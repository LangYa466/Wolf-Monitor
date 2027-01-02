package main

import (
	"flag"
	"log"
	"net/netip"
	"os"
	"strconv"
	"strings"

	"github.com/LangYa466/Wolf-Monitor/node/collector"
)

// Detect tunes how the host is measured. Names match komari-agent, so its
// options carry over. All are optional.
type Detect struct {
	IncludeNICs        string `json:"include_nics"`
	ExcludeNICs        string `json:"exclude_nics"`
	IncludeMountpoint  string `json:"include_mountpoint"`
	ZFSPools           string `json:"zfs_pools"`
	DiskTotal          string `json:"disk_total"`
	DisableBtrfsQuota  bool   `json:"disable_btrfs_quota"`
	MonthRotate        int    `json:"month_rotate"`
	MemoryIncludeCache bool   `json:"memory_include_cache"`
	CgroupCPU          bool   `json:"cgroup_cpu"`
	CgroupMemory       bool   `json:"cgroup_memory"`
	GPU                bool   `json:"gpu"`
	Processes          bool   `json:"processes"`
	CustomIPv4         string `json:"custom_ipv4"`
	CustomIPv6         string `json:"custom_ipv6"`
	IPFromNIC          bool   `json:"get_ip_addr_from_nic"`
}

// option is a setting reachable as the flag -name and the variable WOLF_NAME.
type option struct {
	name  string
	dst   any // *string, *bool or *int
	usage string
}

func (d *Detect) options() []option {
	return []option{
		{"include-nics", &d.IncludeNICs, "count only these network interfaces (comma-separated, * wildcard)"},
		{"exclude-nics", &d.ExcludeNICs, "never count these network interfaces (comma-separated, * wildcard)"},
		{"include-mountpoint", &d.IncludeMountpoint, "count only these mount points (semicolon-separated)"},
		{"zfs-pools", &d.ZFSPools, "count these ZFS pools using zpool list (comma-separated, * for all)"},
		{"disk-total", &d.DiskTotal, "report this disk size (e.g. 20G) and scan files for used space"},
		{"disable-btrfs-quota", &d.DisableBtrfsQuota, "ignore btrfs qgroup limits"},
		{"month-rotate", &d.MonthRotate, "restart traffic totals on this day of every month (0 = off)"},
		{"memory-include-cache", &d.MemoryIncludeCache, "count cache and buffers as used memory"},
		{"cgroup-cpu", &d.CgroupCPU, "measure CPU usage against the container's limit"},
		{"cgroup-memory", &d.CgroupMemory, "measure memory against the container's limit"},
		{"gpu", &d.GPU, "report GPU usage and temperature"},
		{"processes", &d.Processes, "report the processes using the most CPU and memory"},
		{"custom-ipv4", &d.CustomIPv4, "report this IPv4 address instead of looking it up"},
		{"custom-ipv6", &d.CustomIPv6, "report this IPv6 address instead of looking it up"},
		{"get-ip-addr-from-nic", &d.IPFromNIC, "read IP addresses from the network interfaces"},
	}
}

func (o option) fromEnv() {
	v := os.Getenv("WOLF_" + strings.ToUpper(strings.ReplaceAll(o.name, "-", "_")))
	if v == "" {
		return
	}
	switch dst := o.dst.(type) {
	case *string:
		*dst = v
	case *bool:
		*dst = v == "1" || strings.EqualFold(v, "true")
	case *int:
		if n, err := strconv.Atoi(v); err == nil {
			*dst = n
		}
	}
}

func (o option) addFlag(fs *flag.FlagSet) {
	switch dst := o.dst.(type) {
	case *string:
		fs.StringVar(dst, o.name, *dst, o.usage)
	case *bool:
		fs.BoolVar(dst, o.name, *dst, o.usage)
	case *int:
		fs.IntVar(dst, o.name, *dst, o.usage)
	}
}

// collectorOptions validates the settings. A bad value is logged and ignored
// so a typo never takes the node offline.
func (d Detect) collectorOptions(stateDir string) collector.Options {
	opts := collector.Options{
		IncludeNICs:        splitList(d.IncludeNICs, ","),
		ExcludeNICs:        splitList(d.ExcludeNICs, ","),
		Mountpoints:        splitList(d.IncludeMountpoint, ";"),
		ZFSPools:           splitList(d.ZFSPools, ",;"),
		NoBtrfsQuota:       d.DisableBtrfsQuota,
		MemoryIncludeCache: d.MemoryIncludeCache,
		CgroupCPU:          d.CgroupCPU,
		CgroupMemory:       d.CgroupMemory,
		StateDir:           stateDir,
		GPU:                d.GPU,
		Processes:          d.Processes,
		IPv4:               checkIP("custom-ipv4", d.CustomIPv4, netip.Addr.Is4),
		IPv6:               checkIP("custom-ipv6", d.CustomIPv6, netip.Addr.Is6),
		IPFromNIC:          d.IPFromNIC,
	}
	if d.DiskTotal != "" {
		size, err := collector.ParseSize(d.DiskTotal)
		if err != nil {
			log.Printf("ignoring disk-total: %v", err)
		}
		opts.DiskTotal = size
	}
	if d.MonthRotate < 0 || d.MonthRotate > 31 {
		log.Printf("ignoring month-rotate: %d is not a day of the month", d.MonthRotate)
	} else {
		opts.TrafficResetDay = d.MonthRotate
	}
	return opts
}

func checkIP(name, value string, family func(netip.Addr) bool) string {
	if value == "" {
		return ""
	}
	addr, err := netip.ParseAddr(value)
	if err != nil || !family(addr) {
		log.Printf("ignoring %s: %q is not such an address", name, value)
		return ""
	}
	return addr.WithZone("").String()
}

func splitList(s, separators string) []string {
	var out []string
	for _, item := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(separators, r) }) {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
