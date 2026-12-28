package server

import (
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/themes"
)

// themeView is what the desktop needs to show a theme. The addresses of its
// files change with every version, so that browsers can keep them.
type themeView struct {
	store.Manifest
	Builtin    bool              `json:"builtin"`
	Source     string            `json:"source"`
	Preview    string            `json:"preview"`
	CSS        []string          `json:"css"`   // the later ones win
	Icons      map[string]string `json:"icons"` // small versions are called 16/name
	Title      string            `json:"title"`
	Background string            `json:"background"`
	StartMenu  string            `json:"startMenu"`
	Windows    string            `json:"windows"`
}

func (s *Server) themeView(id string) (themeView, error) {
	var v themeView
	var at string
	var files fs.FS
	if themes.Builtin(id) {
		v.Manifest, v.Builtin = themes.Manifest(id), true
		at, files = themes.Stamp(), themes.Folder(id)
	} else {
		p, ok := s.Store.Get().Programs[id]
		if !ok || p.Theme == nil {
			return v, apiError{http.StatusNotFound, "this theme isn't installed"}
		}
		root, err := s.Programs.Files(id)
		if err != nil {
			return v, err
		}
		defer root.Close()
		v.Manifest, v.Source = p.Manifest, p.Source
		at, files = strconv.FormatInt(p.Installed.UnixMilli(), 36), root.FS()
	}
	t := v.Theme
	v.Manifest.Theme = nil // the rest is all there is to know
	v.CSS, v.Icons, v.StartMenu, v.Windows, v.Background = []string{}, map[string]string{}, "95", "95", "#008080"
	if t.Base != "" && !v.Builtin {
		if b, err := s.themeView(t.Base); err == nil {
			v.CSS, v.Icons, v.StartMenu, v.Windows, v.Background, v.Title, v.Preview = b.CSS, b.Icons, b.StartMenu, b.Windows, b.Background, b.Title, b.Preview
		}
	}
	address := func(name string) string {
		return (&url.URL{Path: "/themes/" + id + "/" + at + "/" + name}).EscapedPath()
	}
	if t.CSS != "" {
		v.CSS = append(v.CSS, address(t.CSS))
	}
	own := themes.Icons(files, t.Icons)
	for name, f := range own {
		// A small icon of the base would hide a new one.
		if _, small := own["16/"+name]; !small {
			delete(v.Icons, "16/"+name)
		}
		v.Icons[name] = address(f)
	}
	if t.Title != "" {
		v.Title = address(t.Title)
	}
	if t.Preview != "" {
		v.Preview = address(t.Preview)
	}
	if t.Background != "" {
		v.Background = strings.ToLower(t.Background)
	}
	if t.StartMenu != "" {
		v.StartMenu = t.StartMenu
	}
	if t.Windows != "" {
		v.Windows = t.Windows
	}
	return v, nil
}

func (s *Server) theme(_ http.ResponseWriter, r *http.Request) (any, error) {
	v, err := s.themeView(r.PathValue("id"))
	v.Source = "" // may be a folder of the server
	return v, err
}

// themeList has the built-in ones first.
func (s *Server) themeList(admin bool) []themeView {
	ids := slices.Clone(themes.IDs)
	all := s.Store.Get().Programs
	added := slices.DeleteFunc(slices.Collect(maps.Keys(all)), func(id string) bool { return all[id].Theme == nil })
	slices.SortFunc(added, func(a, b string) int {
		return strings.Compare(strings.ToLower(all[a].Name), strings.ToLower(all[b].Name))
	})
	out := []themeView{}
	for _, id := range append(ids, added...) {
		if v, err := s.themeView(id); err == nil {
			v.CSS, v.Icons = nil, nil // only for the one in use
			if !admin {
				v.Source = ""
			}
			out = append(out, v)
		}
	}
	return out
}

var themeFiles = []string{".css", ".svg", ".png", ".webp", ".jpg", ".jpeg", ".gif", ".woff2", ".woff", ".ttf", ".otf"}

func (s *Server) themeFile(w http.ResponseWriter, r *http.Request) {
	id, name := r.PathValue("id"), r.PathValue("path")
	h := w.Header()
	// An SVG opened on its own could run scripts otherwise.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
	var files fs.FS
	if themes.Builtin(id) {
		files = themes.Folder(id)
	} else if p, ok := s.Store.Get().Programs[id]; ok && p.Theme != nil {
		root, err := s.Programs.Files(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer root.Close()
		files = root.FS()
	}
	if files == nil || !slices.Contains(themeFiles, strings.ToLower(path.Ext(name))) || !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	if st, err := fs.Stat(files, name); err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("Access-Control-Allow-Origin", "*") // the fonts and pictures, for programs in a frame
	http.ServeFileFS(w, r, files, name)
}
