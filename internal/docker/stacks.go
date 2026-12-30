package docker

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
	"sort"
	"strings"
	"sync"

	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

type Service struct {
	Engine *Engine
	Run    run.Runner
	Store  *store.Store

	mu      sync.Mutex
	updates map[string]UpdateStatus // by container ID
	probes  map[string]*probe       // by container ID and port
}

// Stack is a compose project: found in the stacks folder, or running from anywhere.
type Stack struct {
	Name       string      `json:"name"`
	Title      string      `json:"title"`
	Icon       string      `json:"icon,omitempty"`
	Dir        string      `json:"dir"`
	Files      []string    `json:"files"`
	Managed    bool        `json:"managed"` // its compose file is readable here
	InStacks   bool        `json:"inStacks"`
	State      string      `json:"state"` // running, partial, stopped, down
	Update     bool        `json:"update"`
	Containers []Container `json:"containers"`
	meta       *Meta
}

var composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}

var ValidName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

func (s *Service) stacksDir() string { return s.Store.Get().Settings.StacksDir }

func findCompose(dir string) string {
	for _, n := range composeNames {
		p := filepath.Join(dir, n)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

// Snapshot returns every stack and every container. Stacks that are not running
// are still returned when Docker itself is unreachable, along with the error.
func (s *Service) Snapshot(ctx context.Context) ([]Stack, []Container, error) {
	cfg := s.Store.Get()
	list, derr := s.Engine.list(ctx)
	byName := map[string]*Stack{}

	for _, c := range list {
		name := c.Labels[labelProject]
		if name == "" || byName[name] != nil {
			continue
		}
		st := &Stack{Name: name, Dir: c.Labels[labelDir], Containers: []Container{}, Files: []string{}}
		if f := c.Labels[labelFiles]; f != "" {
			st.Files = strings.Split(f, ",")
		}
		byName[name] = st
	}
	entries, _ := os.ReadDir(cfg.Settings.StacksDir)
	for _, e := range entries {
		dir := filepath.Join(cfg.Settings.StacksDir, e.Name())
		file := findCompose(dir)
		if file == "" {
			continue
		}
		name := ProjectName(e.Name())
		if raw, err := os.ReadFile(file); err == nil {
			if c, err := ParseCompose(raw); err == nil && c.Name != "" && !strings.Contains(c.Name, "$") {
				name = c.Name
			}
		}
		if name == "" {
			continue
		}
		// A container's labels keep naming the file it was created from, even after
		// the app was moved here from CasaOS. The copy in the apps folder wins.
		if st := byName[name]; st == nil || !within(st.Files, cfg.Settings.StacksDir) {
			byName[name] = &Stack{Name: name, Dir: dir, Files: []string{file}, Containers: []Container{}}
		}
	}
	for _, st := range byName {
		st.Title = st.Name
		st.Managed = len(st.Files) > 0
		for _, f := range st.Files {
			raw, err := os.ReadFile(f)
			if err != nil {
				st.Managed = false
				break
			}
			if c, err := ParseCompose(raw); err == nil && c.Meta != nil && st.meta == nil {
				st.meta = c.Meta
				st.Title, st.Icon = first(c.Meta.Title, st.Name), c.Meta.Icon
			}
		}
		st.InStacks = filepath.Dir(st.Dir) == filepath.Clean(cfg.Settings.StacksDir)
	}

	containers := []Container{}
	s.mu.Lock()
	for _, c := range list {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		var meta *Meta
		st := byName[c.Labels[labelProject]]
		if st != nil {
			meta = st.meta
		}
		v := view(c, meta, cfg.Shortcuts[name], s.others)
		v.Update = s.updates[c.ID].Available
		containers = append(containers, v)
		if st != nil {
			st.Containers = append(st.Containers, v)
			st.Update = st.Update || v.Update
		}
	}
	for k := range s.probes {
		if id, _, _ := strings.Cut(k, ":"); derr == nil && !slices.ContainsFunc(list, func(c engineContainer) bool { return c.ID == id }) {
			delete(s.probes, k)
		}
	}
	s.mu.Unlock()
	sort.Slice(containers, func(a, b int) bool { return containers[a].Name < containers[b].Name })

	stacks := []Stack{}
	for _, st := range byName {
		up := 0
		for _, c := range st.Containers {
			if c.State == "running" {
				up++
			}
		}
		switch {
		case len(st.Containers) == 0:
			st.State = "down"
		case up == 0:
			st.State = "stopped"
		case up < len(st.Containers):
			st.State = "partial"
		default:
			st.State = "running"
		}
		if st.Icon == "" && len(st.Containers) == 1 {
			st.Icon = st.Containers[0].Icon
		}
		stacks = append(stacks, *st)
	}
	sort.Slice(stacks, func(a, b int) bool { return strings.ToLower(stacks[a].Title) < strings.ToLower(stacks[b].Title) })
	return stacks, containers, derr
}

func within(files []string, dir string) bool {
	return len(files) > 0 && !slices.ContainsFunc(files, func(f string) bool {
		return !strings.HasPrefix(filepath.Clean(f), filepath.Clean(dir)+"/")
	})
}

func (s *Service) Stack(ctx context.Context, name string) (Stack, error) {
	stacks, _, err := s.Snapshot(ctx)
	if i := slices.IndexFunc(stacks, func(st Stack) bool { return st.Name == name }); i >= 0 {
		return stacks[i], nil
	}
	if err != nil {
		return Stack{}, err
	}
	return Stack{}, notFound{"there is no app called " + name}
}

func composeArgs(st Stack, args ...string) []string {
	a := []string{"compose", "--ansi", "never", "--progress", "plain", "-p", st.Name, "--project-directory", st.Dir}
	for _, f := range st.Files {
		a = append(a, "-f", f)
	}
	return append(a, args...)
}

func (s *Service) compose(ctx context.Context, w io.Writer, st Stack, args ...string) error {
	return s.Run.Stream(ctx, w, "", "docker", composeArgs(st, args...)...)
}

func (s *Service) requireManaged(st Stack) error {
	if !st.Managed {
		return fmt.Errorf("the compose file for %s isn't readable on this server (%s)", st.Name, strings.Join(st.Files, ", "))
	}
	return nil
}

// Do runs a compose operation on a stack.
func (s *Service) Do(ctx context.Context, w io.Writer, st Stack, action string) error {
	if err := s.requireManaged(st); err != nil {
		return err
	}
	switch action {
	case "up":
		return s.compose(ctx, w, st, "up", "-d", "--remove-orphans")
	case "stop", "restart", "down":
		return s.compose(ctx, w, st, action)
	case "apply":
		// Only recreates containers whose image or settings changed. A stopped
		// app is recreated but left stopped.
		args := []string{"up", "-d", "--remove-orphans"}
		if st.State == "stopped" || st.State == "down" {
			args = []string{"up", "--no-start", "--remove-orphans"}
		}
		return s.compose(ctx, w, st, args...)
	case "update":
		if err := s.compose(ctx, w, st, "pull", "--ignore-buildable"); err != nil {
			return err
		}
		if err := s.Do(ctx, w, st, "apply"); err != nil {
			return err
		}
		s.mu.Lock()
		for _, c := range st.Containers {
			delete(s.updates, c.ID)
		}
		s.mu.Unlock()
		return nil
	}
	return fmt.Errorf("unknown action %q", action)
}

type Source struct {
	Compose string `json:"compose"`
	Env     string `json:"env"`
}

func (s *Service) Source(st Stack) (Source, error) {
	if err := s.requireManaged(st); err != nil {
		return Source{}, err
	}
	raw, err := os.ReadFile(st.Files[0])
	if err != nil {
		return Source{}, err
	}
	env, err := os.ReadFile(filepath.Join(st.Dir, ".env"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Source{}, err
	}
	return Source{string(raw), string(env)}, nil
}

// SaveSource validates with docker compose before replacing the files.
func (s *Service) SaveSource(ctx context.Context, st Stack, src Source) error {
	if err := s.requireManaged(st); err != nil {
		return err
	}
	composeMode, envMode := os.FileMode(0o644), os.FileMode(0o600)
	if fi, err := os.Stat(st.Files[0]); err == nil {
		composeMode = fi.Mode().Perm()
	}
	envPath := filepath.Join(st.Dir, ".env")
	oldEnv, envErr := os.ReadFile(envPath)
	if fi, err := os.Stat(envPath); err == nil {
		envMode = fi.Mode().Perm()
	}
	oldCompose, err := os.ReadFile(st.Files[0])
	if err != nil {
		return err
	}
	if err := store.WriteFile(st.Files[0], []byte(src.Compose), composeMode); err != nil {
		return err
	}
	if envErr == nil || src.Env != "" {
		err = store.WriteFile(envPath, []byte(src.Env), envMode)
	}
	if err == nil {
		err = s.validate(ctx, st)
	}
	if err == nil {
		return nil
	}
	// Put things back exactly as they were.
	restore := store.WriteFile(st.Files[0], oldCompose, composeMode)
	if envErr == nil {
		restore = errors.Join(restore, store.WriteFile(envPath, oldEnv, envMode))
	} else {
		os.Remove(envPath)
	}
	return errors.Join(fmt.Errorf("not saved: %w", err), restore)
}

func (s *Service) validate(ctx context.Context, st Stack) error {
	_, err := s.Run.Output(ctx, "docker", composeArgs(st, "config", "--quiet")...)
	return err
}

// Create makes a new stack folder. The folder is removed again if it doesn't validate.
func (s *Service) Create(ctx context.Context, name string, src Source) (Stack, error) {
	if !ValidName.MatchString(name) {
		return Stack{}, errors.New("names use lowercase letters, numbers, - and _")
	}
	stacks, _, derr := s.Snapshot(ctx)
	if derr != nil {
		return Stack{}, derr
	}
	if slices.ContainsFunc(stacks, func(st Stack) bool { return st.Name == name }) {
		return Stack{}, fmt.Errorf("an app called %s already exists", name)
	}
	if c, err := ParseCompose([]byte(src.Compose)); err != nil {
		return Stack{}, err
	} else if len(c.Services) == 0 {
		return Stack{}, errors.New("the compose file has no services")
	}
	root := s.stacksDir()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Stack{}, err
	}
	dir := filepath.Join(root, name)
	if err := os.Mkdir(dir, 0o755); errors.Is(err, fs.ErrExist) {
		return Stack{}, fmt.Errorf("the folder %s already exists", dir)
	} else if err != nil {
		return Stack{}, err
	}
	st := Stack{Name: name, Title: name, Dir: dir, Files: []string{filepath.Join(dir, "compose.yaml")}, Managed: true, InStacks: true, State: "down"}
	err := os.WriteFile(st.Files[0], []byte(src.Compose), 0o644)
	if err == nil && src.Env != "" {
		err = os.WriteFile(filepath.Join(dir, ".env"), []byte(src.Env), 0o600)
	}
	if err == nil {
		err = s.validate(ctx, st)
	}
	if err != nil {
		return Stack{}, errors.Join(err, os.RemoveAll(dir))
	}
	return st, nil
}

// Remove takes a stack down. deleteFiles also deletes its folder, and only ever
// a folder directly inside the stacks folder.
func (s *Service) Remove(ctx context.Context, w io.Writer, st Stack, deleteFiles bool) error {
	if deleteFiles && !st.InStacks {
		return fmt.Errorf("%s is outside the apps folder, so its files won't be deleted from here", st.Dir)
	}
	args := []string{"down", "--remove-orphans"}
	if deleteFiles {
		args = append(args, "--volumes")
	}
	if err := s.requireManaged(st); err != nil {
		return err
	}
	if err := s.compose(ctx, w, st, args...); err != nil || !deleteFiles {
		return err
	}
	fmt.Fprintf(w, "Deleting %s\n", st.Dir)
	return os.RemoveAll(st.Dir)
}
