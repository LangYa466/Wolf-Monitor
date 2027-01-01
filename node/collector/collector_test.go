package collector

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/sensors"
)

// Runs the real system calls on whatever OS the tests run on.
func TestCollectOnThisMachine(t *testing.T) {
	dir := t.TempDir()
	c := New(Options{GPU: true, TrafficResetDay: 1, StateDir: dir}, "1.2.3")
	c.Collect(t.Context())
	time.Sleep(300 * time.Millisecond)
	m, h := c.Collect(t.Context()), c.Host()

	hostname, _ := os.Hostname()
	if h.Hostname != hostname || h.AgentVersion != "1.2.3" || h.TrafficResetDay != 1 {
		t.Errorf("identity: %+v", h)
	}
	if h.OS == "" || h.OSName == "" || h.KernelArch == "" || h.BootTime == 0 || h.CPUCores < 1 {
		t.Errorf("missing host facts: %+v", h)
	}
	if h.MemTotal == 0 || m.MemUsed == 0 || m.MemUsed > h.MemTotal || m.MemPercent <= 0 || m.MemPercent > 100 {
		t.Errorf("memory: %d of %d (%v%%)", m.MemUsed, h.MemTotal, m.MemPercent)
	}
	if h.DiskTotal == 0 || m.DiskUsed == 0 || m.DiskUsed > h.DiskTotal || m.DiskPercent <= 0 || m.DiskPercent > 100 {
		t.Errorf("disk: %d of %d (%v%%)", m.DiskUsed, h.DiskTotal, m.DiskPercent)
	}
	if m.CPUUsage < 0 || m.CPUUsage > 100 || m.Uptime == 0 || m.Procs == 0 {
		t.Errorf("metrics: %+v", m)
	}
	if m.GPUs != nil && len(m.GPUs) != len(h.GPUs) {
		t.Errorf("%d GPU readings for %d cards", len(m.GPUs), len(h.GPUs))
	}
	if b, err := json.Marshal(h); err != nil || len(b) > 4096 {
		t.Errorf("host info must fit the master's 4096-byte limit: %d, %v", len(b), err)
	}
	c.Close()
	if _, err := os.Stat(filepath.Join(dir, "traffic.json")); err != nil {
		t.Errorf("monthly totals not saved: %v", err)
	}
}

func TestCPUTemp(t *testing.T) {
	type temps = []sensors.TemperatureStat
	cases := []struct {
		name string
		in   temps
		want float64
	}{
		{"ryzen", temps{{SensorKey: "nvme_composite", Temperature: 70}, {SensorKey: "k10temp_tctl", Temperature: 42}, {SensorKey: "k10temp_tccd1", Temperature: 45}}, 42},
		{"threadripper reports tctl with an offset", temps{{SensorKey: "k10temp_tctl", Temperature: 87}, {SensorKey: "k10temp_tdie", Temperature: 60}}, 60},
		{"intel, hottest socket", temps{{SensorKey: "coretemp_package_id_0", Temperature: 50}, {SensorKey: "coretemp_package_id_1", Temperature: 55}, {SensorKey: "coretemp_core_0", Temperature: 58}}, 55},
		{"arm board", temps{{SensorKey: "cpu_thermal", Temperature: 48.3}}, 48.3},
		{"acpi as a last resort", temps{{SensorKey: "acpitz", Temperature: 27.8}, {SensorKey: "iwlwifi_1", Temperature: 40}}, 27.8},
		{"broken reading", temps{{SensorKey: "k10temp_tctl", Temperature: 65261}, {SensorKey: "acpitz", Temperature: 30}}, 30},
		{"vm", nil, 0},
	}
	for _, c := range cases {
		if got := cpuTemp(c.in); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
