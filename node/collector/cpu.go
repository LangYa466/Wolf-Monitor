package collector

import (
	"context"
	"runtime"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
)

type cpuIdentity struct {
	model             string
	logical, physical int
}

func identifyCPU() cpuIdentity {
	var id cpuIdentity
	infos, err := cpu.Info()
	known := err == nil && len(infos) > 0
	if known {
		id.model = strings.TrimSpace(infos[0].ModelName)
	}
	if id.model == "" {
		id.model = boardCPUName(readTrimmed(procPath("cpuinfo")))
	}
	if id.model == "" && known {
		id.model = strings.TrimSpace(infos[0].VendorID + " " + infos[0].Family)
	}
	id.logical, _ = cpu.Counts(true)
	id.physical, _ = cpu.Counts(false)
	return id
}

// boardCPUName finds the capitalised model line ARM kernels add to cpuinfo.
func boardCPUName(cpuinfo string) string {
	for line := range strings.Lines(cpuinfo) {
		key, value, _ := strings.Cut(line, ":")
		switch strings.TrimSpace(key) {
		case "Model", "Hardware", "Processor":
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// cpuUsage is the average since the previous call, so spikes between two
// reports are not missed.
func (c *Collector) cpuUsage(ctx context.Context, now time.Time) float64 {
	if c.opts.CgroupCPU {
		if pct, ok := c.cgroup.sample(cgroupRoot, runtime.NumCPU(), now); ok {
			return pct
		}
	}
	pcts, err := cpu.PercentWithContext(ctx, 0, false)
	if err != nil || len(pcts) == 0 {
		return 0
	}
	return pcts[0]
}
