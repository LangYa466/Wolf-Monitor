//go:build !linux

package collector

// wholeDisks returns nil to count every device; only Linux lists partitions
// beside their disk.
func wholeDisks() []string { return nil }

func describeDisk(string) (model string, size uint64, ok bool) { return "", 0, true }

func btrfsQuota(string) (limit, used uint64, ok bool) { return 0, 0, false }
