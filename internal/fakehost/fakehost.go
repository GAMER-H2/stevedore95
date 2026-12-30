// Package fakehost simulates a small home server, with data disks and a Docker
// engine, for tests and for working on the desktop on a Mac. It is not part of
// the released program.
package fakehost

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/GAMER-H2/stevedore95/internal/backup"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/packages"
	"github.com/GAMER-H2/stevedore95/internal/parity"
	"github.com/GAMER-H2/stevedore95/internal/programs"
	"github.com/GAMER-H2/stevedore95/internal/shares"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/updater"
)

const (
	gb = uint64(1_000_000_000)
	tb = 1000 * gb
)

type part struct {
	path, fstype, label, uuid string
	size, used                uint64
}

type diskT struct {
	path, model, serial, tran string
	rota                      bool
	size                      uint64
	fstype                    string
	parts                     []part
}

type container struct {
	id, name, image, project, service, state, dir, file string
	ports                                               [][2]int
	host                                                bool
	health, restart                                     string
}

// Host is the simulated machine. It implements run.Runner.
type Host struct {
	Root   string
	Socket string
	// ComposeBin validates compose files if set; otherwise validation passes.
	ComposeBin string
	// Fail makes a command fail, for testing recovery.
	Fail map[string]error
	// Delay slows operations down so progress windows can be seen.
	Delay time.Duration
	// Outdated are more apps with an update.
	Outdated []string
	// Deleted is how many files SnapRAID says are gone.
	Deleted int

	mu         sync.Mutex
	disks      []diskT
	mounts     [][3]string // source, target, type
	containers map[string]*container
	arrays     []*array
	active     map[string]bool   // systemd units
	logins     map[string]string // Samba accounts and their passwords
	Commands   []string
	start      func(unit string) // runs when a unit is started
	fresh      *Fresh
}

type array struct {
	name, path, level, fstype, uuid string
	size                            uint64
	slots                           int
	members                         []string // partitions; a failed one is ""
}

func New(root string) (*Host, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	h := &Host{Root: root, Socket: filepath.Join(root, "docker.sock"), Fail: map[string]error{}, containers: map[string]*container{},
		active: map[string]bool{}, logins: map[string]string{}}
	h.disks = []diskT{
		{path: "/dev/nvme0n1", model: "Samsung SSD 980 500GB", serial: "S64DNF0R", tran: "nvme", size: 500 * gb, parts: []part{
			{"/dev/nvme0n1p1", "vfat", "", "AAAA-0001", gb, gb / 100}, {"/dev/nvme0n1p2", "ext4", "", "root-uuid", 499 * gb, 121 * gb}}},
		{path: "/dev/sda", model: "WDC WD80EFZZ-68BTXN0", serial: "WD-CA0AAAAA", tran: "sata", rota: true, size: 8 * tb, parts: []part{{"/dev/sda1", "ext4", "media1", "sda-uuid", 8 * tb, 5 * tb}}},
		{path: "/dev/sdb", model: "ST4000VN006-3CW104", serial: "ZW60BBBB", tran: "sata", rota: true, size: 4 * tb, parts: []part{{"/dev/sdb1", "xfs", "media2", "sdb-uuid", 4 * tb, 3700 * gb}}},
		{path: "/dev/sdc", model: "ST4000VN006-3CW104", serial: "ZW60CCCC", tran: "sata", rota: true, size: 4 * tb, parts: []part{{"/dev/sdc1", "ext4", "archive", "sdc-uuid", 4 * tb, tb}}},
		{path: "/dev/sdd", model: "TOSHIBA HDWG480", serial: "9170DDDD", tran: "sata", rota: true, size: 8 * tb},
	}
	h.mounts = [][3]string{{"/dev/nvme0n1p2", "/", "ext4"}, {"/dev/nvme0n1p1", "/boot/efi", "vfat"}, {"/dev/sda1", "/mnt/disk1", "ext4"}, {"/dev/sdb1", "/mnt/disk2", "xfs"}}
	for _, d := range []string{"etc", "mnt/disk1", "mnt/disk2", "opt/stacks", "srv/media/films", "srv/media/tv"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			return nil, err
		}
	}
	fstab := `# /etc/fstab: static file system information.
UUID=root-uuid / ext4 errors=remount-ro 0 1
UUID=AAAA-0001 /boot/efi vfat umask=0077 0 1

# data disks, added by hand
UUID=sda-uuid /mnt/disk1 ext4 defaults,nofail 0 2
UUID=sdb-uuid /mnt/disk2 xfs defaults,nofail 0 0
`
	if err := os.WriteFile(h.Paths().Fstab, []byte(fstab), 0o644); err != nil {
		return nil, err
	}
	return h, h.saveMounts()
}

