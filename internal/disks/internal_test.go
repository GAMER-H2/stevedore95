package disks

import "testing"

func TestLocked(t *testing.T) {
	for want, d := range map[string]Device{
		"part of a ZFS pool":               {Type: "part", FSType: "zfs_member"},
		"part of a RAID array":             {Type: "disk", FSType: "linux_raid_member"},
		"read-only":                        {Type: "disk", ReadOnly: true},
		"in use as swap":                   {Type: "part", Path: "/dev/sdx2"},
		"system disk":                      {Type: "part", Mounts: []string{"/srv/x", "/boot/efi"}},
		"sdx1: system disk":                {Type: "disk", Children: []Device{{Name: "sdx1", Locked: "system disk"}}},
		"managed by another storage layer": {Type: "lvm"},
	} {
		if got := locked(d, "Filename Type\n/dev/sdx2 partition 1 0 -2\n"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestSharedBtrfs(t *testing.T) {
	ds := []Device{{Path: "a", FSType: "btrfs", UUID: "x", Locked: "mounted at /mnt/b"}, {Path: "b", Children: []Device{{Name: "b1", FSType: "btrfs", UUID: "x"}}}, {Path: "c", FSType: "btrfs", UUID: "y"}}
	lockSharedBtrfs(ds)
	if ds[1].Children[0].Locked == "" || ds[1].Locked == "" || ds[2].Locked != "" {
		t.Fatalf("%+v", ds)
	}
}
