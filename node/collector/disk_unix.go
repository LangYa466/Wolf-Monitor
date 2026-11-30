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
// filesystems have no /dev source.
func localDisk(p disk.PartitionStat) bool {
	return strings.HasPrefix(p.Device, "/dev/")
}
