package collector

import (
	"os"
	"path"
	"runtime"
	"slices"
	"strings"

	"github.com/shirou/gopsutil/v4/net"
)

// virtualNamePrefixes (lower-case) name interfaces that never carry the host's
// own external traffic: loopback, container/VM bridges and veth ends, tunnels
// and overlay devices. Used where sysfs can't tell us (non-Linux, or a Linux
// container whose only NIC is itself a veth).
var virtualNamePrefixes = []string{
	"lo", "docker", "veth", "br-", "virbr", "vnet", "tun", "tap", "tailscale",
	"wg", "zt", "cni", "flannel", "cali", "kube", "cilium", "lxc", "lxd",
	"podman", "vmnet", "vboxnet", "utun", "awdl", "llw", "bridge", "gif", "stf",
	"loopback", "vethernet", "isatap", "teredo",
}

func hasVirtualName(name string) bool {
	n := strings.ToLower(name)
	for _, p := range virtualNamePrefixes {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

// sysfsVirtual reports whether Linux considers the interface virtual (its
// device lives under /sys/devices/virtual, e.g. lo, docker0, veth*, br-*, tun
// devices with any custom name like "Mihomo"). known=false when sysfs has no
// answer for it.
func sysfsVirtual(name string) (virtual, known bool) {
	if runtime.GOOS != "linux" || name == "" || strings.ContainsRune(name, '/') {
		return false, false
	}
	target, err := os.Readlink("/sys/class/net/" + name)
	if err != nil {
		return false, false
	}
	return strings.Contains(target, "/devices/virtual/"), true
}

// pickNICs chooses which interfaces make up "this machine's network traffic".
// Summing every interface (what pernic=false does) counts one packet once per
// veth end, bridge, tunnel and physical NIC, and counts container-to-container
// traffic that never leaves the box; with Docker that inflated totals by
// 10-100x. Preference order:
//
//  1. Interfaces Linux reports as non-virtual (real NICs; bridges, bonds, VLANs
//     and tunnels ride on these, so nothing is lost).
//  2. If there are none (e.g. inside an LXC container whose NIC is a veth):
//     everything not matching a virtual name prefix.
//  3. If that is empty too: everything, rather than reporting zero.
func pickNICs(names []string, virtualFn func(string) (virtual, known bool)) []string {
	var phys, named []string
	for _, n := range names {
		if v, known := virtualFn(n); known && !v {
			phys = append(phys, n)
		}
		if !hasVirtualName(n) {
			named = append(named, n)
		}
	}
	switch {
	case len(phys) > 0:
		return phys
	case len(named) > 0:
		return named
	default:
		return names
	}
}

// selectNICs applies the operator's lists to the automatic choice. An include
// list replaces that choice, so it can also name virtual interfaces.
func (o Options) selectNICs(names []string, virtualFn func(string) (virtual, known bool)) []string {
	picked := slices.Clone(names)
	if len(o.IncludeNICs) > 0 {
		picked = slices.DeleteFunc(picked, func(n string) bool { return !matchAny(o.IncludeNICs, n) })
	} else {
		picked = slices.Clone(pickNICs(picked, virtualFn))
	}
	return slices.DeleteFunc(picked, func(n string) bool { return matchAny(o.ExcludeNICs, n) })
}

func matchAny(patterns []string, name string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool {
		ok, _ := path.Match(p, name)
		return ok
	})
}

// nicCounters returns the cumulative bytes of every interface that counts, nil
// when counters are unavailable.
func (o Options) nicCounters() map[string]nicBytes {
	stats, err := net.IOCounters(true)
	if err != nil || len(stats) == 0 {
		return nil
	}
	names := make([]string, len(stats))
	for i, s := range stats {
		names[i] = s.Name
	}
	use := o.selectNICs(names, sysfsVirtual)
	nics := make(map[string]nicBytes, len(use))
	for _, s := range stats {
		if slices.Contains(use, s.Name) {
			nics[s.Name] = nicBytes{Sent: s.BytesSent, Recv: s.BytesRecv}
		}
	}
	return nics
}
