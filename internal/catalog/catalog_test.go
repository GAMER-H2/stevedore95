package catalog_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	catalogfiles "github.com/GAMER-H2/stevedore95/catalog"
	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/docker"
)

func load(t *testing.T) []catalog.App {
	t.Helper()
	apps, err := catalog.Load(catalogfiles.Files)
	if err != nil {
		t.Fatal(err)
	}
	return apps
}

func TestCatalogIsConsistent(t *testing.T) {
	ports := map[string]string{}
	for _, a := range load(t) {
		if !docker.ValidName.MatchString(a.ID) || a.Title == "" || a.Icon == "" || a.Category == "" || a.Description == "" || !strings.HasPrefix(a.Website, "https://") {
			t.Errorf("%s: incomplete", a.ID)
		}
		c, _ := docker.ParseCompose([]byte(a.Compose))
		if _, ok := c.Services[a.Web.Service]; !ok {
			t.Errorf("%s: web service %q doesn't exist", a.ID, a.Web.Service)
		}
		known := []string{"TZ", "PUID", "PGID"}
		for _, in := range a.Inputs {
			if !slices.Contains([]string{"text", "password", "port", "path"}, in.Type) {
				t.Errorf("%s: %s has type %q", a.ID, in.Key, in.Type)
			}
			if !strings.Contains(a.Compose, "${"+in.Key+"}") {
				t.Errorf("%s: %s is asked for but not used", a.ID, in.Key)
			}
			if in.Type == "port" {
				if other := ports[in.Default]; other != "" {
					t.Errorf("%s and %s both default to port %s", a.ID, other, in.Default)
				}
				ports[in.Default] = a.ID
			}
			known = append(known, in.Key)
		}
		for _, m := range regexp.MustCompile(`\$\{(\w+)\}`).FindAllStringSubmatch(a.Compose, -1) {
			if !slices.Contains(known, m[1]) {
				t.Errorf("%s: %s is never set", a.ID, m[1])
			}
		}
	}
}

func TestEnv(t *testing.T) {
	a := catalog.App{Meta: docker.Meta{Inputs: []docker.Input{{Key: "PORT", Label: "Port", Type: "port", Default: "80"}, {Key: "DIR", Label: "Folder", Type: "path", Default: "/srv/x/"}, {Key: "PW", Label: "Password", Type: "password"}}}}
	env, err := a.Env(nil, nil)
	if err != nil || !regexp.MustCompile(`^PORT='80'\nDIR='/srv/x'\nPW='[A-Z2-7]{26}'\n$`).MatchString(env) {
		t.Fatalf("%q %v", env, err)
	}
	for name, v := range map[string]map[string]string{
		"quote": {"PW": "a'b"}, "newline": {"DIR": "/a\nX=1"}, "relative": {"DIR": "a"}, "parent": {"DIR": "/a/../etc"}, "extra option": {"DIR": "/a:ro"}, "bad port": {"PORT": "0"}, "empty": {"DIR": " "},
	} {
		if _, err := a.Env(v, nil); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := a.Env(nil, map[int]string{80: "nginx"}); err == nil || !strings.Contains(err.Error(), "nginx") {
		t.Fatalf("port clash: %v", err)
	}
}
