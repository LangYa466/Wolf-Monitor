//go:build linux

package collector

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// wholeDisks lists physical block devices for IO accounting. Partitions and the
// dm, md and loop devices stacked on a disk would count the same bytes again.
func wholeDisks() []string {
	entries, err := os.ReadDir("/sys/block")
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		dir := filepath.Join("/sys/block", e.Name())
		target, err := os.Readlink(dir)
		stacked := strings.Contains(target, "/devices/virtual/block/")
		// Hidden devices are the paths behind a multipath NVMe disk.
		if err != nil || stacked || readTrimmed(dir, "hidden") == "1" {
			continue
		}
		names = append(names, e.Name())
	}
	return names
}

// describeDisk returns what sysfs knows about a disk, false for optical drives
// and empty card readers.
func describeDisk(name string) (model string, size uint64, ok bool) {
	dir := filepath.Join("/sys/block", name)
	sectors, _ := strconv.ParseUint(readTrimmed(dir, "size"), 10, 64) // always 512 bytes
	return readTrimmed(dir, "device/model"), sectors * 512, sectors > 0 && !strings.HasPrefix(name, "sr")
}

// Bits of a qgroup's limit_flags (BTRFS_QGROUP_LIMIT_*).
const (
	qgroupMaxReferenced = 1 << 0
	qgroupMaxExclusive  = 1 << 1
)

// btrfsQuota returns the qgroup limit and usage of the subvolume mounted at
// mountpoint. statfs only knows the whole pool, but newer kernels publish
// qgroups in sysfs, readable without privileges.
//
// Adapted from komari-agent (MIT, see THIRD_PARTY_NOTICES.md).
func btrfsQuota(mountpoint string) (limit, used uint64, ok bool) {
	return btrfsQuotaFrom(readTrimmed(procPath("self/mountinfo")), "/sys/fs/btrfs", mountpoint)
}

func btrfsQuotaFrom(mountinfo, sysfs, mountpoint string) (limit, used uint64, ok bool) {
	id := btrfsSubvolume(mountinfo, mountpoint)
	if id == "" {
		return 0, 0, false
	}
	// More than one match means two filesystems share the id: ambiguous.
	dirs, _ := filepath.Glob(filepath.Join(sysfs, "*/qgroups/0_"+id))
	if len(dirs) != 1 {
		return 0, 0, false
	}
	read := func(name string) uint64 {
		v, _ := strconv.ParseUint(readTrimmed(dirs[0], name), 0, 64)
		return v
	}
	switch flags := read("limit_flags"); {
	case flags&qgroupMaxReferenced != 0:
		limit, used = read("max_referenced"), read("referenced")
	case flags&qgroupMaxExclusive != 0:
		limit, used = read("max_exclusive"), read("exclusive")
	}
	return limit, used, limit > 0
}

// btrfsSubvolume finds the subvolume id of a btrfs mount. The last match wins,
// being the topmost one.
func btrfsSubvolume(mountinfo, mountpoint string) string {
	id := ""
	for line := range strings.Lines(mountinfo) {
		// <id> <parent> <dev> <root> <mountpoint> <opts> ... - <fstype> <source> <super opts>
		mount, super, _ := strings.Cut(line, " - ")
		m, s := strings.Fields(mount), strings.Fields(super)
		if len(m) < 5 || len(s) < 3 || s[0] != "btrfs" || unescapeMount(m[4]) != mountpoint {
			continue
		}
		for opt := range strings.SplitSeq(s[2], ",") {
			if v, ok := strings.CutPrefix(opt, "subvolid="); ok {
				if _, err := strconv.ParseUint(v, 10, 64); err == nil {
					id = v
				}
			}
		}
	}
	return id
}

// unescapeMount undoes mountinfo's octal escapes.
var unescapeMount = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace
