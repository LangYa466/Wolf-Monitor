package collector

import "testing"

func TestGPUStatsLineUpWithCards(t *testing.T) {
	rows := parseNvidiaSMI("00000000:07:00.0, 42, 61, NVIDIA GeForce RTX 4060 Ti\n" +
		"00000000:08:00.0, [N/A], 55, NVIDIA T4, rev 2\n" +
		"garbage\n")
	if len(rows) != 2 || rows[0].addr != "0000:07:00.0" || rows[1].name != "NVIDIA T4, rev 2" {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[1].stat.Usage != nil || *rows[1].stat.Temp != 55 {
		t.Fatalf("an unsupported value must stay unknown: %+v", rows[1].stat)
	}

	byAddr := &Collector{opts: Options{GPU: true}, smi: rows, cards: []gpuCard{
		{name: "NVIDIA T4", addr: "0000:08:00.0", nvidia: true},
		{name: "Intel UHD Graphics 770"},
		{name: "NVIDIA GeForce RTX 4060 Ti", addr: "0000:07:00.0", nvidia: true},
	}}
	stats := byAddr.gpuStats()
	if len(stats) != 3 || *stats[0].Temp != 55 || stats[1] != (GPUStat{}) || *stats[2].Usage != 42 {
		t.Fatalf("by address: %+v", stats)
	}

	// Windows reports no PCI address, and twins share a name.
	twins := parseNvidiaSMI("00000000:01:00.0, 10, 40, GeForce GTX 1080\n00000000:02:00.0, 20, 50, GeForce GTX 1080\n")
	byName := &Collector{opts: Options{GPU: true}, smi: twins, cards: []gpuCard{
		{name: "NVIDIA GeForce GTX 1080", nvidia: true},
		{name: "NVIDIA GeForce GTX 1080", nvidia: true},
	}}
	stats = byName.gpuStats()
	if len(stats) != 2 || *stats[0].Usage != 10 || *stats[1].Usage != 20 {
		t.Fatalf("by name: %+v", stats)
	}
	if len(byName.smi) != 2 || *byName.smi[0].stat.Usage != 10 {
		t.Fatalf("shared readings were modified: %+v", byName.smi)
	}

	byName.smi = nil
	if stats := byName.gpuStats(); stats != nil {
		t.Fatalf("without readings the field must be omitted: %+v", stats)
	}
}
