package programs

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

const (
	maxDownload = 200 << 20
	maxSize     = 1 << 30
	maxFiles    = 50_000
)

// address says where a program is.
type address struct {
	kind string // folder, archive or git
	url  string
	sub  string // folder inside it
}

// parse understands a folder on the server, the address of a repository or of
// a folder in it on GitHub, an archive, and other Git repositories. A folder
// inside an archive or repository can be added after a #.
func parse(in string) (address, error) {
	in = strings.TrimSpace(in)
	if strings.HasPrefix(in, "/") {
		return address{kind: "folder", url: filepath.Clean(strings.TrimSuffix(filepath.Clean(in), "/"+store.ManifestFile))}, nil
	}
	if strings.HasPrefix(in, "github.com/") {
		in = "https://" + in
	}
	u, err := url.Parse(in)
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return address{}, errors.New("enter a web address, or the full path of a folder on this server")
	}
	sub, err := folder(u.Fragment)
	if err != nil {
		return address{}, err
	}
	u.Fragment = ""
	if p := strings.Split(strings.Trim(u.Path, "/"), "/"); u.Host == "github.com" && len(p) >= 2 && (len(p) == 2 || p[2] == "tree" || p[2] == "blob") {
		ref := "HEAD"
		if len(p) > 3 {
			ref = p[3]
		}
		if len(p) > 4 {
			if sub, err = folder(strings.TrimSuffix(strings.Join(p[4:], "/"), store.ManifestFile)); err != nil {
				return address{}, err
			}
		}
		return address{"archive", "https://codeload.github.com/" + url.PathEscape(p[0]) + "/" + url.PathEscape(strings.TrimSuffix(p[1], ".git")) + "/tar.gz/" + url.PathEscape(ref), sub}, nil
	}
	low := strings.ToLower(u.Path)
	if strings.HasSuffix(low, ".tar.gz") || strings.HasSuffix(low, ".tgz") || strings.HasSuffix(low, ".zip") || strings.Contains(low, "/tar.gz/") {
		return address{"archive", u.String(), sub}, nil
	}
	return address{"git", u.String(), sub}, nil
}

func folder(s string) (string, error) {
	s = strings.Trim(s, "/")
	if s != "" && !fs.ValidPath(s) {
		return "", errors.New("the folder in this address isn't valid")
	}
	return s, nil
}

// fetch puts the files of an address into dir, and returns the program's folder in it.
func fetch(ctx context.Context, in string, dir string) (string, error) {
	a, err := parse(in)
	if err != nil {
		return "", err
	}
	switch a.kind {
	case "folder":
		if err := copyTree(ctx, a.url, dir); err != nil {
			return "", err
		}
	case "archive":
		raw, err := download(ctx, a.url)
		if err != nil {
			return "", err
		}
		if err := unpack(raw, dir); err != nil {
			return "", err
		}
	case "git":
		if _, err := exec.LookPath("git"); err != nil {
			return "", errors.New("this isn't an archive, and Git isn't installed; install Git, or use the address of a .tar.gz or .zip file")
		}
		cmd := exec.CommandContext(ctx, "git", "-c", "core.symlinks=true", "clone", "--quiet", "--depth", "1", "--", a.url, filepath.Join(dir, "repository"))
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("Git couldn't get this address: %s", bytes.TrimSpace(out))
		}
	}
	return locate(dir, a.sub)
}

// locate finds the manifest. Archives often have everything in one more folder.
func locate(dir, sub string) (string, error) {
	has := func(d string) bool {
		st, err := os.Lstat(filepath.Join(d, store.ManifestFile))
		return err == nil && st.Mode().IsRegular()
	}
	base := dir
	if list, err := os.ReadDir(dir); err == nil && len(list) == 1 && list[0].IsDir() {
		base = filepath.Join(dir, list[0].Name())
	}
	for _, d := range []string{base, dir} {
		if has(filepath.Join(d, sub)) {
			return filepath.Join(d, sub), nil
		}
	}
	found := []string{}
	filepath.WalkDir(filepath.Join(base, sub), func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && d.Name() == store.ManifestFile && len(found) < 20 {
			rel, _ := filepath.Rel(base, filepath.Dir(p))
			found = append(found, rel)
		}
		return nil
	})
	switch len(found) {
	case 0:
		return "", errors.New("there is no " + store.ManifestFile + " at this address, so it isn't a program for Stevedore95")
	case 1:
		return filepath.Join(base, found[0]), nil
	}
	slices.Sort(found)
	return "", errors.New("there are several programs at this address; add # and the folder of one of them: " + strings.Join(found, ", "))
}

