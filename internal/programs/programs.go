// Package programs adds programs that others made to the desktop. Each has a
// folder with a manifest (store.Manifest), and optionally scripts that build
// and remove it and a service that keeps running. docs/programs.md explains
// all of it to their authors.
package programs

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/themes"
)

type Service struct {
	Store *store.Store
	Run   run.Runner
	Has   func(program string) bool
	// Dir holds a folder for each program with app (its files), data (what it
	// saves, kept when it is updated) and run (its socket).
	Dir string
	// Private is a folder only this program can read. It holds what the pages of programs store.
	Private string
	Version string

	mu       sync.Mutex
	staged   map[string]staged
	services map[string]*process
}

type staged struct {
	dir, program string // the program's folder is inside dir
	manifest     store.Manifest
	source       string
	at           time.Time
}

func (s *Service) app(id string) string  { return filepath.Join(s.Dir, id, "app") }
func (s *Service) Data(id string) string { return filepath.Join(s.Dir, id, "data") }

// Script is shown before it runs.
type Script struct {
	Name string `json:"name"` // install or uninstall
	Text string `json:"text"`
}

// Look is what the installer shows before anything is changed.
type Look struct {
	Token    string         `json:"token"`
	Manifest store.Manifest `json:"manifest"`
	Source   string         `json:"source"`
	Scripts  []Script       `json:"scripts"`
	Account  string         `json:"account"` // that everything runs as
	Current  string         `json:"current"` // the installed version
	Other    string         `json:"other"`   // where the installed one came from, if that is different
}

// Look gets a program and checks it, but installs nothing yet.
func (s *Service) Look(ctx context.Context, source string) (*Look, error) {
	source = strings.TrimSpace(source)
	s.sweep()
	token := rand.Text()
	dir := filepath.Join(s.Dir, ".staged", token)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	program, err := fetch(ctx, source, dir)
	if err != nil {
		return nil, err
	}
	m, scripts, err := Inspect(program)
	if err != nil {
		return nil, err
	}
	if themes.Builtin(m.ID) {
		return nil, fmt.Errorf("%s is the ID of a theme that comes with Stevedore95; it needs another one", m.ID)
	}
	out := &Look{Token: token, Manifest: m, Source: source, Scripts: scripts, Account: "root"}
	if m.Theme != nil {
		out.Account = "" // nothing runs
	} else if !m.Root {
		a, err := s.account(false)
		if err != nil {
			return nil, err
		}
		out.Account = a.name
	}
	if old, ok := s.Store.Get().Programs[m.ID]; ok {
		out.Current = old.Version
		if old.Source != source {
			out.Other = old.Source
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.staged == nil {
		s.staged = map[string]staged{}
	}
	s.staged[token] = staged{dir, program, m, source, time.Now()}
	keep = true
	return out, nil
}

// Update is another version of an installed program at the address it came from.
type Update struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
}

// Updates looks at the addresses of all installed programs and themes. The error names those that didn't answer.
func (s *Service) Updates(ctx context.Context) ([]Update, error) {
	out := []Update{}
	var errs []error
	for _, p := range s.Store.Get().Programs {
		m, err := s.newest(ctx, p.Source)
		if err == nil && m.ID != p.ID {
			err = errors.New("another program is at its address now")
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p.Name, err))
		} else if m.Version != p.Version {
			out = append(out, Update{p.ID, p.Name, p.Version, m.Version})
		}
	}
	slices.SortFunc(out, func(a, b Update) int { return strings.Compare(a.ID, b.ID) })
	return out, errors.Join(errs...)
}

func (s *Service) newest(ctx context.Context, source string) (store.Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	a, err := parse(source)
	if err != nil {
		return store.Manifest{}, err
	}
	var program string
	if a.kind == "folder" { // no need for a copy
		program, err = locate(a.url, a.sub)
	} else {
		var dir string
		if dir, err = os.MkdirTemp("", "stevedore95-*"); err != nil {
			return store.Manifest{}, err
		}
		defer os.RemoveAll(dir)
		program, err = fetch(ctx, source, dir)
	}
	if err != nil {
		return store.Manifest{}, err
	}
	m, _, err := Inspect(program)
	return m, err
}

