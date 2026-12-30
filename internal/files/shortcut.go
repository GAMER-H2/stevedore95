package files

import (
	"crypto/md5"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Shortcuts are small .desktop files, as Dolphin makes them for places. They aren't links of the filesystem, because
// file sharing follows those: other computers would see the original itself, and delete what is in it. For Macs, the
// file is also a symbolic link in the way they store them on servers (Minshall and French). Links are understood too.

// Shortcuts to web pages from Windows are understood as well.
const ShortcutEnding, winEnding = ".desktop", ".url"

// ReadShortcut finds where a .desktop or .url file leads: a path, a web address, or "" if it isn't a shortcut.
func ReadShortcut(path string) string {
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
	if e.Dir || !strings.HasSuffix(e.Name, ShortcutEnding) && !strings.EqualFold(filepath.Ext(e.Name), winEnding) {
		return
	}
	to := ReadShortcut(full)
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
	Mac  string `json:"-"` // where it is on a Mac that opened the shared folder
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
	name := strings.TrimSuffix(s.Name, ShortcutEnding)
	for len(name) > 240 { // with the ending and perhaps a number, a name has up to 255 bytes
		_, n := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-n]
	}
	to := free(filepath.Join(dir, name+ShortcutEnding))
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
	if err != nil {
		return err
	}
	_, err = f.WriteString(s.text())
	if err = errors.Join(err, f.Close()); err == nil {
		Adopt(to)
	}
	return err
}

// Macs know a link by the size of the file.
const macHead, macSize = "XSym\n%04d\n%x\n%s", 1067

// text is what is in the file. What a Mac needs comes before the first group, where KDE skips it, and Macs don't look
// at what follows the path.
func (s Shortcut) text() string {
	to, icon := s.To, "text-html"
	if !WebAddress(to) {
		icon = "text-x-generic"
		if st, err := os.Stat(to); err == nil && st.IsDir() {
			icon = "folder"
		}
		to = (&url.URL{Scheme: "file", Path: to}).String()
	}
	desk := fmt.Sprintf("[Desktop Entry]\nType=Link\nIcon="+icon+"\nName=%s\nURL=%s\n", strings.NewReplacer(`\`, `\\`, "\n", " ").Replace(s.Name), strings.ReplaceAll(to, `\`, `\\`))
	if s.Mac == "" || strings.Contains(s.Mac, "\n") {
		return desk
	}
	all := fmt.Sprintf(macHead, len(s.Mac), md5.Sum([]byte(s.Mac)), s.Mac) + "\n" + desk
	if len(all) >= macSize { // a very long path
		return desk
	}
	return all + strings.Repeat(" ", macSize-1-len(all)) + "\n"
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
