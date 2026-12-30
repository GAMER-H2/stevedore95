package packages

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// tools are the packages for each job, by kind of package manager. Words belong
// together, | stands between alternatives, and what is left out has no package there.
var tools = map[string]map[string]string{
	"mergerfs":      {Apt: "mergerfs", Nix: "mergerfs"},
	"snapraid":      {Apt: "snapraid", Dnf: "snapraid", Zypper: "snapraid", Nix: "snapraid"},
	"smartmontools": same("smartmontools"),
	"mdadm":         same("mdadm"),
	"rsync":         same("rsync"),
	"bsdtar":        {Apt: "libarchive-tools", Dnf: "bsdtar", Zypper: "bsdtar", Pacman: "libarchive", Nix: "libarchive"},
	"xz":            {Apt: "xz-utils", Dnf: "xz", Zypper: "xz", Pacman: "xz", Nix: "xz"},
	"zstd":          same("zstd"),
	"samba":         {Apt: "samba samba-vfs-modules", Dnf: "samba", Zypper: "samba", Pacman: "samba", Nix: "samba"},
	"avahi":         {Apt: "avahi-daemon", Dnf: "avahi", Zypper: "avahi", Pacman: "avahi", Nix: "avahi"},
	"wsdd":          {Apt: "wsdd-server | wsdd", Dnf: "wsdd", Zypper: "wsdd", Pacman: "wsdd", Nix: "wsdd"},
	"ssh":           {Apt: "openssh-server", Dnf: "openssh-server", Zypper: "openssh-server", Pacman: "openssh"},
	"automatic":     {Apt: "unattended-upgrades", Dnf: "dnf5-plugin-automatic | dnf-automatic"},
	"zones":         {Apt: "tzdata", Dnf: "tzdata", Zypper: "timezone", Pacman: "tzdata"},
	"time":          {Apt: "systemd-timesyncd", Dnf: "chrony", Zypper: "chrony"},
	"screen":        {Apt: "xvfb", Dnf: "xorg-x11-server-Xvfb", Zypper: "xorg-x11-server-Xvfb", Pacman: "xorg-server-xvfb", Nix: "xorg.xvfb"},
	"sound": {Apt: "pulseaudio libasound2-plugins", Dnf: "pulseaudio pulseaudio-utils alsa-plugins-pulseaudio",
		Zypper: "pulseaudio pulseaudio-utils alsa-plugins-pulse", Pacman: "pulseaudio alsa-plugins", Nix: "pulseaudio"},
}

func same(name string) map[string]string {
	return map[string]string{Apt: name, Dnf: name, Zypper: name, Pacman: name, Nix: name}
}

// makers build or fetch what some systems have no package for.
var makers = map[string]func(*Service, context.Context, io.Writer) error{"mergerfs": (*Service).mergerfs, "snapraid": (*Service).snapraid}

// Add installs what a job needs, such as "samba".
func (s *Service) Add(ctx context.Context, w io.Writer, tool string) error {
	list := tools[tool][s.Kind()]
	if s.Kind() == "" {
		return s.Install(ctx, w, tool) // it says why not
	}
	var err error
	if list != "" {
		for names := range strings.SplitSeq(list, "|") {
			if err = s.Install(ctx, w, strings.Fields(names)...); err == nil {
				return nil
			}
		}
		if s.extra(ctx, w) {
			if err = s.Install(ctx, w, strings.Fields(list)...); err == nil {
				return nil
			}
		}
	}
	if make := makers[tool]; make != nil && s.Kind() != Nix {
		fmt.Fprintf(w, "%s has no package of %s, so it comes from its makers.\n", s.Linux(), tool)
		return make(s, ctx, w)
	}
	if s.Kind() == Nix && err != nil {
		return err // it says what to do
	}
	if err != nil {
		return fmt.Errorf("%s has no package for this, or it can't be reached: %w", s.Linux(), err)
	}
	return fmt.Errorf("%s has no package for this", s.Linux())
}

