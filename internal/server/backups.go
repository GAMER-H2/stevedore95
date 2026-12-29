package server

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/backup"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/parity"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

func find(c *store.Config, id string) *store.Backup {
	if i := slices.IndexFunc(c.Backups, func(b store.Backup) bool { return b.ID == id }); i >= 0 {
		return &c.Backups[i]
	}
	return nil
}

var errNoBackup = apiError{http.StatusNotFound, "this backup no longer exists"}

type backupView struct {
	store.Backup
	SameDisk bool `json:"sameDisk"`
	Here     bool `json:"here"` // the destination can be opened now
}

func (s *Server) backups(http.ResponseWriter, *http.Request) (any, error) {
	out := []backupView{}
	for _, b := range s.Store.Get().Backups {
		_, err := os.Stat(b.Dest)
		out = append(out, backupView{b, s.Backups.SameDisk(b), b.Remote == nil && err == nil})
	}
	return map[string]any{"backups": out, "installed": s.Disks.Has("rsync")}, nil
}

func (s *Server) saveBackup(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[store.Backup](r)
	if err != nil {
		return nil, err
	}
	c := s.Store.Get()
	if in.ID != "" {
		old := find(&c, in.ID)
		if old == nil {
			return nil, errNoBackup
		}
		if old.Last.Status == "running" {
			return nil, errors.New("this backup is running; stop it or wait for it to finish")
		}
		in.Added, in.Last, in.Success = old.Added, old.Last, old.Success
	} else {
		in.ID, in.Added, in.Last, in.Success = rand.Text()[:12], time.Now(), store.Run{}, time.Time{}
	}
	if err := s.Backups.Check(r.Context(), &in, c.Backups); err != nil {
		return nil, err
	}
	err = s.Store.Update(func(c *store.Config) error {
		if b := find(c, in.ID); b != nil {
			*b = in
		} else {
			c.Backups = append(c.Backups, in)
		}
		return nil
	})
	return backupView{in, s.Backups.SameDisk(in), true}, err
}

// connect logs in to another computer and leaves a key there.
func (s *Server) connect(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		store.Remote
		Password string
	}](r)
	if err != nil {
		return nil, err
	}
	return nil, s.Backups.Connect(r.Context(), in.Remote, in.Password)
}

func (s *Server) deleteBackup(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, s.Store.Update(func(c *store.Config) error {
		if b := find(c, r.PathValue("id")); b != nil && b.Last.Status == "running" {
			return errors.New("this backup is running; stop it first")
		}
		c.Backups = slices.DeleteFunc(c.Backups, func(b store.Backup) bool { return b.ID == r.PathValue("id") })
		return nil
	})
}

func (s *Server) versions(_ http.ResponseWriter, r *http.Request) (any, error) {
	c := s.Store.Get()
	b := find(&c, r.PathValue("id"))
	if b == nil {
		return nil, errNoBackup
	}
	return s.Backups.Versions(r.Context(), *b)
}

func (s *Server) backupOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	c := s.Store.Get()
	b := find(&c, r.PathValue("id"))
	if b == nil {
		return nil, errNoBackup
	}
	switch r.PathValue("op") {
	case "run":
		return s.startBackup(*b)
	case "pause":
		in, err := body[struct{ On bool }](r)
		if err != nil {
			return nil, err
		}
		return nil, s.Store.Update(func(c *store.Config) error {
			if b := find(c, r.PathValue("id")); b != nil {
				b.Paused = in.On
			}
			return nil
		})
	case "restore":
		in, err := body[struct{ Version, Path, To string }](r)
		if err != nil {
			return nil, err
		}
		return s.Jobs.StartLong("Restoring from "+b.Name, "backup", func(ctx context.Context, w io.Writer) error {
			return s.Backups.Restore(ctx, w, *b, in.Version, in.Path, in.To)
		})
	}
	return nil, bad("unknown operation")
}