func (h *Host) Paths() disks.Paths {
	return disks.Paths{Fstab: filepath.Join(h.Root, "etc/fstab"), MountInfo: filepath.Join(h.Root, "mountinfo"), Swaps: filepath.Join(h.Root, "swaps"), MDStat: filepath.Join(h.Root, "mdstat"), Prefix: h.Root}
}

// Here is the disk with the simulated files, which File Explorer really changes.
func (h *Host) Here() []disks.Mount {
	return []disks.Mount{{Target: h.Root, FSType: "ext4", Source: "/dev/nvme0n1p2"}}
}

func (h *Host) Disks() *disks.Manager {
	return &disks.Manager{Run: h, Paths: h.Paths(), Kernel: "6.8.0-45-generic", Has: func(string) bool { return true }, Usage: h.Usage}
}

func (h *Host) saveMounts() error {
	var b strings.Builder
	for i, m := range h.mounts {
		fmt.Fprintf(&b, "%d 1 0:%d / %s rw,relatime shared:1 - %s %s rw\n", 30+i, 30+i, m[1], m[2], m[0])
	}
	return os.WriteFile(h.Paths().MountInfo, []byte(b.String()), 0o644)
}

func (h *Host) Usage(path string) (total, used, free uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.usage(path)
}

func (h *Host) usage(path string) (total, used, free uint64) {
	var m [3]string
	for _, x := range h.mounts { // the deepest mount wins
		if disks.Under(path, x[1]) && len(x[1]) >= len(m[1]) {
			m = x
		}
	}
	if m[2] == "fuse.mergerfs" {
		for _, b := range strings.Split(m[0], ":") {
			b, _, _ = strings.Cut(b, "=")
			t, u, f := h.usage(b)
			total, used, free = total+t, used+u, free+f
		}
		return
	}
	for _, d := range h.disks {
		for _, p := range d.parts {
			if p.path == m[0] {
				return p.size, p.used, p.size - p.used
			}
		}
	}
	for _, a := range h.arrays {
		if a.path == m[0] {
			return a.size, a.size / 50, a.size - a.size/50
		}
	}
	return
}

func (h *Host) lsblk() ([]byte, error) {
	type obj = map[string]any
	null := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	list := []obj{{"path": "/dev/loop0", "name": "loop0", "type": "loop", "size": 1000, "maj:min": "7:0", "ro": true}}
	for _, d := range h.disks {
		kids := []obj{}
		for _, p := range d.parts {
			o := obj{"path": p.path, "name": filepath.Base(p.path), "type": "part", "size": p.size, "fstype": null(p.fstype), "label": null(p.label), "uuid": null(p.uuid), "rota": d.rota, "ro": false, "maj:min": "8:1"}
			for _, a := range h.arrays {
				if slices.Contains(a.members, p.path) {
					o["fstype"], o["uuid"] = "linux_raid_member", "md-"+a.name
					o["children"] = []obj{{"path": a.path, "name": filepath.Base(a.path), "type": a.level, "size": a.size, "fstype": null(a.fstype), "uuid": null(a.uuid), "rota": true, "ro": false, "maj:min": "9:127"}}
				}
			}
			kids = append(kids, o)
		}
		o := obj{"path": d.path, "name": filepath.Base(d.path), "type": "disk", "size": d.size, "fstype": null(d.fstype), "model": d.model, "serial": d.serial, "tran": d.tran, "rota": d.rota, "ro": false, "maj:min": "8:0"}
		if len(kids) > 0 {
			o["children"] = kids
		}
		list = append(list, o)
	}
	return json.Marshal(obj{"blockdevices": list})
}

