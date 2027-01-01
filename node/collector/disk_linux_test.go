//go:build linux

package collector

import "testing"

func TestBtrfsQuotaFrom(t *testing.T) {
	const mountinfo = `22 1 0:21 / / rw,relatime shared:1 - btrfs /dev/sda2 rw,ssd,subvolid=256,subvol=/root
30 22 0:21 /data /srv/my\040data rw shared:2 - btrfs /dev/sda2 rw,subvolid=300,subvol=/data
31 22 0:30 / /boot rw - ext4 /dev/sda1 rw
32 22 0:21 /excl /excl rw - btrfs /dev/sda2 rw,subvolid=301,subvol=/excl
33 22 0:21 /twin /twin rw - btrfs /dev/sda2 rw,subvolid=302,subvol=/twin
`
	sysfs := t.TempDir()
	writeFiles(t, sysfs, map[string]string{
		"uuid-1/qgroups/0_256/limit_flags":    "0x0\n",
		"uuid-1/qgroups/0_256/max_referenced": "0\n",
		"uuid-1/qgroups/0_300/limit_flags":    "0x1\n",
		"uuid-1/qgroups/0_300/max_referenced": "1073741824\n",
		"uuid-1/qgroups/0_300/referenced":     "4096\n",
		"uuid-1/qgroups/0_301/limit_flags":    "0x2\n",
		"uuid-1/qgroups/0_301/max_exclusive":  "2048\n",
		"uuid-1/qgroups/0_301/exclusive":      "1024\n",
		"uuid-1/qgroups/0_302/limit_flags":    "0x1\n",
		"uuid-1/qgroups/0_302/max_referenced": "10\n",
		"uuid-2/qgroups/0_302/limit_flags":    "0x1\n",
		"uuid-2/qgroups/0_302/max_referenced": "20\n",
	})
	cases := []struct {
		mount       string
		limit, used uint64
		ok          bool
	}{
		{"/", 0, 0, false}, // no limit set
		{"/srv/my data", 1 << 30, 4096, true},
		{"/excl", 2048, 1024, true},
		{"/twin", 0, 0, false}, // same id on two filesystems
		{"/boot", 0, 0, false},
		{"/nowhere", 0, 0, false},
	}
	for _, c := range cases {
		limit, used, ok := btrfsQuotaFrom(mountinfo, sysfs, c.mount)
		if ok != c.ok || ok && (limit != c.limit || used != c.used) {
			t.Errorf("%s: got %d/%d %v, want %d/%d %v", c.mount, used, limit, ok, c.used, c.limit, c.ok)
		}
	}
}
