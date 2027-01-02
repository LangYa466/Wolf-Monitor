package collector

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
)

var start = time.Now()

func TestDueToleratesAnEarlyTimer(t *testing.T) {
	var last time.Time
	var taken []int
	for s := 0; s <= 15; s += 3 {
		// Reports every 3 s, each up to 200 ms early.
		if due(&last, start.Add(time.Duration(s)*time.Second-time.Duration(s*13)*time.Millisecond), detailInterval) {
			taken = append(taken, s)
		}
	}
	if want := []int{0, 6, 12}; !slices.Equal(taken, want) {
		t.Errorf("sampled at %v s, want %v", taken, want)
	}
	last = start
	if !due(&last, start.Add(4990*time.Millisecond), detailInterval) {
		t.Error("a 5 s timer firing 10 ms early must not skip every other sample")
	}
}

func TestSplitCPU(t *testing.T) {
	times := []cpu.TimesStat{
		{User: 10, Nice: 1, System: 5, Irq: 0.5, Softirq: 0.25, Iowait: 2, Steal: 3, Idle: 100, Guest: 4},
		{User: 1, System: 1, Idle: 120},
	}
	sum, cores := splitCPU(times, "linux")
	// Guest time is already part of user time.
	if want := (CPUTimes{User: 12000, System: 6750, IOWait: 2000, Steal: 3000, Idle: 220000}); *sum != want {
		t.Errorf("got %+v, want %+v", *sum, want)
	}
	if want := []uint64{19750, 2000}; !slices.Equal(cores, want) {
		t.Errorf("busy time per core %v, want %v", cores, want)
	}
	if sum, _ := splitCPU(times, "windows"); sum.System != 6000 {
		t.Errorf("system time %d counts interrupts twice", sum.System)
	}
	many := make([]cpu.TimesStat, maxCores+1)
	if _, cores := splitCPU(many, "linux"); len(cores) != maxCores {
		t.Errorf("%d cores reported", len(cores))
	}
}

func TestLargestVolumes(t *testing.T) {
	var volumes []volume
	for i := range maxVolumes + 5 {
		volumes = append(volumes, volume{mount: fmt.Sprintf("/v%02d", i), space: diskSpace{total: uint64(100 + i)}})
	}
	got := largestVolumes(volumes)
	if len(got) != maxVolumes || got[0].Mount != "/v05" || got[maxVolumes-1].Mount != fmt.Sprintf("/v%02d", maxVolumes+4) {
		t.Errorf("kept %d, from %s to %s", len(got), got[0].Mount, got[len(got)-1].Mount)
	}
}

func TestProgramRanking(t *testing.T) {
	proc := func(name string, cpu time.Duration, start, memory, shared uint64) procSample {
		return procSample{program: program{name: name}, cpu: cpu, start: start, memory: memory, shared: shared}
	}
	inContainer := func(p procSample, container string) procSample {
		p.container = container
		return p
	}
	old := map[int]procSample{
		1: proc("init", time.Hour, 1, 5, 0),
		2: proc("busy", time.Minute, 2, 1, 0),
		3: proc("reused", time.Hour, 3, 1, 0),
	}
	cur := map[int]procSample{
		1: proc("init", time.Hour, 1, 5, 0),
		2: proc("busy", time.Minute+15*time.Second, 2, 1, 0),
		3: proc("reused", time.Second, 99, 1, 0),
		4: proc("new", 2*time.Second, 100, 1, 0),
		5: proc("", 9*time.Second, 101, 1, 0),
		// A database: three workers sharing 9000, each with a little of its own.
		10: inContainer(proc("postgres", 200*time.Millisecond, 6, 9010, 9000), "db"),
		11: inContainer(proc("postgres", 300*time.Millisecond, 7, 9020, 9000), "db"),
		12: inContainer(proc("postgres", 0, 8, 530, 500), "db"),
		13: inContainer(proc("postgres", 0, 9, 700, 0), "other"),
	}
	for i := range 40 {
		p := proc(fmt.Sprintf("idle%02d", i), 0, 5, uint64(1000+i), 0)
		old[100+i], cur[100+i] = p, p
	}
	var m processMeter
	if got := m.top(old, start); got != nil {
		t.Fatalf("nothing to compare with yet: %+v", got)
	}
	got := m.top(cur, start.Add(10*time.Second))
	if len(got) != 2*topPrograms {
		t.Fatalf("%d programs", len(got))
	}
	for i, want := range []Process{
		{Name: "busy", PID: 2, Count: 1, CPU: 150, Memory: 1}, // one and a half cores
		{Name: "new", PID: 4, Count: 1, CPU: 20, Memory: 1},
		{Name: "reused", PID: 3, Count: 1, CPU: 10, Memory: 1},
		{Name: "postgres", Container: "db", Count: 3, CPU: 5, Memory: 9060},
		{Name: "idle39", PID: 139, Count: 1, Memory: 1039},
	} {
		if got[i] != want {
			t.Errorf("#%d: got %+v, want %+v", i, got[i], want)
		}
	}
	if !slices.IsSortedFunc(got[topPrograms:], func(a, b Process) int { return int(b.Memory) - int(a.Memory) }) {
		t.Errorf("the rest is not sorted by memory: %+v", got[topPrograms:])
	}
}

// Runs the real system calls on whatever OS the tests run on.
func TestReadProcessesFindsThisOne(t *testing.T) {
	block := make([]byte, 64<<20)
	for i := range block {
		block[i] = byte(i)
	}
	pid := os.Getpid()
	p, ok := readProcesses(t.Context())[pid]
	if !ok || p.memory < 32<<20 || p.shared > p.memory || p.start == 0 || p.cpu < 0 || p.cpu > time.Hour {
		t.Errorf("found %v: %+v", ok, p)
	}
	if got := describeProcess(pid, p.comm); got.name == "" {
		t.Error("no name")
	}
	runtime.KeepAlive(block)
}