// startBackup runs one backup at a time, so that they don't slow each other down.
func (s *Server) startBackup(b store.Backup) (any, error) {
	started := time.Now()
	note := func(fn func(*store.Backup)) error {
		return s.Store.Update(func(c *store.Config) error {
			if x := find(c, b.ID); x != nil {
				fn(x)
			}
			return nil
		})
	}
	return s.Jobs.StartLong("Backup: "+b.Name, "backup", func(ctx context.Context, w io.Writer) error {
		if err := note(func(x *store.Backup) { x.Last = store.Run{Started: started, Status: "running"} }); err != nil {
			return err
		}
		err := s.Backups.Do(ctx, w, b)
		run := store.Run{Started: started, Finished: time.Now(), Status: "done"}
		var part backup.Partial
		switch {
		case errors.Is(err, backup.ErrWaiting): // didn't start, so it stays due
			run = store.Run{Started: b.Last.Started, Finished: b.Last.Finished, Status: "waiting", Message: "Waiting for the backup disk or computer."}
		case errors.As(err, &part):
			run.Status, run.Message = "partial", part.Message
		case err != nil:
			run.Status, run.Message = "failed", err.Error()
		}
		return errors.Join(err, note(func(x *store.Backup) {
			if x.Last = run; run.Status == "done" || run.Status == "partial" {
				x.Success = started
			}
		}))
	})
}

// --- SnapRAID protection

func (s *Server) setParity(ctx context.Context, p *store.Parity) error {
	old := s.Store.Get().Parity
	if err := s.Parity.Check(ctx, p, old); err != nil {
		return err
	}
	p.Added, p.Sync, p.Scrubbed, p.Success, p.Damaged = time.Now(), store.Run{}, store.Run{}, time.Time{}, false
	if old != nil {
		p.Added, p.Sync, p.Scrubbed, p.Success, p.Damaged = old.Added, old.Sync, old.Scrubbed, old.Success, old.Damaged
	}
	was := map[string]string{}
	if old != nil {
		for _, x := range append(slices.Clone(old.Data), old.Parity...) {
			was[x.Path] = x.Was
		}
	}
	for _, list := range [][]store.ParityDisk{p.Data, p.Parity} {
		for i := range list {
			list[i].Was = was[list[i].Path]
		}
	}
	if err := s.Parity.Save(*p); err != nil {
		return err
	}
	return s.Store.Update(func(c *store.Config) error { c.Parity = p; return nil })
}

func (s *Server) saveParity(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[store.Parity](r)
	if err != nil {
		return nil, err
	}
	if !s.Disks.Has("snapraid") {
		return nil, bad("SnapRAID isn't installed yet")
	}
	if s.busy("parity") {
		return nil, errors.New("SnapRAID is busy; wait for it to finish")
	}
	return nil, s.setParity(r.Context(), &in)
}

var errNoParity = apiError{http.StatusNotFound, "SnapRAID protection isn't set up"}

func (s *Server) deleteParity(http.ResponseWriter, *http.Request) (any, error) {
	p := s.Store.Get().Parity
	if p == nil {
		return nil, errNoParity
	}
	if s.busy("parity") {
		return nil, errors.New("SnapRAID is busy; wait for it to finish")
	}
	err := s.Parity.Remove(*p)
	return nil, errors.Join(err, s.Store.Update(func(c *store.Config) error { c.Parity = nil; return nil }))
}

func (s *Server) parityChanges(_ http.ResponseWriter, r *http.Request) (any, error) {
	p := s.Store.Get().Parity
	if p == nil {
		return nil, errNoParity
	}
	if s.busy("parity") {
		return nil, errors.New("SnapRAID is busy; wait for it to finish")
	}
	return s.Parity.Diff(r.Context(), io.Discard, *p)
}

func (s *Server) busy(key string) bool { return s.Jobs.Busy(key) }

