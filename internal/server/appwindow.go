package server

import (
	"cmp"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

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
	if web.URL != "" {
		ask.Elsewhere = true
		ask.URL, err = url.Parse(web.URL)
	} else {
		ask.URL, err = url.Parse(cmp.Or(web.Scheme, "http") + "://" + net.JoinHostPort(cmp.Or(web.Host, "127.0.0.1"), strconv.Itoa(web.Port)) + "/" + strings.TrimPrefix(web.Path, "/"))
	}
	if err != nil {
		return nil, err
	}
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && ask.Bind == "" {
		ask.Bind = a.IP.String() // as reachable as the desktop, and no more
	}
	if r.TLS != nil {
		ask.Desktop, ask.Cert = "https://"+r.Host, s.TLS
	}
	return s.AppWindows.Open(r.Context(), ask)
}
