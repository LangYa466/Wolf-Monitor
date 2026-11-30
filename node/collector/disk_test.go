package collector

import (
	"reflect"
	"strings"
	"testing"

	"github.com/shirou/gopsutil/v4/disk"
)

func TestLocalDisks(t *testing.T) {
	devLocal := func(p disk.PartitionStat) bool { return strings.HasPrefix(p.Device, "/dev/") }
	part := func(dev, mp, fs string) disk.PartitionStat {
		return disk.PartitionStat{Device: dev, Mountpoint: mp, Fstype: fs}
	}

	cases := []struct {
		name  string
		parts []disk.PartitionStat
		root  string
		want  []string
	}{
		{
			"data disk beside root counts; bind mount and snap image do not",
			[]disk.PartitionStat{
				part("/dev/vda1", "/", "ext4"),
				part("/dev/vdb", "/data", "ext4"),
				part("/dev/vdb", "/srv/data", "ext4"),
				part("/dev/loop0", "/snap/core/1", "squashfs"),
				part("server:/export", "/mnt/nfs", "nfs4"),
			},
			"/", []string{"/", "/data"},
		},
		{
			"zfs root is kept even though it has no /dev device",
			[]disk.PartitionStat{
				part("rpool/ROOT/debian", "/", "zfs"),
				part("/dev/sda1", "/boot/efi", "vfat"),
			},
			"/", []string{"/", "/boot/efi"},
		},
		{
			"apfs volumes of one container count once",
			[]disk.PartitionStat{
				part("/dev/disk3s1s1", "/", "apfs"),
				part("/dev/disk3s5", "/System/Volumes/Data", "apfs"),
				part("/dev/disk3s6", "/System/Volumes/VM", "apfs"),
				part("/dev/disk5s1", "/Volumes/External", "apfs"),
			},
			"/", []string{"/", "/Volumes/External"},
		},
		{
			"windows drive letter matches root with trailing separator",
			[]disk.PartitionStat{
				part("C:", "C:", "NTFS"),
				part("D:", "D:", "NTFS"),
			},
			`C:\`, []string{"C:", "D:"},
		},
	}
	for _, c := range cases {
		local := devLocal
		if strings.HasSuffix(c.root, `\`) {
			local = func(disk.PartitionStat) bool { return true }
		}
		if got := localDisks(c.parts, c.root, local); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
