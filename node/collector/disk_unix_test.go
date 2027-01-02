//go:build !windows

package collector

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
)

type fakeMount struct {
	device, mount, fstype string
	total, used, free     uint64
	seenAs                string // filesystem statfs reports, when it differs
}

func fakeProbe(opts Options, mounts []fakeMount) *diskProbe {
	return &diskProbe{
		opts:  opts,
		root:  "/",
		local: localDisk,
		partitions: func(bool) (parts []disk.PartitionStat, err error) {
			for _, m := range mounts {
				parts = append(parts, disk.PartitionStat{Device: m.device, Mountpoint: m.mount, Fstype: m.fstype})
			}
			return parts, nil
		},
		usage: func(path string) (*disk.UsageStat, error) {
			for _, m := range mounts {
				if m.mount == path {
					fstype := m.seenAs
					if fstype == "" {
						fstype = m.fstype
					}
					return &disk.UsageStat{Fstype: fstype, Total: m.total, Used: m.used, Free: m.free}, nil
				}
			}
			return nil, errors.New("not mounted")
		},
		quota:     func(string) (uint64, uint64, bool) { return 0, 0, false },
		zpoolList: func() string { return "tank\t1000\t400\t600\nrpool\t50\t20\t30\nbroken\t-\t-\t-\n" },
	}
}

