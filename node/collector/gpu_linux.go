//go:build linux

package collector

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	pciDevicesDir    = "/sys/bus/pci/devices"
	nvidiaSMITimeout = 5 * time.Second
	mib              = 1 << 20
)

var pciIDsPaths = []string{"/usr/share/hwdata/pci.ids", "/usr/share/misc/pci.ids", "/usr/share/pci.ids"}

// Only real GPU vendors count. Hypervisor and BMC display adapters (QEMU
// 1234, Cirrus 1013, Matrox 102b, ASPEED 1a03, VMware 15ad, virtio 1af4,
// QXL 1b36, Hyper-V 1414) never reach this map, so plain VMs report no GPU.
var gpuVendors = map[string]string{
	"10de": "NVIDIA",
	"1002": "AMD",
	"8086": "Intel",
}

type pciDisplay struct {
	addr   string // 0000:07:00.0
	vendor string // 10de
	device string // 2803
	vram   uint64 // bytes; amdgpu only
}

func detectGPUs() []GPU {
	return collectGPUs(pciDevicesDir, pciIDsPaths, queryNvidiaSMI)
}

func collectGPUs(root string, idsPaths []string, smi func() map[string]GPU) []GPU {
	devs := scanPCIDisplays(root)
	if len(devs) == 0 {
		return nil
	}
	var nv map[string]GPU
	for _, d := range devs {
		if d.vendor == "10de" {
			nv = smi()
			break
		}
	}
	names := pciNames(idsPaths, devs)
	out := make([]GPU, 0, len(devs))
	for _, d := range devs {
		g := GPU{Name: gpuName(d.vendor, d.device, names[d.vendor+":"+d.device]), VRAM: d.vram}
		if s, ok := nv[d.addr]; ok {
			if s.Name != "" {
				g.Name = s.Name
			}
			if s.VRAM > 0 {
				g.VRAM = s.VRAM
			}
		}
		g.Name = truncateUTF8(g.Name, maxGPUNameBytes)
		out = append(out, g)
	}
	return out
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
		d := pciDisplay{addr: strings.ToLower(e.Name()), vendor: vendor, device: readHex(dir, "device")}
		if b, err := os.ReadFile(filepath.Join(dir, "mem_info_vram_total")); err == nil {
			d.vram, _ = strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		}
		out = append(out, d)
		if len(out) == maxGPUs {
			break
		}
	}
	return out
}

// readHex reads a sysfs hex attribute like "0x10de\n" as "10de".
func readHex(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(string(b))), "0x")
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

// queryNvidiaSMI returns driver-reported name and VRAM keyed by PCI address.
// Missing driver or tool yields nil, and callers fall back to pci.ids.
func queryNvidiaSMI() map[string]GPU {
	path, err := exec.LookPath("nvidia-smi")
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), nvidiaSMITimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--query-gpu=pci.bus_id,name,memory.total", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil
	}
	return parseNvidiaSMI(string(out))
}

func parseNvidiaSMI(out string) map[string]GPU {
	res := map[string]GPU{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, ",")
		if len(f) != 3 {
			continue
		}
		bus := strings.ToLower(strings.TrimSpace(f[0]))
		// nvidia-smi pads the PCI domain to 8 digits; sysfs uses 4.
		if len(bus) < len("0000:00:00.0") {
			continue
		}
		bus = bus[len(bus)-len("0000:00:00.0"):]
		g := GPU{Name: strings.TrimSpace(f[1])}
		if v, err := strconv.ParseUint(strings.TrimSpace(f[2]), 10, 64); err == nil {
			g.VRAM = v * mib
		}
		res[bus] = g
	}
	return res
}
