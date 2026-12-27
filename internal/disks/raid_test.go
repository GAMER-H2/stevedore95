package disks_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/disks"
)

func ref(t *testing.T, m *disks.Manager, path string) disks.DiskRef {
	t.Helper()
	d := disk(t, m, path)
	return disks.DiskRef{Device: d.Path, Size: d.Size, Serial: d.Serial, UUID: d.UUID}
}

func mirror(t *testing.T, m *disks.Manager) disks.ArrayRequest {
	return disks.ArrayRequest{Name: "vault", Level: 1, Disks: []disks.DiskRef{ref(t, m, "/dev/sdc"), ref(t, m, "/dev/sdd")},
		FSType: "ext4", MountAt: "/mnt/vault", Confirm: "sdc sdd"}
}

func TestArrayLifecycle(t *testing.T) {
	h, m := setup(t)
	ctx := context.Background()
	if err := m.CreateArray(ctx, io.Discard, mirror(t, m)); err != nil {
		t.Fatal(err)
	}
	o := overview(t, m)
	if len(o.Arrays) != 1 || o.Arrays[0].Name != "vault" || o.Arrays[0].Level != "raid1" || o.Arrays[0].Degraded() || o.Arrays[0].Device.Mounts[0] != "/mnt/vault" {
		t.Fatalf("%+v", o.Arrays)
	}
	// The smaller disk decides, less some room for a slightly smaller replacement.
	if !strings.Contains(fstab(t, h), "x-systemd.device-timeout=90s") {
		t.Error("a degraded array needs longer to start:", fstab(t, h))
	}
	for _, p := range []string{"/dev/sdc", "/dev/sdd"} {
		if d := disk(t, m, p); d.Array != "/dev/md127" || !strings.Contains(d.Locked, "RAID array") {
			t.Errorf("%s: %q %q", p, d.Array, d.Locked)
		}
	}
	if err := m.RemoveArray(ctx, io.Discard, "/dev/md127", "vault"); err == nil {
		t.Error("took apart a mounted array")
	}
	h.Break("/dev/sdc1")
	if o = overview(t, m); !o.Arrays[0].Degraded() || len(m.Unwell()) != 1 {
		t.Fatalf("%+v %v", o.Arrays[0], m.Unwell())
	}
	if err := m.Unmount(ctx, io.Discard, "/dev/md127"); err != nil {
		t.Fatal(err)
	}
	if err := m.RemoveArray(ctx, io.Discard, "/dev/md127", "nope"); err == nil {
		t.Error("the name must be typed")
	}
	if err := m.RemoveArray(ctx, io.Discard, "/dev/md127", "vault"); err != nil || len(overview(t, m).Arrays) != 0 {
		t.Fatal(err)
	}
}

func TestArrayRefuses(t *testing.T) {
	h, m := setup(t)
	for name, change := range map[string]func(*disks.ArrayRequest){
		"wrong confirmation": func(r *disks.ArrayRequest) { r.Confirm = "sdc" },
		"too few disks":      func(r *disks.ArrayRequest) { r.Level = 5 },
		"mounted disk":       func(r *disks.ArrayRequest) { r.Disks[0] = ref(t, m, "/dev/sda"); r.Confirm = "sda sdd" },
		"system disk":        func(r *disks.ArrayRequest) { r.Disks[0] = ref(t, m, "/dev/nvme0n1"); r.Confirm = "nvme0n1 sdd" },
		"same disk twice":    func(r *disks.ArrayRequest) { r.Disks[1] = r.Disks[0]; r.Confirm = "sdc sdc" },
		"swapped disk":       func(r *disks.ArrayRequest) { r.Disks[0].Serial = "other" },
		"striping":           func(r *disks.ArrayRequest) { r.Level = 0 },
		"bad name":           func(r *disks.ArrayRequest) { r.Name = "a b" },
		"used folder":        func(r *disks.ArrayRequest) { r.MountAt = "/mnt/disk1" },
	} {
		r := mirror(t, m)
		change(&r)
		if err := m.CreateArray(context.Background(), io.Discard, r); err == nil {
			t.Error(name, "was allowed")
		}
	}
	if len(h.Commands) != 0 {
		t.Error("commands ran:", h.Commands)
	}
}

func TestPlanTouchesNothingWhenAStepIsWrong(t *testing.T) {
	h, m := setup(t)
	f := func(p, at string) disks.FormatRequest {
		return disks.FormatRequest{DiskRef: ref(t, m, p), FSType: "ext4", Confirm: filepath.Base(p), MountAt: at}
	}
	p := &disks.PoolRequest{Mountpoint: "/mnt/all", Policy: "mfs", MinFree: "10G", Branches: []disks.Branch{{Path: "/mnt/new"}, {Path: "/mnt/disk1"}}}
	if err := m.CheckPlan(context.Background(), []disks.FormatRequest{f("/dev/sdd", "/mnt/new")}, nil, p); err != nil {
		t.Fatal(err)
	}
	if m.CheckPlan(context.Background(), []disks.FormatRequest{f("/dev/sdd", "/mnt/new"), f("/dev/sdc", "/mnt/new")}, nil, nil) == nil {
		t.Error("two disks in one folder")
	}
	p.Branches[1].Path = "/mnt/nothere"
	if m.CheckPlan(context.Background(), []disks.FormatRequest{f("/dev/sdd", "/mnt/new")}, nil, p) == nil {
		t.Error("missing folder in the pool")
	}
	if len(h.Commands) != 0 {
		t.Error("commands ran:", h.Commands)
	}
}

func TestPoolCheckFindsClashes(t *testing.T) {
	h, m := setup(t)
	put := func(p string) {
		p = filepath.Join(h.Root, p)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
	}
	put("mnt/disk1/Main/Films/a.mkv")
	put("mnt/disk1/Main/Films/b.mkv")
	put("mnt/disk2/Second/Films/a.mkv")
	r := disks.PoolRequest{Mountpoint: "/mnt/all", Policy: "mfs", MinFree: "10G", Branches: []disks.Branch{{Path: "/mnt/disk1/Main"}, {Path: "/mnt/disk2/Second"}}}
	c, err := m.CheckPool(context.Background(), r)
	if err != nil || c.Files != 3 || c.Same != 1 || c.Examples[0] != "Films/a.mkv" || len(c.Shared) != 0 {
		t.Fatalf("%+v %v", c, err)
	}
	r.Branches = append(r.Branches, disks.Branch{Path: "/mnt/disk1"})
	if _, err := m.CheckPool(context.Background(), r); err == nil {
		t.Error("a folder inside another branch was allowed")
	}
}

func TestHealthVerdicts(t *testing.T) {
	for raw, want := range map[string]string{
		`{"smart_status":{"passed":true}}`:  "ok",
		`{"smart_status":{"passed":false}}`: "fail",
		`{"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":197,"raw":{"value":8}}]}}`: "warn",
		`{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"percentage_used":95}}`:      "warn",
		`{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":4}}`:      "fail",
		`{"smart_status":{"passed":true},"nvme_smart_health_information_log":{"critical_warning":2}}`:      "ok",
		`{"smartctl":{"messages":[{"string":"no SMART"}]}}`:                                                "unknown",
	} {
		if h, err := disks.ParseHealth([]byte(raw)); err != nil || h.Verdict != want {
			t.Errorf("%s: %+v %v", raw, h, err)
		}
	}
}
