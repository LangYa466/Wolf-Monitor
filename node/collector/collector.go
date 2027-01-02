package collector

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/process"
	"github.com/shirou/gopsutil/v4/sensors"
)

// identityInterval is how often slow-changing facts (OS, hypervisor) are
// re-read. Some need external commands, too heavy for every report.
const identityInterval = 5 * time.Minute

// Collector samples the host. Collect keeps the previous counters to derive
// rates, so only one goroutine may call it; Run and Host are safe alongside.
type Collector struct {
	opts  Options
	cards []gpuCard

	mu   sync.Mutex // guards host and smi
	host HostInfo
	smi  []nvidiaRow

	lastAt        time.Time
	lastDiskRead  uint64
	lastDiskWrite uint64

	disks     *diskProbe
	cgroup    cgroupCPU
	nics      nicMeter
	traffic   *trafficMeter // nil unless totals restart monthly
	processes processMeter

	detailAt, processesAt time.Time // last samples
}

// New detects the hardware. version is this binary's build version, shown by
// the master and used to decide on self-updates.
func New(opts Options, version string) *Collector {
	c := &Collector{opts: opts, cards: detectGPUs(), disks: newDiskProbe(opts)}
	c.host.AgentVersion = version
	c.host.TrafficResetDay = opts.TrafficResetDay
	c.host.IPv4, c.host.IPv6 = opts.IPv4, opts.IPv6
	for _, card := range c.cards {
		c.host.GPUs = append(c.host.GPUs, GPU{Name: card.name})
	}
	c.refreshIdentity()
	if opts.TrafficResetDay > 0 {
		c.traffic = openTrafficMeter(filepath.Join(opts.StateDir, "traffic.json"),
			opts.TrafficResetDay, c.host.BootTime, time.Now())
	}
	return c
}

// Run keeps the slow-changing facts fresh until ctx ends.
func (c *Collector) Run(ctx context.Context) {
	go c.watchIP(ctx, ipv4)
	go c.watchIP(ctx, ipv6)
	if c.opts.GPU && hasNvidia(c.cards) {
		go c.watchNvidia(ctx)
	}
	for sleep(ctx, identityInterval) {
		c.refreshIdentity()
	}
}

// Close saves state that must survive a restart.
func (c *Collector) Close() {
	if c.traffic != nil {
		c.traffic.save(time.Now())
	}
}

// Host returns the latest machine information. Capacities are zero until the
// first Collect.
func (c *Collector) Host() HostInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.host
}

func (c *Collector) refreshIdentity() {
	hostname, _ := os.Hostname()
	info, err := host.Info()
	if err != nil {
		log.Printf("[collector] host info: %v", err)
		info = &host.InfoStat{}
	}
	cpu, name, virt := identifyCPU(), osName(info), virtualization()

	c.mu.Lock()
	defer c.mu.Unlock()
	h := &c.host
	h.Hostname = hostname
	h.CPUModel = truncateUTF8(cpu.model, maxTextBytes)
	h.CPUCores, h.CPUPhysicalCores = cpu.logical, cpu.physical
	h.Virtualization = virt
	if err == nil {
		h.OS = info.OS
		h.OSName = truncateUTF8(name, maxTextBytes)
		h.Platform = info.Platform
		h.PlatformVer = info.PlatformVersion
		h.KernelVersion = truncateUTF8(info.KernelVersion, maxTextBytes)
		h.KernelArch = info.KernelArch
		h.BootTime = info.BootTime
	}
}

