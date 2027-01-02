// Package server is the HTTP API and the web desktop. routes.go lists every address; the other files hold one
// feature each.
package server

import (
	"cmp"
	"compress/gzip"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/agents"
	"github.com/GAMER-H2/stevedore95/internal/appview"
	"github.com/GAMER-H2/stevedore95/internal/backup"
	"github.com/GAMER-H2/stevedore95/internal/basics"
	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/desks"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/docs"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/hub"
	"github.com/GAMER-H2/stevedore95/internal/jobs"
	"github.com/GAMER-H2/stevedore95/internal/messages"
	"github.com/GAMER-H2/stevedore95/internal/network"
	"github.com/GAMER-H2/stevedore95/internal/packages"
	"github.com/GAMER-H2/stevedore95/internal/parity"
	"github.com/GAMER-H2/stevedore95/internal/power"
	"github.com/GAMER-H2/stevedore95/internal/procs"
	"github.com/GAMER-H2/stevedore95/internal/programs"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/sftp"
	"github.com/GAMER-H2/stevedore95/internal/shares"
	"github.com/GAMER-H2/stevedore95/internal/stats"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/tailscale"
	"github.com/GAMER-H2/stevedore95/internal/updater"
	"github.com/GAMER-H2/stevedore95/internal/viewer"
	"github.com/GAMER-H2/stevedore95/internal/watch"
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
	// Data is the settings folder. It also has the users' wallpapers and pictures, the system sounds and the icons.
	Data      string
	Shares    *shares.Service
	SFTP      *sftp.Service
	Backups   *backup.Service
	Parity    *parity.Service
	Packages  *packages.Service
	Updater   *updater.Service
	Programs  *programs.Service
	Viewer    *viewer.Service
	Tailscale *tailscale.Service
	Network   *network.Service
	Basics    *basics.Service
	Agents    *agents.Service
	Hub       *hub.Client
	// Desks are the sessions, Docs the texts open in Notepad, and Watch sees changes in folders. Handler makes them.
	Desks    *desks.Service
	Docs     *docs.Service
	Watch    *watch.Service
	live     live
	build    string // of the web files
	messages *messages.Service
	chats    chats
	// AppWindows shows Docker apps on the desktop.
	AppWindows appview.Service
	// TLS has the certificate, if the desktop uses HTTPS.
	TLS *tls.Config
	// Home finds the home folder of an account. Without it, the desktop has no files.
	Home      func(account string) (string, error)
	desktopMu sync.Mutex
	Version   string
	// Listening are the addresses of the desktop, such as ":80".
	Listening []string
	// HashCost is the bcrypt cost; 0 means the secure default. Tests lower it.
	HashCost int

	auth     *auth
	icons    *iconCache
	procs    procs.Lister
	media    mediaLinks
	started  int64
	lastSeen atomic.Int64
	leaving  atomic.Pointer[power.State]
	watch    watching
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
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, agents.ErrNone) || errors.Is(err, hub.ErrNone) || docker.IsNotFound(err):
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

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self' data:; frame-src 'self' http: https:; "+
			"img-src 'self' data: blob:; media-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) static() http.Handler {
	fileServer := http.FileServerFS(s.Assets)
	// Most files are only there compressed, which nearly every browser can read.
	packed := func(w http.ResponseWriter, r *http.Request) bool {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		f, err := s.Assets.Open(name + ".gz")
		if err != nil {
			return false
		}
		defer f.Close()
		h := w.Header()
		h.Set("Content-Type", cmp.Or(mime.TypeByExtension(path.Ext(name)), "application/octet-stream"))
		h.Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.Set("Content-Encoding", "gzip")
			if st, err := f.Stat(); err == nil {
				h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
			}
			io.Copy(w, f)
		} else if z, err := gzip.NewReader(f); err == nil {
			io.Copy(w, z)
		}
		return true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") { // names contain a content hash
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			w.Header().Set("Access-Control-Allow-Origin", "*") // the fonts, for programs in a frame
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if !packed(w, r) {
			fileServer.ServeHTTP(w, r)
		}
	})
}

// Leave tells open desktops why the server is going away, and waits long
// enough for them to hear it. With nobody watching it returns at once.
func (s *Server) Leave(state power.State) {
	s.leaving.Store(&state)
	if time.Since(time.UnixMilli(s.lastSeen.Load())) < 6*time.Second {
		time.Sleep(3 * time.Second)
	}
}
