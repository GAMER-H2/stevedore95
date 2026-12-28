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
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/backup"
	"github.com/GAMER-H2/stevedore95/internal/basics"
	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/jobs"
	"github.com/GAMER-H2/stevedore95/internal/network"
	"github.com/GAMER-H2/stevedore95/internal/parity"
	"github.com/GAMER-H2/stevedore95/internal/power"
	"github.com/GAMER-H2/stevedore95/internal/procs"
	"github.com/GAMER-H2/stevedore95/internal/programs"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/shares"
	"github.com/GAMER-H2/stevedore95/internal/stats"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/tailscale"
	"github.com/GAMER-H2/stevedore95/internal/term"
	"github.com/GAMER-H2/stevedore95/internal/updater"
	"github.com/GAMER-H2/stevedore95/internal/viewer"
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
	// Wallpapers holds a folder of pictures and videos for each user.
	Wallpapers string
	// Pictures holds the picture of each user.
	Pictures string
	// Sounds is the folder of system sounds, shared by all users.
	Sounds    string
	Shares    *shares.Service
	Backups   *backup.Service
	Parity    *parity.Service
	Updater   *updater.Service
	Programs  *programs.Service
	Viewer    *viewer.Service
	Tailscale *tailscale.Service
	Network   *network.Service
	Basics    *basics.Service
	// Home finds the home folder of an account. Without it, the desktop has no files.
	Home      func(account string) (string, error)
	desktopMu sync.Mutex
	Version   string
	// Listening are the addresses of the desktop, such as ":80".
	Listening []string
	// HashCost is the bcrypt cost; 0 means the secure default. Tests lower it.
	HashCost int

	auth     *auth
	procs    procs.Lister
	media    mediaLinks
	started  int64
	lastSeen atomic.Int64
	leaving  atomic.Pointer[power.State]
	watch    watch
	updates  updates
	pages    pagePasses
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
	s.started = time.Now().UnixMilli()
	s.Disks.Needed = s.needed
	mux := http.NewServeMux()
	open := func(p string, h handler) { mux.HandleFunc(p, wrap(h)) }
	// anyone is every logged-in user; api is admins only, so a new route is
	// closed to limited users unless it is opened on purpose.
	anyone := func(p string, h handler) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			u, err := s.caller(r)
			if err != nil {
				wrap(func(http.ResponseWriter, *http.Request) (any, error) { return nil, err })(w, r)
				return
			}
			wrap(h)(w, withUser(r, u))
		})
	}
	api := func(p string, h handler) {
		anyone(p, func(w http.ResponseWriter, r *http.Request) (any, error) {
			if !who(r).IsAdmin() {
				return nil, forbidden("only admins can do that")
			}
			return h(w, r)
		})
	}

	open("GET /api/session", s.session)
	open("POST /api/setup", s.setup)
	open("POST /api/login", s.login)
	anyone("POST /api/logout", func(_ http.ResponseWriter, r *http.Request) (any, error) { return nil, s.auth.logout(bearer(r)) })
	anyone("POST /api/password", s.password)
	anyone("POST /api/ticket", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]string{"ticket": s.auth.ticket(who(r).ID)}, nil
	})

	anyone("GET /api/settings", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return settings{s.Store.Get().Settings, who(r).Prefs.Fill()}, nil
	})
	anyone("PUT /api/settings", s.saveSettings)
	anyone("GET /api/positions", func(_ http.ResponseWriter, r *http.Request) (any, error) { return who(r).Positions, nil })
	anyone("PUT /api/positions", s.savePositions)

	anyone("GET /api/wallpapers", s.wallpapers)
	anyone("POST /api/wallpapers", s.addWallpaper)
	anyone("POST /api/wallpapers/copy", s.copyWallpaper)
	anyone("DELETE /api/wallpapers/{name}", s.deleteWallpaper)
	anyone("GET /api/sounds", s.sounds)
	api("POST /api/sounds", s.addSound)
	api("POST /api/sounds/copy", s.copySounds)
	mux.HandleFunc("GET /api/sounds/{name}", s.sound)
	api("DELETE /api/sounds/{name}", s.deleteSound)
	anyone("POST /api/media", s.mediaLink)
	mux.HandleFunc("GET /api/media/{id}", s.serveMedia)
	anyone("GET /api/mines", s.mines)
	anyone("POST /api/mines", s.saveMines)

	anyone("GET /api/stats", s.statsNow)
	anyone("GET /api/stats/history", func(http.ResponseWriter, *http.Request) (any, error) { return s.Stats.History(), nil })
	anyone("GET /api/system", s.system)
	api("POST /api/power", s.power)

	anyone("GET /api/apps", s.apps)
	anyone("POST /api/containers/{id}/{action}", s.containerAction)
	api("PUT /api/shortcuts/{name}", s.saveShortcut)
	api("GET /api/updater", s.updater)
	api("PUT /api/updater", s.saveUpdater)
	api("POST /api/updater/{op}", s.updaterOp)
	api("POST /api/updates", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.checkApps(r.Context()) })
	api("POST /api/stacks", s.createStack)
	api("GET /api/stacks/{name}", s.stackSource)
	api("PUT /api/stacks/{name}", s.saveStack)
	api("DELETE /api/stacks/{name}", s.removeStack)
	api("POST /api/stacks/{name}/{action}", s.stackAction)
	api("POST /api/prune", s.prune)

	api("GET /api/catalog", func(http.ResponseWriter, *http.Request) (any, error) { return s.catalogWithDefaults(), nil })
	api("POST /api/catalog/{id}", s.install)
	anyone("GET /api/icon", s.icon)

	api("GET /api/users", s.users)
	api("POST /api/users", s.addUser)
	api("PUT /api/users/{id}", s.saveUser)
	api("DELETE /api/users/{id}", s.deleteUser)
	api("POST /api/users/{id}/transfer", s.transfer)
	anyone("PUT /api/users/{id}/picture", s.savePicture)
	anyone("DELETE /api/users/{id}/picture", s.deletePicture)

	anyone("GET /api/usage", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.Docker.Usage(r.Context()) })
	api("GET /api/processes", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.procs.List(r.Context()) })
	api("POST /api/processes/{pid}/end", s.endProcess)

	api("GET /api/jobs", func(http.ResponseWriter, *http.Request) (any, error) { return s.Jobs.List(), nil })
	anyone("GET /api/jobs/{id}", s.job)
	api("POST /api/jobs/{id}/stop", func(_ http.ResponseWriter, r *http.Request) (any, error) { return nil, s.Jobs.Stop(r.PathValue("id")) })

	anyone("GET /api/files", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		if err := allow(who(r), r.FormValue("path"), read); err != nil {
			return nil, err
		}
		return s.Files.List(r.FormValue("path"))
	})
	anyone("GET /api/files/disk", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		if err := allow(who(r), r.FormValue("path"), read); err != nil {
			return nil, err
		}
		disk, err := diskOf(r.FormValue("path"))
		return map[string]string{"disk": disk}, err
	})
	anyone("GET /api/desktop", s.desktop)
	anyone("GET /api/files/text", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		if err := allow(who(r), r.FormValue("path"), read); err != nil {
			return nil, err
		}
		return s.Files.ReadText(r.FormValue("path"))
	})
	anyone("PUT /api/files/text", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		t, err := body[files.Text](r)
		if err != nil {
			return nil, err
		}
		if err := allow(who(r), t.Path, write); err != nil {
			return nil, err
		}
		return s.Files.WriteText(t)
	})
	anyone("POST /api/files/upload", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query() // the body is the file, so it must not be parsed as a form
		if err := allow(who(r), q.Get("dir"), write); err != nil {
			return nil, err
		}
		return nil, s.Files.Upload(q.Get("dir"), q.Get("name"), r.Body)
	})
	anyone("POST /api/files/{op}", s.fileOp)
	mux.HandleFunc("GET /api/files/download", s.download)

	api("GET /api/disks", s.disks)
	api("PUT /api/disks/erasing", s.setErasing)
	api("GET /api/disks/health", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return s.Disks.Health(r.Context(), r.FormValue("device"), false)
	})
	api("POST /api/disks/{op}", s.diskOp)
	api("POST /api/tools/{name}", s.installTool)

	anyone("GET /api/shares", s.shares)
	api("PUT /api/shares", s.saveShare)
	api("DELETE /api/shares/{name}", s.deleteShare)
	anyone("POST /api/shares/password", s.sharePassword)
	api("POST /api/shares/{op}", s.shareOp)

	api("GET /api/computers", s.computers)
	api("POST /api/computers", s.addComputer)
	api("PUT /api/computers/{id}", s.saveComputer)
	api("DELETE /api/computers/{id}", s.deleteComputer)

	api("GET /api/backups", s.backups)
	api("PUT /api/backups", s.saveBackup)
	api("POST /api/backups/connect", s.connect)
	api("DELETE /api/backups/{id}", s.deleteBackup)
	api("GET /api/backups/{id}/versions", s.versions)
	api("POST /api/backups/{id}/{op}", s.backupOp)

	api("GET /api/parity", func(http.ResponseWriter, *http.Request) (any, error) {
		return map[string]any{"parity": s.Store.Get().Parity, "installed": s.Disks.Has("snapraid")}, nil
	})
	api("PUT /api/parity", s.saveParity)
	api("DELETE /api/parity", s.deleteParity)
	api("GET /api/parity/changes", s.parityChanges)
	api("POST /api/parity/{op}", s.parityOp)

	api("GET /api/alerts", s.alerts)
	api("PUT /api/alerts/notify", s.saveNotify)
	api("POST /api/alerts/{op}", s.alertOp)

	anyone("GET /api/programs", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.programViews(who(r)), nil })
	api("POST /api/programs/look", s.lookProgram)
	api("POST /api/programs/install", s.installProgram)
	api("DELETE /api/programs/{id}", s.removeProgram)
	api("GET /api/programs/{id}/log", s.programLog)
	anyone("POST /api/programs/{id}/open", s.openProgram)
	anyone("GET /api/programs/{id}/saved", s.programSaved)
	anyone("PUT /api/programs/{id}/saved", s.saveProgram)
	mux.HandleFunc("/program/{token}/{path...}", s.programPage)
	anyone("GET /api/themes", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.themeList(who(r).IsAdmin()), nil })
	open("GET /api/themes/{id}", s.theme) // also for the page to log on
	mux.HandleFunc("GET /themes/{id}/{stamp}/{path...}", s.themeFile)

	mux.HandleFunc("GET /api/terminal", s.terminal)
	mux.HandleFunc("GET /api/viewer/desk", s.viewerDesk)
	api("GET /api/welcome", s.welcome)
	api("PUT /api/welcome", s.saveWelcome)
	api("GET /api/basics", s.basics)
	api("POST /api/basics", s.doBasics)
	api("GET /api/network", s.network)
	api("POST /api/network/{op}", s.networkOp)
	mux.HandleFunc("GET /api/network/keep/{token}", s.keepAddress)
	api("GET /api/tailscale", s.tailscale)
	api("POST /api/tailscale/{op}", s.tailscaleOp)
	api("GET /api/viewer", func(http.ResponseWriter, *http.Request) (any, error) { return s.Viewer.Status(), nil })
	api("POST /api/viewer/run", s.viewerRun)
	api("DELETE /api/viewer/{id}", s.viewerEnd)
	api("POST /api/programs/{id}/start", s.startGraphical)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusNotFound, map[string]string{"error": "no such API"})
	})
	mux.Handle("/", s.static())
	return headers(mux)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; frame-src 'self'; "+
			"img-src 'self' data: blob:; media-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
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
			w.Header().Set("Access-Control-Allow-Origin", "*") // the fonts, for programs in a frame
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}

