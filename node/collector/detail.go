package collector

import (
	"cmp"
	"context"
	"maps"
	"runtime"
	"slices"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
)

// Sampling intervals. Reports leave on a timer, and the slack keeps a slightly
// early one from being skipped.
const (
	detailInterval  = 5 * time.Second
	processInterval = 10 * time.Second
	timerSlack      = 500 * time.Millisecond
)

// Bounds mirrored by the master, which drops a breakdown that exceeds them.
const (
	maxCores   = 512
	maxVolumes = 32
	maxDisks   = 32
	maxNICs    = 16
)

// due reports whether another sample should be taken, and if so counts it as
// taken now.
func due(last *time.Time, now time.Time, every time.Duration) bool {
	if !last.IsZero() && now.Sub(*last) < every-timerSlack {
		return false
	}
	*last = now
	return true
}

// detail breaks a sample down. readAt is when its counters were read.
func (c *Collector) detail(ctx context.Context, readAt time.Time, ram memUsage, volumes []volume,
	disks map[string]disk.IOCountersStat, nics map[string]nicBytes,
) *Detail {
	d := &Detail{
		At:       readAt.UnixMilli(),
		MemCache: ram.cache,
		Volumes:  largestVolumes(volumes),
		Disks:    diskCounters(disks),
	}
	if !c.opts.CgroupMemory {
		d.MemARC = min(zfsCache(), ram.used)
	}
	// The kernel's numbers cover the whole machine, not a container's share.
	if !c.opts.CgroupCPU {
		if times, err := cpu.TimesWithContext(ctx, true); err == nil && len(times) > 0 {
			d.CPU, d.Cores = splitCPU(times, runtime.GOOS)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(nics)) {
		// A port nothing was ever plugged into is not worth a chart.
		if n := nics[name]; n != (nicBytes{}) && len(d.NICs) < maxNICs {
			d.NICs = append(d.NICs, NIC{Name: truncateUTF8(name, maxTextBytes), Sent: n.Sent, Recv: n.Recv})
		}
	}
	if now := time.Now(); c.opts.Processes && due(&c.processesAt, now, processInterval) {
		d.Processes = c.processes.sample(ctx, now)
	}
	return d
}

// splitCPU sums what all cores spent their time on, and returns each core's
// busy time. Waiting for the disk is not busy, as in cpuUsage.
func splitCPU(times []cpu.TimesStat, goos string) (*CPUTimes, []uint64) {
	ms := func(seconds float64) uint64 { return uint64(max(0, seconds) * 1000) }
	sum := &CPUTimes{}
	cores := make([]uint64, 0, len(times))
	for _, t := range times {
		user, system := ms(t.User+t.Nice), ms(t.System)
		if goos == "linux" { // elsewhere system time already contains interrupts
			system = ms(t.System + t.Irq + t.Softirq)
		}
		steal := ms(t.Steal)
		sum.User += user
		sum.System += system
		sum.Steal += steal
		sum.IOWait += ms(t.Iowait)
		sum.Idle += ms(t.Idle)
		cores = append(cores, user+system+steal)
	}
	return sum, cores[:min(len(cores), maxCores)]
}

// largestVolumes keeps the order by mountpoint.
func largestVolumes(volumes []volume) []Volume {
	kept := slices.Clone(volumes)
	if len(kept) > maxVolumes {
		slices.SortStableFunc(kept, func(a, b volume) int { return cmp.Compare(b.space.total, a.space.total) })
		kept = kept[:maxVolumes]
		slices.SortFunc(kept, func(a, b volume) int { return cmp.Compare(a.mount, b.mount) })
	}
	out := make([]Volume, len(kept))
	for i, v := range kept {
		out[i] = Volume{
			Mount:  truncateUTF8(v.mount, maxTextBytes),
			Device: truncateUTF8(v.device, maxTextBytes),
			FS:     truncateUTF8(v.fstype, maxTextBytes),
			Total:  v.space.total,
			Used:   v.space.used,
			Free:   v.space.free,
		}
	}
	return out
}

func diskCounters(counters map[string]disk.IOCountersStat) []Disk {
	var out []Disk
	for _, name := range slices.Sorted(maps.Keys(counters)) {
		model, size, ok := describeDisk(name)
		if !ok || len(out) == maxDisks {
			continue
		}
		out = append(out, Disk{
			Name:  truncateUTF8(name, maxTextBytes),
			Model: truncateUTF8(model, maxTextBytes),
			Size:  size,
			Read:  counters[name].ReadBytes,
			Write: counters[name].WriteBytes,
		})
	}
	return out
}
