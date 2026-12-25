//go:build linux

package collector

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const testPCIIDs = `# sample
1002  Advanced Micro Devices, Inc. [AMD/ATI]
	744c  Navi 31 [Radeon RX 7900 XT/7900 XTX/7900 GRE/7900M]
10de  NVIDIA Corporation
	2803  AD106 [GeForce RTX 4060 Ti]
		10de 0000  subsystem line
	2330  GH100 [H100 SXM5 80GB]
8086  Intel Corporation
	a780  Raptor Lake-S GT1 [UHD Graphics 770]
C 03  Display controller
	00  VGA compatible controller
`

type fakePCI struct{ addr, class, vendor, device, vram string }

func writePCITree(t *testing.T, devs []fakePCI) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range devs {
		dir := filepath.Join(root, d.addr)
		files := map[string]string{"class": d.class, "vendor": d.vendor, "device": d.device}
		if d.vram != "" {
			files["mem_info_vram_total"] = d.vram
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, v := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(v+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

func TestCollectGPUs(t *testing.T) {
	ids := filepath.Join(t.TempDir(), "pci.ids")
	if err := os.WriteFile(ids, []byte(testPCIIDs), 0o644); err != nil {
		t.Fatal(err)
	}
	vmAdapters := []fakePCI{
		{"0000:00:02.0", "0x030000", "0x1234", "0x1111", ""}, // QEMU std VGA
		{"0000:00:03.0", "0x030000", "0x1013", "0x00b8", ""}, // Cirrus
		{"0000:03:00.0", "0x030000", "0x102b", "0x0536", ""}, // Matrox G200 BMC
		{"0000:04:00.0", "0x030000", "0x1a03", "0x2000", ""}, // ASPEED BMC
	}
	noSMI := func() map[string]GPU { return nil }

	tests := []struct {
		name string
		devs []fakePCI
		smi  func() map[string]GPU
		want []GPU
	}{
		{name: "vm only", devs: vmAdapters, smi: noSMI, want: nil},
		{
			name: "real cards among emulated ones",
			devs: append([]fakePCI{
				{"0000:07:00.0", "0x030000", "0x10de", "0x2803", ""},
				{"0000:07:00.1", "0x040300", "0x10de", "0x22bd", ""}, // HDMI audio
				{"0000:0a:00.0", "0x030000", "0x1002", "0x744c", "25753026560"},
				{"0000:00:1f.0", "0x038000", "0x8086", "0xa780", ""},
			}, vmAdapters...),
			smi: noSMI,
			want: []GPU{
				{Name: "Intel UHD Graphics 770"},
				{Name: "NVIDIA GeForce RTX 4060 Ti"},
				{Name: "AMD Radeon RX 7900 XT/7900 XTX/7900 GRE/7900M", VRAM: 25753026560},
			},
		},
		{
			name: "nvidia-smi overrides name and adds VRAM",
			devs: []fakePCI{
				{"0000:07:00.0", "0x030000", "0x10de", "0x2803", ""},
				{"0000:08:00.0", "0x030200", "0x10de", "0x9999", ""},
			},
			smi: func() map[string]GPU {
				return parseNvidiaSMI("00000000:07:00.0, NVIDIA GeForce RTX 4060 Ti, 8188\n00000000:08:00.0, NVIDIA Unknown, [N/A]\n")
			},
			want: []GPU{
				{Name: "NVIDIA GeForce RTX 4060 Ti", VRAM: 8188 * mib},
				{Name: "NVIDIA Unknown"},
			},
		},
		{
			name: "unknown device without pci.ids entry",
			devs: []fakePCI{{"0000:07:00.0", "0x030200", "0x10de", "0x2330", ""}, {"0000:09:00.0", "0x030000", "0x10de", "0xffff", ""}},
			smi:  noSMI,
			want: []GPU{{Name: "NVIDIA H100 SXM5 80GB"}, {Name: "NVIDIA GPU ffff"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := writePCITree(t, tt.devs)
			got := collectGPUs(root, []string{filepath.Join(t.TempDir(), "missing"), ids}, tt.smi)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCollectGPUsCapsCount(t *testing.T) {
	var devs []fakePCI
	for i := range maxGPUs + 4 {
		devs = append(devs, fakePCI{addr: "0000:" + string(rune('a'+i)) + "0:00.0", class: "0x030200", vendor: "0x10de", device: "0x2330"})
	}
	got := collectGPUs(writePCITree(t, devs), nil, func() map[string]GPU { return nil })
	if len(got) != maxGPUs {
		t.Fatalf("got %d GPUs, want %d", len(got), maxGPUs)
	}
}

func TestTruncateUTF8(t *testing.T) {
	if got := truncateUTF8("ab顯示卡", 5); got != "ab顯" {
		t.Fatalf("got %q", got)
	}
}
