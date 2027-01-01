//go:build !linux

package collector

import (
	"strings"

	"github.com/shirou/gopsutil/v4/host"
)

func uptimeSeconds() uint64 {
	up, _ := host.Uptime()
	return up
}

func osName(info *host.InfoStat) string {
	if info.OS == "darwin" {
		return strings.TrimSpace("macOS " + info.PlatformVersion)
	}
	return strings.TrimPrefix(info.Platform, "Microsoft ")
}