func (h *Host) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	var b strings.Builder
	err := h.exec(ctx, &b, name, args)
	if err != nil {
		if out := strings.TrimSpace(b.String()); out != "" {
			err = fmt.Errorf("%s: %s", name, out)
		}
	}
	return []byte(b.String()), err
}

func (h *Host) Stream(ctx context.Context, w io.Writer, stdin string, name string, args ...string) error {
	fmt.Fprintf(w, "> %s %s\n", name, strings.Join(args, " "))
	time.Sleep(h.Delay)
	if name == "smbpasswd" {
		h.mu.Lock()
		h.logins[args[len(args)-1]], _, _ = strings.Cut(stdin, "\n")
		h.mu.Unlock()
	}
	return h.exec(ctx, w, name, args)
}

func (h *Host) exec(ctx context.Context, w io.Writer, name string, args []string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	line := name + " " + strings.Join(args, " ")
	if name != "lsblk" && name != "zpool" && (len(args) == 0 || args[0] != "--detail") {
		h.Commands = append(h.Commands, line)
	}
	for prefix, err := range h.Fail {
		if strings.HasPrefix(line, prefix) {
			fmt.Fprintln(w, "simulated failure")
			return err
		}
	}
	last := ""
	if len(args) > 0 {
		last = args[len(args)-1]
	}
	if h.fresh != nil {
		if done, err := h.fresh.exec(w, name, args); done {
			return err
		}
	}
	switch name {
	case "lsblk":
		raw, err := h.lsblk()
		w.Write(raw)
		return err
	case "smartctl":
		io.WriteString(w, `{"smart_status":{"passed":true},"temperature":{"current":34},"power_on_time":{"hours":18211},"ata_smart_attributes":{"table":[{"id":5,"raw":{"value":0}},{"id":197,"raw":{"value":0}}]}}`)
		return nil
	case "systemctl":
		switch args[0] {
		case "start":
			return h.mount(last)
		case "is-active":
			if h.active[last] {
				fmt.Fprintln(w, "active")
			} else {
				fmt.Fprintln(w, "inactive")
				return errors.New("exit status 3")
			}
		case "enable", "disable":
			if args[1] == "--now" {
				h.active[last] = args[0] == "enable"
				if h.start != nil && h.active[last] {
					h.start(last)
				}
			}
		}
	case "apt-get":
		if args[0] == "--simulate" {
			io.WriteString(w, "Reading package lists...\nInst curl [8.5.0-2ubuntu10.5] (8.5.0-2ubuntu10.6 Ubuntu:24.04/noble-updates, Ubuntu:24.04/noble-security [amd64])\n"+
				"Inst linux-image-6.8.0-90-generic (6.8.0-90.91 Ubuntu:24.04/noble-updates [amd64])\nInst tzdata [2025a-0] (2025b-0 Ubuntu:24.04/noble-updates [all])\nConf curl (8.5.0-2ubuntu10.6 Ubuntu:24.04/noble-updates [amd64])\n")
		}
	case "dpkg-query":
		return errors.New("no path found")
	case "smbpasswd":
		if slices.Contains(args, "-x") {
			delete(h.logins, last)
		}
	case "pdbedit":
		for name := range h.logins {
			fmt.Fprintf(w, "%s:999:\n", name)
		}
	case "mdadm":
		return h.mdadm(w, args)
	case "snapraid":
		return h.snapraid(w, args)
	case "umount":
		h.mounts = slices.DeleteFunc(h.mounts, func(m [3]string) bool { return m[1] == last })
		return h.saveMounts()
	case "wipefs", "sfdisk", "mkfs.ext4", "mkfs.xfs":
		return h.format(name, last)
	case "cp", "mv", "rm", "rsync":
		out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
		w.Write(out)
		return err
	case "docker":
		if args[0] == "compose" {
			return h.compose(ctx, w, args[1:])
		}
	}
	return nil
}

