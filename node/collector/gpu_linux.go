//go:build linux

package collector

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	pciDevicesDir = "/sys/bus/pci/devices"
	drmDir        = "/sys/class/drm"
)

var pciIDsPaths = []string{"/usr/share/hwdata/pci.ids", "/usr/share/misc/pci.ids", "/usr/share/pci.ids"}

const nvidiaVendor = "10de"

// Only real GPU vendors count. Hypervisor and BMC display adapters (QEMU
// 1234, Cirrus 1013, Matrox 102b, ASPEED 1a03, VMware 15ad, virtio 1af4,
// QXL 1b36, Hyper-V 1414) never reach this map, so plain VMs report no GPU.
var gpuVendors = map[string]string{
	nvidiaVendor: "NVIDIA",
	"1002":       "AMD",
	"8086":       "Intel",
	"1ed5":       "Moore Threads",
}

type pciDisplay struct {
	addr   string // 0000:07:00.0
	vendor string // 10de
	device string // 2803
}

func detectGPUs() []gpuCard {
	cards := pciGPUs(pciDevicesDir, pciIDsPaths, func() []nvidiaRow {
		return queryNvidiaSMI(context.Background())
	})
	if len(cards) == 0 {
		for _, name := range boardGPUs(drmDir) {
			cards = append(cards, gpuCard{name: name})
		}
	}
	return cards
}

func pciGPUs(root string, idsPaths []string, smi func() []nvidiaRow) []gpuCard {
	devs := scanPCIDisplays(root)
	if len(devs) == 0 {
		return nil
	}
	var rows []nvidiaRow
	if slices.ContainsFunc(devs, func(d pciDisplay) bool { return d.vendor == nvidiaVendor }) {
		rows = smi()
	}
	names := pciNames(idsPaths, devs)
	cards := make([]gpuCard, 0, len(devs))
	for _, d := range devs {
		card := gpuCard{addr: d.addr, dir: filepath.Join(root, d.addr), nvidia: d.vendor == nvidiaVendor}
		name := gpuName(d.vendor, d.device, names[d.vendor+":"+d.device])
		if i := findNvidia(rows, card); i >= 0 {
			name = rows[i].name
		}
		card.name = truncateUTF8(name, maxGPUNameBytes)
		cards = append(cards, card)
	}
	return cards
}

// scanPCIDisplays lists display-class PCI functions (class 0x03xxxx) from a
// known GPU vendor, in PCI address order.
func scanPCIDisplays(root string) []pciDisplay {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []pciDisplay
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		if !strings.HasPrefix(readHex(dir, "class"), "03") {
			continue
		}
		vendor := readHex(dir, "vendor")
		if _, ok := gpuVendors[vendor]; !ok {
			continue
		}
		out = append(out, pciDisplay{addr: strings.ToLower(e.Name()), vendor: vendor, device: readHex(dir, "device")})
		if len(out) == maxGPUs {
			break
		}
	}
	return out
}

// readHex reads a sysfs hex attribute like "0x10de\n" as "10de".
func readHex(dir, name string) string {
	return strings.TrimPrefix(strings.ToLower(readTrimmed(dir, name)), "0x")
}

// pciNames resolves "vendor:device" to the pci.ids device name for the given
// devices, reading the first database that exists.
func pciNames(paths []string, devs []pciDisplay) map[string]string {
	want := make(map[string]bool, len(devs))
	for _, d := range devs {
		want[d.vendor+":"+d.device] = true
	}
	names := make(map[string]string, len(want))
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()
		var vendor string
		sc := bufio.NewScanner(f)
		for sc.Scan() && len(names) < len(want) {
			line := sc.Text()
			switch {
			case line == "" || line[0] == '#' || strings.HasPrefix(line, "\t\t"):
			case line[0] == '\t':
				if id, name, ok := splitPCIIDLine(line[1:]); ok && want[vendor+":"+id] {
					names[vendor+":"+id] = name
				}
			case strings.HasPrefix(line, "C "):
				return names // device classes follow the vendor list
			default:
				vendor, _, _ = splitPCIIDLine(line)
			}
		}
		return names
	}
	return names
}