// parityJob runs SnapRAID and notes down how it went.
func (s *Server) parityJob(title string, slot func(*store.Parity) *store.Run, fn func(context.Context, io.Writer, store.Parity) error) (any, error) {
	p := s.Store.Get().Parity
	if p == nil {
		return nil, errNoParity
	}
	started := time.Now()
	note := func(fn func(*store.Parity)) error {
		return s.Store.Update(func(c *store.Config) error {
			if c.Parity != nil {
				fn(c.Parity)
			}
			return nil
		})
	}
	return s.Jobs.StartLong(title, "parity", func(ctx context.Context, w io.Writer) error {
		if slot != nil {
			if err := note(func(x *store.Parity) { *slot(x) = store.Run{Started: started, Status: "running"} }); err != nil {
				return err
			}
		}
		var err error
		if i := slices.IndexFunc(append(slices.Clone(p.Data), p.Parity...), func(x store.ParityDisk) bool { return x.Was != "" }); slot != nil && i >= 0 {
			// An update would take the files that aren't back yet for deleted ones.
			err = errors.New("a replaced disk isn't completely filled yet; continue that in Disk Protection first")
		} else {
			err = fn(ctx, w, *p)
		}
		run := store.Run{Started: started, Finished: time.Now(), Status: "done"}
		if err != nil {
			run.Status, run.Message = "failed", err.Error()
			if errors.As(err, &parity.TooMany{}) {
				run.Status = "blocked"
			}
		}
		if slot != nil {
			err = errors.Join(err, note(func(x *store.Parity) { *slot(x) = run }))
		}
		return err
	})
}

func syncRun(p *store.Parity) *store.Run  { return &p.Sync }
func scrubRun(p *store.Parity) *store.Run { return &p.Scrubbed }

func (s *Server) startSync(force bool) (any, error) {
	return s.parityJob("Updating parity", syncRun, func(ctx context.Context, w io.Writer, p store.Parity) error {
		started := time.Now()
		if err := s.Parity.Sync(ctx, w, p, force); err != nil {
			return err
		}
		return s.Store.Update(func(c *store.Config) error {
			if c.Parity != nil {
				c.Parity.Success = started
			}
			return nil
		})
	})
}

func (s *Server) setDamaged(on bool) error {
	return s.Store.Update(func(c *store.Config) error {
		if c.Parity != nil {
			c.Parity.Damaged = on
		}
		return nil
	})
}

func (s *Server) startScrub(all bool) (any, error) {
	return s.parityJob("Checking disks", scrubRun, func(ctx context.Context, w io.Writer, p store.Parity) error {
		err := s.Parity.Scrub(ctx, w, p, all)
		if errors.Is(err, parity.ErrDamaged) {
			return errors.Join(err, s.setDamaged(true))
		}
		return err
	})
}

func (s *Server) parityOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	switch r.PathValue("op") {
	case "sync":
		in, err := body[struct{ Force bool }](r)
		if err != nil {
			return nil, err
		}
		return s.startSync(in.Force)
	case "check":
		return s.startScrub(true)
	case "repair":
		return s.parityJob("Repairing", nil, func(ctx context.Context, w io.Writer, p store.Parity) error {
			if err := s.Parity.Repair(ctx, w, p); err != nil {
				return err
			}
			return s.setDamaged(false)
		})
	case "undelete":
		return s.parityJob("Bringing back deleted files", nil, s.Parity.Undelete)
	case "rebuild":
		in, err := body[struct{ Disks []store.ParityDisk }](r)
		if err != nil {
			return nil, err
		}
		return s.rebuild(r.Context(), in.Disks)
	}
	return nil, bad("unknown operation")
}

