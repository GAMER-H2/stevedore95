package disks_test

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/fakehost"
)

func setup(t *testing.T) (*fakehost.Host, *disks.Manager) {
	t.Helper()
	h, err := fakehost.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return h, h.Disks()
}

func fstab(t *testing.T, h *fakehost.Host) string {
	t.Helper()
	raw, err := os.ReadFile(h.Paths().Fstab)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func overview(t *testing.T, m *disks.Manager) disks.Overview {
	t.Helper()
	o, err := m.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func disk(t *testing.T, m *disks.Manager, path string) disks.Device {
	t.Helper()
	for _, d := range overview(t, m).Disks {
		if d.Path == path {
			return d
		}
	}
	t.Fatalf("no disk %s", path)
	return disks.Device{}
}

var pool = disks.PoolRequest{Mountpoint: "/mnt/storage", Policy: "mfs", MinFree: "20G",
	Branches: []disks.Branch{{Path: "/mnt/disk1"}, {Path: "/mnt/disk2", Mode: "NC"}}}

func TestOverview(t *testing.T) {
	_, m := setup(t)
	if n := len(overview(t, m).Disks); n != 5 { // the loop device is left out
		t.Fatalf("%d disks", n)
	}
	for path, want := range map[string]string{"/dev/nvme0n1": "nvme0n1p1: system disk", "/dev/sda": "sda1: mounted at /mnt/disk1", "/dev/sdc": "", "/dev/sdd": ""} {
		if got := disk(t, m, path).Locked; got != want {
			t.Errorf("%s locked = %q, want %q", path, got, want)
		}
	}
}

func TestPoolLifecycle(t *testing.T) {
	h, m := setup(t)
	before := fstab(t, h)
	ctx := context.Background()
	if err := m.CreatePool(ctx, io.Discard, pool); err != nil {
		t.Fatal(err)
	}
	want := "# Managed by Stevedore95\n/mnt/disk1=RW:/mnt/disk2=NC /mnt/storage fuse.mergerfs allow_other,cache.files=off,dropcacheonclose=false," +
		"category.create=mfs,minfreespace=20G,fsname=storage,nofail,x-systemd.before=docker.service,x-systemd.after=/mnt/disk1,x-systemd.after=/mnt/disk2 0 0\n"
	if got := fstab(t, h); got != before+want {
		t.Fatalf("fstab:\n%s", got)
	}
	o := overview(t, m)
	if len(o.Pools) != 1 || !o.Pools[0].Mounted || !o.Pools[0].Managed || len(o.Pools[0].Branches) != 2 || o.Pools[0].Total != 12_000_000_000_000 {
		t.Fatalf("pools: %+v", o.Pools)
	}
	if err := m.Unmount(ctx, io.Discard, "/dev/sda1"); err == nil || !strings.Contains(err.Error(), "pool") {
		t.Fatalf("unmounting a pool member: %v", err)
	}
	if err := m.RemovePool(ctx, io.Discard, "/mnt/storage"); err != nil {
		t.Fatal(err)
	}
	if got := fstab(t, h); got != before {
		t.Fatalf("fstab not restored:\n%s", got)
	}
	if _, err := os.Stat(h.Root + "/mnt/storage"); !os.IsNotExist(err) {
		t.Fatal("mount point left behind")
	}
}

func TestOldKernelUsesPageCache(t *testing.T) {
	h, m := setup(t)
	m.Kernel = "5.15.0-100-generic"
	if err := m.CreatePool(context.Background(), io.Discard, pool); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fstab(t, h), "cache.files=auto-full,dropcacheonclose=true") {
		t.Fatal(fstab(t, h))
	}
}

func TestFailedMountRestoresFstab(t *testing.T) {
	h, m := setup(t)
	before := fstab(t, h)
	h.Fail["systemctl start /mnt/"] = errors.New("exit status 32")
	if err := m.CreatePool(context.Background(), io.Discard, pool); err == nil {
		t.Fatal("expected an error")
	}
	if err := m.MountDevice(context.Background(), io.Discard, "/dev/sdc1", "/mnt/disk3"); err == nil {
		t.Fatal("expected an error")
	}
	if fstab(t, h) != before {
		t.Fatalf("fstab changed:\n%s", fstab(t, h))
	}
}

func TestFailedLiveChangeRestoresFstab(t *testing.T) {
	h, m := setup(t)
	if err := m.CreatePool(context.Background(), io.Discard, pool); err != nil {
		t.Fatal(err)
	}
	before := fstab(t, h)
	changed := pool
	changed.Policy = "ff"
	// There is no mergerfs control file here, so applying it live must fail.
	if err := m.UpdatePool(context.Background(), io.Discard, changed); err == nil {
		t.Fatal("expected an error")
	}
	if fstab(t, h) != before {
		t.Fatal("fstab changed")
	}
}

func TestRejectsBadPools(t *testing.T) {
	h, m := setup(t)
	before := fstab(t, h)
	for name, change := range map[string]func(*disks.PoolRequest){
		"outside allowed folders": func(r *disks.PoolRequest) { r.Mountpoint = "/etc" },
		"path traversal":          func(r *disks.PoolRequest) { r.Mountpoint = "/mnt/../etc" },
		"option injection":        func(r *disks.PoolRequest) { r.MinFree = "1G,uid=0" },
		"line injection":          func(r *disks.PoolRequest) { r.Mountpoint = "/mnt/a\n/dev/sda" },
		"no disks":                func(r *disks.PoolRequest) { r.Branches = nil },
		"pool inside a disk":      func(r *disks.PoolRequest) { r.Mountpoint = "/mnt/disk1/pool" },
		"same disk twice":         func(r *disks.PoolRequest) { r.Branches = []disks.Branch{{Path: "/mnt/disk1"}, {Path: "/mnt/disk1/"}} },
		"missing disk":            func(r *disks.PoolRequest) { r.Branches = []disks.Branch{{Path: "/mnt/nope"}} },
		"mounted over files":      func(r *disks.PoolRequest) { r.Mountpoint = "/srv/media" },
	} {
		r := pool
		r.Branches = slices.Clone(pool.Branches)
		change(&r)
		if err := m.CreatePool(context.Background(), io.Discard, r); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if fstab(t, h) != before {
		t.Fatal("fstab changed")
	}
}

func TestMountAndUnmount(t *testing.T) {
	h, m := setup(t)
	before := fstab(t, h)
	ctx := context.Background()
	if err := m.MountDevice(ctx, io.Discard, "/dev/sdc1", "/mnt/archive"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fstab(t, h), "UUID=sdc-uuid /mnt/archive ext4 defaults,nofail,") {
		t.Fatal(fstab(t, h))
	}
	if err := m.Unmount(ctx, io.Discard, "/dev/sdc1"); err != nil {
		t.Fatal(err)
	}
	if fstab(t, h) != before {
		t.Fatalf("fstab not restored:\n%s", fstab(t, h))
	}
	for _, d := range []string{"/dev/nvme0n1p1", "/dev/nvme0n1p2"} {
		if err := m.Unmount(ctx, io.Discard, d); err == nil {
			t.Errorf("unmounted system partition %s", d)
		}
	}
}

func request(d disks.Device) disks.FormatRequest {
	return disks.FormatRequest{Device: d.Path, Size: d.Size, Serial: d.Serial, UUID: d.UUID, FSType: "ext4", Label: "disk4", Confirm: d.Name}
}

func TestFormat(t *testing.T) {
	h, m := setup(t)
	r := request(disk(t, m, "/dev/sdd"))
	r.MountAt = "/mnt/disk4"
	if err := m.Format(context.Background(), io.Discard, r); err != nil {
		t.Fatal(err)
	}
	var ran []string
	for _, c := range h.Commands {
		if strings.Contains(c, "/dev/") {
			ran = append(ran, c)
		}
	}
	want := []string{"wipefs --all /dev/sdd", "sfdisk /dev/sdd", "mkfs.ext4 -F -m 1 -L disk4 /dev/sdd1"}
	if !slices.Equal(ran, want) {
		t.Fatalf("ran %q", ran)
	}
	if got := disk(t, m, "/dev/sdd").Children[0].Mounts; !slices.Equal(got, []string{"/mnt/disk4"}) {
		t.Fatalf("mounts %v", got)
	}
}

func TestFormatRefuses(t *testing.T) {
	h, m := setup(t)
	good := request(disk(t, m, "/dev/sdd"))
	cases := map[string]disks.FormatRequest{
		"system disk":  request(disk(t, m, "/dev/nvme0n1")),
		"mounted disk": request(disk(t, m, "/dev/sda")),
	}
	for name, change := range map[string]func(*disks.FormatRequest){
		"no confirmation":  func(r *disks.FormatRequest) { r.Confirm = "" },
		"different serial": func(r *disks.FormatRequest) { r.Serial = "other" },
		"different size":   func(r *disks.FormatRequest) { r.Size++ },
		"bad label":        func(r *disks.FormatRequest) { r.Label = "-L x" },
		"bad mount point":  func(r *disks.FormatRequest) { r.MountAt = "/mnt/disk1" },
	} {
		r := good
		change(&r)
		cases[name] = r
	}
	for name, r := range cases {
		if err := m.Format(context.Background(), io.Discard, r); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if len(h.Commands) != 0 {
		t.Fatalf("commands ran: %q", h.Commands)
	}
}
