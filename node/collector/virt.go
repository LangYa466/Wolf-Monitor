package collector

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/klauspost/cpuid/v2"
)

// maxVirtBytes is the master's limit for the virtualization field.
const maxVirtBytes = 32

// virtualization names the hypervisor or container runtime this machine runs
// on, "" on bare metal. gopsutil's own answer is not used: it calls every host
// that merely loaded the kvm module "kvm".
//
// Detection order and container patterns follow komari-agent (MIT, see
// THIRD_PARTY_NOTICES.md).
func virtualization() string {
	if runtime.GOOS != "windows" {
		if v := runCommand("systemd-detect-virt"); v != "" {
			if v == "none" {
				return ""
			}
			return truncateUTF8(v, maxVirtBytes)
		}
		if v := containerRuntime("/"); v != "" {
			return v
		}
	}
	return hypervisor(cpuid.CPU.VM(), cpuid.CPU.HypervisorVendorString)
}

// hypervisorVendors maps CPUID vendor strings to systemd-detect-virt names.
var hypervisorVendors = []struct{ vendor, name string }{
	{"kvm", "kvm"},
	{"tcg", "qemu"},
	{"microsoft", "microsoft"},
	{"vmware", "vmware"},
	{"xen", "xen"},
	{"bhyve", "bhyve"},
	{"prl hyperv", "parallels"},
	{"vbox", "oracle"},
	{"acrn", "acrn"},
}

func hypervisor(guest bool, vendor string) string {
	if !guest {
		return ""
	}
	vendor = strings.ToLower(vendor)
	for _, h := range hypervisorVendors {
		if strings.Contains(vendor, h.vendor) {
			return h.name
		}
	}
	return "vm-other"
}

// containerRuntime recognises containers on systems without systemd, such as
// Alpine images.
func containerRuntime(root string) string {
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(root, name))
		return err == nil
	}
	if exists(".dockerenv") {
		return "docker"
	}
	if v := cgroupRuntime(readTrimmed(root, "proc/self/cgroup")); v != "" {
		return v
	}
	if exists("run/.containerenv") {
		return "podman"
	}
	if exists("dev/.lxc-boot-id") {
		return "lxc"
	}
	return ""
}

// Patterns anchor on container IDs, so a host that only has Docker or
// Kubernetes installed doesn't match.
var cgroupRuntimes = []struct {
	name    string
	pattern *regexp.Regexp
}{
	{"docker", regexp.MustCompile(`(?m)/(?:docker|cri-containerd)[/-][0-9a-f]{12,64}(?:\.scope)?$`)},
	{"podman", regexp.MustCompile(`(?m)/(?:libpod|podman)[-_][0-9a-f]{12,64}(?:\.scope)?$`)},
	{"container-other", regexp.MustCompile(`(?m)/crio-[0-9a-f]{12,64}\.scope$`)},
	{"kubernetes", regexp.MustCompile(`(?m)/kubepods[/.].*[0-9a-f]{8}[-_][0-9a-f]{4}[-_][0-9a-f]{4}[-_][0-9a-f]{4}[-_][0-9a-f]{12}`)},
	{"lxc", regexp.MustCompile(`(?m)/lxc/[^/]+$`)},
}

func cgroupRuntime(cgroup string) string {
	cgroup = strings.ToLower(cgroup)
	for _, r := range cgroupRuntimes {
		if r.pattern.MatchString(cgroup) {
			return r.name
		}
	}
	return ""
}
