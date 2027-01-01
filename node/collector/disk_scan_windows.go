//go:build windows

package collector

import "time"

func scanUsed([]string, time.Time) (uint64, bool) { return 0, false }