func (h *Host) mount(target string) error {
	raw, _ := os.ReadFile(h.Paths().Fstab)
	for _, l := range strings.Split(string(raw), "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || f[1] != target {
			continue
		}
		src := f[0]
		for _, d := range h.disks {
			for _, p := range d.parts {
				if "UUID="+p.uuid == src {
					src = p.path
				}
			}
		}
		for _, a := range h.arrays {
			if "UUID="+a.uuid == src {
				src = a.path
			}
		}
		h.mounts = append(h.mounts, [3]string{src, target, f[2]})
		return h.saveMounts()
	}
	return errors.New("not in fstab")
}

// Login returns the Samba password of an account.
func (h *Host) Login(name string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.logins[name]
}

// Break makes a member of every array fail.
func (h *Host) Break(member string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, a := range h.arrays {
		if i := slices.Index(a.members, member); i >= 0 {
			a.members[i] = ""
		}
	}
	h.saveArrays()
}

func (a *array) working() (n int) {
	for _, m := range a.members {
		if m != "" {
			n++
		}
	}
	return min(n, a.slots)
}

func (h *Host) saveArrays() {
	var b strings.Builder
	b.WriteString("Personalities : [raid1]\n")
	for _, a := range h.arrays {
		fmt.Fprintf(&b, "%s : active %s\n      1000 blocks super 1.2 [%d/%d] [U_]\n\n", filepath.Base(a.path), a.level, a.slots, a.working())
	}
	os.WriteFile(h.Paths().MDStat, []byte(b.String()), 0o644)
}

func (h *Host) mdadm(w io.Writer, args []string) error {
	defer h.saveArrays()
	var a *array
	for _, x := range h.arrays {
		if slices.Contains(args, x.path) {
			a = x
		}
	}
	switch args[0] {
	case "--create":
		n := &array{name: filepath.Base(args[1]), path: "/dev/md" + strconv.Itoa(127-len(h.arrays)), members: args[7:]}
		n.level, n.slots = strings.Replace(args[3], "--level=", "raid", 1), len(n.members)
		for _, d := range h.disks {
			for _, p := range d.parts {
				if p.path == n.members[0] {
					n.size = p.size * map[string]uint64{"raid1": 1, "raid5": uint64(n.slots - 1), "raid6": uint64(n.slots - 2), "raid10": uint64(n.slots / 2)}[n.level]
				}
			}
		}
		h.arrays = append(h.arrays, n)
	case "--detail":
		if a == nil {
			return errors.New("no such array")
		}
		state := "clean"
		if a.working() < a.slots {
			state = "clean, degraded"
		}
		fmt.Fprintf(w, "%s:\n        Raid Level : %s\n      Raid Devices : %d\n             State : %s \n    Active Devices : %d\n              Name : homeserver:%s  (local to host homeserver)\n\n    Number   Major   Minor   RaidDevice State\n",
			a.path, a.level, a.slots, state, a.working(), a.name)
		for i, m := range a.members {
			if m == "" {
				fmt.Fprintf(w, "       -       0        0        %d      removed\n", i)
			} else {
				fmt.Fprintf(w, "       %d       8       65        %d      active sync   %s\n", i, i, m)
			}
		}
	case "--manage":
		switch args[2] {
		case "--remove":
			a.members = slices.DeleteFunc(a.members, func(m string) bool { return m == "" })
		case "--add":
			a.members = append(a.members, args[3])
		case "--replace":
			a.members = slices.DeleteFunc(a.members, func(m string) bool { return m == args[3] })
		}
	case "--stop":
		h.arrays = slices.DeleteFunc(h.arrays, func(x *array) bool { return x == a })
	}
	return nil
}

