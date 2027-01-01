//go:build !linux

package collector

import "github.com/shirou/gopsutil/v4/mem"

func readMemory(opts Options) (ram, swap memUsage) {
	if v, err := mem.VirtualMemory(); err == nil {
		ram = memUsage{total: v.Total, used: v.Total - v.Available}
		if opts.MemoryIncludeCache {
			ram.used = v.Total - v.Free
		}
	}
	if s, err := mem.SwapMemory(); err == nil {
		swap = memUsage{total: s.Total, used: s.Used}
	}
	return ram, swap
}
