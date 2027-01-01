//go:build linux

package collector

import (
	"os"
	"path/filepath"
	"slices"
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

type fakePCI struct{ addr, class, vendor, device string }

func writePCITree(t *testing.T, devs []fakePCI) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range devs {
		writeFiles(t, filepath.Join(root, d.addr), map[string]string{
			"class": d.class + "\n", "vendor": d.vendor + "\n", "device": d.device + "\n",
		})
	}
	return root
}

func cardNames(cards []gpuCard) []string {
	var names []string
	for _, c := range cards {
		names = append(names, c.name)
	}
	return names
}

func TestPCIGPUs(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"pci.ids": testPCIIDs})
	ids := filepath.Join(dir, "pci.ids")
	vmAdapters := []fakePCI{
		{"0000:00:02.0", "0x030000", "0x1234", "0x1111"}, // QEMU std VGA
		{"0000:00:03.0", "0x030000", "0x1013", "0x00b8"}, // Cirrus
		{"0000:03:00.0", "0x030000", "0x102b", "0x0536"}, // Matrox G200 BMC
		{"0000:04:00.0", "0x030000", "0x1a03", "0x2000"}, // ASPEED BMC
	}
	noSMI := func() []nvidiaRow { return nil }

	tests := []struct {
		name string
		devs []fakePCI
		smi  func() []nvidiaRow
		want []string
	}{
		{name: "vm only", devs: vmAdapters, smi: noSMI, want: nil},
		{
			name: "real cards among emulated ones",
			devs: append([]fakePCI{
				{"0000:07:00.0", "0x030000", "0x10de", "0x2803"},
				{"0000:07:00.1", "0x040300", "0x10de", "0x22bd"}, // HDMI audio
				{"0000:0a:00.0", "0x030000", "0x1002", "0x744c"},
				{"0000:00:1f.0", "0x038000", "0x8086", "0xa780"},
			}, vmAdapters...),
			smi: noSMI,
			want: []string{
				"Intel UHD Graphics 770",
				"NVIDIA GeForce RTX 4060 Ti",
				"AMD Radeon RX 7900 XT/7900 XTX/7900 GRE/7900M",
			},
		},
		{
			name: "nvidia-smi name overrides pci.ids",
			devs: []fakePCI{
				{"0000:07:00.0", "0x030000", "0x10de", "0x2803"},
				{"0000:08:00.0", "0x030200", "0x10de", "0x9999"},
			},
			smi: func() []nvidiaRow {
				return parseNvidiaSMI("00000000:07:00.0, 1, 30, NVIDIA GeForce RTX 4060 Ti\n00000000:08:00.0, 1, 30, NVIDIA Unknown\n")
			},
			want: []string{"NVIDIA GeForce RTX 4060 Ti", "NVIDIA Unknown"},
		},
		{
			name: "unknown device without pci.ids entry",
			devs: []fakePCI{{"0000:07:00.0", "0x030200", "0x10de", "0x2330"}, {"0000:09:00.0", "0x030000", "0x10de", "0xffff"}},
			smi:  noSMI,
			want: []string{"NVIDIA H100 SXM5 80GB", "NVIDIA GPU ffff"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cardNames(pciGPUs(writePCITree(t, tt.devs), []string{filepath.Join(t.TempDir(), "missing"), ids}, tt.smi))
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPCIGPUsCapsCount(t *testing.T) {
	var devs []fakePCI
	for i := range maxGPUs + 4 {
		devs = append(devs, fakePCI{addr: "0000:" + string(rune('a'+i)) + "0:00.0", class: "0x030200", vendor: "0x10de", device: "0x2330"})
	}
	got := pciGPUs(writePCITree(t, devs), nil, func() []nvidiaRow { return nil })
	if len(got) != maxGPUs {
		t.Fatalf("got %d GPUs, want %d", len(got), maxGPUs)
	}
}

func TestSysfsGPUStat(t *testing.T) {
	amd := t.TempDir()
	writeFiles(t, amd, map[string]string{
		"gpu_busy_percent":          "37\n",
		"power/runtime_status":      "active\n",
		"hwmon/hwmon3/temp1_input":  "48500\n",
		"hwmon/hwmon3/temp2_input":  "60000\n",
		"hwmon/hwmon3/power1_input": "1\n",
	})
	if s := sysfsGPUStat(amd); s.Usage == nil || *s.Usage != 37 || s.Temp == nil || *s.Temp != 48.5 {
		t.Errorf("amdgpu: %+v", s)
	}
	old := t.TempDir()
	writeFiles(t, old, map[string]string{"hwmon/hwmon0/temp1_input": "52000\n"})
	if s := sysfsGPUStat(old); s.Usage != nil || s.Temp == nil || *s.Temp != 52 {
		t.Errorf("radeon publishes temperature only: %+v", s)
	}
	asleep := t.TempDir()
	writeFiles(t, asleep, map[string]string{"power/runtime_status": "suspended\n", "gpu_busy_percent": "0\n"})
	if s := sysfsGPUStat(asleep); s != (GPUStat{}) {
		t.Errorf("a suspended card must be left alone: %+v", s)
	}
}

func TestBoardGPUs(t *testing.T) {
	cases := []struct {
		name  string
		cards map[string][2]string // card -> driver, compatible
		want  []string
	}{
		{"raspberry pi 5", map[string][2]string{
			"card0": {"v3d", "brcm,2712-v3d\x00"}, "card1": {"vc4-drm", "brcm,bcm2712-vc6\x00"},
		}, []string{"Broadcom VideoCore VII"}},
		{"rockchip", map[string][2]string{"card0": {"rockchip-drm", "rockchip,display-subsystem\x00"}, "card1": {"panfrost", "rockchip,rk3568-mali\x00arm,mali-g52\x00"}}, []string{"ARM Mali-G52"}},
		{"snapdragon", map[string][2]string{"card0": {"msm", "qcom,adreno-750.1\x00qcom,adreno\x00"}}, []string{"Qualcomm Adreno 750"}},
		{"vm", map[string][2]string{"card0": {"bochs-drm", ""}, "card1": {"virtio_gpu", ""}}, nil},
	}
	for _, c := range cases {
		drm := t.TempDir()
		for card, info := range c.cards {
			writeFiles(t, filepath.Join(drm, card), map[string]string{"device/of_node/compatible": info[1]})
			if err := os.Symlink("../../../bus/platform/drivers/"+info[0], filepath.Join(drm, card, "device/driver")); err != nil {
				t.Fatal(err)
			}
		}
		writeFiles(t, filepath.Join(drm, "card0-HDMI-A-1"), map[string]string{"status": "connected\n"})
		if got := boardGPUs(drm); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTruncateUTF8(t *testing.T) {
	if got := truncateUTF8("ab顯示卡", 5); got != "ab顯" {
		t.Fatalf("got %q", got)
	}
}
