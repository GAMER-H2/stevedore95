package disks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type Branch struct {
	Path    string `json:"path"`
	Mode    string `json:"mode"` // RW, RO or NC
	Total   uint64 `json:"total"`
	Free    uint64 `json:"free"`
	Mounted bool   `json:"mounted"` // false means it's just a folder on the system disk
}

type Pool struct {
	Name       string   `json:"name"`
	Mountpoint string   `json:"mountpoint"`
	Branches   []Branch `json:"branches"`
	Policy     string   `json:"policy"`
	MinFree    string   `json:"minFree"`
	Options    string   `json:"options"`
	Mounted    bool     `json:"mounted"`
	AtBoot     bool     `json:"atBoot"`
	Managed    bool     `json:"managed"`
	Total      uint64   `json:"total"`
	Used       uint64   `json:"used"`
	Free       uint64   `json:"free"`
}

type PoolRequest struct {
	Mountpoint string   `json:"mountpoint"`
	Branches   []Branch `json:"branches"`
	Policy     string   `json:"policy"`
	MinFree    string   `json:"minFree"`
}

// Policies offered in the UI; mergerfs has more.
var policies = []string{"mfs", "pfrd", "epmfs", "mspmfs", "lfs", "lus", "ff", "rand"}

var (
	branchRe  = regexp.MustCompile(`^(/[A-Za-z0-9_][A-Za-z0-9._-]*)+$`)
	minFreeRe = regexp.MustCompile(`^[0-9]{1,6}[KMGT]?$`)
)

func isMergerfs(t string) bool { return t == "fuse.mergerfs" || t == "mergerfs" }

func parseBranches(s string) []Branch {
	out := []Branch{}
	for _, part := range strings.Split(s, ":") {
		path, opts, _ := strings.Cut(part, "=")
		if path == "" {
			continue
		}
		mode, _, _ := strings.Cut(opts, ",")
		if mode == "" {
			mode = "RW"
		}
		found := []string{path}
		if strings.ContainsAny(path, "*?[") {
			found, _ = filepath.Glob(path)
		}
		for _, p := range found {
			out = append(out, Branch{Path: filepath.Clean(p), Mode: mode})
		}
	}
	return out
}

func formatBranches(bs []Branch) string {
	parts := make([]string, len(bs))
	for i, b := range bs {
		parts[i] = b.Path + "=" + b.Mode
	}
	return strings.Join(parts, ":")
}

func option(opts, key string) string {
	for _, o := range strings.Split(opts, ",") {
		if k, v, _ := strings.Cut(o, "="); k == key {
			return v
		}
	}
	return ""
}

// control reads a live setting through mergerfs' control file.
func control(mountpoint, key string) string {
	buf := make([]byte, 64<<10)
	n, err := unix.Getxattr(filepath.Join(mountpoint, ".mergerfs"), "user.mergerfs."+key, buf)
	if err != nil || n <= 0 {
		return ""
	}
	return string(buf[:n])
}

func setControl(mountpoint, key, value string) error {
	return unix.Setxattr(filepath.Join(mountpoint, ".mergerfs"), "user.mergerfs."+key, []byte(value), 0)
}

func (m *Manager) pools(mounts []Mount, tab *fstab) []Pool {
	out := []Pool{}
	add := func(target, source, opts string, mounted, atBoot, managed bool) {
		p := Pool{Mountpoint: target, Mounted: mounted, AtBoot: atBoot, Managed: managed, Options: opts,
			Policy: option(opts, "category.create"), MinFree: option(opts, "minfreespace")}
		p.Name = filepath.Base(target)
		if mounted {
			if live := control(target, "branches"); live != "" {
				source = live
			}
			if live := control(target, "category.create"); live != "" {
				p.Policy = live
			}
			p.Total, p.Used, p.Free = m.Usage(target)
		}
		p.Branches = parseBranches(source)
		for i := range p.Branches {
			b := &p.Branches[i]
			b.Mounted = slices.ContainsFunc(mounts, func(mt Mount) bool { return mt.Target != "/" && Under(b.Path, mt.Target) })
			b.Total, _, b.Free = m.Usage(b.Path)
		}
		out = append(out, p)
	}
	for _, e := range tab.entries() {
		if isMergerfs(e.FSType) {
			mounted := slices.ContainsFunc(mounts, func(mt Mount) bool { return mt.Target == e.Target && isMergerfs(mt.FSType) })
			add(e.Target, e.Source, e.Options, mounted, true, e.Managed)
		}
	}
	for _, mt := range mounts {
		if isMergerfs(mt.FSType) && !slices.ContainsFunc(out, func(p Pool) bool { return p.Mountpoint == mt.Target }) {
			add(mt.Target, mt.Source, "", true, false, false)
		}
	}
	return out
}