// extra adds EPEL, which has much of what Red Hat's system and its relatives leave out.
// It reports whether that makes another try worthwhile.
func (s *Service) extra(ctx context.Context, w io.Writer) bool {
	r := s.system().release
	if s.Kind() != Dnf || r["ID"] == "fedora" || s.Run.Stream(ctx, io.Discard, "", "rpm", "-q", "epel-release") == nil {
		return false
	}
	version, _, _ := strings.Cut(r["VERSION_ID"], ".")
	fmt.Fprintln(w, "Adding EPEL, the extra packages for this system.")
	return s.Install(ctx, w, "epel-release") == nil ||
		s.Install(ctx, w, "https://dl.fedoraproject.org/pub/epel/epel-release-latest-"+version+".noarch.rpm") == nil
}

// download gets a file of the newest release on GitHub, and checks it.
func download(ctx context.Context, w io.Writer, repo string, pick func(name string) bool) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	get := func(url string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "stevedore95")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("GitHub answered %s", res.Status)
		}
		return io.ReadAll(io.LimitReader(res.Body, 64<<20))
	}
	raw, err := get("https://api.github.com/repos/" + repo + "/releases/latest")
	if err != nil {
		return nil, err
	}
	var rel struct {
		Assets []struct {
			Name   string
			URL    string `json:"browser_download_url"`
			Digest string
		}
	}
	if err := json.Unmarshal(raw, &rel); err != nil {
		return nil, err
	}
	for _, a := range rel.Assets {
		if !pick(a.Name) {
			continue
		}
		fmt.Fprintln(w, "Downloading", a.URL)
		if raw, err = get(a.URL); err != nil {
			return nil, err
		}
		if sum := sha256.Sum256(raw); "sha256:"+hex.EncodeToString(sum[:]) != a.Digest {
			return nil, errors.New("the download is damaged, so nothing was changed; try again")
		}
		return raw, nil
	}
	return nil, errors.New("there is no download for this processor")
}

func unpack(raw []byte, each func(h *tar.Header, r io.Reader) error) error {
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err == nil {
			err = each(h, t)
		}
		if err != nil {
			return err
		}
	}
}

// mergerfs has a program that runs on any Linux.
func (s *Service) mergerfs(ctx context.Context, w io.Writer) error {
	raw, err := download(ctx, w, "trapexit/mergerfs", func(n string) bool { return strings.HasSuffix(n, "-static-linux_"+runtime.GOARCH+".tar.gz") })
	if err != nil {
		return err
	}
	// The second one is what mount looks for, for the line in fstab.
	places := map[string]string{"usr/local/bin/mergerfs": "usr/local/bin/mergerfs", "sbin/mount.mergerfs": "usr/sbin/mount.fuse.mergerfs"}
	n := 0
	err = unpack(raw, func(h *tar.Header, r io.Reader) error {
		to := places[strings.TrimPrefix(h.Name, "./")]
		if to == "" {
			return nil
		}
		file, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		n++
		fmt.Fprintln(w, "Adding", s.path(to))
		return store.WriteFile(s.path(to), file, 0o755)
	})
	if err == nil && n != len(places) {
		return errors.New("something is missing in the download")
	}
	return err
}

// snapraid has only its source code.
func (s *Service) snapraid(ctx context.Context, w io.Writer) error {
	if err := s.Install(ctx, w, "gcc", "make"); err != nil {
		return err
	}
	raw, err := download(ctx, w, "amadvance/snapraid", func(n string) bool {
		return strings.HasPrefix(n, "snapraid-") && strings.HasSuffix(n, ".tar.gz")
	})
	if err != nil {
		return err
	}
	cache := s.path("var/cache/stevedore95") // nothing may run in /tmp on some servers
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(cache, "snapraid-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	root, err := os.OpenRoot(dir) // nothing in the archive can leave it
	if err != nil {
		return err
	}
	defer root.Close()
	err = unpack(raw, func(h *tar.Header, r io.Reader) error {
		if h.Typeflag != tar.TypeReg {
			return nil
		}
		name := filepath.Clean(h.Name)
		if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, h.FileInfo().Mode().Perm())
		if err != nil {
			return err
		}
		_, err = io.Copy(f, r)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		return root.Chtimes(name, h.ModTime, h.ModTime) // make would want to renew files otherwise
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(w, "Building it. This takes a few minutes.")
	return s.Run.Stream(ctx, w, "", "sh", "-c", `cd "$1"/snapraid-* && ./configure -q && make -s -j"$(nproc)" && install -m 0755 snapraid /usr/local/bin/snapraid`, "sh", dir)
}
