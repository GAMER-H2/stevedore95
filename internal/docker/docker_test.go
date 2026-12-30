package docker

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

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
	v := view(c, meta, store.Shortcut{}, nil)
	if v.Title != "App" || v.Icon != "app" || v.Web == nil || v.Web.Port != 6000 || v.Web.Path != "/admin" {
		t.Fatalf("%+v %+v", v, v.Web)
	}
	c.Labels[labelService] = "db"
	if v := view(c, meta, store.Shortcut{}, nil); v.Title != "x-web-1" || v.Icon != "b" || v.Web != nil {
		t.Fatalf("side container: %+v", v)
	}
	if v := view(c, meta, store.Shortcut{Pages: []store.Page{{Key: "main", URL: "https://a.example"}}, Title: "Mine"}, nil); v.Web.URL != "https://a.example" || v.Title != "Mine" {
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

// Apps moved from CasaOS to the apps folder keep labels naming the old file.
func TestAppsFolderWinsOverStaleLabels(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "s95d-") // short, for the socket path
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	const compose = "name: crafty\nservices: {crafty: {image: x}}\n"
	old, current, other := root+"/casaos/crafty", root+"/stacks/crafty", root+"/dockge"
	for _, d := range []string{old, current, other} {
		os.MkdirAll(d, 0o755)
		os.WriteFile(d+"/compose.yaml", []byte(compose), 0o644)
	}
	l, err := net.Listen("unix", root+"/d.sock")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	label := func(name, dir string) engineContainer {
		return engineContainer{ID: name, Names: []string{"/" + name}, State: "running",
			Labels: map[string]string{labelProject: name, labelDir: dir, labelFiles: dir + "/compose.yaml"}}
	}
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode([]engineContainer{label("crafty", old), label("dockge", other)})
	}))
	st, err := store.Open(filepath.Join(root, "data"), store.Settings{StacksDir: root + "/stacks"})
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Engine: NewEngine(root + "/d.sock"), Store: st}
	for name, want := range map[string]string{"crafty": current, "dockge": other} {
		got, err := s.Stack(context.Background(), name)
		if err != nil || got.Dir != want || got.Files[0] != want+"/compose.yaml" || len(got.Containers) != 1 || !got.Managed {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}

func TestLinksFollowTheListeningAddress(t *testing.T) {
	tail := engineContainer{Ports: []Port{{"100.64.0.1", 8080, 8085, "tcp"}}}
	if w := view(tail, nil, store.Shortcut{}, nil).Web; w == nil || w.Host != "100.64.0.1" || w.Port != 8085 {
		t.Fatalf("one address: %+v", w)
	}
	all := engineContainer{Ports: []Port{{"0.0.0.0", 5000, 5000, "tcp"}, {"::", 5000, 5000, "tcp"}}}
	blank := &Meta{Web: Web{Published: true}} // CasaOS with an empty port_map
	if w := view(all, blank, store.Shortcut{}, nil).Web; w == nil || w.Host != "" || w.Port != 5000 {
		t.Fatalf("blank CasaOS port: %+v", w)
	}
}
