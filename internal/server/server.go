// Package server is the HTTP API and the web desktop.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/jobs"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/stats"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/term"
	"github.com/coder/websocket"
)

type Server struct {
	Store   *store.Store
	Docker  *docker.Service
	Disks   *disks.Manager
	Files   *files.Browser
	Jobs    *jobs.Manager
	Stats   *stats.Sampler
	Run     run.Runner
	Catalog []catalog.App
	Assets  fs.FS
	Icons   *IconCache
	Version string
	// HashCost is the bcrypt cost; 0 means the secure default. Tests lower it.
	HashCost int

	auth *auth
}

type apiError struct {
	status int
	msg    string
}

func (e apiError) Error() string { return e.msg }

func bad(msg string) error { return apiError{http.StatusBadRequest, msg} }

type handler func(w http.ResponseWriter, r *http.Request) (any, error)

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func wrap(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := h(w, r)
		if err == nil {
			if v == nil {
				v = map[string]bool{"ok": true}
			}
			reply(w, http.StatusOK, v)
			return
		}
		status := http.StatusUnprocessableEntity
		var ae apiError
		switch {
		case errors.As(err, &ae):
			status = ae.status
		case errors.Is(err, fs.ErrNotExist) || docker.IsNotFound(err):
			status = http.StatusNotFound
		case errors.Is(err, fs.ErrPermission):
			status = http.StatusForbidden
		case errors.Is(err, jobs.ErrBusy):
			status = http.StatusConflict
		}
		reply(w, status, map[string]string{"error": err.Error()})
	}
}

func body[T any](r *http.Request) (T, error) {
	var v T
	d := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	if err := d.Decode(&v); err != nil {
		return v, bad("bad request: " + err.Error())
	}
	return v, nil
}

func (s *Server) Handler() http.Handler {
	s.auth = newAuth(s.Store, s.HashCost)
	mux := http.NewServeMux()
	open := func(p string, h handler) { mux.HandleFunc(p, wrap(h)) }
	api := func(p string, h handler) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			if !s.auth.valid(bearer(r)) {
				reply(w, http.StatusUnauthorized, map[string]string{"error": "please log in"})
				return
			}
			wrap(h)(w, r)
		})
	}

	open("GET /api/session", s.session)
	open("POST /api/setup", s.setup)
	open("POST /api/login", s.login)
	api("POST /api/logout", func(_ http.ResponseWriter, r *http.Request) (any, error) { return nil, s.auth.logout(bearer(r)) })
	api("POST /api/password", s.password)
	api("POST /api/ticket", func(http.ResponseWriter, *http.Request) (any, error) {
		return map[string]string{"ticket": s.auth.ticket()}, nil
	})

	api("GET /api/settings", func(http.ResponseWriter, *http.Request) (any, error) { return s.Store.Get().Settings, nil })
	api("PUT /api/settings", s.saveSettings)
	api("GET /api/positions", func(http.ResponseWriter, *http.Request) (any, error) { return s.Store.Get().Positions, nil })
	api("PUT /api/positions", s.savePositions)

	api("GET /api/stats", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.Stats.Now(r.Context()), nil })
	api("GET /api/stats/history", func(http.ResponseWriter, *http.Request) (any, error) { return s.Stats.History(), nil })
	api("GET /api/system", s.system)
	api("POST /api/power", s.power)

	api("GET /api/apps", s.apps)
	api("POST /api/containers/{id}/{action}", s.containerAction)
	api("PUT /api/shortcuts/{name}", s.saveShortcut)
	api("POST /api/updates", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.Docker.CheckUpdates(r.Context()) })
	api("POST /api/stacks", s.createStack)
	api("GET /api/stacks/{name}", s.stackSource)
	api("PUT /api/stacks/{name}", s.saveStack)
	api("DELETE /api/stacks/{name}", s.removeStack)
	api("POST /api/stacks/{name}/{action}", s.stackAction)
	api("POST /api/prune", s.prune)

	api("GET /api/catalog", func(http.ResponseWriter, *http.Request) (any, error) { return s.catalogWithDefaults(), nil })
	api("POST /api/catalog/{id}", s.install)
	api("GET /api/icon", s.icon)

	api("GET /api/jobs", func(http.ResponseWriter, *http.Request) (any, error) { return s.Jobs.List(), nil })
	api("GET /api/jobs/{id}", s.job)

	api("GET /api/files", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.Files.List(r.FormValue("path")) })
	api("GET /api/files/text", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return s.Files.ReadText(r.FormValue("path"))
	})
	api("PUT /api/files/text", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		t, err := body[files.Text](r)
		if err != nil {
			return nil, err
		}
		return s.Files.WriteText(t)
	})
	api("POST /api/files/upload", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query() // the body is the file, so it must not be parsed as a form
		return nil, s.Files.Upload(q.Get("dir"), q.Get("name"), r.Body)
	})
	api("GET /api/files/image", s.image)
	api("POST /api/files/{op}", s.fileOp)
	mux.HandleFunc("GET /api/files/download", s.download)

	api("GET /api/disks", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.Disks.Overview(r.Context()) })
	api("GET /api/disks/health", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return s.Disks.Health(r.Context(), r.FormValue("device"))
	})
	api("POST /api/disks/{op}", s.diskOp)
	api("POST /api/tools/{name}", s.installTool)

	mux.HandleFunc("GET /api/terminal", s.terminal)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusNotFound, map[string]string{"error": "no such API"})
	})
	mux.Handle("/", s.static())
	return headers(mux)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; "+
			"img-src 'self' data: blob:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) static() http.Handler {
	fileServer := http.FileServerFS(s.Assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") { // names contain a content hash
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}