// Inspect checks the folder of a program.
func Inspect(dir string) (store.Manifest, []Script, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return store.Manifest{}, nil, err
	}
	defer root.Close()
	raw, err := root.ReadFile(store.ManifestFile)
	if err != nil {
		return store.Manifest{}, nil, err
	}
	m, err := store.ParseManifest(raw)
	if err != nil {
		return m, nil, err
	}
	need := []string{m.Icon, m.Install, m.Uninstall}
	if m.Window != nil {
		need = append(need, m.Window.Page)
	}
	if t := m.Theme; t != nil {
		if t.Base != "" && !themes.Builtin(t.Base) {
			return m, nil, fmt.Errorf("\"base\" must be one of the themes that come with Stevedore95: %s", strings.Join(themes.IDs, ", "))
		}
		for _, f := range []string{t.CSS, t.Title, t.Preview} {
			if f != "" && !strings.HasSuffix(f, ".css") && !themes.Picture(f) {
				return m, nil, fmt.Errorf("%s isn't a picture (SVG, PNG, WebP, JPEG or GIF)", f)
			}
		}
		need = append(need, t.CSS, t.Title, t.Preview)
		if st, err := root.Stat(cmp.Or(t.Icons, ".")); err != nil || !st.IsDir() {
			return m, nil, fmt.Errorf("the folder %s is missing in the theme", t.Icons)
		}
	}
	for _, f := range need {
		if f == "" {
			continue
		}
		if st, err := root.Stat(f); err != nil || !st.Mode().IsRegular() {
			return m, nil, fmt.Errorf("the file %s is missing in the program", f)
		}
	}
	scripts := []Script{}
	for _, x := range [][2]string{{"install", m.Install}, {"uninstall", m.Uninstall}} {
		if x[1] == "" {
			continue
		}
		raw, err := root.ReadFile(x[1])
		if err != nil {
			return m, nil, err
		}
		text := strings.ToValidUTF8(string(raw), "?")
		if len(text) > 256<<10 {
			return m, nil, fmt.Errorf("the script %s is too long to show it", x[1])
		}
		scripts = append(scripts, Script{x[0], text})
	}
	return m, scripts, nil
}

// sweep forgets programs that were looked at, but not installed.
func (s *Service) sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, x := range s.staged {
		if time.Since(x.at) > time.Hour {
			os.RemoveAll(x.dir)
			delete(s.staged, k)
		}
	}
}

// Take claims what was looked at, so that it can be installed once.
func (s *Service) Take(token string) (store.Manifest, func(context.Context, io.Writer) error, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, ok := s.staged[token]
	if !ok {
		return x.manifest, nil, errors.New("this took too long; enter the address again")
	}
	delete(s.staged, token)
	return x.manifest, func(ctx context.Context, w io.Writer) error {
		defer os.RemoveAll(x.dir)
		return s.install(ctx, w, x)
	}, nil
}

func (s *Service) install(ctx context.Context, w io.Writer, x staged) (err error) {
	m, id := x.manifest, x.manifest.ID
	acc, err := s.account(m.Root)
	if err != nil {
		return err
	}
	if len(m.Packages) > 0 {
		if err := s.packages(ctx, w, m.Packages); err != nil {
			return err
		}
	}
	old, updating := s.Store.Get().Programs[id]
	app, before := s.app(id), filepath.Join(s.Dir, id, "app.old")
	if err := os.MkdirAll(filepath.Join(s.Dir, id), 0o755); err != nil {
		return err
	}
	s.stop(id)
	os.RemoveAll(before)
	if err := os.Rename(app, before); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	defer func() {
		if err == nil {
			os.RemoveAll(before)
			return
		}
		os.RemoveAll(app)
		if !updating {
			os.RemoveAll(before)
			os.Remove(filepath.Join(s.Dir, id, "run"))
			os.Remove(s.Data(id)) // only if nothing was saved
			os.Remove(filepath.Join(s.Dir, id))
			return
		}
		if os.Rename(before, app) == nil {
			fmt.Fprintf(w, "Version %s is back.\n", old.Version)
			s.start(old)
		}
	}()
	if err := os.Rename(x.program, app); err != nil {
		return err
	}
	os.Chmod(app, 0o755)
	for _, d := range []string{s.Data(id), filepath.Join(s.Dir, id, "run")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return err
		}
	}
	for _, d := range []string{app, s.Data(id), filepath.Join(s.Dir, id, "run")} {
		if err := acc.own(d); err != nil {
			return err
		}
	}
	if m.Install != "" {
		fmt.Fprintf(w, "Running %s as %s\n", m.Install, acc.name)
		cmd := s.command(ctx, acc, m, script(filepath.Join(app, m.Install)))
		cmd.Env = append(cmd.Env, "OLD_VERSION="+old.Version)
		cmd.Stdout, cmd.Stderr = w, w
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("the program's install script failed: %w", err)
		}
	}
	p := store.Program{Manifest: m, Source: x.source, Installed: time.Now()}
	if err := s.Store.Update(func(c *store.Config) error {
		if c.Programs == nil {
			c.Programs = map[string]store.Program{}
		}
		c.Programs[id] = p
		return nil
	}); err != nil {
		return err
	}
	s.start(p)
	fmt.Fprintf(w, "%s %s is installed.\n", m.Name, m.Version)
	return nil
}

