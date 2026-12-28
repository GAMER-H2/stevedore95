package server

import (
	"net/http"
	"path/filepath"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// wallpaperDir is where a user's own wallpapers are.
func (s *Server) wallpaperDir(u *store.User) string { return filepath.Join(s.Data, "wallpapers", u.ID) }

func (s *Server) wallpaperShelf(u *store.User) shelf {
	return shelf{
		dir: s.wallpaperDir(u), max: 500 << 20, total: 2 << 30,
		types:     []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".bmp", ".svg", ".mp4", ".m4v", ".webm"},
		wrongType: "wallpapers can be PNG, JPG, GIF, WebP, AVIF, BMP, SVG, MP4 or WebM files",
		tooBig:    "wallpapers can be up to 500 MB",
		full:      "your wallpapers would take up more than 2 GB; delete one first",
	}
}

func (s *Server) wallpapers(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.wallpaperShelf(who(r)).list()
}

func (s *Server) addWallpaper(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.wallpaperShelf(who(r)).add(r.URL.Query().Get("name"), r.Body)
}

func (s *Server) copyWallpaper(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Path string }](r)
	if err != nil {
		return nil, err
	}
	path, err := readable(who(r), in.Path)
	if err != nil {
		return nil, err
	}
	return s.wallpaperShelf(who(r)).copy(path)
}

func (s *Server) deleteWallpaper(_ http.ResponseWriter, r *http.Request) (any, error) {
	name := r.PathValue("name")
	if err := s.wallpaperShelf(who(r)).remove(name); err != nil {
		return nil, err
	}
	return nil, s.Store.Update(func(c *store.Config) error {
		if u := c.User(who(r).ID); u != nil && u.Prefs.Wallpaper == name {
			u.Prefs.Wallpaper = ""
		}
		return nil
	})
}