// --- session

func (s *Server) session(_ http.ResponseWriter, r *http.Request) (any, error) {
	c := s.Store.Get()
	return map[string]any{"setup": c.PasswordHash == "", "loggedIn": s.auth.valid(bearer(r)), "serverName": c.Settings.ServerName}, nil
}

type credentials struct{ Code, Password, Old string }

func (s *Server) attempt(r *http.Request, fn func(credentials) (string, error)) (any, error) {
	if s.auth.blocked(r) {
		return nil, apiError{http.StatusTooManyRequests, "too many attempts; wait five minutes"}
	}
	c, err := body[credentials](r)
	if err != nil {
		return nil, err
	}
	token, err := fn(c)
	if err != nil {
		s.auth.failed(r)
		return nil, err
	}
	return map[string]string{"token": token}, nil
}

func (s *Server) setup(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.attempt(r, func(c credentials) (string, error) { return s.auth.setup(c.Code, c.Password) })
}

func (s *Server) login(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.attempt(r, func(c credentials) (string, error) { return s.auth.login(c.Password) })
}

func (s *Server) password(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.attempt(r, func(c credentials) (string, error) { return s.auth.changePassword(c.Old, c.Password) })
}

// --- settings and system

var colour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (s *Server) saveSettings(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[store.Settings](r)
	if err != nil {
		return nil, err
	}
	in.ServerName = strings.TrimSpace(in.ServerName)
	if in.ServerName == "" || len(in.ServerName) > 40 {
		return nil, bad("enter a server name of up to 40 characters")
	}
	for _, p := range []*string{&in.StacksDir, &in.MediaDir} {
		if !filepath.IsAbs(*p) || filepath.Clean(*p) == "/" {
			return nil, bad("folders must be full paths such as /opt/stacks")
		}
		*p = filepath.Clean(*p)
	}
	if in.TerminalUser != "" {
		if _, err := user.Lookup(in.TerminalUser); err != nil {
			return nil, bad("there is no account called " + in.TerminalUser)
		}
	}
	if !colour.MatchString(in.Background) {
		return nil, bad("the background must be a colour such as #008080")
	}
	return in, s.Store.Update(func(c *store.Config) error { c.Settings = in; return nil })
}

func (s *Server) savePositions(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[map[string][2]int](r)
	if err != nil {
		return nil, err
	}
	if len(in) > 2000 {
		return nil, bad("too many icons")
	}
	return nil, s.Store.Update(func(c *store.Config) error { c.Positions = in; return nil })
}

