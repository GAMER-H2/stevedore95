package files

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Shortcuts are those of KDE's Dolphin: a link of the filesystem to a file or folder, and a small .desktop file for
// a web address. That is also what a link becomes on disks that can't have any.

// Shortcuts to web pages from Windows are understood as well.
const deskEnding, winEnding = ".desktop", ".url"

// readShortcut finds where a .desktop or .url file leads: a path, a web address, or "" if it isn't a shortcut.
func readShortcut(path string) string {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	windows := strings.EqualFold(filepath.Ext(path), winEnding)
	group, kind, to, expand := "", "", "", false
	for line := range strings.Lines(strings.TrimPrefix(string(raw), "\uFEFF")) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			group = line
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if windows {
			if to = strings.TrimSpace(value); strings.EqualFold(group, "[InternetShortcut]") && strings.EqualFold(strings.TrimSpace(key), "URL") && WebAddress(to) {
				return to
			}
			continue
		}
		if !ok || group != "[Desktop Entry]" || strings.HasPrefix(line, "#") {
			continue
		}
		switch strings.TrimSpace(key) {
		case "Type":
			kind = strings.TrimSpace(value)
		case "URL":
			to, expand = strings.TrimSpace(value), false
		case "URL[$e]": // with variables, as KDE writes it
			to, expand = strings.TrimSpace(value), true
		}
	}
	if kind != "Link" {
		return ""
	}
	to = strings.NewReplacer(`\\`, `\`, `\s`, " ").Replace(to)
	if home := homeOf(path); expand && home != "" {
		to = strings.NewReplacer("${HOME}", home, "$HOME", home).Replace(to)
	}
	if strings.HasPrefix(to, "/") {
		return filepath.Clean(to)
	}
	u, err := url.Parse(to)
	switch {
	case err != nil:
	case (u.Scheme == "http" || u.Scheme == "https") && u.Host != "":
		return u.String()
	case u.Scheme == "file" && (u.Host == "" || u.Host == "localhost") && strings.HasPrefix(u.Path, "/"):
		return filepath.Clean(u.Path)
	}
	return ""
}

// homeOf is the home folder that a file is in.
func homeOf(path string) string {
	if p := strings.SplitN(path, "/", 4); len(p) == 4 && p[1] == "home" {
		return "/home/" + p[2]
	} else if len(p) > 2 && p[1] == "root" {
		return "/root"
	}
	return ""
}

// look adds what is known about a shortcut.
func (e *Entry) look(dir string, link bool) {
	full := filepath.Join(dir, e.Name)
	if link {
		e.Link, _ = os.Readlink(full)
		if !filepath.IsAbs(e.Link) {
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				e.Link = filepath.Join(real, e.Link)
			}
		}
		t, err := os.Stat(full)
		if err != nil {
			e.Gone = true
			return
		}
		e.Dir, e.Size = t.IsDir(), t.Size()
	}
	if e.Dir || !strings.HasSuffix(e.Name, deskEnding) && !strings.EqualFold(filepath.Ext(e.Name), winEnding) {
		return
	}
	to := readShortcut(full)
	if to == "" {
		return
	}
	e.Link, e.Via = to, "web"
	if filepath.IsAbs(to) {
		e.Via = "file"
		if t, err := os.Stat(to); err != nil {
			e.Gone = true
		} else if t.IsDir() {
			e.Via = "folder"
		}
	}
}

// Shortcut is one to make.
type Shortcut struct {
	To   string `json:"to"` // a path or web address
	Name string `json:"name"`
}

// WebAddress reports whether a shortcut goes to a web page.
func WebAddress(to string) bool {
	u, err := url.Parse(to)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Link makes shortcuts in a folder, next to anything that has their names.
func (b *Browser) Link(dir string, list []Shortcut) error {
	dir, err := Clean(dir)
	if err != nil {
		return err
	}
	for i, s := range list {
		if err := checkName(s.Name); err != nil {
			return err
		}
		if WebAddress(s.To) {
			continue
		}
		if list[i].To, err = Clean(s.To); err != nil {
			return err
		}
		if _, err := os.Lstat(list[i].To); err != nil {
			return err
		}
	}
	for _, s := range list {
		if err := link(dir, s); err != nil {
			return err
		}
	}
	return nil
}

func link(dir string, s Shortcut) error {
	to := filepath.Join(dir, s.Name)
	if !WebAddress(s.To) {
		to = free(to)
		err := os.Symlink(s.To, to)
		if err == nil {
			adopt(to)
			return nil
		}
		// Such as exFAT, and some folders of other computers.
		if !errors.Is(err, syscall.EPERM) && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, syscall.EINVAL) {
			return err
		}
		to, s.To = filepath.Join(dir, s.Name), (&url.URL{Scheme: "file", Path: s.To}).String()
	}
	to = free(strings.TrimSuffix(to, deskEnding) + deskEnding)
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "[Desktop Entry]\nType=Link\nName=%s\nURL=%s\n", strings.NewReplacer(`\`, `\\`, "\n", " ").Replace(s.Name), strings.ReplaceAll(s.To, `\`, `\\`))
	if err = errors.Join(err, f.Close()); err == nil {
		adopt(to)
	}
	return err
}

// free is the path itself, or one with a number if there is something already.
func free(p string) string {
	if _, err := os.Lstat(p); err != nil {
		return p
	}
	return numbered(p, "%s (%d)%s", 2)
}

// freeCopy is a name for a copy next to the path.
func freeCopy(p string) string { return numbered(p, "%s (copy %d)%s", 1) }

func numbered(p, how string, i int) string {
	ext := ending(p)
	if st, err := os.Stat(p); err == nil && st.IsDir() {
		ext = ""
	}
	for ; ; i++ {
		c := fmt.Sprintf(how, strings.TrimSuffix(p, ext), i, ext)
		if _, err := os.Lstat(c); err != nil {
			return c
		}
	}
}

// ending is the end of a name that says what it is, both parts of .tar.gz. The name of a hidden file isn't one.
func ending(p string) string {
	name := strings.TrimLeft(filepath.Base(p), ".")
	ext := filepath.Ext(name)
	if tar := filepath.Ext(strings.TrimSuffix(name, ext)); strings.EqualFold(tar, ".tar") {
		return tar + ext
	}
	return ext
}
