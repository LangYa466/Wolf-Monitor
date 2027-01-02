//go:build linux

package collector

import (
	"strconv"
	"strings"
)

func readMemory(opts Options) (ram, swap memUsage) {
	ram, swap = parseMeminfo(readTrimmed(procPath("meminfo")), opts.MemoryIncludeCache)
	if opts.CgroupMemory {
		if limited, ok := cgroupMemory(cgroupRoot); ok {
			ram = limited
		}
	}
	return ram, swap
}

// parseMeminfo counts used RAM the way htop does: cache and buffers the kernel
// can drop are free, shared memory is not. Swap that is also still in RAM
// (SwapCached) doesn't count as used.
func parseMeminfo(meminfo string, includeCache bool) (ram, swap memUsage) {
	m := map[string]uint64{}
	for line := range strings.Lines(meminfo) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if kb, err := strconv.ParseUint(f[1], 10, 64); err == nil {
			m[strings.TrimSuffix(f[0], ":")] = kb * 1024
		}
	}
	less := func(total, part uint64) uint64 { return total - min(part, total) }

	ram.total = m["MemTotal"]
	ram.used = less(ram.total, m["MemFree"])
	if droppable := m["Cached"] + m["SReclaimable"] + m["Buffers"]; !includeCache && droppable <= ram.used {
		ram.used = min(ram.used-droppable+m["Shmem"], ram.total)
	}
	ram.cache = less(less(ram.total, m["MemFree"]), ram.used)
	swap.total = m["SwapTotal"]
	swap.used = less(swap.total, m["SwapFree"]+m["SwapCached"])
	return ram, swap
}

// zfsCache is the size of the ZFS read cache, which Linux counts as used. LXC
// shows the host's here next to the container's own meminfo, so skip it then.
func zfsCache() uint64 {
	for line := range strings.Lines(readTrimmed(procPath("spl/kstat/zfs/arcstats"))) {
		f := strings.Fields(line) // name, type, value
		if len(f) != 3 || f[0] != "size" {
			continue
		}
		if strings.Contains(readTrimmed(procPath("self/mountinfo")), " /proc/meminfo ") {
			return 0
		}
		size, _ := strconv.ParseUint(f[2], 10, 64)
		return size
	}
	return 0
}
