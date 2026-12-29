package docker

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const sample = `# my media server
x-casaos:
  main: web
  port_map: "8096"

services:

  web:   # the main one
    image: ghcr.io/a/web:${VERSION}
    # restarts by itself
    restart: unless-stopped
    ports:
      - "${WEB_PORT}:8096"   # web page
      - 127.0.0.1:1900:1900/udp
      # - "8920:8920"
      - target: 7000
        published: "7001"
        protocol: tcp

    environment:
      - TZ=${TZ}
      - SECRET=${SECRET}
      - PRICE=5$$
      - HANDED
    volumes:
    - ./config:/config
    - ${MEDIA:-/srv}/films:/films:ro,z
    - type: tmpfs
      target: /tmp
    command: ["serve", "--name", "my server"]
    deploy:
      resources:
        limits:
          memory: 1.5G

  db:
    image: db:${VERSION}
    restart: always
    environment: {PASSWORD: "${SECRET}", MODE: fast}
    depends_on:
      init:
        condition: service_completed_successfully

  init: {image: "init:1"}
# the end
`

const sampleEnv = "# values\nVERSION='1.2'\nWEB_PORT=8096\nexport TZ=\"Europe/London\" # home\nSECRET='a$b'\n"

func open(t *testing.T, s Source, service string) Setup {
	t.Helper()
	x, err := s.Setup(service)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func TestSetupIsRead(t *testing.T) {
	got := open(t, Source{sample, sampleEnv}, "web")
	want := Setup{Image: "ghcr.io/a/web:1.2", Command: "serve --name 'my server'",
		Ports:   []PortMap{{"8096", "8096", "tcp", 1}, {"127.0.0.1:1900", "1900", "udp", 2}, {"7001", "7000", "tcp", 3}},
		Volumes: []Mount{{"./config", "/config", false, 1}, {"/srv/films", "/films", true, 2}},
		Env:     []Var{{"TZ", "Europe/London", 1}, {"SECRET", "a$b", 2}, {"PRICE", "5$", 3}, {"HANDED", "", 4}},
		Devices: []Device{}, Capabilities: []string{}, Memory: 1536}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if db := open(t, Source{sample, sampleEnv}, "db"); db.Env[0].Value != "a$b" || db.Env[1].Value != "fast" {
		t.Error(db.Env)
	}
}

// tight takes out what is only for the eye.
func tight(s string) string {
	out := []string{}
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.Join(strings.Fields(l), " "); !strings.HasPrefix(l, "# - ") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// changed lists the lines that differ.
func changed(a, b string) string {
	a, b = tight(a), tight(b)
	count, out := map[string]int{}, []string{}
	for l := range strings.SplitSeq(a, "\n") {
		count[l]++
	}
	for l := range strings.SplitSeq(b, "\n") {
		if count[l]--; count[l] < 0 {
			out = append(out, "+"+strings.TrimSpace(l))
		}
	}
	for l := range strings.SplitSeq(a, "\n") {
		if count[l] > 0 {
			count[l]--
			out = append(out, "-"+strings.TrimSpace(l))
		}
	}
	return strings.Join(out, "\n")
}

func TestSetupIsWritten(t *testing.T) {
	for _, x := range []struct {
		name, service string
		do            func(*Setup)
		compose, env  string
	}{
		{"nothing", "web", func(*Setup) {}, "", ""},
		{"a port from .env", "web", func(s *Setup) { s.Ports[0].Host = "9000" }, "+port_map: \"9000\"\n-port_map: \"8096\"", "+WEB_PORT='9000'\n-WEB_PORT=8096"},
		{"a port with an address", "web", func(s *Setup) { s.Ports[1].Host = "1901" }, "+- \"1901:1900/udp\"\n-- 127.0.0.1:1900:1900/udp", ""},
		{"a long port", "web", func(s *Setup) { s.Ports[2].Host = "7002" }, "+published: \"7002\"\n-published: \"7001\"", ""},
		{"one more port", "web", func(s *Setup) { s.Ports = append(s.Ports, PortMap{Host: "53", Container: "53", Protocol: "udp"}) }, "+- \"53:53/udp\"", ""},
		{"no ports", "web", func(s *Setup) { s.Ports = nil }, "-ports:\n-- \"${WEB_PORT}:8096\" # web page\n-- 127.0.0.1:1900:1900/udp\n-- target: 7000\n-published: \"7001\"\n-protocol: tcp", ""},
		{"the version, which db shares", "web", func(s *Setup) { s.Image = "ghcr.io/a/web:1.3" }, "", "+VERSION='1.3'\n-VERSION='1.2'"},
		{"another image", "web", func(s *Setup) { s.Image = "b:2" }, "+image: b:2\n-image: ghcr.io/a/web:${VERSION}", ""},
		{"a password", "web", func(s *Setup) { s.Env[1].Value = `it's "$5"` }, "", "+SECRET=\"it's \\\"\\$5\\\"\"\n-SECRET='a$b'"},
		{"a variable", "web", func(s *Setup) { s.Env[2].Value = "6$" }, "+- PRICE=6$$\n-- PRICE=5$$", ""},
		{"a variable that goes", "db", func(s *Setup) { s.Env = s.Env[:1] }, "+environment: {PASSWORD: \"${SECRET}\"}\n-environment: {PASSWORD: \"${SECRET}\", MODE: fast}", ""},
		{"a word that looks like something else", "db", func(s *Setup) { s.Env[1].Value = "no" }, "+environment: {PASSWORD: \"${SECRET}\", MODE: no}\n-environment: {PASSWORD: \"${SECRET}\", MODE: fast}", ""},
		{"a folder", "web", func(s *Setup) { s.Volumes[1].Source = "/mnt/films"; s.Volumes[1].ReadOnly = false }, "+- /mnt/films:/films:z\n-- ${MEDIA:-/srv}/films:/films:ro,z", ""},
		{"a volume", "web", func(s *Setup) { s.Volumes = append(s.Volumes, Mount{Source: "cache", Target: "/cache"}) }, "+- cache:/cache\n+volumes:\n+cache:", ""},
		{"memory", "web", func(s *Setup) { s.Memory = 512 }, "+memory: 512m\n-memory: 1.5G", ""},
		{"the rest", "db", func(s *Setup) {
			s.Memory, s.CPUs, s.Shares, s.Privileged, s.Capabilities, s.Hostname, s.Command = 256, 1.5, 512, true, []string{"net_admin"}, "db1", "run --fast"
			s.Devices = []Device{{Host: "/dev/dri"}}
		}, "+command: run --fast\n+hostname: db1\n+devices:\n+- /dev/dri:/dev/dri\n+cap_add:\n+- NET_ADMIN\n+privileged: true\n+mem_limit: 256m\n+cpus: \"1.5\"\n+cpu_shares: 512", ""},
		{"the network of the server", "db", func(s *Setup) { s.Network = "host" }, "+network_mode: host", ""},
		{"another network", "db", func(s *Setup) { s.Network = "proxy" }, "+networks:\n+- default\n+- proxy\n+networks:\n+proxy:\n+external: true", ""},
		{"a service on one line", "init", func(s *Setup) { s.Privileged = true }, "+init: {image: \"init:1\", privileged: true}\n-init: {image: \"init:1\"}", ""},
	} {
		src := Source{sample, sampleEnv}
		s := open(t, src, x.service)
		x.do(&s)
		out, err := src.With(x.service, s)
		if err != nil {
			t.Error(x.name, err)
			continue
		}
		if got := changed(sample, out.Compose); got != x.compose {
			t.Errorf("%s: the compose file changes by\n%s\nand not\n%s", x.name, got, x.compose)
		}
		if got := changed(sampleEnv, out.Env); got != x.env {
			t.Errorf("%s: .env changes by\n%s\nand not\n%s", x.name, got, x.env)
		}
		// And back.
		if x.name == "another network" {
			s.Network = ""
			if out, err = out.With(x.service, s); err != nil || open(t, out, x.service).Network != "" {
				t.Error("it stays in the network", err)
			}
		}
	}
}

func TestSharedValueIsntChangedByAccident(t *testing.T) {
	src := Source{"services:\n  a:\n    image: a\n    ports: [\"${P}:${P}\"]\n", "P=80\n"}
	s := open(t, src, "a")
	s.Ports[0].Host = "81"
	out, err := src.With("a", s)
	if err != nil || out.Env != src.Env || !strings.Contains(out.Compose, `"81:${P}"`) {
		t.Error(err, out)
	}
}

func TestSetupRefuses(t *testing.T) {
	src := Source{sample, sampleEnv}
	for name, do := range map[string]func(*Setup){
		"no image": func(s *Setup) { s.Image = "" }, "an odd image": func(s *Setup) { s.Image = "a b" },
		"port 0": func(s *Setup) { s.Ports[0].Host = "0" }, "a high port": func(s *Setup) { s.Ports[0].Container = "70000" }, "a word": func(s *Setup) { s.Ports[0].Host = "web" },
		"no target": func(s *Setup) { s.Volumes[0].Target = "" }, "a colon": func(s *Setup) { s.Volumes[0].Source = "/a:/b" },
		"twice": func(s *Setup) { s.Env[1].Key = "TZ" }, "no name": func(s *Setup) { s.Env[0].Key = "" }, "a device": func(s *Setup) { s.Devices = []Device{{Host: "dri"}} },
		"custom network": func(s *Setup) { s.Network = "custom" }, "little memory": func(s *Setup) { s.Memory = 2 },
	} {
		s := open(t, src, "web")
		do(&s)
		if _, err := src.With("web", s); err == nil {
			t.Error(name, "was taken")
		}
	}
	shared := Source{"x-a: &a\n  image: a\n  restart: always\nservices:\n  one: *a\n  two:\n    <<: *a\n    hostname: two\n", ""}
	s := open(t, shared, "one")
	s.Privileged = true
	if _, err := shared.With("one", s); !errors.Is(err, errByHand) {
		t.Error("an alias was changed:", err)
	}
	two := open(t, shared, "two")
	two.Image = "b"
	if out, err := shared.With("two", two); err != nil || two.Image != "b" || open(t, out, "one").Image != "a" {
		t.Error(out, err)
	}
}

func TestAutostart(t *testing.T) {
	src := Source{sample, sampleEnv}
	off, which, err := src.Autostart(false, nil)
	if err != nil || changed(sample, off.Compose) != "+restart: \"no\"\n+restart: \"no\"\n-restart: unless-stopped\n-restart: always" {
		t.Fatal(err, changed(sample, off.Compose))
	}
	if !reflect.DeepEqual(which, []string{"web", "db"}) {
		t.Error(which)
	}
	on, which, err := off.Autostart(true, map[string]bool{"db": true})
	if err != nil || !reflect.DeepEqual(which, []string{"web"}) || strings.Count(on.Compose, "unless-stopped") != 1 {
		t.Error(err, which, on.Compose)
	}
}

func TestNewSource(t *testing.T) {
	in := Setup{Image: "a/b:1", Ports: []PortMap{{Host: "81", Container: "80"}}, Volumes: []Mount{{Source: "./data", Target: "/data"}}, Env: []Var{{Key: "A", Value: "1$"}, {Key: "DB_PASSWORD", Value: "x'$y"}}}
	src, err := NewSource("b", Meta{Title: "B", Web: Web{Port: 80}}, in)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ParseCompose([]byte(src.Compose))
	if err != nil || c.Meta.Title != "B" || c.Meta.Web.Port != 80 || c.Meta.Web.Service != "b" || strings.Contains(src.Compose, "$y") || strings.Contains(src.Env, "A=") {
		t.Error(err, src)
	}
	if got := open(t, src, "b"); got.Env[1].Value != "x'$y" || got.Env[0].Value != "1$" || got.Ports[0].Host != "81" {
		t.Error(got)
	}
}

// TestLikeCompose compares how values are read with the real docker compose, which only looks at the files.
func TestLikeCompose(t *testing.T) {
	if exec.Command("docker", "compose", "version").Run() != nil {
		t.Skip("needs docker compose")
	}
	dir := t.TempDir()
	env := "A=plain # comment\nB='sin$gle # x'\nC=\"dou\\\"ble \\$A ${A}\\nnext\"\nexport D=x$A-${NONE:-de${A}f}\nE=\nF=\"two\nlines\"\nG=a#b\nH='it\\'s'\n"
	env = setDotenv(setDotenv(env, "I", `q'"\$A`), "J", "$A")
	compose := "services:\n  a:\n    image: a:${A}\n    environment:\n"
	want, _ := dotenv(env)
	for _, k := range strings.Split("A B C D E F G H I J", " ") {
		compose += "      " + k + ": \"${" + k + "}\"\n      " + k + "2: \"x${" + k + ":-none}y$$z${" + k + "-n}${" + k + ":+set}\"\n"
	}
	os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(compose), 0o600)
	os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600)
	cmd := exec.Command("docker", "compose", "config", "--format", "json")
	cmd.Dir = dir
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err, string(raw))
	}
	var out struct {
		Services map[string]struct {
			Image       string
			Environment map[string]string
		}
	}
	if err := yaml.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	got := open(t, Source{compose, env}, "a")
	if got.Image != out.Services["a"].Image {
		t.Error(got.Image, out.Services["a"].Image)
	}
	for _, v := range got.Env {
		if real := strings.ReplaceAll(out.Services["a"].Environment[v.Key], "$$", "$"); real != v.Value {
			t.Errorf("%s is %q, and docker compose says %q", v.Key, v.Value, real)
		}
	}
	if want["J"] != "$A" || want["I"] != `q'"\$A` {
		t.Error(want)
	}
}
