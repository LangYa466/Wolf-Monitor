//go:build !linux

package collector

import "github.com/shirou/gopsutil/v4/net"

func countConnections() (tcp, udp int) {
	if conns, err := net.Connections("tcp"); err == nil {
		tcp = len(conns)
	}
	if conns, err := net.Connections("udp"); err == nil {
		udp = len(conns)
	}
	return tcp, udp
}
