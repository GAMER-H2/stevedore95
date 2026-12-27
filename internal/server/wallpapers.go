package server

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// Limits, because wallpapers are kept on the system disk.
const (
	maxWallpaper  = 500 << 20
	maxWallpapers = 2 << 30 // per user
)

var wallpaperTypes = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".bmp", ".svg", ".mp4", ".m4v", ".webm"}

type wallpaper struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// wallpaperDir is where a user's own wallpapers are.
func (s *Server) wallpaperDir(u *store.User) string { return filepath.Join(s.Wallpapers, u.ID) }

func wallpaperName(n string) error {
	if n == "" || len(n) > 200 || n != filepath.Base(n) || strings.HasPrefix(n, ".") || strings.ContainsAny(n, "/\x00") {
		return bad("that file name can't be used")
	}
	if !slices.Contains(wallpaperTypes, strings.ToLower(filepath.Ext(n))) {
		return bad("wallpapers can be PNG, JPG, GIF, WebP, AVIF, BMP, SVG, MP4 or WebM files")
	}
	return nil
}

func (s *Server) wallpapers(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.listWallpapers(who(r))
}

func (s *Server) listWallpapers(u *store.User) ([]wallpaper, error) {
	out := []wallpaper{}
	entries, err := os.ReadDir(s.wallpaperDir(u))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && wallpaperName(e.Name()) == nil {
			out = append(out, wallpaper{e.Name(), info.Size()})
		}
	}
	return out, nil
}

// addWallpaper stores the request body. The original name is kept if it is free.
func (s *Server) addWallpaper(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.keepWallpaper(who(r), r.URL.Query().Get("name"), r.Body)
}

// copyWallpaper takes a file that is already on the server.
func (s *Server) copyWallpaper(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Path string }](r)
	if err != nil {
		return nil, err
	}
	path, err := files.Clean(in.Path)
	if err == nil {
		err = allow(who(r), path, read)
	}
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
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return s.keepWallpaper(who(r), filepath.Base(path), f)
}

func (s *Server) keepWallpaper(u *store.User, name string, from io.Reader) (any, error) {
	if err := wallpaperName(name); err != nil {
		return nil, err
	}
	have, err := s.listWallpapers(u)
	if err != nil {
		return nil, err
	}
	room := int64(maxWallpapers)
	for _, w := range have {
		room -= w.Size
	}
	limit := min(room, maxWallpaper)
	dir := s.wallpaperDir(u)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(dir, ".new-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	n, err := io.Copy(f, io.LimitReader(from, max(limit, 0)+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	if n > limit {
		if limit < maxWallpaper {
			return nil, bad("your wallpapers would take up more than 2 GB; delete one first")
		}
		return nil, bad("wallpapers can be up to 500 MB")
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; i < 1000; i++ {
		err = os.Link(f.Name(), filepath.Join(dir, name))
		if !errors.Is(err, fs.ErrExist) {
			break
		}
		name = fmt.Sprintf("%s (%d)%s", stem, i, ext)
	}
	return wallpaper{name, n}, err
}

func (s *Server) deleteWallpaper(_ http.ResponseWriter, r *http.Request) (any, error) {
	name := r.PathValue("name")
	if err := wallpaperName(name); err != nil {
		return nil, err
	}
	if err := os.Remove(filepath.Join(s.wallpaperDir(who(r)), name)); err != nil {
		return nil, err
	}
	return nil, s.Store.Update(func(c *store.Config) error {
		if u := c.User(who(r).ID); u != nil && u.Prefs.Wallpaper == name {
			u.Prefs.Wallpaper = ""
		}
		return nil
	})
}