// --- session

func (s *Server) session(_ http.ResponseWriter, r *http.Request) (any, error) {
	c := s.Store.Get()
	u := s.auth.user(bearer(r))
	return map[string]any{"setup": len(c.Users) == 0, "naming": c.Unnamed() != nil, "loggedIn": u != nil, "user": s.public(u),
		"serverName": c.Settings.ServerName, "started": s.started}, nil
}

type credentials struct{ Code, Name, Password, Old string }

var errThrottled = apiError{http.StatusTooManyRequests, "too many attempts; wait five minutes"}

func (s *Server) attempt(r *http.Request, fn func(credentials) (string, error)) (any, error) {
	if s.auth.blocked(r) {
		return nil, errThrottled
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
	return s.attempt(r, func(c credentials) (string, error) { return s.auth.setup(c.Code, c.Name, c.Password) })
}

func (s *Server) login(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.attempt(r, func(c credentials) (string, error) {
		token, err := s.auth.login(c.Name, c.Password)
		if u := s.auth.user(token); err == nil && u != nil {
			s.sharingChanged() // the first login after an update can give the owner a name
			s.learn(u.ID, c.Password)
		}
		return token, err
	})
}

func (s *Server) password(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.attempt(r, func(c credentials) (string, error) {
		token, err := s.auth.changePassword(who(r).ID, c.Old, c.Password)
		if err == nil {
			s.learn(who(r).ID, c.Password)
		}
		return token, err
	})
}

// --- settings and system

var colour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// settings is what the Settings app sees: the server's, and the user's own.
type settings struct {
	store.Settings
	store.Prefs
}

func (s *Server) saveSettings(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[settings](r)
	if err != nil {
		return nil, err
	}
	if !colour.MatchString(in.Background) {
		return nil, bad("the background must be a colour such as #008080")
	}
	in.Prefs = in.Prefs.Fill()
	if err := in.Prefs.Check(); err != nil {
		return nil, bad(err.Error())
	}
	savePrefs := func(c *store.Config) error {
		u := c.User(who(r).ID)
		if u == nil {
			return errors.New("this account no longer exists")
		}
		u.Prefs = in.Prefs
		return nil
	}
	if !who(r).IsAdmin() { // only their own preferences
		in.Settings = s.Store.Get().Settings
		return in, s.Store.Update(savePrefs)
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
	if in.Sounds == nil {
		in.Sounds = s.Store.Get().Settings.Sounds
	} else if err := s.checkSounds(in.Sounds); err != nil {
		return nil, err
	}
	return in, s.Store.Update(func(c *store.Config) error { c.Settings = in.Settings; return savePrefs(c) })
}

func (s *Server) savePositions(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[map[string][2]int](r)
	if err != nil {
		return nil, err
	}
	if len(in) > 2000 {
		return nil, bad("too many icons")
	}
	return nil, s.Store.Update(func(c *store.Config) error {
		if u := c.User(who(r).ID); u != nil {
			u.Positions = in
		}
		return nil
	})
}

func (s *Server) system(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := map[string]any{"system": stats.Describe(r.Context()), "version": s.Version, "root": os.Geteuid() == 0, "timezone": timezone()}
	if who(r).IsAdmin() {
		out["listening"] = s.Listening
	}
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
	log.Printf("%s requested by %s from %s", in.Action, who(r).Name, r.RemoteAddr)
	_, err = s.Run.Output(r.Context(), "systemctl", in.Action)
	return nil, err
}

// --- power and processes

type nowReply struct {
	stats.Now
	Power   power.State `json:"power"`
	Started int64       `json:"started"` // changes when Stevedore95 restarts
	Alerts  int         `json:"alerts"`  // that an admin hasn't dismissed
	Updates *found      `json:"updates"` // for admins
}

func (s *Server) statsNow(_ http.ResponseWriter, r *http.Request) (any, error) {
	s.lastSeen.Store(time.Now().UnixMilli())
	state := power.Scheduled(power.ScheduleFile)
	if p := s.leaving.Load(); p != nil {
		state = *p
	}
	out := nowReply{Now: s.Stats.Now(r.Context()), Power: state, Started: s.started}
	if who(r).IsAdmin() {
		out.Alerts, out.Updates = int(s.watch.open.Load()), s.found()
	}
	return out, nil
}

// Leave tells open desktops why the server is going away, and waits long
// enough for them to hear it. With nobody watching it returns at once.
func (s *Server) Leave(state power.State) {
	s.leaving.Store(&state)
	if time.Since(time.UnixMilli(s.lastSeen.Load())) < 6*time.Second {
		time.Sleep(3 * time.Second)
	}
}

func (s *Server) endProcess(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Started int64
		Force   bool
	}](r)
	if err != nil {
		return nil, err
	}
	pid, err := strconv.ParseInt(r.PathValue("pid"), 10, 32)
	if err != nil {
		return nil, bad("bad process number")
	}
	log.Printf("end process %d requested by %s", pid, who(r).Name)
	return nil, procs.End(r.Context(), int32(pid), in.Started, in.Force)
}

