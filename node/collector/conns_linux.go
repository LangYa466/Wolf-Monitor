//go:build linux

package collector

import (
	"bytes"
	"os"
)

func countConnections() (tcp, udp int) {
	return countSockets("tcp") + countSockets("tcp6"), countSockets("udp") + countSockets("udp6")
}

// countSockets counts the rows of a /proc/net table. gopsutil would also walk
// every process's descriptors to attribute the sockets.
func countSockets(table string) int {
	f, err := os.Open(procPath("net", table))
	if err != nil {
		return 0
	}
	defer f.Close()
	lines := 0
	buf := make([]byte, 32<<10)
	for {
		n, err := f.Read(buf)
		lines += bytes.Count(buf[:n], []byte{'\n'})
		if err != nil {
			return max(lines-1, 0) // minus the header
		}
	}
}