// Collect takes one live sample. The first call after start produces zero
// rates (no previous snapshot); subsequent calls derive real rates. The
// breakdown is nil when the last one is only seconds old.
func (c *Collector) Collect(ctx context.Context) (Metrics, *Detail) {
	now := time.Now()
	var elapsed float64
	if !c.lastAt.IsZero() {
		elapsed = now.Sub(c.lastAt).Seconds()
	}
	c.lastAt = now

	var m Metrics
	m.Uptime = uptimeSeconds()
	m.CPUUsage = round2(c.cpuUsage(ctx, now))
	// One unreadable sensor is an error beside the values of all the others.
	temps, _ := sensors.TemperaturesWithContext(ctx)
	m.CPUTemp = cpuTemp(temps)
	m.GPUs = c.gpuStats()

	ram, swap := readMemory(c.opts)
	m.MemUsed = ram.used
	m.MemPercent = ram.percent()
	m.SwapUsed = swap.used

	volumes, space := c.disks.measure()
	m.DiskUsed = space.used
	m.DiskPercent = space.usedPercent()

	c.mu.Lock()
	c.host.MemTotal, c.host.SwapTotal, c.host.DiskTotal = ram.total, swap.total, space.total
	c.mu.Unlock()

	readAt := time.Now()
	counters, err := disk.IOCountersWithContext(ctx, wholeDisks()...)
	if err == nil {
		for _, v := range counters {
			m.DiskReadBytes += v.ReadBytes
			m.DiskWriteBytes += v.WriteBytes
		}
		m.DiskReadSpeed = perSec(m.DiskReadBytes, c.lastDiskRead, elapsed)
		m.DiskWriteSpeed = perSec(m.DiskWriteBytes, c.lastDiskWrite, elapsed)
		c.lastDiskRead, c.lastDiskWrite = m.DiskReadBytes, m.DiskWriteBytes
	}

	nics := c.opts.nicCounters()
	if nics != nil {
		for _, n := range nics {
			m.NetSent += n.Sent
			m.NetRecv += n.Recv
		}
		sent, recv := c.nics.advance(nics, now)
		m.NetUpSpeed = perSec(sent, 0, elapsed)
		m.NetDownSpeed = perSec(recv, 0, elapsed)
		if c.traffic != nil {
			m.NetSent, m.NetRecv = c.traffic.advance(nics, now)
		}
	}

	if avg, err := load.Avg(); err == nil {
		m.Load1 = round2(avg.Load1)
		m.Load5 = round2(avg.Load5)
		m.Load15 = round2(avg.Load15)
	}
	m.TCPConns, m.UDPConns = countConnections()
	if procs, err := process.PidsWithContext(ctx); err == nil {
		m.Procs = len(procs)
	}
	if !due(&c.detailAt, now, detailInterval) {
		return m, nil
	}
	return m, c.detail(ctx, readAt, ram, volumes, counters, nics)
}

// perSec converts two cumulative counters into a bytes/second rate, guarding
// against counter resets (e.g. interface restart) which would underflow.
func perSec(cur, prev uint64, elapsed float64) uint64 {
	if cur < prev || elapsed <= 0 {
		return 0
	}
	return uint64(float64(cur-prev) / elapsed)
}

func round2(f float64) float64 {
	return float64(int64(f*100+0.5)) / 100
}

// cpuSensors are the sensors that stand for the CPU, best first. Tctl comes after
// Tdie because some Ryzens add an offset to it.
var cpuSensors = []*regexp.Regexp{
	regexp.MustCompile(`^(coretemp_package|k10temp_tdie|zenpower_tdie)`),
	regexp.MustCompile(`^(k10temp|k10temp_tctl|zenpower_tctl)$`),
	regexp.MustCompile(`^coretemp_core|core `),
	regexp.MustCompile(`cpu_thermal|soc_thermal`),
	regexp.MustCompile(`cpu`),
	regexp.MustCompile(`acpitz|thermal_zone`),
}

// cpuTemp returns the CPU temperature in °C, 0 when nothing usable is exposed —
// most cloud VMs, containers, or Windows without WMI perms.
func cpuTemp(temps []sensors.TemperatureStat) float64 {
	for _, sensor := range cpuSensors {
		var hottest float64
		for _, t := range temps {
			if t.Temperature <= 200 && sensor.MatchString(strings.ToLower(t.SensorKey)) {
				hottest = max(hottest, t.Temperature)
			}
		}
		if hottest > 0 {
			return round2(hottest)
		}
	}
	return 0
}
