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
	swap.total = m["SwapTotal"]
	swap.used = less(swap.total, m["SwapFree"]+m["SwapCached"])
	return ram, swap
}
