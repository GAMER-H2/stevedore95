package server

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/shares"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// sharingChanged brings Samba up to date after users changed. The change itself
// is already saved, so a problem becomes an alert.
func (s *Server) sharingChanged() {
	if s.Shares == nil || !shares.Active(s.Store.Get()) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s.sharing(s.Shares.Apply(ctx))
}

func (s *Server) sharing(err error) error {
	msg := ""
	if err != nil {
		msg = err.Error()
		log.Printf("file sharing: %v", err)
	}
	s.watch.sharing.Store(&msg)
	return err
}

// learn passes a password on to Samba, which can't use the stored hash.
func (s *Server) learn(id, password string) {
	if s.Shares == nil || !shares.Active(s.Store.Get()) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.Shares.SetPassword(ctx, id, password); err != nil {
		log.Printf("file sharing password: %v", err)
	}
}

type shareUser struct {
	Name   string `json:"name"`
	Access string `json:"access"`
	Ready  bool   `json:"ready"` // has logged in since sharing was turned on
}

type shareView struct {
	store.Share
	Access string      `json:"access"` // of the user who asks
	Users  []shareUser `json:"users"`
}

func (s *Server) shares(_ http.ResponseWriter, r *http.Request) (any, error) {
	c, me := s.Store.Get(), who(r)
	list := []shareView{}
	ready := map[string]bool{}
	if shares.Active(c) {
		ready = s.Shares.Ready(r.Context())
	}
	for _, sh := range c.Shares {
		v := shareView{sh, shares.Access(*me, sh), []shareUser{}}
		if !me.IsAdmin() {
			if v.Access == "" {
				continue
			}
			if allow(me, v.Path, read) != nil {
				v.Path = ""
			}
		} else {
			for _, u := range c.Users {
				if a := shares.Access(u, sh); a != "" {
					v.Users = append(v.Users, shareUser{u.Name, a, ready[strings.ToLower(u.ID)]})
				}
			}
		}
		list = append(list, v)
	}
	out := map[string]any{"shares": list, "ready": ready[strings.ToLower(me.ID)], "nameOK": shares.LoginOK(me.Name)}
	if me.IsAdmin() {
		out["installed"] = s.Shares.Has("smbd")
		out["running"] = s.Shares.Running(r.Context())
		out["taken"] = s.Shares.Taken(r.Context())
		out["blocked"] = s.Shares.Blocked(r.Context())
		if s.SFTP.Port() != "" {
			out["sftp"] = map[string]any{"port": s.SFTP.Port(), "blocked": s.Shares.Closed(r.Context(), s.SFTP.Port())}
		}
	}
	return out, nil
}

func (s *Server) checkShare(in *store.Share) error {
	if err := shares.CheckName(in.Name); err != nil {
		return bad(err.Error())
	}
	path, err := files.Clean(in.Path)
	if err != nil {
		return err
	}
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		return bad("there is no folder " + path)
	}
	if in.Path = path; path != "/" {
		if in.Path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
	}
	if err := shares.CheckPath(in.Path); err != nil {
		return bad(err.Error())
	}
	switch in.Guest {
	case "":
	case "read", "write":
		if in.ReadOnly {
			in.Guest = "read"
		}
		if _, err := s.checkFolders([]store.Folder{{Path: in.Path}}); err != nil {
			return bad(in.Path + " holds files that everyone could then read, such as passwords, so it needs a login")
		}
	default:
		return bad("unknown kind of access")
	}
	return nil
}

