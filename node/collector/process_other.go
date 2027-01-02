//go:build !linux

package collector

import (
	"context"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

func readProcesses(ctx context.Context) map[int]procSample {
	list, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil
	}
	procs := make(map[int]procSample, len(list))
	for _, p := range list {
		times, err := p.TimesWithContext(ctx)
		if err != nil || p.Pid == 0 { // 0 is the idle time on Windows
			continue
		}
		s := procSample{cpu: time.Duration((times.User + times.System) * float64(time.Second))}
		if mem, err := p.MemoryInfoWithContext(ctx); err == nil {
			s.memory = mem.RSS
		}
		if start, err := p.CreateTimeWithContext(ctx); err == nil {
			s.start = uint64(start)
		}
		procs[int(p.Pid)] = s
	}
	return procs
}

func describeProcess(pid int, _ string) (prog program) {
	if p, err := process.NewProcess(int32(pid)); err == nil {
		prog.name, _ = p.Name()
	}
	return prog
}
