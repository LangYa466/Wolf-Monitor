package collector

// Report is the full metrics payload a node sends to the master.
// JSON tags are the wire contract shared with the master (TypeScript).
type Report struct {
	Token    string   `json:"token"`
	Host     HostInfo `json:"host"`
	Metrics  Metrics  `json:"metrics"`
	Detail   *Detail  `json:"detail,omitempty"` // only every few seconds
	ClientTS int64    `json:"clientTs"`         // unix millis on the node when sampled
}

// HostInfo is mostly static information about the machine. It changes rarely
// so the master can treat it as upsert-on-every-report.
type HostInfo struct {
	Hostname         string `json:"hostname"`
	OS               string `json:"os"`       // linux / windows
	OSName           string `json:"osName"`   // "Debian GNU/Linux 13.8 (trixie)" / "Proxmox VE 9.3.1 (trixie)"
	Platform         string `json:"platform"` // ubuntu / "Microsoft Windows 11" ...
	PlatformVer      string `json:"platformVersion"`
	KernelVersion    string `json:"kernelVersion"`
	KernelArch       string `json:"arch"` // amd64 / arm64
	CPUModel         string `json:"cpuModel"`
	CPUCores         int    `json:"cpuCores"`         // logical
	CPUPhysicalCores int    `json:"cpuPhysicalCores"` // 0 when unknown
	MemTotal         uint64 `json:"memTotal"`
	SwapTotal        uint64 `json:"swapTotal"`
	DiskTotal        uint64 `json:"diskTotal"`
	BootTime         uint64 `json:"bootTime"` // unix seconds
	// AgentVersion is the build version of this binary, reported up so the
	// master can show version drift and route the self-update directive.
	AgentVersion string `json:"agentVersion"`
	// Virtualization is the hypervisor or container runtime in
	// systemd-detect-virt's vocabulary ("kvm", "microsoft", "lxc", ...).
	// Empty on bare metal.
	Virtualization string `json:"virtualization"`
	// GPUs lists physical GPUs; omitted when the machine has none (VMs with
	// only an emulated display adapter).
	GPUs []GPU `json:"gpus,omitempty"`
	// Public addresses, omitted until known.
	IPv4 string `json:"ipv4,omitempty"`
	IPv6 string `json:"ipv6,omitempty"`
	// TrafficResetDay, when set, means netSent/netRecv restart on this day of
	// every month instead of counting since boot.
	TrafficResetDay int `json:"trafficResetDay,omitempty"`
}

// GPU is one graphics card.
type GPU struct {
	Name string `json:"name"`
}

// GPUStat is a live GPU reading. Values the driver doesn't publish are omitted.
type GPUStat struct {
	Usage *float64 `json:"usage,omitempty"` // 0..100
	Temp  *float64 `json:"temp,omitempty"`  // °C
}

// Metrics is the live, fast-changing sample.
type Metrics struct {
	Uptime uint64 `json:"uptime"` // seconds

	CPUUsage float64 `json:"cpuUsage"` // 0..100 overall, averaged since the last report
	// CPUTemp is the best-guess CPU package temperature in °C. 0 when the
	// platform doesn't expose a usable sensor (Windows without WMI perms,
	// most cloud VMs, minimal containers).
	CPUTemp float64 `json:"cpuTemp"`

	// GPUs lines up with HostInfo.GPUs; omitted when no card has readings.
	GPUs []GPUStat `json:"gpus,omitempty"`

	MemUsed    uint64  `json:"memUsed"`
	MemPercent float64 `json:"memPercent"`
	SwapUsed   uint64  `json:"swapUsed"`

	DiskUsed    uint64  `json:"diskUsed"`
	DiskPercent float64 `json:"diskPercent"`

	// Disk IO — cumulative counters and per-second rates.
	DiskReadBytes  uint64 `json:"diskReadBytes"`
	DiskWriteBytes uint64 `json:"diskWriteBytes"`
	DiskReadSpeed  uint64 `json:"diskReadSpeed"`  // bytes/s
	DiskWriteSpeed uint64 `json:"diskWriteSpeed"` // bytes/s

	// Network — cumulative counters and per-second rates.
	NetSent      uint64 `json:"netSent"`
	NetRecv      uint64 `json:"netRecv"`
	NetUpSpeed   uint64 `json:"netUpSpeed"`   // bytes/s
	NetDownSpeed uint64 `json:"netDownSpeed"` // bytes/s

	// Load averages (0 on Windows).
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`

	TCPConns int `json:"tcpConns"`
	UDPConns int `json:"udpConns"`
	Procs    int `json:"procs"`
}

// Detail breaks Metrics down. Counters are cumulative and CPU times are in
// milliseconds: the master averages between any two samples, so a lost report
// costs nothing.
type Detail struct {
	At    int64     `json:"at"` // unix millis on the node
	CPU   *CPUTimes `json:"cpu,omitempty"`
	Cores []uint64  `json:"cores,omitempty"` // busy time of each logical core
	// Memory the kernel gives back on demand. MemCache is free in MemUsed's
	// terms, the ZFS cache (MemARC) is part of it.
	MemCache uint64   `json:"memCache"`
	MemARC   uint64   `json:"memArc,omitempty"`
	Volumes  []Volume `json:"volumes"`
	Disks    []Disk   `json:"disks"`
	NICs     []NIC    `json:"nics"`
	// Processes is absent when not sampled this time.
	Processes []Process `json:"processes,omitempty"`
}

// CPUTimes is summed over all cores.
type CPUTimes struct {
	User   uint64 `json:"user"`
	System uint64 `json:"system"`
	IOWait uint64 `json:"iowait"`
	Steal  uint64 `json:"steal"`
	Idle   uint64 `json:"idle"`
}

// Volume is a filesystem or storage pool.
type Volume struct {
	Mount  string `json:"mount"` // "" for a pool measured as a whole
	Device string `json:"device"`
	FS     string `json:"fs"`
	Total  uint64 `json:"total"`
	Used   uint64 `json:"used"`
	Free   uint64 `json:"free"`
}

// Disk is a physical disk.
type Disk struct {
	Name  string `json:"name"`
	Model string `json:"model,omitempty"`
	Size  uint64 `json:"size,omitempty"`
	Read  uint64 `json:"read"`
	Write uint64 `json:"write"`
}

// NIC is a network interface that counts towards the traffic totals.
type NIC struct {
	Name string `json:"name"`
	Sent uint64 `json:"sent"`
	Recv uint64 `json:"recv"`
}

// Process is a program using much CPU or memory: every process with the same
// name in the same container.
type Process struct {
	Name      string  `json:"name"`
	Container string  `json:"container,omitempty"`
	PID       int     `json:"pid,omitempty"` // only when it is a single process
	Count     int     `json:"count"`
	CPU       float64 `json:"cpu"`    // percent of one core
	Memory    uint64  `json:"memory"` // memory they share counts once
}