// saveShare adds a share, or changes the one called old.
func (s *Server) saveShare(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		store.Share
		Old string `json:"old"`
	}](r)
	if err != nil {
		return nil, err
	}
	in.For = ""
	if err := s.checkShare(&in.Share); err != nil {
		return nil, err
	}
	before := s.Store.Get().Shares
	err = s.Store.Update(func(c *store.Config) error {
		at := slices.IndexFunc(c.Shares, func(x store.Share) bool { return x.Name == in.Old })
		for i, x := range c.Shares {
			if strings.EqualFold(x.Name, in.Name) && (in.Old == "" || i != at) {
				return bad("there already is a shared folder called " + x.Name)
			}
		}
		if strings.HasPrefix(strings.ToLower(in.Name), "backup-") {
			return bad("names starting with Backup- are used for computer backups")
		}
		if in.Old == "" {
			c.Shares = append(c.Shares, in.Share)
		} else if at < 0 {
			return apiError{http.StatusNotFound, "this share no longer exists"}
		} else {
			c.Shares[at] = in.Share
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return nil, s.applyShares(r.Context(), func(c *store.Config) { c.Shares = before })
}

// applyShares undoes the change if Samba can't use it.
func (s *Server) applyShares(ctx context.Context, undo func(*store.Config)) error {
	if err := s.sharing(s.Shares.Apply(ctx)); err != nil {
		uerr := s.Store.Update(func(c *store.Config) error { undo(c); return nil })
		return errors.Join(err, uerr, s.sharing(s.Shares.Apply(context.WithoutCancel(ctx))))
	}
	return nil
}

// mount is what Instant Mount asks for: a share that opens this folder for the
// one who asks, and the way from the share to the folder.
func (s *Server) mount(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Path, System string
	}](r)
	if err != nil {
		return nil, err
	}
	me := who(r)
	if err := allow(me, in.Path, read); err != nil {
		return nil, err
	}
	if in.System == "linux" {
		return s.mountLinux(r.Context(), me, in.Path)
	}
	if !shares.LoginOK(me.Name) {
		return nil, bad("your user name has characters that don't work for file sharing; ask an admin to change it")
	}
	new := store.Share{Name: "x", Path: in.Path}
	if err := s.checkShare(&new); err != nil {
		return nil, err
	}
	real := new.Path
	if !me.IsAdmin() {
		// The folder they were given, because they could put a link in the place of one inside it.
		if new.Path = given(me, real); new.Path == "" {
			return nil, errNoAccess
		}
	} else if in.System == "mac" {
		new.Path = top(real)
	}
	new.For, new.ReadOnly = me.ID, new.Path == "/"
	before := s.Store.Get().Shares
	if i := shareAt(before, me, new.Path); i >= 0 {
		new = before[i]
	} else {
		if shares.Access(*me, new) == "" {
			return nil, errNoAccess
		}
		err := s.Store.Update(func(c *store.Config) error {
			new.Name = freeShare(c, new.Path)
			c.Shares = append(c.Shares, new)
			return nil
		})
		if err != nil {
			return nil, err
		}
		if err := s.applyShares(r.Context(), func(c *store.Config) { c.Shares = before }); err != nil {
			return nil, err
		}
	}
	rest, err := filepath.Rel(new.Path, real)
	return map[string]any{"share": new.Name, "rest": strings.TrimPrefix(rest, "."), "ready": s.Shares.Ready(r.Context())[strings.ToLower(me.ID)]}, err
}

// given is the folder of a limited user that holds this path: one they may
// write to if there is any, and the outermost of those.
func given(u *store.User, real string) string {
	best := store.Folder{}
	for _, f := range u.Folders {
		if disks.Under(real, f.Path) && (best.Path == "" || f.Write && !best.Write || f.Write == best.Write && len(f.Path) < len(best.Path)) {
			best = f
		}
	}
	return best.Path
}

func shareAt(list []store.Share, me *store.User, path string) int {
	return slices.IndexFunc(list, func(x store.Share) bool { return x.Path == path && shares.Access(*me, x) != "" })
}

// top is the highest folder over a path that is on the same disk, but not all of the server. Macs open that one:
// shortcuts between its folders lead somewhere then, and the free space is still that of the disk.
func top(path string) string {
	best, disk := path, device(path)
	for p := path; p != "/"; p = filepath.Dir(p) {
		if device(p) == disk {
			best = p
		}
	}
	return best
}

func device(path string) uint64 {
	var st syscall.Stat_t
	syscall.Stat(path, &st)
	return uint64(st.Dev)
}

// onMac is where a file or folder is on a Mac of this user, once Instant Mount opened it there.
func (s *Server) onMac(me *store.User, path string) string {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	dir := filepath.Dir(real)
	if st, err := os.Stat(real); err == nil && st.IsDir() {
		dir = real
	}
	share := given(me, real)
	if me.IsAdmin() {
		share = top(dir)
	}
	c := s.Store.Get()
	name := freeShare(&c, share)
	if i := shareAt(c.Shares, me, share); i >= 0 {
		name = c.Shares[i].Name
	}
	rest, err := filepath.Rel(share, real)
	if err != nil {
		return ""
	}
	return filepath.Join("/Volumes", name, rest)
}

var notShare = regexp.MustCompile(`[^\p{L}\p{N}_ .-]+`)

// freeShare makes the name of a share from its folder, or from the server for all of it.
func freeShare(c *store.Config, path string) string {
	base := filepath.Base(path)
	if path == "/" {
		base = c.Settings.ServerName
	}
	base = strings.Trim(notShare.ReplaceAllString(base, " "), " .-")
	if r := []rune(base); len(r) > 34 {
		base = strings.TrimRight(string(r[:34]), " .-")
	}
	if base == "" || strings.HasPrefix(strings.ToLower(base), "backup-") || shares.CheckName(base) != nil {
		base = "Folder"
	}
	name := base
	for n := 2; slices.ContainsFunc(c.Shares, func(x store.Share) bool { return strings.EqualFold(x.Name, name) }); n++ {
		name = fmt.Sprintf("%s %d", base, n)
	}
	return name
}

