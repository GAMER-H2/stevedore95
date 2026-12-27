package server

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// shelf is a folder of files that Stevedore95 looks after itself, on the system disk.
type shelf struct {
	dir        string
	types      []string // extensions
	max, total int64
	wrongType  string // messages
	tooBig     string
	full       string
	replace    bool // a file of the same name, instead of numbering the new one
}

type shelfFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func (s shelf) check(name string) error {
	if name == "" || len(name) > 200 || name != filepath.Base(name) || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\x00") {
		return bad("that file name can't be used")
	}
	if !s.takes(name) {
		return bad(s.wrongType)
	}
	return nil
}

func (s shelf) takes(name string) bool {
	return slices.Contains(s.types, strings.ToLower(filepath.Ext(name)))
}

// path is for a name that may come from outside.
func (s shelf) path(name string) (string, error) { return filepath.Join(s.dir, name), s.check(name) }

func (s shelf) list() ([]shelfFile, error) {
	out := []shelfFile{}
	entries, err := os.ReadDir(s.dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && s.check(e.Name()) == nil {
			out = append(out, shelfFile{e.Name(), info.Size()})
		}
	}
	return out, nil
}

// add stores a file. Unless it replaces one, its name is kept only if it is free.
func (s shelf) add(name string, from io.Reader) (shelfFile, error) {
	none := shelfFile{}
	if err := s.check(name); err != nil {
		return none, err
	}
	have, err := s.list()
	if err != nil {
		return none, err
	}
	room := s.total
	for _, f := range have {
		if !s.replace || f.Name != name {
			room -= f.Size
		}
	}
	limit := min(room, s.max)
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return none, err
	}
	f, err := os.CreateTemp(s.dir, ".new-*")
	if err != nil {
		return none, err
	}
	defer os.Remove(f.Name())
	n, err := io.Copy(f, io.LimitReader(from, max(limit, 0)+1))
	if err = errors.Join(err, f.Close()); err != nil {
		return none, err
	}
	if n > limit {
		if limit < s.max {
			return none, bad(s.full)
		}
		return none, bad(s.tooBig)
	}
	if s.replace {
		return shelfFile{name, n}, os.Rename(f.Name(), filepath.Join(s.dir, name))
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; i < 1000; i++ {
		err = os.Link(f.Name(), filepath.Join(s.dir, name))
		if !errors.Is(err, fs.ErrExist) {
			break
		}
		name = fmt.Sprintf("%s (%d)%s", stem, i, ext)
	}
	return shelfFile{name, n}, err
}

// copy adds a file that is already on the server.
func (s shelf) copy(path string) (shelfFile, error) {
	st, err := os.Stat(path)
	if err != nil {
		return shelfFile{}, err
	}
	if !st.Mode().IsRegular() {
		return shelfFile{}, bad("this isn't a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return shelfFile{}, err
	}
	defer f.Close()
	return s.add(filepath.Base(path), f)
}

func (s shelf) remove(name string) error {
	path, err := s.path(name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// readable is a path sent by the browser, if u may read it.
func readable(u *store.User, path string) (string, error) {
	path, err := files.Clean(path)
	if err != nil {
		return "", err
	}
	return path, allow(u, path, read)
}
