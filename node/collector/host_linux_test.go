//go:build linux

package collector

import (
	"testing"
	"time"
)

func TestPrettyName(t *testing.T) {
	cases := []struct{ pretty, id, full, want string }{
		{"Debian GNU/Linux 13 (trixie)", "13", "13.8", "Debian GNU/Linux 13.8 (trixie)"},
		{"Debian GNU/Linux 13 (trixie)", "13", "trixie/sid", "Debian GNU/Linux 13 (trixie)"},
		{"Ubuntu 24.04.4 LTS", "24.04", "24.04", "Ubuntu 24.04.4 LTS"},
		{"AlmaLinux 9.6 (Sage Margay)", "9.6", "9.6", "AlmaLinux 9.6 (Sage Margay)"},
		{"Arch Linux", "", "", "Arch Linux"},
		{"Nobara", "44", "44", "Nobara 44"},
		{"", "", "", "Linux"},
	}
	for _, c := range cases {
		release := map[string]string{"PRETTY_NAME": c.pretty, "VERSION_ID": c.id}
		if got := prettyName(release, c.full); got != c.want {
			t.Errorf("prettyName(%q, %q) = %q, want %q", c.pretty, c.full, got, c.want)
		}
	}
}

func TestProductNames(t *testing.T) {
	if got := proxmoxName("pve-manager/9.3.1/4cbab754a7da645d (running kernel: 7.0.14-34-pve)", "trixie"); got != "Proxmox VE 9.3.1 (trixie)" {
		t.Errorf("proxmox: %q", got)
	}
	if got := proxmoxName("", "trixie"); got != "Proxmox VE" {
		t.Errorf("proxmox without a version: %q", got)
	}

	cases := []struct {
		name  string
		files map[string]string
		got   func(root string) string
		want  string
	}{
		{"synology", map[string]string{
			"etc/synoinfo.conf":    "unique=\"synology_geminilake_920+\"\n",
			"etc.defaults/VERSION": "majorversion=\"7\"\nproductversion=\"7.2.2\"\n",
		}, synologyName, "Synology 920+ DSM 7.2.2"},
		{"not synology", map[string]string{"etc/os-release": "ID=debian\n"}, synologyName, ""},
		{"fnOS", map[string]string{"usr/trim/BUILD_VERSION": "1.1.11\n"}, fnOSName, "fnOS 1.1.11"},
		{"not fnOS", nil, fnOSName, ""},
		{"android", map[string]string{
			"system/build.prop": "ro.build.version.release=14\nro.product.brand=google\nro.product.model=Pixel 8\n",
		}, androidName, "Android 14 (google Pixel 8)"},
		{"not android", nil, androidName, ""},
	}
	for _, c := range cases {
		root := t.TempDir()
		writeFiles(t, root, c.files)
		if got := c.got(root); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestParseMeminfo(t *testing.T) {
	const meminfo = `MemTotal:        1000 kB
MemFree:          200 kB
MemAvailable:     550 kB
Buffers:           50 kB
Cached:           400 kB
SwapCached:        30 kB
Shmem:            100 kB
SReclaimable:      50 kB
SwapTotal:        500 kB
SwapFree:         300 kB
HugePages_Total:       0
`
	ram, swap := parseMeminfo(meminfo, false)
	// 1000 - free 200 - droppable 500 + shared 100
	if want := (memUsage{1000 << 10, 400 << 10, 400 << 10}); ram != want {
		t.Errorf("ram = %+v, want %+v", ram, want)
	}
	if want := (memUsage{total: 500 << 10, used: 170 << 10}); swap != want {
		t.Errorf("swap = %+v, want %+v", swap, want)
	}
	if ram, _ := parseMeminfo(meminfo, true); ram.used != 800<<10 || ram.cache != 0 {
		t.Errorf("with cache: %+v", ram)
	}
	// Containers can report more cache than used memory; never underflow.
	if ram, _ := parseMeminfo("MemTotal: 100 kB\nMemFree: 60 kB\nCached: 90 kB\n", false); ram.used != 40<<10 {
		t.Errorf("inconsistent counters: used = %d", ram.used)
	}
	if ram, swap := parseMeminfo("", false); ram != (memUsage{}) || swap != (memUsage{}) {
		t.Errorf("empty file: %+v %+v", ram, swap)
	}
}

func TestCgroupCPU(t *testing.T) {
	start := time.Now()
	cases := []struct {
		name          string
		before, after map[string]string
		want          float64
	}{
		{
			"v2 quota of two cores",
			map[string]string{"cpu.stat": "usage_usec 1000000\nuser_usec 1\n", "cpu.max": "200000 100000"},
			map[string]string{"cpu.stat": "usage_usec 2000000\n"},
			50, // 1s of CPU in 1s, two cores allowed
		},
		{
			"v2 unlimited falls back to the cpuset",
			map[string]string{"cpu.stat": "usage_usec 0\n", "cpu.max": "max 100000", "cpuset.cpus.effective": "0-2,7"},
			map[string]string{"cpu.stat": "usage_usec 1000000\n"},
			25,
		},
		{
			"v1 combined hierarchy",
			map[string]string{"cpu,cpuacct/cpuacct.usage": "0", "cpu,cpuacct/cpu.cfs_quota_us": "50000", "cpu,cpuacct/cpu.cfs_period_us": "100000"},
			map[string]string{"cpu,cpuacct/cpuacct.usage": "250000000"},
			50,
		},
	}
	for _, c := range cases {
		root := t.TempDir()
		var cg cgroupCPU
		writeFiles(t, root, c.before)
		if _, ok := cg.sample(root, 8, start); ok {
			t.Errorf("%s: first sample has nothing to compare with", c.name)
		}
		writeFiles(t, root, c.after)
		if got, ok := cg.sample(root, 8, start.Add(time.Second)); !ok || got != c.want {
			t.Errorf("%s: got %v %v, want %v", c.name, got, ok, c.want)
		}
	}
	var cg cgroupCPU
	if _, ok := cg.sample(t.TempDir(), 8, start); ok {
		t.Error("no cgroup files must fall back to the host's numbers")
	}
}

func TestCgroupMemory(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  memUsage
		ok    bool
	}{
		{"v2", map[string]string{"memory.max": "1073741824", "memory.current": "536870912"}, memUsage{total: 1 << 30, used: 1 << 29}, true},
		{"v2 unlimited", map[string]string{"memory.max": "max", "memory.current": "536870912"}, memUsage{}, false},
		{"v1", map[string]string{"memory/memory.limit_in_bytes": "1048576", "memory/memory.usage_in_bytes": "4096"}, memUsage{total: 1 << 20, used: 4096}, true},
		{"v1 unlimited", map[string]string{"memory/memory.limit_in_bytes": "9223372036854771712", "memory/memory.usage_in_bytes": "4096"}, memUsage{}, false},
		{"none", nil, memUsage{}, false},
	}
	for _, c := range cases {
		root := t.TempDir()
		writeFiles(t, root, c.files)
		if got, ok := cgroupMemory(root); got != c.want || ok != c.ok {
			t.Errorf("%s: got %+v %v, want %+v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}
