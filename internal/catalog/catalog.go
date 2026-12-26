// Package catalog holds the apps offered by the store.
package catalog

import (
	"crypto/rand"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/docker"
)

type App struct {
	ID string `json:"id"`
	docker.Meta
	Images  []string `json:"images"`
	Compose string   `json:"compose"`
}

// Load reads every *.yaml file in fsys.
func Load(fsys fs.FS) ([]App, error) {
	files, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, err
	}
	apps := []App{}
	for _, f := range files {
		raw, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		c, err := docker.ParseCompose(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if c.Meta == nil {
			return nil, fmt.Errorf("%s has no x-stevedore95 block", f)
		}
		a := App{ID: strings.TrimSuffix(path.Base(f), ".yaml"), Meta: *c.Meta, Compose: string(raw), Images: []string{}}
		if a.Inputs == nil {
			a.Inputs = []docker.Input{}
		}
		for _, s := range c.Services {
			a.Images = append(a.Images, s.Image)
		}
		sort.Strings(a.Images)
		apps = append(apps, a)
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Title) < strings.ToLower(apps[j].Title) })
	return apps, nil
}

var pathRe = regexp.MustCompile(`^(\.?/)[^:'"\\\n\r$]*$`)

// Env checks the answers and turns them into a .env file. Passwords left empty
// are generated.
func (a App) Env(values map[string]string, used map[int]string) (string, error) {
	var b strings.Builder
	ports := []int{}
	for _, in := range a.Inputs {
		v, ok := values[in.Key]
		if !ok {
			v = in.Default
		}
		v = strings.TrimSpace(v)
		if v == "" && in.Type == "password" {
			v = secret()
		}
		if v == "" {
			return "", fmt.Errorf("%s is required", in.Label)
		}
		if strings.ContainsAny(v, "'\n\r\\") {
			return "", fmt.Errorf("%s can't contain quotes or backslashes", in.Label)
		}
		switch in.Type {
		case "port":
			p, err := strconv.Atoi(v)
			if err != nil || p < 1 || p > 65535 {
				return "", fmt.Errorf("%s must be a port from 1 to 65535", in.Label)
			}
			if who := used[p]; who != "" {
				return "", fmt.Errorf("port %d is already used by %s", p, who)
			}
			if slices.Contains(ports, p) {
				return "", fmt.Errorf("port %d is entered twice", p)
			}
			ports = append(ports, p)
		case "path":
			if !pathRe.MatchString(v) || slices.Contains(strings.Split(v, "/"), "..") {
				return "", fmt.Errorf("%s must be a full path such as /srv/media", in.Label)
			}
			if !strings.HasPrefix(v, "./") {
				v = filepath.Clean(v)
			}
		}
		fmt.Fprintf(&b, "%s='%s'\n", in.Key, v)
	}
	return b.String(), nil
}

func secret() string {
	return rand.Text() // 26 letters and digits
}