// whileAdmin closes an open terminal soon after its user stops being an admin.
func (s *Server) whileAdmin(ctx context.Context, stop func(), id string) {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c := s.Store.Get()
			if u := c.User(id); u == nil || !u.IsAdmin() {
				stop()
				return
			}
		}
	}
}

// --- apps

func (s *Server) apps(_ http.ResponseWriter, r *http.Request) (any, error) {
	stacks, containers, err := s.Docker.Snapshot(r.Context())
	if !who(r).IsAdmin() { // no paths on the server, and nothing to manage
		for i := range stacks {
			stacks[i].Dir, stacks[i].Files, stacks[i].Managed, stacks[i].InStacks = "", []string{}, false, false
		}
	}
	out := map[string]any{"stacks": stacks, "containers": containers, "programs": s.programViews(who(r))}
	if err != nil {
		out["error"] = err.Error()
	}
	return out, nil
}

func (s *Server) containerAction(_ http.ResponseWriter, r *http.Request) (any, error) {
	if u := who(r); !u.IsAdmin() && (!u.RunApps || !slices.Contains([]string{"start", "stop", "restart"}, r.PathValue("action"))) {
		return nil, forbidden("your account can't do that; ask an admin")
	}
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
		return s.Run.Stream(ctx, w, "", "docker", "image", "prune", "--force") // untagged only: tagged images may be kept on purpose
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
	markBusyPorts(app, in.Values, used)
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
		l, err := net.Listen("tcp", ":"+strconv.Itoa(p))
		if err == nil {
			l.Close()
		} else if errors.Is(err, syscall.EADDRINUSE) {
			used[p] = "another program on this server"
		}
	}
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
		Keep             bool // mkdir: the folder may exist
	}](r)
	if err != nil {
		return nil, err
	}
	count := strconv.Itoa(len(in.Paths)) + " item(s)"
	op := r.PathValue("op")
	switch op {
	case "mkdir":
		err = allow(who(r), in.Path, write)
	case "rename":
		err = allow(who(r), in.Path, remove)
	case "delete":
		err = allowAll(who(r), in.Paths, remove)
	case "copy":
		err = errors.Join(allowAll(who(r), in.Paths, read), allow(who(r), in.Dest, write))
	case "move":
		err = errors.Join(allowAll(who(r), in.Paths, remove), allow(who(r), in.Dest, write))
	}
	if err != nil {
		return nil, errNoAccess
	}
	switch op {
	case "mkdir":
		return nil, s.Files.Mkdir(in.Path, in.Name, in.Keep)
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
	u := s.auth.redeem(r.FormValue("ticket"))
	if u == nil {
		http.Error(w, "This download link has expired.", http.StatusForbidden)
		return
	}
	path, err := files.Clean(r.FormValue("path"))
	if err == nil {
		err = allow(u, path, read)
	}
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

// --- terminal

var containerID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (s *Server) terminal(w http.ResponseWriter, r *http.Request) {
	u := s.auth.redeem(r.FormValue("ticket"))
	if u == nil || !u.IsAdmin() {
		http.Error(w, "please log in", http.StatusForbidden)
		return
	}
	id := r.FormValue("id")
	var cmd *exec.Cmd
	var err error
	switch kind := r.FormValue("kind"); {
	case kind == "upgrade":
	case kind == "host":
		cmd, err = term.HostShell(s.Store.Get().Settings.TerminalUser, s.Viewer.Env(u.ID))
	case kind == "program":
		var p store.Program
		if p, err = s.programTerminal(u, id); err == nil {
			if cmd, err = s.Programs.Shell(context.Background(), p, p.Terminal); err == nil {
				cmd.SysProcAttr.Setpgid = false // it gets a session of its own
				cmd.Env = append(append(cmd.Env, "TERM=xterm-256color"), s.Viewer.Env(u.ID)...)
			}
		}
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
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go s.whileAdmin(ctx, cancel, u.ID)
	size := term.Size{Cols: uint16(cols), Rows: uint16(rows)}
	if r.FormValue("kind") == "upgrade" {
		socket, err := s.upgrade()
		if err == nil {
			err = term.Join(ctx, ws, socket, size)
		}
		if err != nil {
			ws.Close(websocket.StatusInternalError, err.Error()[:min(len(err.Error()), 120)]) // the most a close can carry
		}
		return
	}
	if err := term.Serve(ctx, ws, cmd, size); err != nil {
		ws.Close(websocket.StatusInternalError, "could not start: "+err.Error())
	}
}
