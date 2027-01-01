//go:build linux

package collector

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/host"
)

// uptimeSeconds prefers /proc/uptime: inside LXC it is the container's own,
// while the sysinfo syscall behind gopsutil returns the host's.
func uptimeSeconds() uint64 {
	first, _, _ := strings.Cut(readTrimmed(procPath("uptime")), " ")
	if secs, err := strconv.ParseFloat(first, 64); err == nil && secs >= 0 {
		return uint64(secs)
	}
	up, _ := host.Uptime()
	return up
}

// osName is the product name people know the system by. Products built on a
// stock distribution come first, since os-release only names their base.
//
// The product list follows komari-agent (MIT, see THIRD_PARTY_NOTICES.md).
func osName(info *host.InfoStat) string {
	release := readKeyValues("/etc/os-release")
	if name := androidName("/"); name != "" {
		return name
	}
	if _, err := exec.LookPath("pveversion"); err == nil {
		return proxmoxName(runCommand("pveversion"), release["VERSION_CODENAME"])
	}
	if name := synologyName("/"); name != "" {
		return name
	}
	if name := fnOSName("/"); name != "" {
		return name
	}
	return prettyName(release, info.PlatformVersion)
}

// readKeyValues parses KEY="value" files such as os-release.
func readKeyValues(elem ...string) map[string]string {
	values := map[string]string{}
	for line := range strings.Lines(readTrimmed(elem...)) {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			values[key] = strings.Trim(value, `"'`)
		}
	}
	return values
}

// prettyName completes os-release's name: "Debian GNU/Linux 13 (trixie)" becomes
// "Debian GNU/Linux 13.8 (trixie)", and a bare "Nobara" gets its version.
func prettyName(release map[string]string, full string) string {
	name, major := release["PRETTY_NAME"], release["VERSION_ID"]
	if name == "" {
		return "Linux"
	}
	if major != "" && !strings.ContainsAny(name, "0123456789") {
		return name + " " + major
	}
	if major != "" && strings.HasPrefix(full, major+".") && !strings.Contains(name, full) {
		name = strings.Replace(name, major, full, 1)
	}
	return name
}

// proxmoxName reads `pveversion` output such as
// "pve-manager/9.3.1/4cbab754a7da645d (running kernel: 7.0.14-34-pve)".
func proxmoxName(out, codename string) string {
	name := "Proxmox VE"
	rest, ok := strings.CutPrefix(out, "pve-manager/")
	if !ok {
		return name
	}
	version, _, _ := strings.Cut(rest, "/")
	version, _, _ = strings.Cut(version, "~")
	name += " " + version
	if codename != "" {
		name += " (" + codename + ")"
	}
	return name
}

func synologyName(root string) string {
	conf := readKeyValues(root, "etc/synoinfo.conf")
	if len(conf) == 0 {
		conf = readKeyValues(root, "etc.defaults/synoinfo.conf")
	}
	// unique="synology_geminilake_920+"
	parts := strings.Split(conf["unique"], "_")
	if len(parts) < 3 || parts[0] != "synology" {
		if info, err := os.Stat(filepath.Join(root, "usr/syno")); err == nil && info.IsDir() {
			return "Synology DSM"
		}
		return ""
	}
	name := "Synology " + strings.ToUpper(parts[len(parts)-1]) + " DSM"
	if version := readKeyValues(root, "etc.defaults/VERSION")["productversion"]; version != "" {
		name += " " + version
	}
	return name
}

func fnOSName(root string) string {
	if info, err := os.Stat(filepath.Join(root, "usr/trim")); err != nil || !info.IsDir() {
		return ""
	}
	return strings.TrimSpace("fnOS " + readTrimmed(root, "usr/trim/BUILD_VERSION"))
}

func androidName(root string) string {
	var version, model, brand string
	if _, err := exec.LookPath("getprop"); err == nil {
		version = runCommand("getprop", "ro.build.version.release")
		model = runCommand("getprop", "ro.product.model")
		brand = runCommand("getprop", "ro.product.brand")
	} else if props := readKeyValues(root, "system/build.prop"); len(props) > 0 {
		version = props["ro.build.version.release"]
		model = props["ro.product.model"]
		brand = props["ro.product.brand"]
	} else {
		return ""
	}
	name := strings.TrimSpace("Android " + version)
	if brand != "" && brand != model {
		model = strings.TrimSpace(brand + " " + model)
	}
	if model != "" {
		name += " (" + model + ")"
	}
	return name
}