func splitPCIIDLine(s string) (id, name string, ok bool) {
	id, name, ok = strings.Cut(s, "  ")
	return strings.ToLower(id), strings.TrimSpace(name), ok && len(id) == 4
}

// gpuName turns a pci.ids entry like "AD106 [GeForce RTX 4060 Ti]" into
// "NVIDIA GeForce RTX 4060 Ti".
func gpuName(vendor, device, raw string) string {
	brand := gpuVendors[vendor]
	if raw == "" {
		return fmt.Sprintf("%s GPU %s", brand, device)
	}
	if i := strings.LastIndexByte(raw, '['); i >= 0 {
		if j := strings.IndexByte(raw[i:], ']'); j > 1 {
			raw = raw[i+1 : i+j]
		}
	}
	if strings.HasPrefix(raw, brand) {
		return raw
	}
	return brand + " " + raw
}

// sysfsGPUStat reads what the kernel driver publishes: amdgpu has usage and
// temperature, most others only the latter.
func sysfsGPUStat(dir string) GPUStat {
	if dir == "" || gpuAsleep(dir) {
		return GPUStat{}
	}
	stat := GPUStat{Usage: gpuReading(readTrimmed(dir, "gpu_busy_percent"), 1)}
	sensors, _ := filepath.Glob(filepath.Join(dir, "hwmon/hwmon*/temp*_input")) // millidegrees
	for _, s := range sensors {
		if stat.Temp = gpuReading(readTrimmed(s), 1000); stat.Temp != nil {
			break
		}
	}
	return stat
}

// boardGPUs names GPUs built into ARM boards, which are not PCI devices.
// Adapted from komari-agent (MIT, see THIRD_PARTY_NOTICES.md).
func boardGPUs(drm string) []string {
	cards, _ := filepath.Glob(filepath.Join(drm, "card[0-9]*"))
	var names []string
	for _, card := range cards {
		driver, err := os.Readlink(filepath.Join(card, "device/driver"))
		if err != nil { // also skips connectors such as card0-HDMI-A-1
			continue
		}
		name := boardGPUName(filepath.Base(driver), readTrimmed(card, "device/of_node/compatible"))
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

var (
	adrenoModel = regexp.MustCompile(`adreno[-_](\d+)`)
	maliModel   = regexp.MustCompile(`mali[-_]([a-z]\d+)`)
)

// boardGPUName reads the model from the device tree's compatible strings, such
// as "qcom,adreno-750.1" or "arm,mali-g610".
func boardGPUName(driver, compatible string) string {
	compatible = strings.ToLower(compatible)
	model := func(brand string, known ...[2]string) string {
		for _, k := range known {
			if strings.Contains(compatible, k[0]) {
				return brand + " " + k[1]
			}
		}
		return brand
	}
	switch driver {
	case "msm", "msm_drm", "msm_dpu":
		if m := adrenoModel.FindStringSubmatch(compatible); m != nil {
			return "Qualcomm Adreno " + m[1]
		}
		return "Qualcomm Adreno"
	case "panfrost", "panthor", "lima":
		if m := maliModel.FindStringSubmatch(compatible); m != nil {
			return "ARM Mali-" + strings.ToUpper(m[1])
		}
		return "ARM Mali"
	case "vc4", "vc4-drm", "v3d", "v3d-drm":
		return model("Broadcom VideoCore", [2]string{"2712", "VII"}, [2]string{"2711", "VI"}, [2]string{"283", "IV"})
	case "tegra":
		return model("NVIDIA Tegra", [2]string{"tegra234", "Orin"}, [2]string{"tegra194", "Xavier"}, [2]string{"tegra210", "X1"})
	}
	return ""
}
