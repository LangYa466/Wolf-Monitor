package collector

import (
	"fmt"
	"log"
	"maps"
	"math"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/disk"
)

// imageFstypes are read-only image filesystems (snap packages, ISOs): always
// 100% full and not storage the host can use.
var imageFstypes = map[string]bool{
	"squashfs": true, "iso9660": true, "udf": true, "erofs": true, "cramfs": true,
}

// injectedFiles are bind-mounted into containers from the host, so each one
// looks like a mount of the host's disk.
var injectedFiles = map[string]bool{
	"/etc/hosts": true, "/etc/hostname": true, "/etc/resolv.conf": true,
}

// layerDirs hold container layers. On ZFS each layer is a dataset that reports
// the blocks it shares with the others again.
var layerDirs = []string{"/var/lib/docker/", "/var/lib/containers/"}

// apfsVolume captures the container of an APFS volume device
// (/dev/disk3s5 -> disk3). All volumes of a container share its space.
var apfsVolume = regexp.MustCompile(`^/dev/(disk\d+)s\d+`)

type diskSpace struct{ total, used, free uint64 }

func (d diskSpace) plus(o diskSpace) diskSpace {
	return diskSpace{d.total + o.total, d.used + o.used, d.free + o.free}
}

// usedPercent matches df: reserved blocks count as neither used nor free.
func (d diskSpace) usedPercent() float64 {
	if d.used+d.free == 0 {
		return 0
	}
	return round2(float64(d.used) / float64(d.used+d.free) * 100)
}

// volume is one pool of space, however many times it is mounted.
type volume struct {
	mount  string // shortest mountpoint
	device string
	fstype string
	space  diskSpace
}

// diskProbe measures local storage. The function fields are its view of the
// system, replaced in tests.
type diskProbe struct {
	opts       Options
	root       string
	local      func(disk.PartitionStat) bool
	partitions func(all bool) ([]disk.PartitionStat, error)
	usage      func(path string) (*disk.UsageStat, error)
	quota      func(mountpoint string) (limit, used uint64, ok bool)
	zpoolList  func() string

	scan    diskScan
	missing string // last logged set of missing ZFS pools
}

func newDiskProbe(opts Options) *diskProbe {
	return &diskProbe{
		opts:       opts,
		root:       rootPath(),
		local:      localDisk,
		partitions: disk.Partitions,
		usage:      disk.Usage,
		quota:      btrfsQuota,
		zpoolList:  listZpools,
	}
}

// measure returns every volume that counts, and their sum.
func (d *diskProbe) measure() ([]volume, diskSpace) {
	var volumes []volume
	mounts := d.opts.Mountpoints
	if len(mounts) > 0 || len(d.opts.ZFSPools) > 0 {
		volumes = d.selected()
	} else {
		volumes = d.volumes()
		for _, v := range volumes {
			mounts = append(mounts, v.mount)
		}
	}
	var sum diskSpace
	for _, v := range volumes {
		sum = sum.plus(v.space)
	}
	if total := d.opts.DiskTotal; total > 0 {
		used, ok := d.scan.latest(mounts)
		if !ok {
			used = sum.used
		}
		used = min(used, total)
		sum = diskSpace{total: total, used: used, free: total - used}
		volumes = []volume{{mount: d.root, space: sum}}
	}
	return volumes, sum
}

// volumes lists local storage: every disk once, plus the root whatever it is
// on. Bind mounts share a device, APFS volumes a container and ZFS datasets a
// pool.
func (d *diskProbe) volumes() []volume {
	// all=true because gopsutil's own filter trusts /proc/filesystems, which
	// can miss real disks inside containers. Windows reports per-drive
	// warnings as an error next to valid results.
	parts, _ := d.partitions(true)
	byKey := map[string]*volume{}
	seen := map[string]bool{} // ZFS datasets
	for _, p := range parts {
		zfs := p.Fstype == "zfs"
		if !d.counts(p) || zfs && seen[p.Device] {
			continue
		}
		space, ok := d.space(p.Mountpoint, p.Fstype)
		if !ok {
			continue
		}
		seen[p.Device] = true
		key := volumeKey(p)
		v := byKey[key]
		if v == nil {
			v = &volume{p.Mountpoint, p.Device, p.Fstype, space}
			if zfs {
				v.device = strings.TrimPrefix(key, zfsKey)
			}
			byKey[key] = v
			continue
		}
		if len(p.Mountpoint) < len(v.mount) {
			v.mount = p.Mountpoint
		}
		switch {
		case zfs: // each dataset reports its own use and the pool's free space
			v.space.used += space.used
			v.space.free = max(v.space.free, space.free)
			v.space.total = v.space.used + v.space.free
		case space.total > v.space.total: // the other mount is under a quota
			v.space = space
		}
	}
	if len(byKey) == 0 {
		if space, ok := d.space(d.root, ""); ok {
			return []volume{{mount: d.root, space: space}}
		}
	}
	out := make([]volume, 0, len(byKey))
	for _, v := range byKey {
		out = append(out, *v)
	}
	slices.SortFunc(out, func(a, b volume) int { return strings.Compare(a.mount, b.mount) })
	return out
}

