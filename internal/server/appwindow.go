package server

import (
	"cmp"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/appview"
	"github.com/GAMER-H2/stevedore95/internal/docker"
)

// appWindow says where a window on the desktop finds a page of an app, by its key or the default one. The window asks again as long as it is open.
func (s *Server) appWindow(_ http.ResponseWriter, r *http.Request) (any, error) {
	_, list, err := s.Docker.Snapshot(r.Context())
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(c docker.Container) bool { return c.Name == r.PathValue("name") })
	var web *docker.WebLink
	if i >= 0 {
		web = list[i].Link(r.FormValue("page"))
	}
	if web == nil {
		return nil, apiError{http.StatusNotFound, "this app has no web page"}
	}
	ask := appview.Ask{Name: list[i].Name, Desktop: "http://" + r.Host, Bind: web.Host}
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && ask.Bind == "" {
		ask.Bind = a.IP.String() // as reachable as the desktop, and no more
	}
	if first := list[i].Web; first != nil && (web.Port != first.Port || web.Host != first.Host) {
		ask.Name += ":" + strconv.Itoa(web.Port) // each finds again what it saved, whichever is opened first
	}
	ask.From, _, _ = net.SplitHostPort(r.RemoteAddr)
	if web.URL != "" {
		ask.Elsewhere = true
		ask.URL, err = url.Parse(web.URL)
	} else {
		ask.URL, err = url.Parse(cmp.Or(web.Scheme, "http") + "://" + appAddress(ask.Bind, strconv.Itoa(web.Port)) + "/" + strings.TrimPrefix(web.Path, "/"))
	}
	if err != nil {
		return nil, err
	}
	if r.TLS != nil {
		ask.Desktop, ask.Cert = "https://"+r.Host, s.TLS
	}
	return s.AppWindows.Open(r.Context(), ask)
}

// appAddress is where this server reaches an app. Some apps ask nobody on the server itself for a password, so they
// shouldn't see visitors of the window as that, unless they only listen there.
func appAddress(ip, port string) string {
	outside, inside := net.JoinHostPort(ip, port), net.JoinHostPort("127.0.0.1", port)
	answers := func(address string) bool {
		c, err := net.DialTimeout("tcp", address, time.Second)
		if err == nil {
			c.Close()
		}
		return err == nil
	}
	if ip == "" || (!answers(outside) && answers(inside)) {
		return inside
	}
	return outside
}