func TestDiskVolumes(t *testing.T) {
	cases := []struct {
		name   string
		mounts []fakeMount
		want   diskSpace
	}{
		{
			"data disks count once, images and remote or virtual mounts never",
			[]fakeMount{
				{"/dev/vda1", "/", "ext4", 100, 40, 55, ""},
				{"/dev/vdb", "/data", "xfs", 1000, 600, 400, ""},
				{"/dev/vdb", "/srv/data", "xfs", 1000, 600, 400, ""},
				{"/dev/vdc", "/var/lib/docker", "ext4", 500, 100, 400, ""},
				{"/dev/loop0", "/snap/core/1", "squashfs", 7, 7, 0, ""},
				{"/dev/loop1", "/mnt/image", "ext4", 9, 1, 8, ""},
				{"/dev/sr0", "/media/cd", "iso9660", 5, 5, 0, ""},
				{"server:/export", "/mnt/nfs", "nfs4", 9000, 1, 8999, ""},
				{"/dev/fuse", "/etc/pve", "fuse", 128, 0, 128, ""},
				{"tmpfs", "/run", "tmpfs", 64, 1, 63, ""},
			},
			diskSpace{1600, 740, 855},
		},
		{
			"zfs adds up datasets but shares the pool's free space",
			[]fakeMount{
				{"rpool/ROOT/pve-1", "/", "zfs", 350, 50, 300, ""},
				{"rpool", "/rpool", "zfs", 300, 0, 300, ""},
				{"rpool/data", "/rpool/data", "zfs", 320, 20, 300, ""},
				{"rpool/data", "/mnt/bind", "zfs", 320, 20, 300, ""},
				{"rpool/quota", "/rpool/quota", "zfs", 10, 5, 5, ""},
				{"rpool/data@daily", "/rpool/data/.zfs/snapshot/daily", "zfs", 320, 20, 300, ""},
				{"rpool/docker/layer", "/var/lib/docker/zfs/graph/layer", "zfs", 310, 10, 300, ""},
				{"tank/media", "/tank", "zfs", 900, 400, 500, ""},
				{"/dev/sda2", "/boot/efi", "vfat", 1, 0, 1, ""},
			},
			diskSpace{375 + 900 + 1, 75 + 400, 300 + 500 + 1},
		},
		{
			"apfs volumes share their container",
			[]fakeMount{
				{"/dev/disk3s1s1", "/", "apfs", 500, 200, 300, ""},
				{"/dev/disk3s5", "/System/Volumes/Data", "apfs", 500, 200, 300, ""},
				{"/dev/disk5s1", "/Volumes/External", "apfs", 50, 10, 40, ""},
			},
			diskSpace{550, 210, 340},
		},
		{
			"container counts its overlay root, not files injected from the host",
			[]fakeMount{
				{"overlay", "/", "overlay", 100, 40, 60, ""},
				{"/dev/sda1", "/etc/hosts", "ext4", 100, 40, 60, ""},
				{"/dev/sda1", "/etc/hostname", "ext4", 100, 40, 60, ""},
				{"/dev/sda1", "/etc/resolv.conf", "ext4", 100, 40, 60, ""},
			},
			diskSpace{100, 40, 60},
		},
		{
			"a directory the service cannot see is not mistaken for its disk",
			[]fakeMount{
				{"/dev/sda1", "/", "ext4", 100, 40, 60, ""},
				{"/dev/sdb1", "/home", "ext4", 8, 0, 8, "tmpfs"},
			},
			diskSpace{100, 40, 60},
		},
		{
			"android shared storage",
			[]fakeMount{
				{"/dev/block/dm-5", "/", "ext4", 3, 3, 0, ""},
				{"/dev/fuse", "/sdcard", "fuse", 200, 80, 120, ""},
			},
			diskSpace{203, 83, 120},
		},
	}
	for _, c := range cases {
		if _, got := fakeProbe(Options{}, c.mounts).measure(); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestVolumesAreNamed(t *testing.T) {
	mounts := []fakeMount{
		{"rpool/ROOT/pve-1", "/", "zfs", 350, 50, 300, ""},
		{"rpool/data", "/rpool/data", "zfs", 320, 20, 300, ""},
		{"/dev/vdb", "/srv/media/public", "xfs", 1000, 600, 400, ""},
		{"/dev/vdb", "/srv/media", "xfs", 1000, 600, 400, ""},
	}
	cases := []struct {
		name string
		opts Options
		want []volume
	}{
		{"pools by name, disks by shortest mount", Options{}, []volume{
			{"/", "rpool", "zfs", diskSpace{370, 70, 300}},
			{"/srv/media", "/dev/vdb", "xfs", diskSpace{1000, 600, 400}},
		}},
		{"listed", Options{Mountpoints: []string{"/srv/media"}, ZFSPools: []string{"tank"}}, []volume{
			{"/srv/media", "", "", diskSpace{1000, 600, 400}},
			{"", "tank", "zfs", diskSpace{1000, 400, 600}},
		}},
		{"fixed size hides the host's disk", Options{DiskTotal: 500, Mountpoints: []string{"/gone"}}, []volume{
			{mount: "/", space: diskSpace{500, 0, 500}},
		}},
	}
	for _, c := range cases {
		if got, _ := fakeProbe(c.opts, mounts).measure(); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestDiskRootFallback(t *testing.T) {
	p := fakeProbe(Options{}, []fakeMount{{"/dev/sda1", "/", "ext4", 100, 40, 60, ""}})
	p.partitions = func(bool) ([]disk.PartitionStat, error) { return nil, errors.New("no mountinfo") }
	if _, got := p.measure(); got.total != 100 {
		t.Errorf("without a mount table: got %+v", got)
	}
}

func TestBtrfsQuotaLimitsSpace(t *testing.T) {
	mounts := []fakeMount{{"/dev/sda1", "/", "btrfs", 1000, 700, 300, ""}}
	quota := func(limit, used uint64) func(string) (uint64, uint64, bool) {
		return func(string) (uint64, uint64, bool) { return limit, used, true }
	}
	cases := []struct {
		name  string
		opts  Options
		quota func(string) (uint64, uint64, bool)
		want  diskSpace
	}{
		{"tighter than the pool", Options{}, quota(50, 20), diskSpace{50, 20, 30}},
		{"over the limit", Options{}, quota(50, 60), diskSpace{50, 50, 0}},
		{"pool fuller than the quota", Options{}, quota(900, 100), diskSpace{900, 100, 300}},
		{"larger than the pool", Options{}, quota(5000, 20), diskSpace{1000, 700, 300}},
		{"disabled", Options{NoBtrfsQuota: true}, quota(50, 20), diskSpace{1000, 700, 300}},
	}
	for _, c := range cases {
		p := fakeProbe(c.opts, mounts)
		p.quota = c.quota
		if _, got := p.measure(); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestSelectedDisks(t *testing.T) {
	mounts := []fakeMount{
		{"/dev/sda1", "/", "ext4", 100, 40, 60, ""},
		{"server:/export", "/mnt/nfs", "nfs4", 9000, 1000, 8000, ""},
	}
	cases := []struct {
		name string
		opts Options
		want diskSpace
	}{
		{"listed mounts only, even remote ones", Options{Mountpoints: []string{"/mnt/nfs", "/gone"}}, diskSpace{9000, 1000, 8000}},
		{"one pool", Options{ZFSPools: []string{"tank", "missing"}}, diskSpace{1000, 400, 600}},
		{"all pools", Options{ZFSPools: []string{"*"}}, diskSpace{1050, 420, 630}},
		{"both", Options{Mountpoints: []string{"/"}, ZFSPools: []string{"rpool"}}, diskSpace{150, 60, 90}},
	}
	for _, c := range cases {
		if _, got := fakeProbe(c.opts, mounts).measure(); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestScanUsed(t *testing.T) {
	dir := t.TempDir()
	block := make([]byte, 1<<20)
	for i := range block {
		block[i] = byte(i*7 + i>>8)
	}
	writeFiles(t, dir, map[string]string{"a/data": string(block), "b/more": string(block)})
	if err := os.Link(filepath.Join(dir, "a/data"), filepath.Join(dir, "b/hardlink")); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(filepath.Join(dir, "b/more"), 64<<20); err != nil { // sparse tail
		t.Fatal(err)
	}
	used, ok := scanUsed([]string{dir, "/does/not/exist"}, time.Now().Add(time.Minute))
	if !ok || used < 2<<20 || used > 3<<20 {
		t.Errorf("used = %d, %v, want about 2 MiB", used, ok)
	}
	if _, ok := scanUsed([]string{dir}, time.Now().Add(-time.Second)); ok {
		t.Error("a scan past its deadline must not report a partial sum")
	}
}
