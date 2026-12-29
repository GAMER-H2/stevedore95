package hub

import (
	"context"
	"crypto/rand"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/docker"
)

// Suggestion is how an image could be set up. The maker's example is used if the description has one, and otherwise
// what is written into the image.
type Suggestion struct {
	Setup docker.Setup `json:"setup"`
	Web   int          `json:"web"` // the port in the container that has a web page, or 0
	// Variables are others that the description mentions.
	Variables []docker.Var `json:"variables"`
	// Compose is an example for an app that needs several containers.
	Compose string `json:"compose,omitempty"`
}

// Here are the values of this server that images often ask for.
type Here struct{ Zone, UID, GID string }

var (
	fences  = regexp.MustCompile("(?ms)^[ \t]*(?:```+|~~~+)[^\n]*\n(.*?)^[ \t]*(?:```+|~~~+)[ \t]*$")
	options = regexp.MustCompile(`(?:\s-e|--env)[ =]+["']?([A-Z][A-Z0-9_]{2,})=("[^"\n]*"|'[^'\n]*'|[^\s"'\x60\\]*)`)
	titles  = regexp.MustCompile("(?m)^#+[ \t]*`([A-Z][A-Z0-9_]{2,})`")
	system  = regexp.MustCompile(`^/(etc|dev|proc|sys|run|var/run|lib|usr)(/|$)`)
)

// examples are the compose files in a description.
func examples(readme string) []string {
	out := []string{}
	for _, m := range fences.FindAllStringSubmatch(strings.ReplaceAll(readme, "\r", ""), -1) {
		if strings.Contains(m[1], "services:") {
			out = append(out, strings.TrimSpace(m[1])+"\n")
		}
	}
	return out
}

// Suggest works out a setup for one version of an image.
func (c *Client) Suggest(ctx context.Context, name, version string, here Here) (Suggestion, error) {
	r, err := c.about(ctx, name)
	if err != nil {
		return Suggestion{}, err
	}
	t, err := c.tag(ctx, name, version)
	if err != nil {
		return Suggestion{}, err
	}
	digest := t.digest(c.Arch)
	if digest == "" {
		return Suggestion{}, errors.New("this image isn't made for the processor of this server")
	}
	out := Suggestion{Setup: docker.Setup{}, Variables: []docker.Var{}}
	base := path.Base(name)
	for _, text := range examples(r.Readme) {
		in, err := docker.ParseCompose([]byte(text))
		if err != nil {
			continue
		}
		for service, x := range in.Services {
			if image, _, _ := strings.Cut(path.Base(x.Image), ":"); image != base {
				continue
			}
			if len(in.Services) > 1 {
				if out.Compose == "" {
					out.Compose = text
				}
			} else if s, err := (docker.Source{Compose: text}).Setup(service); err == nil && out.Setup.Image == "" {
				out.Setup = s
			}
		}
	}
	s := &out.Setup
	s.Image = short(name) + ":" + version
	if s.Network != "host" {
		s.Network = ""
	}
	made, err := c.config(ctx, name, digest)
	if err != nil && len(s.Ports)+len(s.Volumes) == 0 {
		return Suggestion{}, err
	}
	*s = s.Plain()
	complete(s, made, here)
	out.Web = docker.GuessWebPort(s.Ports)
	have := map[string]bool{}
	for _, v := range s.Env {
		have[v.Key] = true
	}
	mention := func(key, value string) {
		if have[key] || len(out.Variables) >= 40 {
			return
		}
		have[key] = true
		if strings.ContainsAny(value, "<>$ ") || strings.Contains(strings.ToLower(value), "your") {
			value = ""
		}
		out.Variables = append(out.Variables, docker.Var{Key: key, Value: here.fill(key, value)})
	}
	for _, m := range options.FindAllStringSubmatch(r.Readme, -1) {
		mention(m[1], strings.Trim(m[2], `"'`))
	}
	for _, m := range titles.FindAllStringSubmatch(r.Readme, -1) {
		mention(m[1], "")
	}
	return out, nil
}

var (
	password = regexp.MustCompile(`(?i)passw(or)?d|secret`)
	noWord   = regexp.MustCompile(`(?i)^(|yes|no|true|false|\d|/.*)$`)
)

// fill is the value of a variable here. The passwords of examples are known to everyone, so there is a new one.
func (h Here) fill(key, value string) string {
	if password.MatchString(key) && !strings.HasSuffix(key, "_FILE") && !noWord.MatchString(value) {
		return rand.Text()[:20]
	}
	switch key {
	case "TZ":
		return h.Zone
	case "PUID":
		return h.UID
	case "PGID":
		return h.GID
	}
	return value
}

// complete turns an example into something that works here: folders inside the one of the app instead of made up ones,
// and everything the image says it needs.
func complete(s *docker.Setup, made config, here Here) {
	if len(s.Ports) == 0 {
		for p := range made.ExposedPorts {
			port, protocol, _ := strings.Cut(p, "/")
			s.Ports = append(s.Ports, docker.PortMap{Host: port, Container: port, Protocol: protocol})
		}
		slices.SortFunc(s.Ports, func(a, b docker.PortMap) int { return strings.Compare(a.Container+a.Protocol, b.Container+b.Protocol) })
	}
	targets, folders := []string{}, map[string]bool{}
	own := func(target string) string {
		p := "./" + strings.TrimLeft(path.Base(target), ".")
		if folders[p] {
			p = "./" + strings.ReplaceAll(strings.Trim(target, "/."), "/", "-")
		}
		folders[p] = true
		return p
	}
	for i := range s.Volumes {
		v := &s.Volumes[i]
		targets = append(targets, strings.TrimRight(v.Target, "/"))
		if !system.MatchString(v.Source) {
			v.Source = own(v.Target)
		}
	}
	for t := range made.Volumes {
		if t = strings.TrimRight(t, "/"); t != "" && !slices.Contains(targets, t) {
			s.Volumes = append(s.Volumes, docker.Mount{Source: own(t), Target: t})
		}
	}
	slices.SortStableFunc(s.Volumes, func(a, b docker.Mount) int { return strings.Compare(a.Target, b.Target) })
	for i := range s.Env {
		s.Env[i].Value = here.fill(s.Env[i].Key, s.Env[i].Value)
	}
}
