package server

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/hub"
)

func page(r *http.Request) int {
	n, _ := strconv.Atoi(r.FormValue("page"))
	return min(max(n, 1), 100)
}

func (s *Server) hubSearch(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.Hub.Search(r.Context(), r.FormValue("q"), page(r))
}

func (s *Server) hubBy(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.Hub.By(r.Context(), r.FormValue("who"), page(r))
}

func (s *Server) hubImage(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.Hub.Get(r.Context(), r.FormValue("name"))
}

type hubSetup struct {
	hub.Suggestion
	Networks []string `json:"networks"`
}

// hubSetup suggests how to set up an image, with ports that are still free.
func (s *Server) hubSetup(_ http.ResponseWriter, r *http.Request) (any, error) {
	uid, gid := s.everyday()
	out, err := s.Hub.Suggest(r.Context(), r.FormValue("name"), r.FormValue("tag"), hub.Here{Zone: timezone(), UID: uid, GID: gid})
	if err != nil {
		return nil, err
	}
	used, err := s.Docker.UsedPorts(r.Context())
	if err != nil {
		return nil, err
	}
	taken := []string{}
	for i := range out.Setup.Ports {
		p := &out.Setup.Ports[i]
		n, err := strconv.Atoi(p.Host)
		if err != nil || p.Protocol == "udp" {
			continue
		}
		for n < 65535 && (used[n] != "" || slices.Contains(taken, p.Host) || portBusy(n)) {
			if n++; n < 1024 {
				n += 8000 // 80 becomes 8081
			}
			p.Host = strconv.Itoa(n)
		}
		taken = append(taken, p.Host)
	}
	networks, err := s.Docker.Networks(r.Context())
	return hubSetup{out, networks}, err
}

// hubInstall sets up an image as an app.
func (s *Server) hubInstall(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Name, Title, Site string
		Web               int
		Scheme            string
		Setup             docker.Setup
	}](r)
	if err != nil {
		return nil, err
	}
	if !docker.ValidName.MatchString(in.Name) {
		return nil, bad("names use lowercase letters, numbers, - and _")
	}
	if in.Scheme != "https" {
		in.Scheme = "http"
	}
	if in.Title == "" {
		in.Title = in.Name
	}
	src, err := docker.NewSource(in.Name, docker.Meta{Title: in.Title, Website: in.Site, Web: docker.Web{Port: in.Web, Scheme: in.Scheme}}, in.Setup)
	if err != nil {
		return nil, err
	}
	used, err := s.Docker.UsedPorts(r.Context())
	if err != nil {
		return nil, err
	}
	if in.Setup.Network != "host" {
		if err := docker.FreePorts(in.Setup.Ports, nil, used, portBusy); err != nil {
			return nil, err
		}
	}
	st, err := s.Docker.Create(r.Context(), in.Name, src)
	if err != nil {
		return nil, err
	}
	return s.stackJob("Installing "+in.Title, st, func(ctx context.Context, w io.Writer) error {
		if err := s.ownFolders(st, in.Setup.Volumes); err != nil {
			return err
		}
		return s.Docker.Do(ctx, w, st, "up")
	})
}
