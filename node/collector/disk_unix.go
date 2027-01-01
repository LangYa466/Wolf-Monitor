//go:build !windows

package collector

import (
	"strings"

	"github.com/shirou/gopsutil/v4/disk"
)

// rootPath returns the filesystem root on Unix-like systems.
func rootPath() string {
	return "/"
}

// localDisk keeps block-device filesystems; network shares and pseudo
// filesystems have no /dev source. A loop device is a file on another disk,
// and /dev/fuse only backs real storage as Android's /sdcard.
func localDisk(p disk.PartitionStat) bool {
	switch {
	case p.Device == "/dev/fuse":
		return p.Mountpoint == "/sdcard"
	case strings.HasPrefix(p.Device, "/dev/loop"):
		return false
	}
	return strings.HasPrefix(p.Device, "/dev/")
}
