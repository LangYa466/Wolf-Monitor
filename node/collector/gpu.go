package collector

import "unicode/utf8"

// Bounds mirrored by the master's report sanitizer; exceeding them there
// rejects the whole report.
const (
	maxGPUs         = 16
	maxGPUNameBytes = 128
)

func truncateUTF8(s string, max int) string {
	for len(s) > max {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}
