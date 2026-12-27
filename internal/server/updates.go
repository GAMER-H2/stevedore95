package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/term"
	"github.com/GAMER-H2/stevedore95/internal/updater"
)

// updates remembers what the last checks found.
type updates struct {
	checking sync.Mutex // one check of the system at a time
	mu       sync.Mutex
	view     updateView
	session  *term.Session // the upgrade of the system, also after its window was closed
}

type updateView struct {
	Version    string            `json:"version"`
	Package    string            `json:"package"` // set if a system package installed Stevedore95
	Failed     string            `json:"failed"`  // version that was undone
	Release    *updater.Release  `json:"release"`
	ReleaseAt  time.Time         `json:"releaseAt"`
	Manager    string            `json:"manager"`
	Managers   []string          `json:"managers"`
	Command    string            `json:"command"`
	Packages   []updater.Package `json:"packages"`
	PackagesAt time.Time         `json:"packagesAt"`
	Reboot     bool              `json:"reboot"`
	Upgrading  bool              `json:"upgrading"`
}

func (s *Server) updater(_ http.ResponseWriter, r *http.Request) (any, error) {
	c := s.Store.Get().Updater
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	v := s.updates.view
	v.Version, v.Package, v.Failed = s.Version, s.Updater.Package(r.Context()), s.Updater.Failed()
	v.Managers, v.Manager = s.Updater.Managers(), s.Updater.Pick(c.Manager)
	v.Command, v.Reboot, v.Upgrading = updater.Command(v.Manager), updater.RebootNeeded(), s.upgrading()
	if v.Packages == nil {
		v.Packages = []updater.Package{}
	}
	return v, nil
}

// upgrading must be called with updates.mu held.
func (s *Server) upgrading() bool { return s.updates.session != nil && s.updates.session.Running() }

func (s *Server) saveUpdater(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Manager string }](r)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(s.Updater.Managers(), in.Manager) {
		return nil, bad("this package manager isn't installed")
	}
	return nil, s.Store.Update(func(c *store.Config) error { c.Updater.Manager = in.Manager; return nil })
}

func (s *Server) updaterOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	switch r.PathValue("op") {
	case "release":
		rel, err := s.Updater.Latest(r.Context())
		if err != nil {
			return nil, err
		}
		s.updates.mu.Lock()
		s.updates.view.Release, s.updates.view.ReleaseAt = rel, time.Now()
		s.updates.mu.Unlock()
		return nil, nil
	case "packages":
		if !s.updates.checking.TryLock() {
			return nil, errors.New("a check is already running")
		}
		defer s.updates.checking.Unlock()
		s.updates.mu.Lock()
		running := s.upgrading()
		s.updates.mu.Unlock()
		if running || s.busy("apt") {
			return nil, errors.New("packages are being installed right now; check again afterwards")
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		list, err := s.Updater.Packages(ctx)
		if err == nil || len(list) > 0 {
			s.updates.mu.Lock()
			s.updates.view.Packages, s.updates.view.PackagesAt = list, time.Now()
			s.updates.mu.Unlock()
		}
		return nil, err
	case "install":
		return s.installUpdate(r)
	}
	return nil, bad("unknown operation")
}

func (s *Server) installUpdate(r *http.Request) (any, error) {
	if p := s.Updater.Package(r.Context()); p != "" {
		return nil, bad("Stevedore95 was installed as the package " + p + ", so it is updated together with the system")
	}
	s.updates.mu.Lock()
	rel, busy := s.updates.view.Release, s.upgrading()
	s.updates.mu.Unlock()
	if rel == nil || !rel.Newer {
		return nil, bad("there is no newer version; check for updates first")
	}
	// The restart would cut these off.
	if busy {
		return nil, errors.New("the system is being upgraded; wait for that to finish")
	}
	for _, j := range s.Jobs.List() {
		if j.Status == "running" {
			return nil, errors.New("wait for this to finish first: " + j.Title)
		}
	}
	return s.Jobs.Start("Updating Stevedore95 to "+rel.Version, "apt", func(ctx context.Context, w io.Writer) error { return s.Updater.Install(ctx, w, rel) })
}

// upgradeSession returns the running upgrade, or starts one.
func (s *Server) upgradeSession(size term.Size) (*term.Session, error) {
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	if s.upgrading() {
		return s.updates.session, nil
	}
	if s.busy("apt") {
		return nil, errors.New("packages are already being installed; wait for that to finish")
	}
	m := s.Updater.Pick(s.Store.Get().Updater.Manager)
	if m == "" {
		return nil, errors.New("no supported package manager was found")
	}
	t, err := term.Start(s.Updater.Upgrade(m), size)
	s.updates.session = t
	return t, err
}