// deleteShare stops sharing a folder. Limited users can do that with their own.
func (s *Server) deleteShare(_ http.ResponseWriter, r *http.Request) (any, error) {
	me := who(r)
	err := s.Store.Update(func(c *store.Config) error {
		i := slices.IndexFunc(c.Shares, func(x store.Share) bool { return x.Name == r.PathValue("name") })
		if !me.IsAdmin() && (i < 0 || c.Shares[i].For != me.ID) {
			return forbidden("only admins can do that")
		}
		if i >= 0 {
			c.Shares = slices.Delete(c.Shares, i, i+1)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return nil, s.sharing(s.Shares.Apply(r.Context()))
}

// sharePassword sets up the user's own login for sharing.
func (s *Server) sharePassword(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[credentials](r)
	if err != nil {
		return nil, err
	}
	if s.auth.blocked(address(r)) {
		return nil, errThrottled
	}
	if !s.auth.matches(who(r), in.Password) {
		s.auth.failed(address(r))
		return nil, bad("wrong password")
	}
	if !shares.LoginOK(who(r).Name) {
		return nil, bad("your user name has characters that don't work for file sharing; ask an admin to change it")
	}
	return nil, s.Shares.SetPassword(r.Context(), who(r).ID, in.Password)
}

func (s *Server) shareOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	switch r.PathValue("op") {
	case "install":
		return s.Jobs.Start("Installing file sharing", "packages", s.Shares.Install)
	case "replace":
		return s.Jobs.Start("Turning off the old file sharing", "samba", func(ctx context.Context, w io.Writer) error { return s.Shares.Replace(ctx, w) })
	case "unblock":
		var ports []string
		if s.Shares.Has("smbd") {
			ports = shares.Ports
		}
		if s.SFTP.Port() != "" {
			ports = append(ports[:len(ports):len(ports)], s.SFTP.Port()+"/tcp")
		}
		return nil, s.Shares.Unblock(r.Context(), ports...)
	case "linux-off":
		return s.stopSFTP()
	case "restart":
		_, err := s.Run.Output(r.Context(), "systemctl", "restart", shares.Unit)
		return nil, err
	}
	return nil, bad("unknown operation")
}

// --- computers that back up to this server

type computerView struct {
	store.Computer
	Share     string `json:"share"`
	Connected bool   `json:"connected"`
	Missing   bool   `json:"missing"` // its disk isn't mounted
}

func (s *Server) computers(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := []computerView{}
	list := s.Store.Get().Computers
	open := map[string]bool{}
	if len(list) > 0 {
		open = s.Shares.Connected(r.Context())
	}
	for _, p := range list {
		_, err := os.Stat(p.Path)
		out = append(out, computerView{p, shares.ComputerShare(p), open[shares.ComputerShare(p)], err != nil})
	}
	return map[string]any{"computers": out, "installed": s.Shares.Has("smbd"), "taken": s.Shares.Taken(r.Context()), "blocked": s.Shares.Blocked(r.Context())}, nil
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

func (s *Server) addComputer(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[store.Computer](r)
	if err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	slug := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(in.Name), "-"), "-")
	slug = strings.Trim(slug[:min(len(slug), 20)], "-")
	switch {
	case in.Name == "" || len(in.Name) > 40:
		return nil, bad("enter a name of up to 40 characters")
	case !slices.Contains([]string{"mac", "windows", "linux"}, in.System):
		return nil, bad("choose Mac, Windows or Linux")
	case in.LimitGB < 0 || in.LimitGB > 1_000_000 || in.WarnDays < 0 || in.WarnDays > 365:
		return nil, bad("that limit is out of range")
	case !s.Shares.Has("smbd"):
		return nil, bad("file sharing isn't installed yet")
	}
	if slug == "" {
		slug = in.System
	}
	parent, err := files.Clean(in.Path)
	if err != nil {
		return nil, err
	}
	if parent, err = filepath.EvalSymlinks(parent); err != nil {
		return nil, bad("there is no folder " + in.Path)
	}
	if err := shares.CheckPath(parent); err != nil {
		return nil, bad(err.Error())
	}
	if in.System == "mac" && slices.Contains([]string{"vfat", "exfat", "ntfs", "ntfs3"}, s.Shares.FSType(parent)) {
		return nil, bad("Time Machine needs a disk formatted as ext4 or xfs")
	}
	pw := strings.ToLower(rand.Text())
	in.ID, in.Password = rand.Text()[:12], pw[:4]+"-"+pw[4:8]+"-"+pw[8:12]+"-"+pw[12:16]
	in.Added, in.Used, in.Last = time.Now(), 0, time.Time{}
	before := s.Store.Get()
	if in.Login = slug; true {
		taken := func(name string) bool {
			return before.UserNamed(name) != nil || slices.ContainsFunc(before.Computers, func(p store.Computer) bool { return p.Login == name }) ||
				exists(filepath.Join(parent, name))
		}
		for n := '2'; taken(in.Login) && n <= '9'; n++ {
			in.Login = slug + "-" + string(n)
		}
		if taken(in.Login) {
			return nil, bad("there are too many computers with this name")
		}
	}
	in.Path = filepath.Join(parent, in.Login)
	if err := os.Mkdir(in.Path, 0o700); err != nil {
		return nil, err
	}
	if err := s.Store.Update(func(c *store.Config) error { c.Computers = append(c.Computers, in); return nil }); err != nil {
		return nil, err
	}
	drop := func(c *store.Config) {
		c.Computers = slices.DeleteFunc(c.Computers, func(p store.Computer) bool { return p.ID == in.ID })
	}
	if err := s.applyShares(r.Context(), drop); err != nil {
		os.Remove(in.Path)
		return nil, err
	}
	if err := s.Shares.SetPassword(r.Context(), in.ID, in.Password); err != nil {
		uerr := s.Store.Update(func(c *store.Config) error { drop(c); return nil })
		os.Remove(in.Path)
		return nil, errors.Join(err, uerr, s.Shares.Apply(r.Context()))
	}
	return computerView{Computer: in, Share: shares.ComputerShare(in)}, nil
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func (s *Server) saveComputer(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[store.Computer](r)
	if err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 40 || in.LimitGB < 0 || in.LimitGB > 1_000_000 || in.WarnDays < 0 || in.WarnDays > 365 {
		return nil, bad("check the name and the limits")
	}
	err = s.Store.Update(func(c *store.Config) error {
		p := computer(c, r.PathValue("id"))
		if p == nil {
			return apiError{http.StatusNotFound, "this computer was removed"}
		}
		p.Name, p.LimitGB, p.WarnDays = in.Name, in.LimitGB, in.WarnDays
		return nil
	})
	if err != nil {
		return nil, err
	}
	return nil, s.sharing(s.Shares.Apply(r.Context()))
}

func computer(c *store.Config, id string) *store.Computer {
	if i := slices.IndexFunc(c.Computers, func(p store.Computer) bool { return p.ID == id }); i >= 0 {
		return &c.Computers[i]
	}
	return nil
}

// deleteComputer closes its login. The backups stay on the disk.
func (s *Server) deleteComputer(_ http.ResponseWriter, r *http.Request) (any, error) {
	err := s.Store.Update(func(c *store.Config) error {
		c.Computers = slices.DeleteFunc(c.Computers, func(p store.Computer) bool { return p.ID == r.PathValue("id") })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return nil, s.sharing(s.Shares.Apply(r.Context()))
}

// measure finds how much a computer has stored, and when it last wrote.
func measure(root string) (used int64, last time.Time) {
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return nil
		}
		if info, err := d.Info(); err == nil {
			if info.Mode().IsRegular() {
				used += info.Size()
			}
			if info.ModTime().After(last) {
				last = info.ModTime()
			}
		}
		return nil
	})
	if now := time.Now(); last.After(now) { // a file dated in the future
		last = now
	}
	return
}

// look measures computers that were connected since the last time. Others are
// left alone, so that their disks can sleep.
func (s *Server) look(ctx context.Context) {
	list := s.Store.Get().Computers
	if len(list) == 0 || s.Shares == nil {
		return
	}
	open := s.Shares.Connected(ctx)
	for _, p := range list {
		if open[shares.ComputerShare(p)] {
			if s.watch.seen == nil {
				s.watch.seen = map[string]time.Time{}
			}
			if at, ok := s.watch.seen[p.ID]; !ok {
				s.watch.seen[p.ID] = time.Now()
				continue
			} else if time.Since(at) < time.Hour {
				continue
			}
		} else if _, ok := s.watch.seen[p.ID]; !ok {
			continue
		}
		delete(s.watch.seen, p.ID)
		if _, err := os.Stat(p.Path); err != nil {
			continue
		}
		used, last := measure(p.Path)
		s.Store.Update(func(c *store.Config) error {
			if q := computer(c, p.ID); q != nil {
				q.Used, q.Last = used, last
				return s.Shares.Room(*q)
			}
			return nil
		})
	}
}
