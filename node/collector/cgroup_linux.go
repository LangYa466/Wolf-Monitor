//go:build linux

package collector

// Container limits, adapted from komari-agent (MIT, see
// THIRD_PARTY_NOTICES.md).

import (
	"strconv"
	"strings"
	"time"
)

// cgroupRoot is the mounted hierarchy, which covers the whole container. The
// node's own cgroup would only account for its service.
const cgroupRoot = "/sys/fs/cgroup"

// cgroupCPU measures a container's CPU time against the cores it may use.
type cgroupCPU struct {
	at    time.Time
	usage uint64 // nanoseconds
	cores float64
}

func (c *cgroupCPU) sample(root string, cpus int, now time.Time) (float64, bool) {
	prev := *c
	*c = cgroupCPU{}
	usage, ok := cgroupCPUTime(root)
	if !ok {
		return 0, false
	}
	*c = cgroupCPU{at: now, usage: usage, cores: cgroupCores(root, cpus)}
	elapsed := now.Sub(prev.at)
	if prev.at.IsZero() || elapsed <= 0 || usage < prev.usage || c.cores != prev.cores {
		return 0, false
	}
	return min(100, 100*float64(usage-prev.usage)/float64(elapsed)/c.cores), true
}

// firstOf returns the first non-empty file; v1 mounts cpu and cpuacct either
// separately or together, in either order.
func firstOf(root string, files ...string) string {
	for _, f := range files {
		if s := readTrimmed(root, f); s != "" {
			return s
		}
	}
	return ""
}

func cgroupCPUTime(root string) (uint64, bool) {
	for line := range strings.Lines(readTrimmed(root, "cpu.stat")) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "usage_usec "); ok {
			usec, err := strconv.ParseUint(v, 10, 64)
			return usec * 1000, err == nil
		}
	}
	nsec, err := strconv.ParseUint(firstOf(root,
		"cpuacct/cpuacct.usage", "cpu,cpuacct/cpuacct.usage", "cpuacct,cpu/cpuacct.usage"), 10, 64)
	return nsec, err == nil
}

// cgroupCores is the tightest of the machine's cores, the CPU quota and the
// cpuset.
func cgroupCores(root string, cpus int) float64 {
	cores := float64(cpus)
	quota, period, _ := strings.Cut(readTrimmed(root, "cpu.max"), " ")
	if quota == "" {
		quota = firstOf(root, "cpu/cpu.cfs_quota_us", "cpu,cpuacct/cpu.cfs_quota_us", "cpuacct,cpu/cpu.cfs_quota_us")
		period = firstOf(root, "cpu/cpu.cfs_period_us", "cpu,cpuacct/cpu.cfs_period_us", "cpuacct,cpu/cpu.cfs_period_us")
	}
	q, errQ := strconv.ParseUint(quota, 10, 64) // "max" and "-1" mean no limit
	p, errP := strconv.ParseUint(period, 10, 64)
	if errQ == nil && errP == nil && q > 0 && p > 0 {
		cores = min(cores, float64(q)/float64(p))
	}
	if n := cpusetSize(firstOf(root, "cpuset.cpus.effective", "cpuset/cpuset.cpus")); n > 0 {
		cores = min(cores, float64(n))
	}
	return cores
}

// cpusetSize counts the CPUs in a list like "0-3,7", 0 when malformed.
func cpusetSize(list string) int {
	n := 0
	for span := range strings.SplitSeq(list, ",") {
		first, last, ranged := strings.Cut(span, "-")
		if !ranged {
			last = first
		}
		lo, errLo := strconv.Atoi(first)
		hi, errHi := strconv.Atoi(last)
		if errLo != nil || errHi != nil || hi < lo {
			return 0
		}
		n += hi - lo + 1
	}
	return n
}

// cgroupMemory returns the container's limit and usage, false without a limit.
func cgroupMemory(root string) (memUsage, bool) {
	limit, usage := readTrimmed(root, "memory.max"), "memory.current"
	if limit == "" {
		limit, usage = readTrimmed(root, "memory/memory.limit_in_bytes"), "memory/memory.usage_in_bytes"
	}
	total, err := strconv.ParseUint(limit, 10, 64)
	// v2 spells unlimited "max", v1 as a huge page-aligned number.
	if err != nil || total == 0 || total >= 1<<60 {
		return memUsage{}, false
	}
	used, err := strconv.ParseUint(readTrimmed(root, usage), 10, 64)
	if err != nil {
		return memUsage{}, false
	}
	return memUsage{total: total, used: min(used, total)}, true
}
