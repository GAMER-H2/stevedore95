package server

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/agents"
	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/packages"
	"github.com/GAMER-H2/stevedore95/internal/programs"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/updater"
)

// updates remembers what the last checks found.
type updates struct {
	checking sync.Mutex // one check of the system at a time
	mu       sync.Mutex
	view     updateView
	auto     time.Time // the last check that started by itself
	failures int       // checks in a row that couldn't reach everything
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
	Packages   []packages.Update `json:"packages"`
	PackagesAt time.Time         `json:"packagesAt"`
	Reboot     bool              `json:"reboot"`
	Upgrading  bool              `json:"upgrading"`
	AppsAt     time.Time         `json:"appsAt"`
	Programs   []programs.Update `json:"programs"` // and themes
	Agents     []agents.Update   `json:"agents"`   // the programs of AI agents
	ProgramsAt time.Time         `json:"programsAt"`
	Every      int               `json:"every"` // hours between checks, or -1
}

func (s *Server) updater(_ http.ResponseWriter, r *http.Request) (any, error) {
	c := s.Store.Get().Updater
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	v := s.updates.view
	v.Version, v.Package, v.Failed = s.Version, s.Packages.Owner(r.Context(), s.Updater.Exe), s.Updater.Failed()
	v.Managers, v.Manager = s.Packages.Managers(), s.Packages.Pick(c.Manager)
	v.Command, v.Reboot, v.Upgrading = s.Packages.Command(v.Manager), s.Packages.RestartNeeded(), s.Updater.Upgrading()
	v.Every = every(c)
	if v.Packages == nil {
		v.Packages = []packages.Update{}
	}
	v.Programs, v.Agents = s.newPrograms(), s.newAgents()
	return v, nil
}

func (s *Server) saveUpdater(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct { // what is left out stays
		Manager string
		Every   int
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Every < -1 || in.Every > 24*30 {
		return nil, bad("check at least once a month, or only on request")
	}
	if in.Manager != "" && !slices.Contains(s.Packages.Managers(), in.Manager) {
		return nil, bad("this package manager isn't installed")
	}
	return nil, s.Store.Update(func(c *store.Config) error {
		c.Updater.Manager = cmp.Or(in.Manager, c.Updater.Manager)
		c.Updater.Every = cmp.Or(in.Every, c.Updater.Every)
		return nil
	})
}

func (s *Server) updaterOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	switch r.PathValue("op") {
	case "release":
		return nil, s.checkRelease(r.Context())
	case "packages":
		return nil, s.checkPackages(r.Context())
	case "programs":
		return nil, s.checkPrograms(r.Context())
	case "install":
		return s.installUpdate(r)
	}
	return nil, bad("unknown operation")
}

func (s *Server) checkRelease(ctx context.Context) error {
	rel, err := s.Updater.Latest(ctx)
	if err != nil {
		return err
	}
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	s.updates.view.Release, s.updates.view.ReleaseAt = rel, time.Now()
	return nil
}