func (s *Server) system(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := map[string]any{"system": stats.Describe(r.Context()), "version": s.Version, "root": os.Geteuid() == 0}
	info, err := s.Docker.Engine.Info(r.Context())
	if err != nil {
		out["dockerError"] = err.Error()
	} else {
		out["docker"] = info
	}
	return out, nil
}

func (s *Server) power(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Action string }](r)
	if err != nil {
		return nil, err
	}
	if in.Action != "reboot" && in.Action != "poweroff" {
		return nil, bad("unknown action")
	}
	for _, j := range s.Jobs.List() {
		if j.Status == "running" {
			return nil, errors.New("still busy: " + j.Title)
		}
	}
	log.Printf("%s requested from %s", in.Action, r.RemoteAddr)
	_, err = s.Run.Output(r.Context(), "systemctl", in.Action)
	return nil, err
}

// --- apps

func (s *Server) apps(_ http.ResponseWriter, r *http.Request) (any, error) {
	stacks, containers, err := s.Docker.Snapshot(r.Context())
	out := map[string]any{"stacks": stacks, "containers": containers}
	if err != nil {
		out["error"] = err.Error()
	}
	return out, nil
}

func (s *Server) containerAction(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, s.Docker.Engine.Action(r.Context(), r.PathValue("id"), r.PathValue("action"))
}

func (s *Server) saveShortcut(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[store.Shortcut](r)
	if err != nil {
		return nil, err
	}
	if in.URL != "" && !strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://") {
		return nil, bad("the web address must start with http:// or https://")
	}
	if in.Icon != "" && !validIcon(in.Icon) {
		return nil, bad("the icon must be a dashboard-icons name or an https:// address")
	}
	return nil, s.Store.Update(func(c *store.Config) error {
		if in == (store.Shortcut{}) {
			delete(c.Shortcuts, r.PathValue("name"))
		} else {
			c.Shortcuts[r.PathValue("name")] = in
		}
		return nil
	})
}

type stackBody struct {
	Name string
	docker.Source
	Deploy bool
}

func (s *Server) stackJob(title string, st docker.Stack, fn func(context.Context, io.Writer) error) (any, error) {
	return s.Jobs.Start(title, "stack:"+st.Name, fn)
}

func (s *Server) createStack(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[stackBody](r)
	if err != nil {
		return nil, err
	}
	return s.create(r.Context(), in.Name, in.Name, in.Source)
}

func (s *Server) create(ctx context.Context, name, title string, src docker.Source) (any, error) {
	st, err := s.Docker.Create(ctx, name, src)
	if err != nil {
		return nil, err
	}
	return s.stackJob("Installing "+title, st, func(ctx context.Context, w io.Writer) error { return s.Docker.Do(ctx, w, st, "up") })
}