// snapraid only imitates the output; the content file marks the first update.
func (h *Host) snapraid(w io.Writer, args []string) error {
	file := filepath.Join(filepath.Dir(args[1]), "snapraid.content")
	switch args[len(args)-1] {
	case "diff":
		if _, err := os.Stat(file); err != nil {
			fmt.Fprintln(w, "summary:added:812\nsummary:exit:diff")
			return errors.New("exit status 2")
		}
		fmt.Fprintln(w, "summary:added:3\nsummary:removed:"+strconv.Itoa(h.Deleted)+"\nsummary:updated:1\nsummary:exit:diff")
		return errors.New("exit status 2")
	case "sync":
		fmt.Fprintln(w, "msg:progress: Syncing...\nSyncing...\nsummary:error_file:0\nsummary:error_io:0\nsummary:error_data:0\nsummary:exit:ok")
		return os.WriteFile(file, nil, 0o644)
	case "fix":
		fmt.Fprintln(w, "recovered films/one.mkv\nsummary:error_unrecoverable:0\nsummary:exit:recovered")
	}
	return nil
}

func (h *Host) format(tool, path string) error {
	for _, a := range h.arrays {
		if a.path == path && strings.HasPrefix(tool, "mkfs.") {
			a.fstype, a.uuid = tool[5:], "fs-"+a.name
		}
	}
	for i := range h.disks {
		d := &h.disks[i]
		if d.path == path {
			d.parts, d.fstype = nil, ""
			if tool == "sfdisk" {
				d.parts = []part{{path: path + "1", size: d.size}}
			}
			return nil
		}
		for j := range d.parts {
			if p := &d.parts[j]; p.path == path && strings.HasPrefix(tool, "mkfs.") {
				p.fstype, p.uuid, p.used = tool[5:], "new-"+filepath.Base(path), 0
			}
		}
	}
	return nil
}

func (h *Host) compose(ctx context.Context, w io.Writer, args []string) error {
	var project, dir, file string
	rest := []string{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-p":
			i++
			project = args[i]
		case "--project-directory":
			i++
			dir = args[i]
		case "-f":
			i++
			file = args[i]
		case "--ansi", "--progress":
			i++
		default:
			rest = append(rest, args[i])
		}
	}
	mine := func(fn func(*container)) {
		for _, c := range h.containers {
			if c.project == project {
				fn(c)
			}
		}
	}
	switch rest[0] {
	case "config":
		if h.ComposeBin == "" {
			return nil
		}
		out, err := exec.CommandContext(ctx, h.ComposeBin, args...).CombinedOutput()
		w.Write(out)
		return err
	case "stop":
		mine(func(c *container) { c.state = "exited" })
	case "restart":
		mine(func(c *container) { c.state = "running" })
	case "down":
		mine(func(c *container) { delete(h.containers, c.name) })
	case "pull":
		fmt.Fprintln(w, " Image Pulling\n Image Pulled")
	case "up":
		if err := h.up(w, project, dir, file); err != nil {
			return err
		}
		if slices.Contains(rest, "--no-start") {
			mine(func(c *container) { c.state = "exited" })
		}
	}
	return nil
}

