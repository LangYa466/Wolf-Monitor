package collector

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const commandTimeout = 5 * time.Second

// maxTextBytes bounds free-form host fields; the master rejects longer ones.
const maxTextBytes = 128

// runCommand returns a command's trimmed stdout, even when it exits non-zero
// (systemd-detect-virt does so for "none"). "" means missing, hung or silent.
func runCommand(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	out, _ := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(out))
}

// procPath resolves a /proc entry. HOST_PROC is honoured like gopsutil does, so
// a containerised node can watch its host.
func procPath(elem ...string) string {
	root := os.Getenv("HOST_PROC")
	if root == "" {
		root = "/proc"
	}
	return filepath.Join(append([]string{root}, elem...)...)
}

// readTrimmed returns a small file's trimmed content, "" when unreadable.
func readTrimmed(elem ...string) string {
	b, err := os.ReadFile(filepath.Join(elem...))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func truncateUTF8(s string, max int) string {
	for len(s) > max {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

// sleep waits for d and reports false when ctx ended first.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