func (m *Manager) checkPool(r *PoolRequest) error {
	if len(r.Branches) == 0 {
		return errors.New("choose at least one disk")
	}
	if !slices.Contains(policies, r.Policy) {
		return fmt.Errorf("unknown policy %q", r.Policy)
	}
	if !minFreeRe.MatchString(r.MinFree) {
		return errors.New("minimum free space looks like 20G")
	}
	seen := map[string]bool{}
	for i := range r.Branches {
		b := &r.Branches[i]
		b.Path = filepath.Clean(b.Path)
		if b.Mode == "" {
			b.Mode = "RW"
		}
		if !slices.Contains([]string{"RW", "RO", "NC"}, b.Mode) {
			return fmt.Errorf("unknown mode %q", b.Mode)
		}
		if !branchRe.MatchString(b.Path) {
			return fmt.Errorf("%s: paths can only use letters, numbers, dots, - and _", b.Path)
		}
		if st, err := os.Stat(m.Paths.Prefix + b.Path); err != nil {
			return err
		} else if !st.IsDir() {
			return fmt.Errorf("%s isn't a folder", b.Path)
		}
		if Under(b.Path, r.Mountpoint) || Under(r.Mountpoint, b.Path) {
			return fmt.Errorf("%s and the pool can't be inside each other", b.Path)
		}
		for other := range seen {
			if other == b.Path {
				return fmt.Errorf("%s is listed twice", b.Path)
			}
			if Under(b.Path, other) || Under(other, b.Path) { // its files would show up twice
				return fmt.Errorf("%s and %s can't both be in the pool, because one is inside the other", b.Path, other)
			}
		}
		seen[b.Path] = true
	}
	return nil
}

// poolEntry builds the fstab line, following the mergerfs quick-start settings
// for the running kernel.
func (m *Manager) poolEntry(r PoolRequest) fstabEntry {
	var major, minor int
	fmt.Sscanf(m.Kernel, "%d.%d", &major, &minor)
	cache := "cache.files=auto-full,dropcacheonclose=true"
	if major > 6 || major == 6 && minor >= 6 { // can mmap without page caching
		cache = "cache.files=off,dropcacheonclose=false"
	}
	opts := []string{"allow_other", cache, "category.create=" + r.Policy, "minfreespace=" + r.MinFree,
		"fsname=" + filepath.Base(r.Mountpoint), "nofail", beforeDocker}
	for _, b := range r.Branches {
		// Ordering only: the pool still comes up if one disk is missing.
		opts = append(opts, "x-systemd.after="+b.Path)
	}
	return fstabEntry{Source: formatBranches(r.Branches), Target: r.Mountpoint, FSType: "fuse.mergerfs", Options: strings.Join(opts, ",")}
}

// Clashes is what stands in the way of a clean merge: the same path on more
// than one branch, where the pool can only show one of the files.
type Clashes struct {
	Files    int      `json:"files"`
	Same     int      `json:"same"` // files found on more than one branch
	Examples []string `json:"examples"`
	Shared   []string `json:"shared"`  // branches on the same disk as an earlier one
	Partial  bool     `json:"partial"` // there were too many files to look at them all
}

