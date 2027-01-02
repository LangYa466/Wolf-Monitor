package collector

// Options tunes how the host is measured. The zero value detects everything
// automatically.
type Options struct {
	IncludeNICs []string // path.Match patterns; when set, only these count
	ExcludeNICs []string

	Mountpoints  []string // when this or ZFSPools is set, only those count
	ZFSPools     []string // measured with `zpool list`; "*" means all
	DiskTotal    uint64   // fixed capacity; used space is then scanned
	NoBtrfsQuota bool

	MemoryIncludeCache bool
	CgroupCPU          bool
	CgroupMemory       bool

	TrafficResetDay int    // 1-31 restarts traffic totals monthly; 0 is off
	StateDir        string // where the monthly totals are saved

	GPU       bool // sample GPU usage and temperature
	Processes bool // report the top processes

	IPv4, IPv6 string // replace the public address lookup
	IPFromNIC  bool
}