func (s *Service) packages(ctx context.Context, w io.Writer, names []string) error {
	if !s.Has("apt-get") {
		return errors.New("this program needs packages, and those can only be installed with apt: " + strings.Join(names, " "))
	}
	return errors.Join(s.Run.Stream(ctx, w, "", "apt-get", "update"), s.Run.Stream(ctx, w, "", "apt-get", append([]string{"install", "-y", "--no-install-recommends"}, names...)...))
}

// Remove takes a program away. Without data, what it saved stays for the next time.
func (s *Service) Remove(ctx context.Context, w io.Writer, id string, data bool) error {
	p, ok := s.Store.Get().Programs[id]
	if !ok {
		return ErrNone
	}
	s.stop(id)
	if p.Uninstall != "" {
		if acc, err := s.account(p.Root); err != nil {
			fmt.Fprintln(w, err)
		} else {
			fmt.Fprintf(w, "Running %s as %s\n", p.Uninstall, acc.name)
			cmd := s.command(ctx, acc, p.Manifest, script(filepath.Join(s.app(id), p.Uninstall)))
			cmd.Stdout, cmd.Stderr = w, w
			if err := cmd.Run(); err != nil {
				fmt.Fprintln(w, "The program's uninstall script failed:", err) // it still has to be possible to remove it
			}
		}
	}
	if err := s.Store.Update(func(c *store.Config) error {
		delete(c.Programs, id)
		return nil
	}); err != nil {
		return err
	}
	dirs := []string{"app", "app.old", "run"}
	if data || p.Theme != nil {
		dirs = append(dirs, "data")
		for _, f := range s.saved(id) {
			os.Remove(f)
		}
	}
	var errs []error
	for _, d := range dirs {
		errs = append(errs, os.RemoveAll(filepath.Join(s.Dir, id, d)))
	}
	os.Remove(filepath.Join(s.Dir, id)) // if it is empty
	fmt.Fprintf(w, "%s was removed.\n", p.Name)
	return errors.Join(errs...)
}

var ErrNone = errors.New("this program isn't installed")

// File opens a file of a program's page. Links can't lead out of its folder.
func (s *Service) File(p store.Program, name string) (*os.File, error) {
	root, err := os.OpenRoot(filepath.Join(s.app(p.ID), filepath.Dir(p.Window.Page)))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(name)
}

// Files opens the folder of a theme. Links can't lead out of it. Close it after use.
func (s *Service) Files(id string) (*os.Root, error) { return os.OpenRoot(s.app(id)) }

// Icon returns the picture of a program.
func (s *Service) Icon(id string) ([]byte, error) {
	p, ok := s.Store.Get().Programs[id]
	if !ok || p.Icon == "" {
		return nil, fs.ErrNotExist
	}
	root, err := os.OpenRoot(s.app(id))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(p.Icon)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 1<<20))
}

// --- what the page of a program saves, for each user

const maxSaved = 1 << 20

func (s *Service) savedFile(id, user string) string {
	return filepath.Join(s.Private, id+"."+user+".json")
}
func (s *Service) saved(id string) []string {
	list, _ := filepath.Glob(filepath.Join(s.Private, id+".*.json")) // an ID has no dot
	return list
}

func (s *Service) Saved(id, user string) ([]byte, error) {
	raw, err := os.ReadFile(s.savedFile(id, user))
	if errors.Is(err, fs.ErrNotExist) {
		return []byte("{}"), nil
	}
	return raw, err
}

func (s *Service) Save(id, user string, raw []byte) error {
	if len(raw) > maxSaved {
		return errors.New("a program can save up to 1 MB for each user")
	}
	if err := os.MkdirAll(s.Private, 0o700); err != nil {
		return err
	}
	return store.WriteFile(s.savedFile(id, user), raw, 0o600)
}

// Start prepares the folder and starts the services of all programs. They end with ctx.
func (s *Service) Start(ctx context.Context) {
	os.RemoveAll(filepath.Join(s.Dir, ".staged"))
	for _, p := range s.Store.Get().Programs {
		// An update that was cut off by a power cut.
		if old := filepath.Join(s.Dir, p.ID, "app.old"); exists(old) {
			os.RemoveAll(s.app(p.ID))
			os.Rename(old, s.app(p.ID))
		}
		s.start(p)
	}
	go func() {
		<-ctx.Done()
		s.stopAll()
	}()
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func (s *Service) stopAll() {
	s.mu.Lock()
	ids := []string{}
	for id := range s.services {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	slices.Sort(ids)
	var all sync.WaitGroup
	for _, id := range ids {
		all.Go(func() { s.stop(id) })
	}
	all.Wait()
}