// CheckPool looks through the branches of a pool before it is made.
func (m *Manager) CheckPool(ctx context.Context, r PoolRequest) (Clashes, error) {
	out := Clashes{Examples: []string{}, Shared: []string{}}
	if err := m.checkPool(&r); err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	seen, disks := map[string]bool{}, map[string]bool{}
	for _, b := range r.Branches {
		mt, err := m.MountOf(b.Path)
		if err != nil {
			return out, err
		}
		if disks[mt.Target] {
			out.Shared = append(out.Shared, b.Path)
		}
		disks[mt.Target] = true
		root := m.Paths.Prefix + b.Path
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil || out.Files >= 1_000_000 {
				out.Partial = true
				return fs.SkipAll
			}
			if err != nil || d.IsDir() { // folders merge; unreadable ones can't be compared
				return nil
			}
			out.Files++
			rel := strings.TrimPrefix(path, root)
			if seen[rel] {
				if out.Same++; len(out.Examples) < 5 {
					out.Examples = append(out.Examples, strings.TrimPrefix(rel, "/"))
				}
			}
			seen[rel] = true
			return nil
		})
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func (m *Manager) CreatePool(ctx context.Context, w io.Writer, r PoolRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.checkPool(&r); err != nil {
		return err
	}
	mounts, err := ReadMounts(m.Paths.MountInfo)
	if err != nil {
		return err
	}
	tab, err := m.readFstab()
	if err != nil {
		return err
	}
	if err := m.newMountpoint(r.Mountpoint, mounts, tab); err != nil {
		return err
	}
	return m.mountNew(ctx, w, tab, m.poolEntry(r))
}

// UpdatePool changes disks or policy on a pool without unmounting it.
func (m *Manager) UpdatePool(ctx context.Context, w io.Writer, r PoolRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.checkPool(&r); err != nil {
		return err
	}
	mounts, err := ReadMounts(m.Paths.MountInfo)
	if err != nil {
		return err
	}
	tab, err := m.readFstab()
	if err != nil {
		return err
	}
	old := tab.find(r.Mountpoint)
	if old == nil || !isMergerfs(old.FSType) {
		return errors.New("this pool isn't in fstab, so it can't be changed here")
	}
	if !old.Managed {
		return errors.New("this pool was set up by hand; edit its fstab line yourself so your options aren't lost")
	}
	e := m.poolEntry(r)
	tab.set(e)
	fmt.Fprintf(w, "Updating %s:\n  %s\n", m.Paths.Fstab, e)
	undo, err := m.writeFstab(tab)
	if err != nil {
		return err
	}
	m.reload(ctx, w)
	if !slices.ContainsFunc(mounts, func(mt Mount) bool { return mt.Target == r.Mountpoint }) {
		return m.startMount(ctx, w, r.Mountpoint)
	}
	oldBranches := control(r.Mountpoint, "branches")
	oldPolicy := control(r.Mountpoint, "category.create")
	for _, kv := range [][2]string{{"branches", e.Source}, {"category.create", r.Policy}, {"minfreespace", r.MinFree}} {
		fmt.Fprintf(w, "Applying %s to the running pool\n", kv[0])
		if err := setControl(r.Mountpoint, kv[0], kv[1]); err != nil {
			if oldBranches != "" {
				setControl(r.Mountpoint, "branches", oldBranches)
			}
			if oldPolicy != "" {
				setControl(r.Mountpoint, "category.create", oldPolicy)
			}
			uerr := undo()
			m.reload(ctx, w)
			return errors.Join(fmt.Errorf("mergerfs refused the change to %s, so nothing was changed: %w", kv[0], err), uerr)
		}
	}
	return nil
}

// RemovePool unmounts the pool. Files stay where they are on each disk.
func (m *Manager) RemovePool(ctx context.Context, w io.Writer, mountpoint string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	mounts, err := ReadMounts(m.Paths.MountInfo)
	if err != nil {
		return err
	}
	tab, err := m.readFstab()
	if err != nil {
		return err
	}
	mounted := slices.ContainsFunc(mounts, func(mt Mount) bool { return mt.Target == mountpoint && isMergerfs(mt.FSType) })
	e := tab.find(mountpoint)
	if !mounted && (e == nil || !isMergerfs(e.FSType)) {
		return fmt.Errorf("there is no pool at %s", mountpoint)
	}
	if mounted {
		if err := m.Run.Stream(ctx, w, "", "umount", mountpoint); err != nil {
			return fmt.Errorf("%w (an app may still be using the pool; stop it first)", err)
		}
	}
	if e != nil {
		tab.remove(mountpoint)
		if _, err := m.writeFstab(tab); err != nil {
			return err
		}
		m.reload(ctx, w)
	}
	if mountpointRe.MatchString(mountpoint) {
		m.dropMountpoint(ctx, mountpoint)
	}
	return nil
}
