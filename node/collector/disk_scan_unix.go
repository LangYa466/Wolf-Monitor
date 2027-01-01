//go:build !windows

package collector

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

var errScanTimeout = errors.New("scan timed out")

// scanUsed adds up allocated blocks like `du -x`: hard links count once and
// other filesystems are skipped. Adapted from komari-agent (MIT, see
// THIRD_PARTY_NOTICES.md).
func scanUsed(mounts []string, deadline time.Time) (uint64, bool) {
	type inode struct{ dev, ino uint64 }
	linked := map[inode]bool{}
	var used uint64
	scanned := false
	for _, root := range mounts {
		info, err := os.Lstat(root)
		if err != nil {
			continue
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			continue
		}
		scanned = true
		dev := uint64(stat.Dev)
		err = filepath.WalkDir(root, func(_ string, e fs.DirEntry, err error) error {
			if time.Now().After(deadline) {
				return errScanTimeout
			}
			if err != nil { // unreadable: count the rest
				if e != nil && e.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			info, err := e.Info()
			if err != nil {
				return nil
			}
			st := info.Sys().(*syscall.Stat_t)
			if uint64(st.Dev) != dev {
				if e.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if st.Nlink > 1 && !e.IsDir() {
				id := inode{dev, uint64(st.Ino)}
				if linked[id] {
					return nil
				}
				linked[id] = true
			}
			used += uint64(st.Blocks) * 512
			return nil
		})
		if errors.Is(err, errScanTimeout) {
			return 0, false
		}
	}
	return used, scanned
}
