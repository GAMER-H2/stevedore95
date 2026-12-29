package server

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/docker"
)

func (s *Server) catalogWithDefaults() []catalog.App {
	media := s.Store.Get().Settings.MediaDir
	apps := slices.Clone(s.Catalog)
	for i := range apps {
		apps[i].Inputs = slices.Clone(apps[i].Inputs)
		for j := range apps[i].Inputs {
			in := &apps[i].Inputs[j]
			in.Default = strings.ReplaceAll(in.Default, "{{media}}", media)
		}
	}
	return apps
}

func (s *Server) install(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Name   string
		Values map[string]string
	}](r)
	if err != nil {
		return nil, err
	}
	apps := s.catalogWithDefaults()
	i := slices.IndexFunc(apps, func(a catalog.App) bool { return a.ID == r.PathValue("id") })
	if i < 0 {
		return nil, apiError{http.StatusNotFound, "no such app"}
	}
	app := apps[i]
	if in.Name == "" {
		in.Name = app.ID
	}
	used, err := s.Docker.UsedPorts(r.Context())
	if err != nil {
		return nil, err
	}
	markBusyPorts(app, in.Values, used)
	env, err := app.Env(in.Values, used)
	if err != nil {
		return nil, err
	}
	uid, gid := s.everyday()
	for _, i := range app.Inputs {
		path, given := in.Values[i.Key]
		if !given {
			path = i.Default
		}
		if i.Type == "path" && filepath.IsAbs(path) {
			if err := makeOwned(filepath.Clean(path), uid, gid); err != nil {
				return nil, err
			}
		}
	}
	env = "TZ='" + timezone() + "'\nPUID='" + uid + "'\nPGID='" + gid + "'\n" + env
	v, err := s.create(r.Context(), in.Name, app.Title, docker.Source{Compose: app.Compose, Env: env})
	if err != nil {
		return nil, err
	}
	return v, nil
}

// markBusyPorts adds ports held by programs outside Docker, or by containers on
// the host network, whose ports Docker doesn't list. Our own ports count too.
func markBusyPorts(app catalog.App, values map[string]string, used map[int]string) {
	for _, in := range app.Inputs {
		if in.Type != "port" {
			continue
		}
		v, ok := values[in.Key]
		if !ok {
			v = in.Default
		}
		p, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || p < 1 || p > 65535 || used[p] != "" {
			continue
		}
		if portBusy(p) {
			used[p] = "another program on this server"
		}
	}
}

func portBusy(p int) bool {
	l, err := net.Listen("tcp", ":"+strconv.Itoa(p))
	if err == nil {
		l.Close()
	}
	return errors.Is(err, syscall.EADDRINUSE)
}

// everyday is the account that apps run as if they can, rather than root.
func (s *Server) everyday() (uid, gid string) {
	if u, err := user.Lookup(s.Store.Get().Settings.TerminalUser); err == nil && u.Uid != "0" {
		return u.Uid, u.Gid
	}
	return "1000", "1000"
}

// ownFolders creates the missing folders that an app gets.
func (s *Server) ownFolders(st docker.Stack, list []docker.Mount) error {
	uid, gid := s.everyday()
	for _, v := range list {
		path := v.Source
		if strings.HasPrefix(path, ".") {
			path = filepath.Join(st.Dir, path)
		}
		if filepath.IsAbs(path) {
			if err := makeOwned(filepath.Clean(path), uid, gid); err != nil {
				return err
			}
		}
	}
	return nil
}

// makeOwned creates a missing folder for an app. Docker would create it too, but
// owned by root, and apps running as an ordinary account couldn't write to it.
func makeOwned(path, uid, gid string) error {
	missing := []string{}
	for p := path; ; p = filepath.Dir(p) {
		if _, err := os.Stat(p); err == nil {
			break
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		missing = append(missing, p)
	}
	if len(missing) == 0 { // it can be a file too
		return nil
	}
	if err := os.MkdirAll(path, 0o775); err != nil {
		return fmt.Errorf("can't create %s (is its disk mounted?): %w", path, err)
	}
	u, _ := strconv.Atoi(uid)
	g, _ := strconv.Atoi(gid)
	if os.Geteuid() != 0 {
		return nil
	}
	for _, p := range missing {
		if err := os.Chown(p, u, g); err != nil {
			return err
		}
	}
	return nil
}