func (s *Server) stackSource(_ http.ResponseWriter, r *http.Request) (any, error) {
	st, err := s.Docker.Stack(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	return s.Docker.Source(st)
}

func (s *Server) saveStack(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[stackBody](r)
	if err != nil {
		return nil, err
	}
	st, err := s.Docker.Stack(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	if err := s.Docker.SaveSource(r.Context(), st, in.Source); err != nil || !in.Deploy {
		return nil, err
	}
	return s.stackJob("Applying changes to "+st.Title, st, func(ctx context.Context, w io.Writer) error { return s.Docker.Do(ctx, w, st, "up") })
}

func (s *Server) removeStack(_ http.ResponseWriter, r *http.Request) (any, error) {
	st, err := s.Docker.Stack(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	del := r.FormValue("files") == "1"
	if del {
		if err := s.Files.Removable(st.Dir); err != nil {
			return nil, err
		}
	}
	return s.stackJob("Removing "+st.Title, st, func(ctx context.Context, w io.Writer) error { return s.Docker.Remove(ctx, w, st, del) })
}

var verbs = map[string]string{"up": "Starting", "stop": "Stopping", "restart": "Restarting", "down": "Taking down", "update": "Updating"}

func (s *Server) stackAction(_ http.ResponseWriter, r *http.Request) (any, error) {
	action := r.PathValue("action")
	if verbs[action] == "" {
		return nil, bad("unknown action")
	}
	st, err := s.Docker.Stack(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	return s.stackJob(verbs[action]+" "+st.Title, st, func(ctx context.Context, w io.Writer) error { return s.Docker.Do(ctx, w, st, action) })
}

func (s *Server) prune(http.ResponseWriter, *http.Request) (any, error) {
	return s.Jobs.Start("Deleting unused images", "prune", func(ctx context.Context, w io.Writer) error {
		return s.Run.Stream(ctx, w, "", "docker", "image", "prune", "--all", "--force")
	})
}

// --- store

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

func timezone() string {
	if raw, err := os.ReadFile("/etc/timezone"); err == nil && strings.TrimSpace(string(raw)) != "" {
		return strings.TrimSpace(string(raw))
	}
	if l, err := os.Readlink("/etc/localtime"); err == nil {
		if _, zone, ok := strings.Cut(l, "zoneinfo/"); ok {
			return zone
		}
	}
	return "Etc/UTC"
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
	env, err := app.Env(in.Values, used)
	if err != nil {
		return nil, err
	}
	// Apps that support it run as the everyday account rather than root.
	uid, gid := "1000", "1000"
	if u, err := user.Lookup(s.Store.Get().Settings.TerminalUser); err == nil && u.Uid != "0" {
		uid, gid = u.Uid, u.Gid
	}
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

// --- jobs

func (s *Server) job(_ http.ResponseWriter, r *http.Request) (any, error) {
	j := s.Jobs.Get(r.PathValue("id"))
	if j == nil {
		return nil, apiError{http.StatusNotFound, "that job is gone; Stevedore95 may have restarted"}
	}
	from, _ := strconv.Atoi(r.FormValue("from"))
	return j.View(from), nil
}

// --- files

func (s *Server) fileOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Path, Name, Dest string
		Paths            []string
	}](r)
	if err != nil {
		return nil, err
	}
	count := strconv.Itoa(len(in.Paths)) + " item(s)"
	switch op := r.PathValue("op"); op {
	case "mkdir":
		return nil, s.Files.Mkdir(in.Path, in.Name)
	case "rename":
		return nil, s.Files.Rename(in.Path, in.Name)
	case "delete":
		return s.Jobs.Start("Deleting "+count, "files", func(_ context.Context, w io.Writer) error { return s.Files.Delete(w, in.Paths) })
	case "copy", "move":
		verb := map[string]string{"copy": "Copying ", "move": "Moving "}[op]
		return s.Jobs.Start(verb+count, "files", func(ctx context.Context, w io.Writer) error {
			return s.Files.Transfer(ctx, w, in.Paths, in.Dest, op == "move")
		})
	}
	return nil, bad("unknown operation")
}

func attachment(name string) string {
	// RFC 5987 encoding covers every character a file name can contain.
	var b strings.Builder
	for _, c := range []byte(name) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_' {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)+256, 16)[1:]))
		}
	}
	return "attachment; filename*=UTF-8''" + b.String()
}

// download always sends an attachment: showing a server file as a page here
// would let it run scripts with the user's session.
func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	if !s.auth.redeem(r.FormValue("ticket")) {
		http.Error(w, "This download link has expired.", http.StatusForbidden)
		return
	}
	path, err := files.Clean(r.FormValue("path"))
	if err == nil {
		var st os.FileInfo
		if st, err = os.Stat(path); err == nil {
			switch {
			case st.IsDir():
				w.Header().Set("Content-Type", "application/zip")
				w.Header().Set("Content-Disposition", attachment(filepath.Base(path)+".zip"))
				if err := s.Files.Zip(w, path); err != nil {
					log.Printf("zip %s: %v", path, err)
					panic(http.ErrAbortHandler) // make the browser report a failed download
				}
				return
			case st.Mode().IsRegular():
				var f *os.File
				if f, err = os.Open(path); err == nil {
					defer f.Close()
					w.Header().Set("Content-Type", "application/octet-stream")
					w.Header().Set("Content-Disposition", attachment(filepath.Base(path)))
					http.ServeContent(w, r, "", st.ModTime(), f)
					return
				}
			default:
				err = errors.New("this isn't a regular file")
			}
		}
	}
	http.Error(w, err.Error(), http.StatusUnprocessableEntity)
}

