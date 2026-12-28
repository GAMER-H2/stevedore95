package disks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Array is a Linux software RAID array.
type Array struct {
	Name   string   `json:"name"`
	Level  string   `json:"level"` // raid1, raid5, ...
	Device Device   `json:"device"`
	State  string   `json:"state"` // as mdadm words it, e.g. "clean, degraded"
	Slots  int      `json:"slots"`
	Active int      `json:"active"`
	Disks  []Member `json:"disks"`
	// Busy is what the array is doing, such as rebuilding, and how far along it is.
	Busy    string `json:"busy,omitempty"`
	Percent int    `json:"percent"`
}

type Member struct {
	Path  string `json:"path"`
	State string `json:"state"`
}

func (a *Array) Degraded() bool { return a.Slots > 0 && a.Active < a.Slots }

var (
	fieldRe  = regexp.MustCompile(`^\s*([A-Z][A-Za-z ]*?) : (.*?)\s*$`)
	memberRe = regexp.MustCompile(`^\s*(?:\d+|-)\s+\d+\s+\d+\s+(?:\d+|-)\s+(.*?)\s*(/dev/\S+)?$`)
	arrayRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,20}$`)
)

func (m *Manager) inspect(ctx context.Context, a *Array) {
	a.Disks = []Member{}
	raw, err := m.Run.Output(ctx, "mdadm", "--detail", a.Device.Path)
	if err != nil {
		a.State = "unknown"
		return
	}
	table := false
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, "RaidDevice") {
			table = true
			continue
		}
		if table {
			if f := memberRe.FindStringSubmatch(line); f != nil && f[1] != "removed" {
				a.Disks = append(a.Disks, Member{Path: f[2], State: f[1]})
			}
			continue
		}
		f := fieldRe.FindStringSubmatch(line)
		if f == nil {
			continue
		}
		switch f[1] {
		case "Raid Level":
			a.Level = f[2]
		case "Raid Devices":
			a.Slots, _ = strconv.Atoi(f[2])
		case "Active Devices":
			a.Active, _ = strconv.Atoi(f[2])
		case "State":
			a.State = f[2]
		case "Name":
			name, _, _ := strings.Cut(f[2], " ")
			if _, short, ok := strings.Cut(name, ":"); ok {
				name = short
			}
			a.Name = name
		case "Rebuild Status", "Resync Status", "Check Status", "Reshape Status":
			a.Busy = map[string]string{"Rebuild Status": "Rebuilding", "Resync Status": "Preparing", "Check Status": "Checking", "Reshape Status": "Resizing"}[f[1]]
			a.Percent, _ = strconv.Atoi(strings.TrimSuffix(strings.Fields(f[2])[0], "%"))
		}
	}
}

type ArrayRequest struct {
	Name    string    `json:"name"`
	Level   int       `json:"level"`
	Disks   []DiskRef `json:"disks"`
	FSType  string    `json:"fstype"`
	MountAt string    `json:"mountAt"`
	Confirm string    `json:"confirm"` // the disk names, typed by the user
}

const mib = 1 << 20

// minimum is how many disks each RAID level offered here needs.
var minimum = map[int]int{1: 2, 5: 3, 6: 4, 10: 4}

// raidPart is the size in MiB of the partition used on each disk. A little is
// left free, because a replacement of the "same" size is often slightly smaller.
func raidPart(smallest uint64) uint64 { return smallest/mib - 100 }

func (m *Manager) checkArray(o Overview, r ArrayRequest) ([]*Device, error) {
	need, ok := minimum[r.Level]
	switch {
	case !ok:
		return nil, errors.New("choose RAID 1, 5, 6 or 10")
	case len(r.Disks) < need:
		return nil, fmt.Errorf("RAID %d needs at least %d disks", r.Level, need)
	case r.Level == 10 && len(r.Disks)%2 != 0:
		return nil, errors.New("RAID 10 needs an even number of disks")
	case !arrayRe.MatchString(r.Name):
		return nil, errors.New("the name can have up to 21 letters, numbers, - and _, and starts with a letter")
	case slices.ContainsFunc(o.Arrays, func(a Array) bool { return a.Name == r.Name }):
		return nil, fmt.Errorf("there already is an array called %s", r.Name)
	}
	if err := checkFS(r.FSType, ""); err != nil {
		return nil, err
	}
	var out []*Device
	var names []string
	for _, ref := range r.Disks {
		d, err := erasable(o, ref)
		if err != nil {
			return nil, err
		}
		if d.Type != "disk" {
			return nil, fmt.Errorf("%s isn't a whole disk", d.Name)
		}
		if slices.Contains(names, d.Name) {
			return nil, fmt.Errorf("%s is listed twice", d.Name)
		}
		if d.Size < 512*mib {
			return nil, fmt.Errorf("%s is too small", d.Name)
		}
		out, names = append(out, d), append(names, d.Name)
	}
	if want := strings.Join(names, " "); strings.Join(strings.Fields(r.Confirm), " ") != want {
		return nil, fmt.Errorf("type %s to confirm", want)
	}
	return out, nil
}

// CreateArray erases whole disks and joins them into one RAID volume.
func (m *Manager) CreateArray(ctx context.Context, w io.Writer, r ArrayRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, mounts, tab, err := m.state(ctx)
	if err != nil {
		return err
	}
	devs, err := m.checkArray(o, r)
	if err != nil {
		return err
	}
	if err := m.newMountpoint(r.MountAt, mounts, tab); err != nil {
		return err
	}
	module := map[int]string{1: "raid1", 10: "raid10"}[r.Level]
	if _, err := m.Run.Output(ctx, "modprobe", cmp.Or(module, "raid456")); err != nil {
		return errors.New("the kernel of this server has no RAID: cloud images leave it out. Install the full kernel (kernel-default on openSUSE, kernel-modules on Fedora) and restart the server")
	}
	smallest := devs[0].Size
	for _, d := range devs {
		smallest = min(smallest, d.Size)
	}
	parts := []string{}
	for _, d := range devs {
		if err := m.wipe(ctx, w, d); err != nil {
			return err
		}
		p, err := m.partition(ctx, w, d, fmt.Sprintf(",%dMiB,R", raidPart(smallest)))
		if err != nil {
			return err
		}
		// An old array can reappear when the new partition starts where the old one did.
		m.Run.Stream(ctx, w, "", "wipefs", "--all", p)
		parts = append(parts, p)
	}
	args := []string{"--create", "/dev/md/" + r.Name, "--run", "--level=" + strconv.Itoa(r.Level),
		"--raid-devices=" + strconv.Itoa(len(parts)), "--metadata=1.2", "--bitmap=internal"}
	if err := m.Run.Stream(ctx, w, "", "mdadm", append(args, parts...)...); err != nil {
		return err
	}
	m.Run.Stream(ctx, w, "", "udevadm", "settle")
	if o, err = m.Overview(ctx); err != nil {
		return err
	}
	i := slices.IndexFunc(o.Arrays, func(a Array) bool {
		return slices.ContainsFunc(a.Disks, func(d Member) bool { return d.Path == parts[0] })
	})
	if i < 0 {
		return errors.New("the new array didn't appear")
	}
	dev := o.Arrays[i].Device.Path
	if err := m.mkfs(ctx, w, r.FSType, "", dev); err != nil {
		return err
	}
	if err := m.mountDevice(ctx, w, dev, r.MountAt); err != nil {
		return err
	}
	fmt.Fprintln(w, "The array can be used now. It keeps preparing its disks in the background, which can take hours on large ones.")
	return nil
}

func (o *Overview) array(path string) (*Array, error) {
	for i := range o.Arrays {
		if o.Arrays[i].Device.Path == path {
			return &o.Arrays[i], nil
		}
	}
	return nil, fmt.Errorf("there is no RAID array %s", path)
}

type MemberRequest struct {
	Array   string  `json:"array"`
	Old     string  `json:"old"` // a working member to take out, or "" to fill a gap
	New     DiskRef `json:"new"`
	Confirm string  `json:"confirm"` // name of the new disk
}

// ReplaceMember erases a disk and lets it take a place in the array.
func (m *Manager) ReplaceMember(ctx context.Context, w io.Writer, r MemberRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, err := m.Overview(ctx)
	if err != nil {
		return err
	}
	a, err := o.array(r.Array)
	if err != nil {
		return err
	}
	d, err := erasable(o, r.New)
	switch {
	case err != nil:
		return err
	case d.Type != "disk":
		return fmt.Errorf("%s isn't a whole disk", d.Name)
	case r.Confirm != d.Name:
		return fmt.Errorf("type %s to confirm", d.Name)
	case r.Old != "" && !slices.ContainsFunc(a.Disks, func(x Member) bool { return x.Path == r.Old }):
		return fmt.Errorf("%s isn't in this array", r.Old)
	}
	var size uint64 // of the members
	for _, x := range a.Disks {
		if p := o.find(x.Path); p != nil && (size == 0 || p.Size < size) {
			size = p.Size
		}
	}
	if size == 0 {
		return errors.New("can't tell how big the array's disks are")
	}
	if d.Size < size+2*mib {
		return fmt.Errorf("%s is too small: the array needs %d GB from each disk", d.Name, size/1e9)
	}
	if err := m.wipe(ctx, w, d); err != nil {
		return err
	}
	p, err := m.partition(ctx, w, d, fmt.Sprintf(",%dMiB,R", (size+mib-1)/mib))
	if err != nil {
		return err
	}
	m.Run.Stream(ctx, w, "", "wipefs", "--all", p)
	// Slots of disks that failed or were pulled out are freed first.
	m.Run.Output(ctx, "mdadm", "--manage", r.Array, "--remove", "failed")
	m.Run.Output(ctx, "mdadm", "--manage", r.Array, "--remove", "detached")
	if err := m.Run.Stream(ctx, w, "", "mdadm", "--manage", r.Array, "--add", p); err != nil {
		return err
	}
	if r.Old != "" && !a.Degraded() {
		return m.Run.Stream(ctx, w, "", "mdadm", "--manage", r.Array, "--replace", r.Old, "--with", p)
	}
	return nil
}

// DropMember takes a failed or spare disk out of the array and frees it for
// something else.
func (m *Manager) DropMember(ctx context.Context, w io.Writer, array, member string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, err := m.Overview(ctx)
	if err != nil {
		return err
	}
	a, err := o.array(array)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(a.Disks, func(x Member) bool { return x.Path == member })
	if i < 0 || !strings.HasPrefix(a.Disks[i].State, "faulty") && !strings.HasPrefix(a.Disks[i].State, "spare") || a.Busy != "" {
		return errors.New("only a failed or spare disk can be taken out, while the array isn't busy")
	}
	if err := m.Run.Stream(ctx, w, "", "mdadm", "--manage", array, "--remove", member); err != nil {
		return err
	}
	return m.Run.Stream(ctx, w, "", "mdadm", "--zero-superblock", member)
}

// Forget removes the marks of an array that isn't running any more, such as
// one from another computer, so that the disk can be used again.
func (m *Manager) Forget(ctx context.Context, w io.Writer, device, confirm string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, err := m.Overview(ctx)
	if err != nil {
		return err
	}
	d := o.find(device)
	switch {
	case d == nil || !d.Leftover:
		return fmt.Errorf("%s has nothing left over from a RAID array", device)
	case confirm != d.Name:
		return fmt.Errorf("type %s to confirm", d.Name)
	}
	return m.Run.Stream(ctx, w, "", "mdadm", "--zero-superblock", device)
}

// CheckArray compares all copies in the background and repairs unreadable places.
func (m *Manager) CheckArray(ctx context.Context, path string) error {
	o, err := m.Overview(ctx)
	if err != nil {
		return err
	}
	a, err := o.array(path)
	if err != nil {
		return err
	}
	if a.Busy != "" {
		return errors.New("the array is already busy")
	}
	_, err = m.Run.Output(ctx, "mdadm", "--action=check", path)
	return err
}

// RemoveArray takes an unmounted array apart. Its files are lost.
func (m *Manager) RemoveArray(ctx context.Context, w io.Writer, path, confirm string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, err := m.Overview(ctx)
	if err != nil {
		return err
	}
	a, err := o.array(path)
	if err != nil {
		return err
	}
	in := func(d Device) bool { return len(d.Mounts) > 0 || d.AtBoot }
	switch {
	case in(a.Device) || slices.ContainsFunc(a.Device.Children, in):
		return errors.New("unmount the array first")
	case len(a.Device.Children) > 0:
		return errors.New("this array holds partitions or volumes that weren't made here; take it apart in a terminal")
	case confirm != a.Name:
		return fmt.Errorf("type %s to confirm", a.Name)
	}
	if err := m.Run.Stream(ctx, w, "", "mdadm", "--stop", path); err != nil {
		return err
	}
	for _, d := range a.Disks {
		if d.Path != "" {
			err = errors.Join(err, m.Run.Stream(ctx, w, "", "mdadm", "--zero-superblock", d.Path))
		}
	}
	return err
}

var slotsRe = regexp.MustCompile(`\[(\d+)/(\d+)\]`)

// Unwell lists the arrays with a disk missing, by kernel name, and what is
// wrong. It reads the kernel's summary only, so no disk is woken up.
func (m *Manager) Unwell() map[string]string {
	out := map[string]string{}
	raw, _ := os.ReadFile(m.Paths.MDStat)
	blocks := strings.Split("\n"+string(raw), "\nmd")
	for _, b := range blocks[1:] {
		head, rest, _ := strings.Cut("md"+b, "\n")
		name, state, _ := strings.Cut(head, " : ")
		if strings.HasPrefix(state, "inactive") {
			out[name] = "It couldn't be started, because too many disks are missing."
			continue
		}
		if f := slotsRe.FindStringSubmatch(rest); f != nil && f[1] != f[2] {
			out[name] = fmt.Sprintf("Only %s of its %s disks are working.", f[2], f[1])
			if strings.Contains(rest, "recovery =") {
				out[name] += " It is rebuilding."
			}
		}
	}
	return out
}

// Zpool is a ZFS pool. They are shown, but not managed.
type Zpool struct {
	Name   string `json:"name"`
	Size   uint64 `json:"size"`
	Used   uint64 `json:"used"`
	Free   uint64 `json:"free"`
	Health string `json:"health"`
}

func (m *Manager) zpools(ctx context.Context) []Zpool {
	out := []Zpool{}
	if !m.Has("zpool") {
		return out
	}
	raw, _ := m.Run.Output(ctx, "zpool", "list", "-Hp", "-o", "name,size,alloc,free,health")
	for _, l := range strings.Split(string(raw), "\n") {
		if f := strings.Fields(l); len(f) == 5 {
			n := func(s string) uint64 { v, _ := strconv.ParseUint(s, 10, 64); return v }
			out = append(out, Zpool{f[0], n(f[1]), n(f[2]), n(f[3]), f[4]})
		}
	}
	return out
}

// --- mounts used by backups and protection

func (m *Manager) needed(mountpoint string) string {
	if m.Needed == nil {
		return ""
	}
	return m.Needed(mountpoint)
}

// MountOf returns the mount a path is on.
func (m *Manager) MountOf(path string) (Mount, error) {
	mounts, err := ReadMounts(m.Paths.MountInfo)
	if err != nil {
		return Mount{}, err
	}
	path = strings.TrimPrefix(filepath.Clean(path), m.Paths.Prefix)
	best := Mount{}
	for _, mt := range mounts { // a later mount on the same folder hides the earlier one
		if Under(path, mt.Target) && len(mt.Target) >= len(best.Target) {
			best = mt
		}
	}
	return best, nil
}

// Mounts lists the places a path depends on: its own mount and, for a pool,
// those of the disks in the pool. The system disk is left out.
func (m *Manager) Mounts(path string) ([]string, error) {
	mt, err := m.MountOf(path)
	if err != nil || mt.Target == "/" || mt.Target == "" {
		return []string{}, err
	}
	out := []string{mt.Target}
	if isMergerfs(mt.FSType) {
		tab, err := m.readFstab()
		if err != nil {
			return nil, err
		}
		mounts, err := ReadMounts(m.Paths.MountInfo)
		if err != nil {
			return nil, err
		}
		for _, p := range m.pools(mounts, tab) {
			if p.Mountpoint != mt.Target {
				continue
			}
			for _, b := range p.Branches {
				if bm, err := m.MountOf(b.Path); err == nil && bm.Target != "/" && !slices.Contains(out, bm.Target) {
					out = append(out, bm.Target)
				}
			}
		}
	}
	return out, nil
}

// Missing returns the first place that has nothing mounted on it, or "".
func (m *Manager) Missing(places []string) (string, error) {
	mounts, err := ReadMounts(m.Paths.MountInfo)
	if err != nil {
		return "", err
	}
	for _, p := range places {
		if !slices.ContainsFunc(mounts, func(mt Mount) bool { return mt.Target == p }) {
			return p, nil
		}
	}
	return "", nil
}

// Connected reports whether the disk that fstab puts at a folder is there.
func (m *Manager) Connected(ctx context.Context, mountpoint string) bool {
	o, err := m.Glance(ctx)
	if err != nil {
		return false
	}
	tab, err := m.readFstab()
	if err != nil {
		return false
	}
	e := tab.find(mountpoint)
	return e != nil && slices.ContainsFunc(o.Volumes(), func(d Device) bool {
		return d.UUID != "" && e.Source == "UUID="+d.UUID || e.Source == d.Path || d.Label != "" && e.Source == "LABEL="+d.Label
	})
}

// Attach mounts a disk that is in fstab and was plugged in after startup. It
// does nothing if the disk isn't there.
func (m *Manager) Attach(ctx context.Context, w io.Writer, mountpoint string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if gone, err := m.Missing([]string{mountpoint}); err != nil || gone == "" || !m.Connected(ctx, mountpoint) {
		return err
	}
	return m.startMount(ctx, w, mountpoint)
}

// Detach unmounts a disk so that it can be unplugged. It stays in fstab.
func (m *Manager) Detach(ctx context.Context, w io.Writer, mountpoint string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.Run.Stream(ctx, w, "", "umount", mountpoint)
}

// Absent lists what fstab should have mounted but isn't there.
func (m *Manager) Absent() ([]string, error) {
	mounts, err := ReadMounts(m.Paths.MountInfo)
	if err != nil {
		return nil, err
	}
	tab, err := m.readFstab()
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, e := range tab.entries() {
		opts := strings.Split(e.Options, ",")
		if !strings.HasPrefix(e.Target, "/") || slices.Contains(opts, "noauto") || e.FSType == "swap" ||
			slices.ContainsFunc(mounts, func(mt Mount) bool { return mt.Target == e.Target }) {
			continue
		}
		out = append(out, e.Target)
	}
	return out, nil
}

// CheckPlan looks at several steps together before any of them is carried out.
func (m *Manager) CheckPlan(ctx context.Context, formats []FormatRequest, array *ArrayRequest, pool *PoolRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, mounts, tab, err := m.state(ctx)
	if err != nil {
		return err
	}
	places := []string{}
	place := func(path string) error {
		if slices.ContainsFunc(places, func(p string) bool { return Under(p, path) || Under(path, p) }) {
			return fmt.Errorf("%s is used twice", path)
		}
		places = append(places, path)
		return m.newMountpoint(path, mounts, tab)
	}
	used := map[string]bool{}
	for _, f := range formats {
		d, err := checkFormat(o, f)
		if err != nil {
			return err
		}
		if used[d.Path] {
			return fmt.Errorf("%s is listed twice", d.Name)
		}
		used[d.Path] = true
		if err := place(f.MountAt); err != nil {
			return err
		}
	}
	if array != nil {
		devs, err := m.checkArray(o, *array)
		if err != nil {
			return err
		}
		for _, d := range devs {
			if used[d.Path] {
				return fmt.Errorf("%s is listed twice", d.Name)
			}
		}
		if err := place(array.MountAt); err != nil {
			return err
		}
	}
	if pool == nil {
		return nil
	}
	// Folders that the plan itself makes don't exist yet.
	old := *pool
	old.Branches = slices.DeleteFunc(slices.Clone(pool.Branches), func(b Branch) bool { return slices.Contains(places, b.Path) })
	if len(old.Branches) > 0 {
		if err := m.checkPool(&old); err != nil {
			return err
		}
	} else if !slices.Contains(policies, pool.Policy) || !minFreeRe.MatchString(pool.MinFree) {
		return errors.New("choose where new files go")
	}
	return place(pool.Mountpoint)
}