func (h *Host) up(w io.Writer, project, dir, file string) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	env, _ := os.ReadFile(filepath.Join(dir, ".env"))
	text := string(raw)
	for _, l := range strings.Split(string(env), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			text = strings.ReplaceAll(text, "${"+k+"}", strings.Trim(v, "'"))
		}
	}
	var c struct {
		Services map[string]struct {
			Image       string
			Ports       []any
			NetworkMode string `yaml:"network_mode"`
			Restart     string
		}
	}
	if err := yaml.Unmarshal([]byte(text), &c); err != nil {
		return err
	}
	for svc, s := range c.Services {
		n := project + "-" + svc + "-1"
		fmt.Fprintf(w, " Image %s Pulled\n Container %s Started\n", s.Image, n)
		k := h.add(n, s.Image, project, svc, dir, file)
		k.host, k.restart = s.NetworkMode == "host", cmp.Or(s.Restart, "no")
		for _, p := range s.Ports {
			p := fmt.Sprint(p)
			var a, b int
			if fmt.Sscanf(p, "%d:%d", &a, &b); a != 0 && !strings.HasSuffix(p, "/udp") {
				k.ports = append(k.ports, [2]int{a, b})
			}
		}
	}
	return nil
}

func (h *Host) add(name, image, project, service, dir, file string) *container {
	sum := sha256.Sum256([]byte(name))
	c := &container{id: hex.EncodeToString(sum[:]), name: name, image: image, project: project, service: service, dir: dir, file: file, state: "running"}
	h.containers[name] = c
	return c
}

// AddStack writes a compose file to the stacks folder and starts it.
func (h *Host) AddStack(name, compose string) error {
	dir := filepath.Join(h.Root, "opt/stacks", name)
	file := filepath.Join(dir, "compose.yaml")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(file, []byte(compose), 0o644); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.up(io.Discard, name, dir, file)
}

// AddContainer adds one made with plain docker run.
func (h *Host) AddContainer(name, image, state, health string, ports ...[2]int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.add(name, image, "", "", "", "")
	c.state, c.health, c.ports, c.restart = state, health, ports, "always"
}

// ServeDocker answers the Docker API on Socket until ctx ends.
func (h *Host) ServeDocker(ctx context.Context) error {
	os.Remove(h.Socket)
	l, err := net.Listen("unix", h.Socket)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h.docker()}
	go srv.Serve(l)
	go func() { <-ctx.Done(); srv.Close() }()
	return nil
}

