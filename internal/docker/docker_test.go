package docker

import "testing"

import "github.com/GAMER-H2/stevedore95/internal/store"

func TestGuessWeb(t *testing.T) {
	for _, c := range []struct {
		name  string
		ports []Port
		want  int
	}{
		{"prefers web ports", []Port{{"0.0.0.0", 9443, 9443, "tcp"}, {"0.0.0.0", 80, 8081, "tcp"}}, 8081},
		{"skips databases", []Port{{"0.0.0.0", 5432, 5432, "tcp"}}, 0},
		{"skips loopback", []Port{{"127.0.0.1", 80, 80, "tcp"}}, 0},
		{"skips udp and unpublished", []Port{{"0.0.0.0", 80, 80, "udp"}, {"", 80, 0, "tcp"}}, 0},
	} {
		got := 0
		if w := guessWeb(c.ports); w != nil {
			got = w.Port
		}
		if got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestViewUsesMetadata(t *testing.T) {
	c := engineContainer{Names: []string{"/x-web-1"}, Image: "ghcr.io/a/b:1", Labels: map[string]string{labelService: "web"}, Ports: []Port{{"0.0.0.0", 5000, 6000, "tcp"}}}
	meta := &Meta{Title: "App", Icon: "app", Web: Web{Service: "web", Port: 5000, Path: "/admin"}}
	v := view(c, meta, store.Shortcut{})
	if v.Title != "App" || v.Icon != "app" || v.Web == nil || v.Web.Port != 6000 || v.Web.Path != "/admin" {
		t.Fatalf("%+v %+v", v, v.Web)
	}
	c.Labels[labelService] = "db"
	if v := view(c, meta, store.Shortcut{}); v.Title != "x-web-1" || v.Icon != "b" || v.Web != nil {
		t.Fatalf("side container: %+v", v)
	}
	if v := view(c, meta, store.Shortcut{URL: "https://a.example", Title: "Mine"}); v.Web.URL != "https://a.example" || v.Title != "Mine" {
		t.Fatalf("override: %+v", v)
	}
}

func TestCasaOSMetadata(t *testing.T) {
	c, err := ParseCompose([]byte("services: {plex: {image: plex}}\nx-casaos:\n  main: plex\n  port_map: \"32400\"\n  index: /web\n  scheme: http\n  title: {en_us: Plex}\n  icon: https://x/y.png\n"))
	if err != nil || c.Meta == nil || c.Meta.Title != "Plex" || c.Meta.Web.Port != 32400 || !c.Meta.Web.Published || c.Meta.Web.Service != "plex" {
		t.Fatalf("%+v %v", c.Meta, err)
	}
}

func TestProjectName(t *testing.T) {
	if got := ProjectName("_My App.v2"); got != "myappv2" {
		t.Fatal(got)
	}
}
