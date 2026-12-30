package server

import (
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// mediaTypes are the only kinds of file the browser may load by address.
var mediaTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif",
	".bmp": "image/bmp", ".svg": "image/svg+xml", ".ico": "image/x-icon",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime", ".mkv": "video/x-matroska", ".ogv": "video/ogg", ".avi": "video/x-msvideo",
	".mp3": "audio/mpeg", ".flac": "audio/flac", ".wav": "audio/wav", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg", ".m4a": "audio/mp4", ".m4b": "audio/mp4", ".aac": "audio/aac", ".weba": "audio/webm",
	".pdf": "application/pdf",
}

// mediaType goes by the ending of the name, and then by what is in the file. Pictures with scripts are only shown if
// their name says what they are.
func mediaType(path string) string {
	if t := mediaTypes[strings.ToLower(filepath.Ext(path))]; t != "" {
		return t
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	start := make([]byte, 512)
	n, _ := io.ReadFull(f, start)
	t, _, _ := strings.Cut(http.DetectContentType(start[:n]), ";")
	for _, known := range mediaTypes {
		if t == known && t != "image/svg+xml" {
			return t
		}
	}
	return ""
}

const maxLinks = 2000

// mediaLinks are addresses for <img>, <video> and <audio>, which can't send the login
// token and ask for a file in many pieces. A link works as long as the login
// that made it, and only while that user may still read the file.
type mediaLinks struct {
	mu    sync.Mutex
	byID  map[string]mediaLink
	byKey map[mediaLink]string
}

type mediaLink struct {
	token     string // the login
	path      string
	version   string // so that a replaced file isn't taken from the browser's cache
	wallpaper bool   // from the user's own wallpaper folder
}

func (m *mediaLinks) add(l mediaLink) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.byKey[l]; ok {
		return id
	}
	if m.byID == nil || len(m.byID) >= maxLinks { // pages ask for a new link when one stops working
		m.byID, m.byKey = map[string]mediaLink{}, map[mediaLink]string{}
	}
	id := rand.Text()
	m.byID[id], m.byKey[l] = l, id
	return id
}

func (m *mediaLinks) get(id string) (mediaLink, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.byID[id]
	return l, ok
}

// mediaPath finds the file and checks that u may read it.
func (s *Server) mediaPath(u *store.User, path string, wallpaper bool) (string, error) {
	if wallpaper {
		return s.wallpaperShelf(u).path(path)
	}
	path, err := readable(u, path)
	if err == nil && mediaType(path) == "" {
		err = bad("this kind of file can't be shown here")
	}
	return path, err
}

func (s *Server) mediaLink(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Path, Wallpaper string }](r)
	if err != nil {
		return nil, err
	}
	l := mediaLink{token: bearer(r), path: in.Path}
	if in.Wallpaper != "" {
		l.path, l.wallpaper = in.Wallpaper, true
	}
	path, err := s.mediaPath(who(r), l.path, l.wallpaper)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, bad("this isn't a regular file")
	}
	l.version = fmt.Sprint(st.ModTime().UnixNano(), st.Size())
	return map[string]string{"url": "/api/media/" + s.media.add(l), "type": mediaType(path)}, nil
}

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	l, ok := s.media.get(r.PathValue("id"))
	u := s.auth.user(l.token)
	if !ok || u == nil {
		http.Error(w, "This link no longer works.", http.StatusForbidden)
		return
	}
	path, err := s.mediaPath(u, l.path, l.wallpaper)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.Error(w, "This file can't be read.", http.StatusNotFound)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.Error(w, "This file can't be read.", http.StatusNotFound)
		return
	}
	h := w.Header()
	h.Set("Content-Type", mediaType(path))
	h.Set("Cache-Control", "private, max-age=86400")
	// An SVG opened by its own address must not be able to run scripts here.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	http.ServeContent(w, r, "", st.ModTime().Truncate(time.Second), f)
}