func (s *Server) checkPackages(ctx context.Context) error {
	asked := time.Now()
	s.updates.checking.Lock() // waits for a check that is running
	defer s.updates.checking.Unlock()
	s.updates.mu.Lock()
	fresh := s.updates.view.PackagesAt.After(asked)
	s.updates.mu.Unlock()
	if fresh {
		return nil // that check has the answer
	}
	if s.Updater.Upgrading() || s.busy("packages") {
		return errors.New("packages are being installed right now; check again afterwards")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	list, err := s.Packages.Updates(ctx)
	if err == nil || len(list) > 0 {
		s.updates.mu.Lock()
		s.updates.view.Packages, s.updates.view.PackagesAt = list, time.Now()
		s.updates.mu.Unlock()
	}
	return err
}

func (s *Server) checkApps(ctx context.Context) ([]docker.UpdateStatus, error) {
	list, err := s.Docker.CheckUpdates(ctx)
	if err == nil {
		s.updates.mu.Lock()
		s.updates.view.AppsAt = time.Now()
		s.updates.mu.Unlock()
	}
	return list, err
}

func (s *Server) checkPrograms(ctx context.Context) error {
	list, err := s.Programs.Updates(ctx)
	agents, e := s.Agents.Updates(ctx)
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	s.updates.view.Programs, s.updates.view.Agents, s.updates.view.ProgramsAt = list, agents, time.Now()
	return errors.Join(err, e)
}

// newPrograms leaves out what was updated or removed since the check. The caller holds the lock.
func (s *Server) newPrograms() []programs.Update {
	out := []programs.Update{}
	have := s.Store.Get().Programs
	for _, u := range s.updates.view.Programs {
		if have[u.ID].Version == u.From {
			out = append(out, u)
		}
	}
	return out
}

func (s *Server) newAgents() []agents.Update {
	out := []agents.Update{}
	for _, u := range s.updates.view.Agents {
		if s.Agents.Version(u.ID) == u.From {
			out = append(out, u)
		}
	}
	return out
}

func every(c store.Updater) int { return cmp.Or(c.Every, 4) }

// CheckDue looks for updates if it is time: after a start, then every few hours,
// and sooner if something couldn't be reached.
func (s *Server) CheckDue(ctx context.Context, now time.Time) {
	wait := time.Duration(every(s.Store.Get().Updater)) * time.Hour
	s.updates.mu.Lock()
	if n := s.updates.failures; n > 0 {
		wait = min(wait, 15*time.Minute<<min(n-1, 10))
	}
	if wait < 0 || now.Sub(s.updates.auto) < wait {
		s.updates.mu.Unlock()
		return
	}
	s.updates.auto = now
	programsDue := now.Sub(s.updates.view.ProgramsAt) > 24*time.Hour // each one is downloaded, so not as often
	s.updates.mu.Unlock()
	_, apps := s.checkApps(ctx)
	err := errors.Join(apps, s.checkRelease(ctx), s.checkPackages(ctx))
	if programsDue { // an address that is gone for good is no reason to try everything again soon
		if err := s.checkPrograms(ctx); err != nil {
			log.Printf("looking for updates of programs: %v", err)
		}
	}
	if err != nil {
		log.Printf("looking for updates: %v", err)
	}
	s.updates.mu.Lock()
	if s.updates.failures++; err == nil {
		s.updates.failures = 0
	}
	s.updates.mu.Unlock()
}

// found is what the taskbar shows. The apps' updates come with the apps.
type found struct {
	Checked  bool   `json:"checked"`
	Release  string `json:"release"` // a newer version
	Programs int    `json:"programs"`
	Packages int    `json:"packages"`
	Security int    `json:"security"` // of those packages
	Reboot   bool   `json:"reboot"`
}

func (s *Server) found() *found {
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	v := &s.updates.view
	f := &found{Checked: !v.AppsAt.IsZero() || !v.ReleaseAt.IsZero() || !v.PackagesAt.IsZero(), Programs: len(s.newPrograms()) + len(s.newAgents()), Packages: len(v.Packages), Reboot: s.Packages.RestartNeeded()}
	if v.Release != nil && v.Release.Newer {
		f.Release = v.Release.Version
	}
	for _, p := range v.Packages {
		if p.Security {
			f.Security++
		}
	}
	return f
}

func (s *Server) installUpdate(r *http.Request) (any, error) {
	if p := s.Packages.Owner(r.Context(), s.Updater.Exe); p != "" {
		return nil, bad("Stevedore95 was installed as the package " + p + ", so it is updated together with the system")
	}
	s.updates.mu.Lock()
	rel := s.updates.view.Release
	s.updates.mu.Unlock()
	if rel == nil || !rel.Newer {
		return nil, bad("there is no newer version; check for updates first")
	}
	if err := s.mayStop(r, "update", optional[consent](r)); err != nil {
		return nil, err
	}
	if s.Updater.Upgrading() {
		return nil, errors.New("the system is being upgraded; wait for that to finish")
	}
	// The restart would cut these off.
	for _, j := range s.Jobs.List() {
		if j.Status == "running" {
			return nil, errors.New("wait for this to finish first: " + j.Title)
		}
	}
	if t := s.Agents.Busy(); t != "" {
		return nil, errors.New("wait for this agent to finish first, or stop it: " + t)
	}
	by := who(r)
	return s.Jobs.Start("Updating Stevedore95 to "+rel.Version, "packages", func(ctx context.Context, w io.Writer) error {
		tell := func(version string) {
			s.each(func(p *visitor) { p.send(note{"t": "updating", "version": version, "by": by.Name}) })
		}
		tell(rel.Version)
		err := s.Updater.Install(ctx, w, rel)
		if err != nil {
			tell("")
		}
		return err
	})
}

// upgrade returns the socket of the running upgrade, or starts one. A window that only came back never starts one.
func (s *Server) upgrade(back bool) (string, error) {
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	if back && !s.Updater.Upgrading() {
		return "", errors.New("this upgrade has ended")
	}
	if !s.Updater.Upgrading() && s.busy("packages") {
		return "", errors.New("packages are already being installed; wait for that to finish")
	}
	m := s.Packages.Pick(s.Store.Get().Updater.Manager)
	if m == "" {
		return "", errors.New("no supported package manager was found")
	}
	return s.Updater.Upgrade(s.Packages.Command(m))
}
