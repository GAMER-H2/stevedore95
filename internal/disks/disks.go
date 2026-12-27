package disks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/GAMER-H2/stevedore95/internal/run"
)

type Manager struct {
	Run   run.Runner
	Paths Paths
	// Kernel is the running kernel release, e.g. "6.8.0-45-generic".
	Kernel string
	Has    func(program string) bool
	Usage  func(path string) (total, used, free uint64)
	// Needed says why the disk mounted at a folder must stay, or returns "".
	Needed func(mountpoint string) string

	mu sync.Mutex // one change to disks or fstab at a time
}

// Device is a disk, or a partition or volume on it.
type Device struct {
	Path     string   `json:"path"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Size     uint64   `json:"size"`
	FSType   string   `json:"fstype,omitempty"`
	Label    string   `json:"label,omitempty"`
	UUID     string   `json:"uuid,omitempty"`
	Model    string   `json:"model,omitempty"`
	Serial   string   `json:"serial,omitempty"`
	Bus      string   `json:"bus,omitempty"`
	SSD      bool     `json:"ssd"`
	ReadOnly bool     `json:"readOnly"`
	Mounts   []string `json:"mounts"`
	Total    uint64   `json:"total"`
	Used     uint64   `json:"used"`
	Free     uint64   `json:"free"`
	AtBoot   bool     `json:"atBoot"`
	Pool     string   `json:"pool,omitempty"`   // mount point of the pool using it
	Array    string   `json:"array,omitempty"`  // the RAID array it belongs to
	Locked   string   `json:"locked,omitempty"` // why it can't be formatted
	Leftover bool     `json:"leftover"`         // has the marks of a RAID array that isn't running
	Children []Device `json:"children"`

	majMin string
}

type lsblkDevice struct {
	Path, Name, Type, FSType, Label, UUID, Model, Serial, Tran string
	MajMin                                                     string `json:"maj:min"`
	Size                                                       json.Number
	Rota, RO                                                   any
	Children                                                   []lsblkDevice
}

func truthy(v any) bool { return v == true || v == "1" || v == float64(1) }

// Overview is everything the disk screens show.
type Overview struct {
	Disks       []Device `json:"disks"`
	Pools       []Pool   `json:"pools"`
	Arrays      []Array  `json:"arrays"`
	ZFS         []Zpool  `json:"zfs"`
	HasMergerfs bool     `json:"hasMergerfs"`
	HasMdadm    bool     `json:"hasMdadm"`
	HasSmart    bool     `json:"hasSmart"`
	Missing     []string `json:"missing"` // where fstab wants a disk that isn't there
	Warning     string   `json:"warning,omitempty"`
}

func (m *Manager) Overview(ctx context.Context) (Overview, error) {
	o, err := m.Glance(ctx)
	for i := range o.Arrays {
		m.inspect(ctx, &o.Arrays[i])
	}
	o.Missing = []string{}
	if gone, err := m.Absent(); err == nil {
		o.Missing = append(o.Missing, gone...)
	}
	return o, err
}

// Glance is an overview without the details of RAID arrays. Unlike Overview it
// never wakes a sleeping disk, so it is safe to call all day.
func (m *Manager) Glance(ctx context.Context) (Overview, error) {
	o := Overview{Disks: []Device{}, Pools: []Pool{}, Arrays: []Array{}, ZFS: m.zpools(ctx),
		HasMergerfs: m.Has("mergerfs"), HasSmart: m.Has("smartctl"), HasMdadm: m.Has("mdadm")}
	mounts, err := ReadMounts(m.Paths.MountInfo)
	if err != nil {
		return o, fmt.Errorf("can't read the mount table: %w", err)
	}
	tab, err := m.readFstab()
	if err != nil {
		o.Warning = "Can't read fstab: " + err.Error()
		tab = parseFstab("")
	}
	o.Pools = m.pools(mounts, tab)
	raw, err := m.Run.Output(ctx, "lsblk", "--json", "--bytes", "--output",
		"PATH,NAME,TYPE,SIZE,FSTYPE,LABEL,UUID,MODEL,SERIAL,TRAN,ROTA,RO,MAJ:MIN")
	if err != nil {
		return o, err
	}
	var parsed struct{ Blockdevices []lsblkDevice }
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return o, fmt.Errorf("lsblk: %w", err)
	}
	swaps, _ := os.ReadFile(m.Paths.Swaps)
	for _, d := range parsed.Blockdevices {
		if d.Type != "disk" || strings.HasPrefix(d.Name, "zram") || strings.HasPrefix(d.Name, "nbd") || strings.HasPrefix(d.Name, "fd") {
			continue
		}
		dev := m.convert(d, mounts, tab, &o, string(swaps))
		if dev.Size > 0 { // empty card readers report size 0
			o.Disks = append(o.Disks, dev)
		}
	}
	lockSharedBtrfs(o.Disks)
	return o, nil
}

// find looks on the disks and in the RAID arrays.
func (o *Overview) find(path string) *Device {
	if d := find(o.Disks, path); d != nil {
		return d
	}
	for i := range o.Arrays {
		if o.Arrays[i].Device.Path == path {
			return &o.Arrays[i].Device
		}
		if d := find(o.Arrays[i].Device.Children, path); d != nil {
			return d
		}
	}
	return nil
}

// Volumes lists everything that can hold a filesystem.
func (o *Overview) Volumes() []Device {
	var out []Device
	var walk func([]Device)
	walk = func(ds []Device) {
		for _, d := range ds {
			out = append(out, d)
			walk(d.Children)
		}
	}
	walk(o.Disks)
	for _, a := range o.Arrays {
		walk([]Device{a.Device})
	}
	return out
}

// lockSharedBtrfs protects multi-disk btrfs volumes. The mount table names only
// one member, but every member carries the same UUID.
func lockSharedBtrfs(disks []Device) {
	count := map[string]int{}
	var walk func([]Device, func(*Device))
	walk = func(ds []Device, fn func(*Device)) {
		for i := range ds {
			walk(ds[i].Children, fn)
			fn(&ds[i])
		}
	}
	walk(disks, func(d *Device) {
		if d.FSType == "btrfs" {
			count[d.UUID]++
		}
	})
	walk(disks, func(d *Device) {
		if d.FSType == "btrfs" && count[d.UUID] > 1 && d.Locked == "" {
			d.Locked = "part of a multi-disk btrfs volume"
		}
		for _, c := range d.Children {
			if c.Locked != "" && d.Locked == "" {
				d.Locked = c.Name + ": " + c.Locked
			}
		}
	})
}

func (m *Manager) convert(d lsblkDevice, mounts []Mount, tab *fstab, o *Overview, swaps string) Device {
	size, _ := d.Size.Int64()
	out := Device{Path: d.Path, Name: d.Name, Type: d.Type, Size: uint64(size), FSType: d.FSType, Label: d.Label,
		UUID: d.UUID, Model: strings.TrimSpace(d.Model), Serial: d.Serial, Bus: d.Tran, SSD: !truthy(d.Rota),
		ReadOnly: truthy(d.RO), Mounts: []string{}, Children: []Device{}, majMin: d.MajMin}
	for _, mt := range mounts {
		if (mt.Source == d.Path || mt.Dev == d.MajMin) && !slices.Contains(out.Mounts, mt.Target) {
			out.Mounts = append(out.Mounts, mt.Target)
		}
	}
	if len(out.Mounts) > 0 {
		out.Total, out.Used, out.Free = m.Usage(out.Mounts[0])
	}
	for _, e := range tab.entries() {
		if d.UUID != "" && e.Source == "UUID="+d.UUID || e.Source == d.Path ||
			d.Label != "" && e.Source == "LABEL="+d.Label {
			out.AtBoot = true
		}
	}
	for _, p := range o.Pools {
		for _, b := range p.Branches {
			for _, mp := range out.Mounts {
				if mp != "/" && Under(b.Path, mp) {
					out.Pool = p.Mountpoint
				}
			}
		}
	}
	for _, c := range d.Children {
		child := m.convert(c, mounts, tab, o, swaps)
		if strings.HasPrefix(c.Type, "raid") || c.Type == "md" { // listed once, not under each of its disks
			out.Array = c.Path
			if !slices.ContainsFunc(o.Arrays, func(a Array) bool { return a.Device.Path == c.Path }) {
				o.Arrays = append(o.Arrays, Array{Name: c.Name, Level: c.Type, Device: child})
			}
			if child.Locked == "system disk" {
				out.Locked = child.Locked
			}
			continue
		}
		if child.Array != "" {
			out.Array = child.Array
		}
		out.Children = append(out.Children, child)
	}
	if out.Locked != "" {
		return out
	}
	out.Locked = locked(out, swaps)
	if d.FSType == "linux_raid_member" && out.Array == "" {
		out.Leftover, out.Locked = true, "has data from a RAID array that isn't running"
	}
	return out
}

// locked explains why formatting must be refused, or returns "". It errs on
// the side of refusing: anything in use, or owned by another storage system.
func locked(d Device, swaps string) string {
	for _, line := range strings.Split(swaps, "\n") {
		if f := strings.Fields(line); len(f) > 0 && f[0] == d.Path {
			return "in use as swap"
		}
	}
	switch {
	case d.ReadOnly:
		return "read-only"
	case slices.ContainsFunc(d.Mounts, func(mp string) bool {
		return mp == "/" || mp == "/usr" || mp == "/var" || mp == "/home" || Under(mp, "/boot")
	}):
		return "system disk"
	case len(d.Mounts) > 0:
		return "mounted at " + d.Mounts[0]
	case d.AtBoot:
		return "listed in fstab; remove its mount first"
	case d.FSType == "zfs_member" || d.FSType == "LVM2_member" || d.FSType == "linux_raid_member" || d.FSType == "crypto_LUKS" || d.FSType == "ceph_bluestore":
		return "part of a " + map[string]string{"zfs_member": "ZFS pool", "LVM2_member": "LVM volume group",
			"linux_raid_member": "RAID array", "crypto_LUKS": "LUKS encrypted volume", "ceph_bluestore": "Ceph cluster"}[d.FSType]
	case d.Type != "disk" && d.Type != "part":
		return "managed by another storage layer"
	}
	for _, c := range d.Children {
		if c.Locked != "" {
			return c.Name + ": " + c.Locked
		}
	}
	return ""
}

// Statfs is the normal Usage function.
func Statfs(path string) (total, used, free uint64) {
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) != nil {
		return
	}
	bs := uint64(s.Bsize)
	return uint64(s.Blocks) * bs, (uint64(s.Blocks) - uint64(s.Bfree)) * bs, uint64(s.Bavail) * bs
}

func find(devs []Device, path string) *Device {
	for i := range devs {
		if devs[i].Path == path {
			return &devs[i]
		}
		if d := find(devs[i].Children, path); d != nil {
			return d
		}
	}
	return nil
}

var mountpointRe = regexp.MustCompile(`^/(mnt|media|srv)(/[A-Za-z0-9_][A-Za-z0-9._-]*)+$`)

// newMountpoint checks that path is a safe, unused place to mount something.
func (m *Manager) newMountpoint(path string, mounts []Mount, tab *fstab) error {
	if !mountpointRe.MatchString(path) {
		return errors.New("choose a folder inside /mnt, /media or /srv, using letters, numbers, dots, - and _")
	}
	if real, err := filepath.EvalSymlinks(m.Paths.Prefix + path); err == nil && real != m.Paths.Prefix+path {
		return fmt.Errorf("%s is a link to %s", path, real)
	}
	for _, mt := range mounts {
		if mt.Target == path {
			return fmt.Errorf("something is already mounted at %s", path)
		}
	}
	if tab.find(path) != nil {
		return fmt.Errorf("fstab already has an entry for %s", path)
	}
	entries, err := os.ReadDir(m.Paths.Prefix + path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s already contains files; mounting there would hide them", path)
	}
	return nil
}

// makeMountpoint creates the folder and marks it immutable. While the disk is
// missing, writes then fail instead of quietly filling up the system disk.
func (m *Manager) makeMountpoint(ctx context.Context, w io.Writer, path string) error {
	if err := os.MkdirAll(m.Paths.Prefix+path, 0o755); err != nil {
		return err
	}
	if _, err := m.Run.Output(ctx, "chattr", "+i", m.Paths.Prefix+path); err != nil {
		fmt.Fprintf(w, "Note: couldn't protect the empty folder %s (%v)\n", path, err)
	}
	return nil
}

func (m *Manager) dropMountpoint(ctx context.Context, path string) {
	m.Run.Output(ctx, "chattr", "-i", m.Paths.Prefix+path)
	os.Remove(m.Paths.Prefix + path) // only succeeds when empty
}

// mountNew writes an fstab entry and mounts it, undoing everything on failure.
func (m *Manager) mountNew(ctx context.Context, w io.Writer, tab *fstab, e fstabEntry) error {
	if err := m.makeMountpoint(ctx, w, e.Target); err != nil {
		return err
	}
	tab.set(e)
	fmt.Fprintf(w, "Adding to %s:\n  %s\n", m.Paths.Fstab, e)
	undo, err := m.writeFstab(tab)
	if err != nil {
		m.dropMountpoint(ctx, e.Target)
		return err
	}
	m.reload(ctx, w)
	if err := m.startMount(ctx, w, e.Target); err != nil {
		fmt.Fprintln(w, "Mount failed. Putting fstab back as it was.")
		uerr := undo()
		m.reload(ctx, w)
		m.dropMountpoint(ctx, e.Target)
		return errors.Join(err, uerr)
	}
	return nil
}

// startMount mounts an fstab entry through its systemd unit. mergerfs is a
// background process; started with plain mount it would belong to our service,
// and systemd would kill it, and the pool, whenever Stevedore95 restarts.
func (m *Manager) startMount(ctx context.Context, w io.Writer, target string) error {
	err := m.Run.Stream(ctx, w, "", "systemctl", "start", target)
	if err != nil {
		m.Run.Stream(ctx, w, "", "systemctl", "status", "--no-pager", "--full", "--lines=15", target)
	}
	return err
}

func (m *Manager) reload(ctx context.Context, w io.Writer) {
	if err := m.Run.Stream(ctx, w, "", "systemctl", "daemon-reload"); err != nil {
		fmt.Fprintf(w, "Note: %v\n", err)
	}
}

func (m *Manager) state(ctx context.Context) (Overview, []Mount, *fstab, error) {
	o, err := m.Overview(ctx)
	if err != nil {
		return o, nil, nil, err
	}
	mounts, err := ReadMounts(m.Paths.MountInfo)
	if err != nil {
		return o, nil, nil, err
	}
	tab, err := m.readFstab()
	return o, mounts, tab, err
}

// MountDevice mounts a filesystem now and at every boot.
func (m *Manager) MountDevice(ctx context.Context, w io.Writer, device, target string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mountDevice(ctx, w, device, target)
}

func (m *Manager) mountDevice(ctx context.Context, w io.Writer, device, target string) error {
	o, mounts, tab, err := m.state(ctx)
	if err != nil {
		return err
	}
	d := o.find(device)
	switch {
	case d == nil:
		return fmt.Errorf("%s isn't connected", device)
	case len(d.Mounts) > 0:
		return fmt.Errorf("%s is already mounted at %s", device, d.Mounts[0])
	case d.AtBoot:
		return fmt.Errorf("%s already has an fstab entry", device)
	case d.UUID == "":
		return fmt.Errorf("%s has no filesystem; format it first", device)
	}
	if err := m.newMountpoint(target, mounts, tab); err != nil {
		return err
	}
	e := fstabEntry{Source: "UUID=" + d.UUID, Target: target, FSType: d.FSType}
	// nofail: a dead disk must never stop the server from booting.
	wait := "15s"
	if strings.HasPrefix(d.Type, "raid") { // with a disk missing, mdadm waits 30 seconds before it starts the array
		wait = "90s"
	}
	base := "defaults,nofail,x-systemd.device-timeout=" + wait + "," + beforeDocker
	switch d.FSType {
	case "ext4", "ext3", "ext2":
		e.Options, e.Pass = base+",noatime", 2
	case "xfs", "btrfs":
		e.Options = base + ",noatime"
	case "vfat", "exfat":
		e.Options = base + ",umask=0002"
	case "ntfs":
		e.FSType, e.Options = "ntfs3", base
	default:
		return fmt.Errorf("mounting %s filesystems isn't supported", d.FSType)
	}
	return m.mountNew(ctx, w, tab, e)
}

func system(target string) bool {
	return !strings.HasPrefix(target, "/") || slices.Contains([]string{"/", "/usr", "/var", "/home"}, target) || Under(target, "/boot")
}

// ForgetMount removes the startup entry of a disk that is gone for good.
func (m *Manager) ForgetMount(ctx context.Context, w io.Writer, target string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, mounts, tab, err := m.state(ctx)
	if err != nil {
		return err
	}
	e := tab.find(target)
	switch {
	case e == nil:
		return fmt.Errorf("nothing is set up at %s", target)
	case system(target):
		return fmt.Errorf("%s belongs to the system", target)
	case slices.ContainsFunc(mounts, func(mt Mount) bool { return mt.Target == target }):
		return fmt.Errorf("the disk at %s is there; use Unmount instead", target)
	}
	for _, p := range o.Pools {
		if p.Mountpoint == target {
			return fmt.Errorf("%s is a merged drive; use Remove instead", target)
		}
		if slices.ContainsFunc(p.Branches, func(b Branch) bool { return Under(b.Path, target) }) {
			return fmt.Errorf("the merged drive %s still uses this disk; take it out there first", p.Mountpoint)
		}
	}
	if why := m.needed(target); why != "" {
		return errors.New(why)
	}
	tab.remove(target)
	if _, err := m.writeFstab(tab); err != nil {
		return err
	}
	m.reload(ctx, w)
	if mountpointRe.MatchString(target) {
		m.dropMountpoint(ctx, target)
	}
	fmt.Fprintln(w, "The missing disk at", target, "is forgotten.")
	return nil
}

// Unmount unmounts a data disk and removes its fstab entry. Files stay on the disk.
func (m *Manager) Unmount(ctx context.Context, w io.Writer, device string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, _, tab, err := m.state(ctx)
	if err != nil {
		return err
	}
	d := o.find(device)
	if d == nil {
		return fmt.Errorf("%s isn't connected", device)
	}
	if d.Locked == "system disk" {
		return errors.New("this disk runs the server and can't be unmounted")
	}
	if d.Pool != "" {
		return fmt.Errorf("this disk is part of the pool at %s; take it out of the pool first", d.Pool)
	}
	for _, mp := range d.Mounts {
		if why := m.needed(mp); why != "" {
			return errors.New(why)
		}
	}
	for _, mp := range d.Mounts {
		if err := m.Run.Stream(ctx, w, "", "umount", mp); err != nil {
			return fmt.Errorf("%w (an app or terminal may still be using %s)", err, mp)
		}
	}
	targets := slices.Clone(d.Mounts)
	for _, e := range tab.entries() {
		if e.Source == "UUID="+d.UUID && d.UUID != "" || e.Source == d.Path || e.Source == "LABEL="+d.Label && d.Label != "" {
			if system(e.Target) {
				return fmt.Errorf("the fstab entry for %s belongs to the system", e.Target)
			}
			targets = append(targets, e.Target)
		}
	}
	changed := false
	for _, t := range targets {
		if tab.find(t) != nil {
			tab.remove(t)
			changed = true
		}
	}
	if changed {
		if _, err := m.writeFstab(tab); err != nil {
			return err
		}
		m.reload(ctx, w)
	}
	for _, t := range targets {
		if mountpointRe.MatchString(t) {
			m.dropMountpoint(ctx, t)
		}
	}
	return nil
}

// DiskRef is a disk to erase. It repeats what the user saw, so a device that was swapped
// or renamed in the meantime can't be erased by mistake.
type DiskRef struct {
	Device string `json:"device"`
	Size   uint64 `json:"size"`
	Serial string `json:"serial"`
	UUID   string `json:"uuid"`
}

type FormatRequest struct {
	DiskRef
	FSType  string `json:"fstype"`
	Label   string `json:"label"`
	Confirm string `json:"confirm"` // the device name, typed by the user
	MountAt string `json:"mountAt"`
}

// beforeDocker makes Docker wait for the mount at boot. systemd doesn't order
// nofail mounts by itself, so apps could start with an empty folder.
const beforeDocker = "x-systemd.before=docker.service"

var labelRe = regexp.MustCompile(`^[A-Za-z0-9_-]{0,12}$`)

// erasable checks that a disk is still what the user saw, and that nothing uses it.
func erasable(o Overview, r DiskRef) (*Device, error) {
	d := o.find(r.Device)
	switch {
	case d == nil:
		return nil, fmt.Errorf("%s isn't connected", r.Device)
	case d.Size != r.Size || d.Serial != r.Serial || d.UUID != r.UUID:
		return nil, fmt.Errorf("%s has changed since you opened this window; check it again", r.Device)
	case d.Locked != "":
		return nil, fmt.Errorf("%s can't be erased: %s", d.Name, d.Locked)
	}
	return d, nil
}

func checkFormat(o Overview, r FormatRequest) (*Device, error) {
	d, err := erasable(o, r.DiskRef)
	switch {
	case err != nil:
		return nil, err
	case r.Confirm != d.Name:
		return nil, fmt.Errorf("type %s to confirm", d.Name)
	}
	return d, checkFS(r.FSType, r.Label)
}

func checkFS(fstype, label string) error {
	if fstype != "ext4" && fstype != "xfs" {
		return errors.New("choose ext4 or xfs")
	}
	if !labelRe.MatchString(label) {
		return errors.New("labels are up to 12 letters, numbers, - and _")
	}
	return nil
}

// wipe removes every trace of filesystems and partitions.
func (m *Manager) wipe(ctx context.Context, w io.Writer, d *Device) error {
	// Without --force, wipefs refuses if the kernel says the device is in use.
	for _, c := range d.Children {
		if err := m.Run.Stream(ctx, w, "", "wipefs", "--all", c.Path); err != nil {
			return err
		}
	}
	return m.Run.Stream(ctx, w, "", "wipefs", "--all", d.Path)
}

// partition gives an empty disk one partition and returns its path. line is
// what sfdisk expects: start, size and type.
func (m *Manager) partition(ctx context.Context, w io.Writer, d *Device, line string) (string, error) {
	if err := m.Run.Stream(ctx, w, "label: gpt\n"+line+"\n", "sfdisk", d.Path); err != nil {
		return "", err
	}
	m.Run.Stream(ctx, w, "", "udevadm", "settle")
	now, err := m.Overview(ctx)
	if err != nil {
		return "", err
	}
	nd := now.find(d.Path)
	if nd == nil || len(nd.Children) != 1 || nd.Children[0].Type != "part" {
		return "", fmt.Errorf("the new partition on %s didn't appear", d.Path)
	}
	return nd.Children[0].Path, nil
}

func (m *Manager) mkfs(ctx context.Context, w io.Writer, fstype, label, device string) error {
	args := []string{"mkfs.ext4", "-F", "-m", "1"}
	if fstype == "xfs" {
		args = []string{"mkfs.xfs", "-f"}
	}
	if label != "" {
		args = append(args, "-L", label)
	}
	err := m.Run.Stream(ctx, w, "", args[0], append(args[1:], device)...)
	m.Run.Stream(ctx, w, "", "udevadm", "settle")
	return err
}

// Format erases a disk or partition and creates one filesystem on it.
func (m *Manager) Format(ctx context.Context, w io.Writer, r FormatRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, mounts, tab, err := m.state(ctx)
	if err != nil {
		return err
	}
	d, err := checkFormat(o, r)
	if err != nil {
		return err
	}
	if r.MountAt != "" { // find out before erasing anything
		if err := m.newMountpoint(r.MountAt, mounts, tab); err != nil {
			return err
		}
	}
	if err := m.wipe(ctx, w, d); err != nil {
		return err
	}
	target := d.Path
	if d.Type == "disk" {
		if target, err = m.partition(ctx, w, d, ",,L"); err != nil {
			return err
		}
	}
	if err := m.mkfs(ctx, w, r.FSType, r.Label, target); err != nil || r.MountAt == "" {
		return err
	}
	return m.mountDevice(ctx, w, target, r.MountAt)
}
