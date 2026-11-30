package collector

import (
	"regexp"
	"strings"

	"github.com/shirou/gopsutil/v4/disk"
)

// imageFstypes are read-only image filesystems (snap packages, ISOs): always
// 100% full and not storage the host can use.
var imageFstypes = map[string]bool{
	"squashfs": true, "iso9660": true, "udf": true, "erofs": true, "cramfs": true,
}

// apfsVolume captures the container of an APFS volume device
// (/dev/disk3s5 -> disk3). All volumes of a container share its space.
var apfsVolume = regexp.MustCompile(`^/dev/(disk\d+)s\d+`)

type diskSpace struct{ total, used, free uint64 }

// usedPercent matches df: reserved blocks count as neither used nor free.
func (d diskSpace) usedPercent() float64 {
	if d.used+d.free == 0 {
		return 0
	}
	return round2(float64(d.used) / float64(d.used+d.free) * 100)
}

// localDisks picks one mountpoint per local filesystem so data disks mounted
// beside the root count toward the node's storage. Bind mounts share a device
// and APFS volumes share a container, so each is counted once. The root is
// always included, even when the filter drops it (ZFS root, no /dev device).
func localDisks(parts []disk.PartitionStat, root string, local func(disk.PartitionStat) bool) []string {
	seen := make(map[string]bool, len(parts))
	var mounts []string
	hasRoot := false
	for _, p := range parts {
		if p.Mountpoint == "" || imageFstypes[p.Fstype] || !local(p) {
			continue
		}
		hasRoot = hasRoot || sameMount(p.Mountpoint, root)
		key := p.Device
		if p.Fstype == "apfs" {
			if m := apfsVolume.FindStringSubmatch(p.Device); m != nil {
				key = m[1]
			}
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		mounts = append(mounts, p.Mountpoint)
	}
	if !hasRoot {
		mounts = append([]string{root}, mounts...)
	}
	return mounts
}

// sameMount compares mountpoints ignoring trailing separators ("C:" vs "C:\").
func sameMount(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, `/\`), strings.TrimRight(b, `/\`))
}

// localDiskSpace sums capacity over every local filesystem.
func localDiskSpace() (diskSpace, bool) {
	// Windows reports per-drive warnings as an error next to valid results.
	parts, _ := disk.Partitions(false)
	var sum diskSpace
	ok := false
	for _, mp := range localDisks(parts, rootPath(), localDisk) {
		u, err := disk.Usage(mp)
		if err != nil || u.Total == 0 {
			continue
		}
		sum.total += u.Total
		sum.used += u.Used
		sum.free += u.Free
		ok = true
	}
	return sum, ok
}
