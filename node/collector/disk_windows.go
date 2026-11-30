//go:build windows

package collector

import (
	"os"
	"strings"

	"github.com/shirou/gopsutil/v4/disk"
	"golang.org/x/sys/windows"
)

// rootPath returns the system drive on Windows (e.g. "C:\\"), falling back to C:.
func rootPath() string {
	if sd := os.Getenv("SystemDrive"); sd != "" {
		return sd + "\\"
	}
	return "C:\\"
}

// localDisk keeps fixed drives; mapped network shares, optical and removable
// drives are not the host's storage.
func localDisk(p disk.PartitionStat) bool {
	root := p.Mountpoint
	if !strings.HasSuffix(root, `\`) {
		root += `\`
	}
	ptr, err := windows.UTF16PtrFromString(root)
	return err == nil && windows.GetDriveType(ptr) == windows.DRIVE_FIXED
}
