package main

import (
	"encoding/json"
	"flag"
	"reflect"
	"testing"

	"github.com/LangYa466/Wolf-Monitor/node/collector"
)

func TestDetectSettings(t *testing.T) {
	cfg := defaultConfig()
	file := `{"token":"x","month_rotate":5,"exclude_nics":"tun0, wg*","gpu":false,"processes":false,"include_mountpoint":"/;/my data"}`
	if err := json.Unmarshal([]byte(file), &cfg); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WOLF_MONTH_ROTATE", "10")
	t.Setenv("WOLF_CGROUP_CPU", "true")
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	for _, o := range cfg.Detect.options() {
		o.fromEnv()
		o.addFlag(fs)
	}
	if err := fs.Parse([]string{"-month-rotate", "20", "--zfs-pools", "tank;rpool", "-disk-total=1.5G", "-custom-ipv4", "203.0.113.9"}); err != nil {
		t.Fatal(err)
	}
	want := collector.Options{
		ExcludeNICs:     []string{"tun0", "wg*"},
		Mountpoints:     []string{"/", "/my data"},
		ZFSPools:        []string{"tank", "rpool"},
		DiskTotal:       3 << 29,
		CgroupCPU:       true,
		TrafficResetDay: 20, // flag over variable over file
		StateDir:        "/state",
		IPv4:            "203.0.113.9",
	}
	if got := cfg.collectorOptions("/state"); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestBadSettingsAreIgnored(t *testing.T) {
	d := Detect{DiskTotal: "lots", MonthRotate: 42, CustomIPv4: "2001:db8::1", CustomIPv6: "nope"}
	if got := d.collectorOptions(""); !reflect.DeepEqual(got, collector.Options{}) {
		t.Errorf("got %+v, want defaults", got)
	}
}

func TestDefaultsSampleEverything(t *testing.T) {
	if got := defaultConfig().collectorOptions(""); !reflect.DeepEqual(got, collector.Options{GPU: true, Processes: true}) {
		t.Errorf("got %+v", got)
	}
}
