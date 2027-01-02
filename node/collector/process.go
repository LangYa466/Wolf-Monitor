package collector

import (
	"cmp"
	"context"
	"slices"
	"time"
)

// topPrograms is how many of the busiest and of the biggest programs are
// reported, so up to twice as many in total.
const topPrograms = 10

const maxProgramName = 64

// program is what processes are grouped by.
type program struct{ name, container string }

// procSample is a process at one moment.
type procSample struct {
	program
	comm   string
	cpu    time.Duration // spent since it started
	start  uint64        // tells a reused PID apart
	memory uint64        // resident, including shared
	shared uint64
}

// processMeter ranks programs by what they used since the previous sample.
type processMeter struct {
	prev map[int]procSample
	at   time.Time
}

func (m *processMeter) sample(ctx context.Context, now time.Time) []Process {
	procs := readProcesses(ctx)
	for pid, p := range procs {
		// Naming a process takes more reads than measuring it, so do it once.
		if old, ok := m.prev[pid]; ok && old.start == p.start && old.comm == p.comm {
			p.program = old.program
		} else {
			p.program = describeProcess(pid, p.comm)
		}
		procs[pid] = p
	}
	return m.top(procs, now)
}

// top returns the busiest programs followed by the biggest others. The first
// call has nothing to compare with and returns nil.
func (m *processMeter) top(procs map[int]procSample, now time.Time) []Process {
	prev, elapsed := m.prev, now.Sub(m.at)
	m.prev, m.at = procs, now
	if prev == nil || elapsed <= 0 {
		return nil
	}
	type usage struct {
		count, pid      int
		cpu             time.Duration
		private, shared uint64
	}
	programs := map[program]usage{}
	for pid, p := range procs {
		if p.name == "" { // ended before it was named
			continue
		}
		spent := p.cpu
		if old, ok := prev[pid]; ok && old.start == p.start {
			spent -= old.cpu
		}
		u := programs[p.program]
		u.count++
		u.pid = pid
		u.cpu += max(0, spent)
		// Workers map the same memory. Counting it in each would make a
		// database look many times bigger than the machine.
		u.private += p.memory - min(p.shared, p.memory)
		u.shared = max(u.shared, min(p.shared, p.memory))
		programs[p.program] = u
	}
	list := make([]Process, 0, len(programs))
	for prog, u := range programs {
		if u.count > 1 {
			u.pid = 0
		}
		list = append(list, Process{
			Name:      truncateUTF8(prog.name, maxProgramName),
			Container: truncateUTF8(prog.container, maxProgramName),
			PID:       u.pid,
			Count:     u.count,
			CPU:       round2(100 * float64(u.cpu) / float64(elapsed)),
			Memory:    u.private + u.shared,
		})
	}
	byName := func(a, b Process) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Container, b.Container))
	}
	slices.SortFunc(list, func(a, b Process) int {
		return cmp.Or(cmp.Compare(b.CPU, a.CPU), cmp.Compare(b.Memory, a.Memory), byName(a, b))
	})
	slices.SortFunc(list[min(len(list), topPrograms):], func(a, b Process) int {
		return cmp.Or(cmp.Compare(b.Memory, a.Memory), byName(a, b))
	})
	return list[:min(len(list), 2*topPrograms)]
}
