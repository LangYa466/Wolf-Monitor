package collector

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestNICMeter(t *testing.T) {
	at := time.Now()
	var m nicMeter
	step := func(name string, nics map[string]nicBytes, wantSent, wantRecv uint64) {
		t.Helper()
		at = at.Add(3 * time.Second)
		if sent, recv := m.advance(nics, at); sent != wantSent || recv != wantRecv {
			t.Errorf("%s: got %d/%d, want %d/%d", name, sent, recv, wantSent, wantRecv)
		}
	}
	step("first sample is a baseline", map[string]nicBytes{"eth0": {1000, 2000}}, 0, 0)
	step("growth", map[string]nicBytes{"eth0": {1100, 2300}}, 100, 300)
	step("a new interface's history is not traffic", map[string]nicBytes{"eth0": {1100, 2300}, "eth1": {1 << 40, 1 << 40}}, 0, 0)
	step("both grow", map[string]nicBytes{"eth0": {1110, 2300}, "eth1": {1<<40 + 5, 1 << 40}}, 15, 0)
	step("an interface leaving is not negative", map[string]nicBytes{"eth0": {1120, 2300}}, 10, 0)
	step("counter dips to zero", map[string]nicBytes{"eth0": {0, 0}}, 0, 0)
	step("and bounces back with only the surplus counted", map[string]nicBytes{"eth0": {1125, 2301}}, 5, 1)
}

func TestCounterRestartIsAccepted(t *testing.T) {
	c := counterTrack{value: 1 << 30}
	var total uint64
	for v := uint64(0); v <= 100; v++ {
		total += c.advance(v * 10)
	}
	if total != 1000 {
		t.Fatalf("after a real restart: got %d, want 1000", total)
	}
	// Long after the restart, passing the old level is ordinary traffic.
	if got := c.advance(1<<30 + 1000); got != 1<<30 {
		t.Fatalf("passing the old level: got %d, want %d", got, 1<<30)
	}
}

func TestLastReset(t *testing.T) {
	date := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	cases := []struct {
		day       int
		now, want time.Time
	}{
		{1, date(2027, 1, 2), date(2027, 1, 1)},
		{15, date(2027, 1, 2), date(2026, 12, 15)},
		{15, date(2027, 1, 15), date(2027, 1, 15)},
		{31, date(2027, 1, 31).Add(time.Hour), date(2027, 1, 31)},
		{31, date(2027, 2, 28), date(2027, 1, 31)},
		{31, date(2027, 3, 1), date(2027, 3, 1)}, // February has no 31st
		{30, date(2027, 3, 5), date(2027, 3, 1)},
		{29, date(2028, 2, 29), date(2028, 2, 29)},
		{31, date(2027, 5, 10), date(2027, 5, 1)}, // nor has April
	}
	for _, c := range cases {
		if got := lastReset(c.day, c.now); !got.Equal(c.want) {
			t.Errorf("day %d at %s: got %s, want %s", c.day, c.now.Format(time.DateOnly), got.Format(time.DateOnly), c.want.Format(time.DateOnly))
		}
	}
}

func TestTrafficMeterSurvivesRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traffic.json")
	const boot = 1_800_000_000
	now := time.Date(2027, 1, 20, 12, 0, 0, 0, time.Local)
	var m *trafficMeter
	step := func(name string, sent, want uint64) {
		t.Helper()
		now = now.Add(3 * time.Second)
		if got, _ := m.advance(map[string]nicBytes{"eth0": {Sent: sent}}, now); got != want {
			t.Errorf("%s: got %d, want %d", name, got, want)
		}
	}

	m = openTrafficMeter(path, 1, boot, now)
	step("traffic from before monitoring doesn't count", 5000, 0)
	step("growth", 5100, 100)
	m.save(now)

	m = openTrafficMeter(path, 1, boot+1, now)
	step("restart catches up with what it missed", 5400, 400)
	m.save(now)

	m = openTrafficMeter(path, 1, boot+86400, now)
	step("after a reboot the whole counter is new", 70, 470)
	step("growth after the reboot", 80, 480)

	now = time.Date(2027, 2, 1, 0, 0, 0, 0, time.Local)
	step("the reset day starts over", 90, 10)
	m.save(now)

	now = time.Date(2027, 3, 2, 0, 0, 0, 0, time.Local)
	m = openTrafficMeter(path, 1, boot+86400, now)
	step("a reset missed while stopped still happens", 95, 5)

	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	m = openTrafficMeter(path, 1, boot+86400, now)
	step("an unreadable file starts over", 100, 0)
}

func TestTrafficMeterSavesPeriodically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "traffic.json")
	now := time.Now()
	m := openTrafficMeter(path, 1, 1, now)
	m.advance(map[string]nicBytes{"eth0": {}}, now.Add(time.Minute))
	if _, err := os.Stat(path); err == nil {
		t.Error("saved too early")
	}
	m.advance(map[string]nicBytes{"eth0": {}}, now.Add(trafficSaveInterval))
	if _, err := os.Stat(path); err != nil {
		t.Errorf("not saved after %s: %v", trafficSaveInterval, err)
	}
}

func TestSelectNICs(t *testing.T) {
	virtual := map[string]bool{"lo": true, "eth0": false, "eth1": false, "wg0": true, "docker0": true}
	sysfs := func(n string) (bool, bool) { v, ok := virtual[n]; return v, ok }
	names := []string{"lo", "eth0", "eth1", "wg0", "docker0"}
	cases := []struct {
		name string
		opts Options
		want []string
	}{
		{"automatic", Options{}, []string{"eth0", "eth1"}},
		{"exclude", Options{ExcludeNICs: []string{"eth1"}}, []string{"eth0"}},
		{"include may name virtual interfaces", Options{IncludeNICs: []string{"wg*", "eth0"}}, []string{"eth0", "wg0"}},
		{"exclude wins over include", Options{IncludeNICs: []string{"eth*"}, ExcludeNICs: []string{"eth0"}}, []string{"eth1"}},
		{"excluding every real one doesn't fall back to virtual ones", Options{ExcludeNICs: []string{"eth*"}}, nil},
	}
	for _, c := range cases {
		if got := c.opts.selectNICs(names, sysfs); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if !slices.Equal(names, []string{"lo", "eth0", "eth1", "wg0", "docker0"}) {
		t.Errorf("input was modified: %v", names)
	}
}