func (h *Host) docker() http.Handler {
	mux := http.NewServeMux()
	send := func(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }
	mux.HandleFunc("GET /info", func(w http.ResponseWriter, _ *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		send(w, map[string]any{"ServerVersion": "29.1.3", "OperatingSystem": "Ubuntu 24.04", "Driver": "overlay2", "DockerRootDir": "/var/lib/docker", "Containers": len(h.containers), "ContainersRunning": len(h.containers), "Images": 14})
	})
	mux.HandleFunc("GET /containers/json", func(w http.ResponseWriter, _ *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		out := []map[string]any{}
		for _, c := range h.containers {
			labels := map[string]string{}
			if c.project != "" {
				labels = map[string]string{"com.docker.compose.project": c.project, "com.docker.compose.service": c.service, "com.docker.compose.project.working_dir": c.dir, "com.docker.compose.project.config_files": c.file}
			}
			status := "Up 3 days"
			if c.state != "running" {
				status = "Exited (0) 2 hours ago"
			} else if c.health != "" {
				status += " (" + c.health + ")"
			}
			ports := []map[string]any{}
			for _, p := range c.ports {
				if c.state == "running" {
					ports = append(ports, map[string]any{"IP": "0.0.0.0", "PublicPort": p[0], "PrivatePort": p[1], "Type": "tcp"}, map[string]any{"IP": "::", "PublicPort": p[0], "PrivatePort": p[1], "Type": "tcp"})
				}
			}
			net := "bridge"
			if c.host {
				net = "host"
			}
			out = append(out, map[string]any{"Id": c.id, "Names": []string{"/" + c.name}, "Image": c.image, "ImageID": "sha256:" + c.image, "State": c.state, "Status": status, "Labels": labels, "Ports": ports, "HostConfig": map[string]string{"NetworkMode": net}})
		}
		sort.Slice(out, func(a, b int) bool { return out[a]["Id"].(string) < out[b]["Id"].(string) })
		send(w, out)
	})
	change := func(w http.ResponseWriter, r *http.Request, fn func(*container)) {
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, c := range h.containers {
			if c.id == r.PathValue("id") {
				fn(c)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
		send(w, map[string]string{"message": "No such container"})
	}
	mux.HandleFunc("POST /containers/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		change(w, r, func(c *container) {
			c.state = map[string]string{"start": "running", "restart": "running", "stop": "exited"}[r.PathValue("action")]
		})
	})
	mux.HandleFunc("GET /containers/{id}/json", func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, c := range h.containers {
			if c.id == r.PathValue("id") {
				send(w, map[string]any{"HostConfig": map[string]any{"RestartPolicy": map[string]string{"Name": c.restart}}})
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("POST /containers/{id}/update", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ RestartPolicy struct{ Name string } }
		json.NewDecoder(r.Body).Decode(&in)
		change(w, r, func(c *container) { c.restart = in.RestartPolicy.Name })
	})
	mux.HandleFunc("GET /networks", func(w http.ResponseWriter, _ *http.Request) {
		send(w, []map[string]string{{"Name": "bridge"}, {"Name": "host"}, {"Name": "none"}, {"Name": "proxy"}})
	})
	mux.HandleFunc("DELETE /containers/{id}", func(w http.ResponseWriter, r *http.Request) {
		change(w, r, func(c *container) { delete(h.containers, c.name) })
	})
	// Sonarr always has an update waiting.
	mux.HandleFunc("GET /images/{ref...}", func(w http.ResponseWriter, r *http.Request) {
		ref := strings.TrimSuffix(r.PathValue("ref"), "/json")
		send(w, map[string]any{"Id": "sha256:" + ref, "RepoDigests": []string{"x@sha256:old"}})
	})
	mux.HandleFunc("GET /distribution/{ref...}", func(w http.ResponseWriter, r *http.Request) {
		d := "sha256:old"
		if strings.Contains(r.URL.Path, "sonarr") || slices.ContainsFunc(h.Outdated, func(app string) bool { return strings.Contains(r.URL.Path, app) }) {
			d = "sha256:new"
		}
		send(w, map[string]any{"Descriptor": map[string]string{"digest": d}})
	})
	return mux
}

// Packages is the package manager of this host. has can be nil.
func (h *Host) Packages(has func(string) bool) *packages.Service {
	if has == nil {
		has = func(p string) bool { return p != "aptitude" }
	}
	return &packages.Service{Run: h, Has: has, Root: h.Root}
}

// Updater looks for updates of this host.
func (h *Host) Updater(version string) *updater.Service {
	return &updater.Service{Run: h, API: updater.Repo, Version: version,
		Exe: filepath.Join(h.Root, "bin/stevedore95"), Unit: filepath.Join(h.Root, "etc/stevedore95.service"), Data: filepath.Join(h.Root, "data"), Socket: filepath.Join(h.Root, "upgrade.sock")}
}

// Storage builds the services for sharing, backups and protection on this host.
func (h *Host) Storage(st *store.Store, d *disks.Manager) (*shares.Service, *backup.Service, *parity.Service) {
	return &shares.Service{Run: h, Store: st, Has: func(p string) bool { return p != "ufw" && p != "firewall-cmd" }, Packages: h.Packages(nil), Dir: filepath.Join(h.Root, "samba"), Units: filepath.Join(h.Root, "etc"),
			FSType: func(path string) string { mt, _ := d.MountOf(path); return mt.FSType }},
		&backup.Service{Run: h, Disks: d, SSH: filepath.Join(h.Root, "ssh")}, &parity.Service{Run: h, Disks: d, Dir: filepath.Join(h.Root, "snapraid")}
}

// Programs are real ones, in the simulated server's folder.
func (h *Host) Programs(st *store.Store, version string) *programs.Service {
	return &programs.Service{Store: st, Run: h, Packages: h.Packages(nil), Dir: filepath.Join(h.Root, "opt/programs"), Private: filepath.Join(h.Root, "programs"), Version: version}
}