func download(ctx context.Context, from string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", from, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Stevedore95")
	res, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't download it: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, errors.New("there is nothing at this address")
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("can't download it: %s", res.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("the download was cut off: %w", err)
	}
	if len(raw) > maxDownload {
		return nil, errTooBig
	}
	return raw, nil
}

var errTooBig = errors.New("the program is too large: downloads can have up to 200 MB, and 1 GB or 50000 files when unpacked")

// writer creates files below a folder, whatever their names say: os.Root
// refuses everything that would end up elsewhere.
type writer struct {
	root  *os.Root
	files int
	size  int64
}

func (w *writer) add(name string, mode fs.FileMode, link string, r io.Reader) error {
	name = path.Clean(strings.ReplaceAll(name, "\\", "/"))
	if name == "." {
		return nil
	}
	if w.files++; w.files > maxFiles {
		return errTooBig
	}
	if mode.IsDir() {
		return w.root.MkdirAll(name, 0o755)
	}
	if err := w.root.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	switch {
	case mode&fs.ModeSymlink != 0:
		if path.IsAbs(link) || !fs.ValidPath(path.Join(path.Dir(name), link)) {
			return nil // to somewhere outside of the program
		}
		return w.root.Symlink(link, name)
	case mode.IsRegular():
		perm := fs.FileMode(0o644)
		if mode&0o111 != 0 {
			perm = 0o755
		}
		f, err := w.root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			return err
		}
		n, err := io.Copy(f, io.LimitReader(r, maxSize-w.size+1))
		if w.size += n; w.size > maxSize {
			err = errTooBig
		}
		return errors.Join(err, f.Close())
	}
	return nil // devices and the like
}

func into(dir string, fn func(*writer) error) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return fn(&writer{root: root})
}

func unpack(raw []byte, dir string) error {
	return into(dir, func(w *writer) error {
		if bytes.HasPrefix(raw, []byte("PK")) {
			z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
			if err != nil {
				return fmt.Errorf("the archive is damaged: %w", err)
			}
			for _, f := range z.File {
				r, err := f.Open()
				if err != nil {
					return fmt.Errorf("the archive is damaged: %w", err)
				}
				link := ""
				if f.Mode()&fs.ModeSymlink != 0 {
					l, _ := io.ReadAll(io.LimitReader(r, 4096))
					link = string(l)
				}
				err = w.add(f.Name, f.Mode(), link, r)
				r.Close()
				if err != nil {
					return err
				}
			}
			return nil
		}
		g, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return errors.New("this isn't a .tar.gz or .zip file")
		}
		t := tar.NewReader(g)
		for {
			h, err := t.Next()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("the archive is damaged: %w", err)
			}
			if h.Typeflag == tar.TypeXGlobalHeader || h.Typeflag == tar.TypeLink {
				continue
			}
			if err := w.add(h.Name, h.FileInfo().Mode(), h.Linkname, t); err != nil {
				return err
			}
		}
	})
}

// copyTree copies a folder on the server, without its Git history.
func copyTree(ctx context.Context, from, to string) error {
	if st, err := os.Stat(from); err != nil || !st.IsDir() {
		return errors.New(from + " isn't a folder on this server")
	}
	return into(to, func(w *writer) error {
		return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if d.Name() == ".git" {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			rel, err := filepath.Rel(from, p)
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			var link string
			var r io.Reader
			switch {
			case info.Mode()&fs.ModeSymlink != 0:
				if link, err = os.Readlink(p); err != nil {
					return err
				}
			case info.Mode().IsRegular():
				f, err := os.Open(p)
				if err != nil {
					return err
				}
				defer f.Close()
				r = f
			}
			return w.add(rel, info.Mode(), link, r)
		})
	})
}