// rebuild fills new disks with what the lost ones held, and lets merged drives
// use them. With the same path as before, it goes on with an interrupted one.
func (s *Server) rebuild(ctx context.Context, lost []store.ParityDisk) (any, error) {
	cur := s.Store.Get().Parity
	if cur == nil {
		return nil, errNoParity
	}
	if s.busy("parity") {
		return nil, errors.New("SnapRAID is busy; wait for it to finish")
	}
	p := *cur
	p.Data, p.Parity = slices.Clone(cur.Data), slices.Clone(cur.Parity)
	names := []string{}
	for _, x := range lost {
		path := filepath.Clean(x.Path)
		for _, list := range [][]store.ParityDisk{p.Data, p.Parity} {
			for i := range list {
				d := &list[i]
				if d.Name != x.Name {
					continue
				}
				names = append(names, d.Name)
				if d.Path == path {
					continue
				}
				entries, err := os.ReadDir(s.Disks.Paths.Prefix + path)
				if err != nil {
					return nil, bad("there is no folder " + path)
				}
				if slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() != "lost+found" && e.Name() != files.Bin }) {
					return nil, bad(path + " already contains files; use an empty disk")
				}
				if d.Was == "" {
					d.Was = d.Path
				}
				d.Path = path
			}
		}
	}
	if len(names) == 0 || len(names) != len(lost) {
		return nil, bad("that disk isn't part of the protection")
	}
	same := p
	same.Data, same.Parity = slices.Clone(p.Data), slices.Clone(p.Parity)
	if err := s.Parity.Check(ctx, &p, &same); err != nil {
		return nil, err
	}
	if err := s.Parity.Save(p); err != nil {
		return nil, err
	}
	if err := s.Store.Update(func(c *store.Config) error { c.Parity = &p; return nil }); err != nil {
		return nil, err
	}
	return s.parityJob("Rebuilding "+strings.Join(names, " and "), nil, func(ctx context.Context, w io.Writer, p store.Parity) error {
		err := s.Parity.Rebuild(ctx, w, p, names)
		if err != nil && !errors.Is(err, parity.ErrIncomplete) {
			return err
		}
		for _, x := range p.Data {
			if x.Was != "" && slices.Contains(names, x.Name) {
				err = errors.Join(err, s.moveBranches(ctx, w, x.Was, x.Path))
			}
		}
		for _, x := range append(slices.Clone(p.Data), p.Parity...) {
			if x.Was == "" || !slices.Contains(names, x.Name) {
				continue
			}
			if gone, _ := s.Disks.Missing([]string{x.Was}); gone != "" { // the old disk needn't be expected at startup
				if ferr := s.Disks.ForgetMount(ctx, w, x.Was); ferr != nil {
					fmt.Fprintln(w, ferr)
				}
			}
		}
		return errors.Join(err, s.Store.Update(func(c *store.Config) error {
			if c.Parity != nil {
				for _, list := range [][]store.ParityDisk{c.Parity.Data, c.Parity.Parity} {
					for i := range list {
						if slices.Contains(names, list[i].Name) {
							list[i].Was = ""
						}
					}
				}
			}
			return nil
		}))
	})
}

// moveBranches points merged drives at the disk that took over from old.
func (s *Server) moveBranches(ctx context.Context, w io.Writer, old, path string) error {
	o, err := s.Disks.Overview(ctx)
	if err != nil {
		return err
	}
	for _, pool := range o.Pools {
		changed := false
		for i := range pool.Branches {
			b := &pool.Branches[i]
			if disks.Under(b.Path, old) {
				b.Path, changed = path+strings.TrimPrefix(b.Path, old), true
			}
		}
		if !changed {
			continue
		}
		if !pool.Managed {
			fmt.Fprintf(w, "The merged drive %s was set up by hand, so replace %s with %s in it yourself.\n", pool.Mountpoint, old, path)
			continue
		}
		fmt.Fprintf(w, "Switching the merged drive %s from %s to %s\n", pool.Mountpoint, old, path)
		if err := s.Disks.UpdatePool(ctx, w, disks.PoolRequest{Mountpoint: pool.Mountpoint, Branches: pool.Branches, Policy: pool.Policy, MinFree: pool.MinFree}); err != nil {
			return err
		}
	}
	return nil
}