const maxImage = 40 << 20

func (s *Server) image(w http.ResponseWriter, r *http.Request) (any, error) {
	path, err := files.Clean(r.FormValue("path"))
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxImage {
		return nil, errors.New("this picture is too large to preview")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": raw}, nil // base64; the page turns it into a blob
}

// --- disks

func (s *Server) diskOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	op := r.PathValue("op")
	job := func(title string, fn func(context.Context, io.Writer) error) (any, error) {
		return s.Jobs.Start(title, "disks", fn)
	}
	switch op {
	case "mount", "unmount":
		in, err := body[struct{ Device, Target string }](r)
		if err != nil {
			return nil, err
		}
		if op == "mount" {
			return job("Mounting "+in.Device, func(ctx context.Context, w io.Writer) error {
				return s.Disks.MountDevice(ctx, w, in.Device, in.Target)
			})
		}
		return job("Unmounting "+in.Device, func(ctx context.Context, w io.Writer) error { return s.Disks.Unmount(ctx, w, in.Device) })
	case "format":
		in, err := body[disks.FormatRequest](r)
		if err != nil {
			return nil, err
		}
		log.Printf("format %s requested from %s", in.Device, r.RemoteAddr)
		return job("Formatting "+in.Device, func(ctx context.Context, w io.Writer) error { return s.Disks.Format(ctx, w, in) })
	case "pool-create", "pool-update", "pool-remove":
		in, err := body[disks.PoolRequest](r)
		if err != nil {
			return nil, err
		}
		switch op {
		case "pool-create":
			return job("Creating pool "+in.Mountpoint, func(ctx context.Context, w io.Writer) error { return s.Disks.CreatePool(ctx, w, in) })
		case "pool-update":
			return job("Changing pool "+in.Mountpoint, func(ctx context.Context, w io.Writer) error { return s.Disks.UpdatePool(ctx, w, in) })
		}
		return job("Removing pool "+in.Mountpoint, func(ctx context.Context, w io.Writer) error { return s.Disks.RemovePool(ctx, w, in.Mountpoint) })
	}
	return nil, bad("unknown operation")
}

func (s *Server) installTool(_ http.ResponseWriter, r *http.Request) (any, error) {
	name := r.PathValue("name")
	if name != "mergerfs" && name != "smartmontools" {
		return nil, bad("unknown tool")
	}
	return s.Jobs.Start("Installing "+name, "apt", func(ctx context.Context, w io.Writer) error {
		if err := s.Run.Stream(ctx, w, "", "apt-get", "update"); err != nil {
			return err
		}
		return s.Run.Stream(ctx, w, "", "apt-get", "install", "-y", name)
	})
}

// --- terminal

var containerID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (s *Server) terminal(w http.ResponseWriter, r *http.Request) {
	if !s.auth.redeem(r.FormValue("ticket")) {
		http.Error(w, "please log in", http.StatusForbidden)
		return
	}
	id := r.FormValue("id")
	var cmd *exec.Cmd
	var err error
	switch kind := r.FormValue("kind"); {
	case kind == "host":
		cmd, err = term.HostShell(s.Store.Get().Settings.TerminalUser)
	case !containerID.MatchString(id):
		err = errors.New("bad container")
	case kind == "exec":
		cmd = exec.Command("docker", "exec", "-it", id, "sh", "-c", "command -v bash >/dev/null && exec bash || exec sh")
	case kind == "logs":
		cmd = exec.Command("docker", "logs", "--follow", "--tail", "500", id)
	default:
		err = errors.New("bad terminal")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ws, err := websocket.Accept(w, r, nil) // rejects other origins
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	cols, _ := strconv.ParseUint(r.FormValue("cols"), 10, 16)
	rows, _ := strconv.ParseUint(r.FormValue("rows"), 10, 16)
	if err := term.Serve(r.Context(), ws, cmd, term.Size{Cols: uint16(cols), Rows: uint16(rows)}); err != nil {
		ws.Close(websocket.StatusInternalError, "could not start: "+err.Error())
	}
}
