package collector

import (
	"context"
	"log"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Bounds mirrored by the master's report sanitizer; exceeding them there
// rejects the whole report.
const (
	maxGPUs         = 16
	maxGPUNameBytes = 128
)

const (
	nvidiaInterval = 5 * time.Second
	nvidiaRetry    = 5 * time.Minute
)

// gpuCard is a detected card and where its live readings come from.
type gpuCard struct {
	name   string
	addr   string // PCI address, "" when the platform doesn't tell
	dir    string // sysfs device directory (Linux)
	nvidia bool
}

// nvidiaRow is one card as nvidia-smi sees it.
type nvidiaRow struct {
	addr string
	name string
	stat GPUStat
}

// gpuAsleep reports a card powered down by the kernel, as laptops do. Reading
// it would wake it up.
func gpuAsleep(dir string) bool {
	return dir != "" && readTrimmed(dir, "power/runtime_status") == "suspended"
}

func hasNvidia(cards []gpuCard) bool {
	return slices.ContainsFunc(cards, func(c gpuCard) bool { return c.nvidia })
}

// gpuStats returns one reading per card, nil when no card has any.
func (c *Collector) gpuStats() []GPUStat {
	if !c.opts.GPU || len(c.cards) == 0 {
		return nil
	}
	c.mu.Lock()
	rows := slices.Clone(c.smi)
	c.mu.Unlock()

	stats := make([]GPUStat, len(c.cards))
	known := false
	for i, card := range c.cards {
		if j := findNvidia(rows, card); j >= 0 {
			stats[i] = rows[j].stat
			rows = slices.Delete(rows, j, j+1) // identical cards share a name
		} else {
			stats[i] = sysfsGPUStat(card.dir)
		}
		known = known || stats[i] != GPUStat{}
	}
	if !known {
		return nil
	}
	return stats
}

// findNvidia matches by PCI address where the platform reports one, else by
// name.
func findNvidia(rows []nvidiaRow, card gpuCard) int {
	if !card.nvidia {
		return -1
	}
	return slices.IndexFunc(rows, func(r nvidiaRow) bool {
		if card.addr != "" {
			return r.addr == card.addr
		}
		return strings.TrimPrefix(r.name, "NVIDIA ") == strings.TrimPrefix(card.name, "NVIDIA ")
	})
}

// watchNvidia polls nvidia-smi in the background: it can take seconds on an
// idle headless card, too long to hold up a report.
func (c *Collector) watchNvidia(ctx context.Context) {
	awake := func(card gpuCard) bool { return card.nvidia && !gpuAsleep(card.dir) }
	warned := false
	for {
		var rows []nvidiaRow
		wait := nvidiaInterval
		if slices.ContainsFunc(c.cards, awake) {
			start := time.Now()
			rows = queryNvidiaSMI(ctx)
			// Without persistence mode a headless card starts up for every query.
			// Keep that below a tenth of the time.
			wait = max(wait, 10*time.Since(start))
			if len(rows) == 0 {
				wait = nvidiaRetry
				if !warned {
					log.Printf("[gpu] nvidia-smi gives no readings, usage and temperature are unavailable")
					warned = true
				}
			}
		}
		c.mu.Lock()
		c.smi = rows
		c.mu.Unlock()
		if !sleep(ctx, wait) {
			return
		}
	}
}

func queryNvidiaSMI(ctx context.Context) []nvidiaRow {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "nvidia-smi",
		"--query-gpu=pci.bus_id,utilization.gpu,temperature.gpu,name",
		"--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil
	}
	return parseNvidiaSMI(string(out))
}

func parseNvidiaSMI(out string) []nvidiaRow {
	const addrLen = len("0000:00:00.0")
	var rows []nvidiaRow
	for line := range strings.Lines(out) {
		f := strings.SplitN(line, ",", 4)
		if len(f) != 4 {
			continue
		}
		addr, name := strings.ToLower(strings.TrimSpace(f[0])), strings.TrimSpace(f[3])
		if name == "" || len(addr) < addrLen {
			continue
		}
		rows = append(rows, nvidiaRow{
			addr: addr[len(addr)-addrLen:], // the PCI domain is padded to 8 digits; sysfs uses 4
			name: name,
			stat: GPUStat{Usage: gpuReading(f[1], 1), Temp: gpuReading(f[2], 1)},
		})
	}
	return rows
}

// gpuReading parses a driver value, nil for "[N/A]" and the like.
func gpuReading(s string, divisor float64) *float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || !(v >= 0 && v < 1e6) {
		return nil
	}
	v = round2(v / divisor)
	return &v
}