func (d *diskProbe) counts(p disk.PartitionStat) bool {
	switch {
	case sameMount(p.Mountpoint, d.root):
		return true
	case imageFstypes[p.Fstype] || injectedFiles[p.Mountpoint]:
		return false
	case p.Fstype == "zfs":
		snapshot := strings.Contains(p.Device, "@")
		return !snapshot && !slices.ContainsFunc(layerDirs, func(dir string) bool {
			return strings.HasPrefix(p.Mountpoint, dir)
		})
	}
	return d.local(p)
}

const zfsKey = "zfs:"

func volumeKey(p disk.PartitionStat) string {
	switch p.Fstype {
	case "zfs":
		pool, _, _ := strings.Cut(p.Device, "/")
		return zfsKey + pool
	case "apfs":
		if m := apfsVolume.FindStringSubmatch(p.Device); m != nil {
			return m[1]
		}
	}
	return p.Device
}

// space is a mountpoint's capacity, or its btrfs quota when that is tighter.
func (d *diskProbe) space(mount, fstype string) (diskSpace, bool) {
	u, err := d.usage(mount)
	if err != nil || u.Total == 0 {
		return diskSpace{}, false
	}
	// A hardened service sees an empty tmpfs over directories hidden from it.
	if u.Fstype == "tmpfs" && fstype != "" && fstype != "tmpfs" {
		return diskSpace{}, false
	}
	s := diskSpace{total: u.Total, used: u.Used, free: u.Free}
	if !d.opts.NoBtrfsQuota {
		if limit, used, ok := d.quota(mount); ok && limit < s.total {
			used = min(used, limit)
			s = diskSpace{total: limit, used: used, free: min(limit-used, s.free)}
		}
	}
	return s, true
}

// selected lists only what the operator asked for.
func (d *diskProbe) selected() []volume {
	var out []volume
	for _, mount := range d.opts.Mountpoints {
		if s, ok := d.space(mount, ""); ok {
			out = append(out, volume{mount: mount, space: s})
		}
	}
	if len(d.opts.ZFSPools) == 0 {
		return out
	}
	pools := parseZpools(d.zpoolList())
	names := d.opts.ZFSPools
	if slices.Contains(names, "*") {
		names = slices.Sorted(maps.Keys(pools))
	}
	var missing []string
	for _, name := range names {
		if s, ok := pools[name]; ok {
			out = append(out, volume{device: name, fstype: "zfs", space: s})
		} else {
			missing = append(missing, name)
		}
	}
	if m := strings.Join(missing, ", "); m != d.missing {
		d.missing = m
		if m != "" {
			log.Printf("[disk] ZFS pools not found: %s", m)
		}
	}
	return out
}

func listZpools() string {
	bin := "zpool"
	if _, err := exec.LookPath(bin); err != nil {
		bin = "/usr/sbin/zpool"
	}
	return runCommand(bin, "list", "-Hp", "-o", "name,size,alloc,free")
}

func parseZpools(out string) map[string]diskSpace {
	pools := map[string]diskSpace{}
	for line := range strings.Lines(out) {
		f := strings.Fields(line)
		if len(f) != 4 {
			continue
		}
		size, errSize := strconv.ParseUint(f[1], 10, 64)
		alloc, errAlloc := strconv.ParseUint(f[2], 10, 64)
		free, errFree := strconv.ParseUint(f[3], 10, 64)
		if errSize == nil && errAlloc == nil && errFree == nil { // "-" for a faulted pool
			pools[f[0]] = diskSpace{total: size, used: alloc, free: free}
		}
	}
	return pools
}

// sameMount compares mountpoints ignoring trailing separators ("C:" vs "C:\").
func sameMount(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, `/\`), strings.TrimRight(b, `/\`))
}

// ParseSize reads capacities such as "512M", "1.5GiB" or plain bytes. Units are
// 1024-based.
func ParseSize(s string) (uint64, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	v = strings.TrimSuffix(strings.TrimSuffix(v, "b"), "i")
	unit := 1.0
	if n := len(v); n > 0 {
		if i := strings.IndexByte("kmgtp", v[n-1]); i >= 0 {
			unit = math.Pow(1024, float64(i+1))
			v = v[:n-1]
		}
	}
	num, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if size := num * unit; err == nil && size >= 1 && size < math.MaxInt64 {
		return uint64(size), nil
	}
	return 0, fmt.Errorf("invalid size %q", s)
}
