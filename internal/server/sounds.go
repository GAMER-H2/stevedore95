package server

import (
	"errors"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// soundEvents are the events that can have a sound, with the file names, without
// extension, that are picked for them automatically. The first match wins.
var soundEvents = map[string][]string{
	"startup":  {"startup", "the microsoft sound", "start"},
	"exit":     {"shutdown", "exit", "tada"},
	"error":    {"chord", "error"},
	"warning":  {"exclamation", "chord"},
	"question": {"question", "ding"},
	"info":     {"asterisk", "ding"},
	"beep":     {"ding", "beep"},
	"done":     {"chimes", "notify"},
	"message":  {"notify", "ding"},
	"won":      {"win", "tada"},
}

func (s *Server) soundDir() string { return filepath.Join(s.Data, "sounds") }

func soundShelf(dir string) shelf {
	return shelf{
		dir: dir, max: 10 << 20, total: 100 << 20, replace: true,
		types:     []string{".wav", ".mp3", ".ogg", ".oga", ".opus", ".flac", ".m4a", ".aac", ".weba"},
		wrongType: "sounds can be WAV, MP3, OGG, Opus, FLAC, M4A or AAC files",
		tooBig:    "sounds can be up to 10 MB",
		full:      "the sounds would take up more than 100 MB; delete some first",
	}
}

// AddSounds copies a sound, or every sound in a folder, and gives them to the
// events that were never set up. It returns the names of the files.
func AddSounds(st *store.Store, dir, from string) ([]string, error) {
	sh := soundShelf(dir)
	paths := []string{from}
	if info, err := os.Stat(from); err != nil {
		return nil, err
	} else if info.IsDir() {
		entries, err := os.ReadDir(from)
		if err != nil {
			return nil, err
		}
		paths = nil
		for _, e := range entries {
			if !e.IsDir() && sh.takes(e.Name()) && !strings.HasPrefix(e.Name(), ".") {
				paths = append(paths, filepath.Join(from, e.Name()))
			}
		}
		if len(paths) == 0 {
			return nil, bad("there are no sounds in this folder")
		}
	}
	added := []string{}
	for _, p := range paths {
		f, err := sh.copy(p)
		if err != nil {
			return added, errors.Join(err, matchSounds(st, dir))
		}
		added = append(added, f.Name)
	}
	return added, matchSounds(st, dir)
}

// matchSounds gives events that were never set up a sound with a fitting name.
func matchSounds(st *store.Store, dir string) error {
	list, err := soundShelf(dir).list()
	if err != nil {
		return err
	}
	byStem := map[string]string{}
	for _, f := range list {
		byStem[strings.ToLower(strings.TrimSuffix(f.Name, filepath.Ext(f.Name)))] = f.Name
	}
	return st.Update(func(c *store.Config) error {
		if c.Settings.Sounds == nil {
			c.Settings.Sounds = map[string]string{}
		}
		for event, stems := range soundEvents {
			if _, set := c.Settings.Sounds[event]; set {
				continue
			}
			for _, stem := range stems {
				if name, ok := byStem[stem]; ok {
					c.Settings.Sounds[event] = name
					break
				}
			}
		}
		return nil
	})
}

// checkSounds refuses events and files that don't exist.
func (s *Server) checkSounds(sounds map[string]string) error {
	list, err := soundShelf(s.soundDir()).list()
	if err != nil {
		return err
	}
	for event, name := range sounds {
		if _, ok := soundEvents[event]; !ok {
			return bad("unknown sound event " + event)
		}
		if name != "" && !slices.ContainsFunc(list, func(f shelfFile) bool { return f.Name == name }) {
			return bad("there is no sound called " + name)
		}
	}
	return nil
}

func (s *Server) sounds(http.ResponseWriter, *http.Request) (any, error) {
	return soundShelf(s.soundDir()).list()
}

// sound sends one file. It isn't a media link, because the browser keeps the
// sounds in memory and still plays one after logging off.
func (s *Server) sound(w http.ResponseWriter, r *http.Request) {
	if s.auth.user(bearer(r)) == nil {
		reply(w, http.StatusUnauthorized, map[string]string{"error": "please log in"})
		return
	}
	path, err := soundShelf(s.soundDir()).path(r.PathValue("name"))
	if err != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	f, err := os.Open(path)
	if err != nil {
		reply(w, http.StatusNotFound, map[string]string{"error": "there is no such sound"})
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		reply(w, http.StatusNotFound, map[string]string{"error": "there is no such sound"})
		return
	}
	w.Header().Set("Content-Type", mediaType(path))
	w.Header().Set("Cache-Control", "private, no-cache")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// soundMap is what every change answers with, as it may affect several events.
func (s *Server) soundMap() (any, error) {
	return map[string]any{"sounds": s.Store.Get().Settings.Sounds}, nil
}

func (s *Server) addSound(_ http.ResponseWriter, r *http.Request) (any, error) {
	if _, err := soundShelf(s.soundDir()).add(r.URL.Query().Get("name"), r.Body); err != nil {
		return nil, err
	}
	if err := matchSounds(s.Store, s.soundDir()); err != nil {
		return nil, err
	}
	return s.soundMap()
}

func (s *Server) copySounds(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Path string }](r)
	if err != nil {
		return nil, err
	}
	path, err := readable(who(r), in.Path)
	if err != nil {
		return nil, err
	}
	if _, err := AddSounds(s.Store, s.soundDir(), path); err != nil {
		return nil, err
	}
	return s.soundMap()
}

func (s *Server) deleteSound(_ http.ResponseWriter, r *http.Request) (any, error) {
	name := r.PathValue("name")
	if err := soundShelf(s.soundDir()).remove(name); err != nil {
		return nil, err
	}
	err := s.Store.Update(func(c *store.Config) error {
		maps.DeleteFunc(c.Settings.Sounds, func(_, v string) bool { return v == name })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.soundMap()
}
