package docker

import (
	"context"
	"net"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

type Container struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Image   string   `json:"image"`
	State   string   `json:"state"`
	Status  string   `json:"status"`
	Health  string   `json:"health,omitempty"`
	Stack   string   `json:"stack,omitempty"`
	Service string   `json:"service,omitempty"`
	Title   string   `json:"title"`
	Icon    string   `json:"icon,omitempty"`
	Web     *WebLink `json:"web,omitempty"`  // the default page
	Page    string   `json:"page,omitempty"` // its key
	Pages   []Page   `json:"pages"`
	Ports   []string `json:"ports"`
	Hidden  bool     `json:"hidden"`
	Open    string   `json:"open,omitempty"` // see store.Shortcut
	Update  bool     `json:"update"`

	imageID string
	found   []Page // the pages without the user's changes
}

// WebLink is either a full URL, or a port on whatever address the browser used.
type WebLink struct {
	URL    string `json:"url,omitempty"`
	Scheme string `json:"scheme,omitempty"`
	Host   string `json:"host,omitempty"` // set when the port only listens on one address
	Port   int    `json:"port,omitempty"`
	Path   string `json:"path,omitempty"`
}

const (
	labelProject = "com.docker.compose.project"
	labelService = "com.docker.compose.service"
	labelFiles   = "com.docker.compose.project.config_files"
	labelDir     = "com.docker.compose.project.working_dir"
)

// view is a container as the desktop shows it. others finds more pages, given the main one, and can be nil.
func view(c engineContainer, meta *Meta, sc store.Shortcut, others func(engineContainer, *WebLink) (string, []Page)) Container {
	out := Container{ID: c.ID, Image: c.Image, State: c.State, Status: c.Status,
		Stack: c.Labels[labelProject], Service: c.Labels[labelService], Hidden: sc.Hidden, Open: sc.Open,
		Ports: []string{}, imageID: c.ImageID}
	if len(c.Names) > 0 {
		out.Name = strings.TrimPrefix(c.Names[0], "/")
	}
	for _, h := range []string{"unhealthy", "healthy", "health: starting"} {
		if strings.Contains(c.Status, "("+h+")") {
			out.Health = strings.TrimPrefix(h, "health: ")
			break
		}
	}
	for _, p := range c.Ports {
		s := strconv.Itoa(p.PrivatePort) + "/" + p.Type
		if p.PublicPort != 0 {
			s = strconv.Itoa(p.PublicPort) + " -> " + s
		}
		if !slices.Contains(out.Ports, s) { // IPv4 and IPv6 are listed separately
			out.Ports = append(out.Ports, s)
		}
	}
	sort.Strings(out.Ports)

	isMain := meta != nil && (meta.Web.Service == "" || meta.Web.Service == out.Service)
	out.Title, out.Icon = sc.Title, sc.Icon
	if isMain {
		out.Title, out.Icon = first(out.Title, meta.Title), first(out.Icon, meta.Icon)
	}
	out.Title = first(out.Title, out.Name)
	out.Icon = first(out.Icon, iconGuess(c.Image))

	var main *WebLink
	switch {
	case isMain && meta.Web.Port != 0:
		if port, host := publicPort(c, meta.Web); port != 0 {
			main = &WebLink{Scheme: first(meta.Web.Scheme, "http"), Host: host, Port: port, Path: meta.Web.Path}
		}
	case meta == nil || isMain && meta.Web.Published: // CasaOS sometimes leaves the port blank
		// Without metadata, guess from ports. With it, side containers stay link-free.
		main = guessWeb(c.Ports)
	}
	if main != nil {
		out.found = []Page{{Key: store.MainPage, WebLink: *main}}
	}
	if others != nil {
		name, more := others(c, main)
		if main != nil {
			out.found[0].Name = name
		}
		out.found = append(out.found, more...)
	}
	out.Pages, out.Page = resolve(out.found, sc)
	for i := range out.Pages {
		if out.Pages[i].Key == out.Page {
			out.Web = &out.Pages[i].WebLink
		}
	}
	return out
}

func first(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func iconGuess(ref string) string {
	if strings.HasPrefix(ref, "sha256:") {
		return ""
	}
	base := path.Base(ref)
	base, _, _ = strings.Cut(base, "@")
	base, _, _ = strings.Cut(base, ":")
	return base
}

// publicPort finds the app's port on the server, and the one address it listens
// on if it isn't open on all of them.
func publicPort(c engineContainer, w Web) (port int, host string) {
	for _, p := range c.Ports {
		if reachable(p) && (w.Published && p.PublicPort == w.Port || !w.Published && p.PrivatePort == w.Port) {
			return p.PublicPort, onlyHost(p)
		}
	}
	if w.Published || c.HostConfig.NetworkMode == "host" {
		return w.Port, ""
	}
	return 0, ""
}

func onlyHost(p Port) string {
	if ip := net.ParseIP(p.IP); ip == nil || ip.IsUnspecified() {
		return ""
	}
	return p.IP
}

func reachable(p Port) bool {
	ip := net.ParseIP(p.IP)
	return p.PublicPort != 0 && p.Type == "tcp" && (ip == nil || !ip.IsLoopback())
}

var (
	webPorts    = []int{80, 8080, 3000, 8000, 8443, 443, 5000, 8096, 9000, 8888}
	nonWebPorts = []int{21, 22, 25, 53, 139, 445, 853, 1433, 1883, 2222, 3306, 5432, 5672, 6379, 6881, 11211, 22000, 25565, 27017}
)

// guessWeb picks the published port most likely to serve a web page.
func guessWeb(ports []Port) *WebLink {
	best, bestRank := Port{}, 1<<30
	for _, p := range ports {
		if !reachable(p) || slices.Contains(nonWebPorts, p.PrivatePort) {
			continue
		}
		rank := slices.Index(webPorts, p.PrivatePort)
		if rank < 0 {
			rank = 1000 + p.PublicPort
		}
		if rank < bestRank {
			best, bestRank = p, rank
		}
	}
	if best.PublicPort == 0 {
		return nil
	}
	scheme := "http"
	if best.PrivatePort == 443 || best.PrivatePort == 8443 {
		scheme = "https"
	}
	return &WebLink{Scheme: scheme, Host: onlyHost(best), Port: best.PublicPort}
}

// UsedPorts lists TCP ports already published by containers.
func (s *Service) UsedPorts(ctx context.Context) (map[int]string, error) {
	list, err := s.Engine.list(ctx)
	if err != nil {
		return nil, err
	}
	used := map[int]string{}
	for _, c := range list {
		for _, p := range c.Ports {
			if p.PublicPort != 0 && len(c.Names) > 0 {
				used[p.PublicPort] = strings.TrimPrefix(c.Names[0], "/")
			}
		}
	}
	return used, nil
}
