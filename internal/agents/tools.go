package agents

import (
	"archive/tar"
	"cmp"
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
)

// The programs of the agents come from their makers, unchanged, and are kept apart from any that the accounts of this
// server have.

type toolInfo struct {
	name   string
	latest func(ctx context.Context, s *Service) (release, error)
	bin    string // in its folder
}

type release struct {
	version, address, sum string
	packed                bool // a .tar.gz rather than the program itself
}

var tools = map[string]toolInfo{
	"claude": {"Claude Code", claudeRelease, "claude"},
	"codex":  {"Codex", codexRelease, "bin/codex"},
}

// tool is an installed program. root is the folder to mount in a sandbox.
type tool struct{ path, root, version string }

func (s *Service) tool(id string) tool {
	root := filepath.Join(s.Dir, "bin", id)
	version, err := os.Readlink(filepath.Join(root, "current"))
	if err != nil {
		return tool{}
	}
	root = filepath.Join(root, version)
	t := tool{filepath.Join(root, tools[id].bin), root, version}
	if _, err := os.Stat(t.path); err != nil {
		return tool{}
	}
	return t
}

func fetch(ctx context.Context, address string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "stevedore95")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: %s", address, res.Status)
	}
	return res, nil
}

func fetchText(ctx context.Context, address string) ([]byte, error) {
	res, err := fetch(ctx, address)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	return io.ReadAll(io.LimitReader(res.Body, 8<<20))
}

func claudeRelease(ctx context.Context, s *Service) (release, error) {
	base := cmp.Or(s.ClaudeReleases, "https://downloads.claude.ai/claude-code-releases")
	raw, err := fetchText(ctx, base+"/stable")
	if err != nil {
		return release{}, err
	}
	v := strings.TrimSpace(string(raw))
	if v == "" || strings.ContainsAny(v, "/ \n") {
		return release{}, errors.New("the version of Claude Code can't be read")
	}
	platform := map[string]string{"amd64": "linux-x64", "arm64": "linux-arm64"}[runtime.GOARCH]
	if raw, err = fetchText(ctx, base+"/"+v+"/manifest.json"); err != nil {
		return release{}, err
	}
	var m struct {
		Platforms map[string]struct{ Checksum string }
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return release{}, err
	}
	return release{version: v, address: base + "/" + v + "/" + platform + "/claude", sum: m.Platforms[platform].Checksum}, nil
}

func codexRelease(ctx context.Context, s *Service) (release, error) {
	raw, err := fetchText(ctx, cmp.Or(s.CodexReleases, "https://api.github.com/repos/openai/codex/releases/latest"))
	if err != nil {
		return release{}, err
	}
	var m struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name, Digest string
			URL          string `json:"browser_download_url"`
		}
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return release{}, err
	}
	name := "codex-package-" + map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH] + "-unknown-linux-musl.tar.gz"
	for _, a := range m.Assets {
		if a.Name == name {
			return release{version: strings.TrimPrefix(m.TagName, "rust-v"), address: a.URL, sum: strings.TrimPrefix(a.Digest, "sha256:"), packed: true}, nil
		}
	}
	return release{}, errors.New("this version of Codex has no program for this server")
}

// Install puts the newest version of an agent's program on the server.
func (s *Service) Install(ctx context.Context, w io.Writer, id string) error {
	info, ok := tools[id]
	if !ok {
		return errors.New("unknown agent")
	}
	rel, err := info.latest(ctx, s)
	if err != nil {
		return err
	}
	if len(rel.sum) != 64 || rel.version != filepath.Base(rel.version) {
		return errors.New("the download has no checksum")
	}
	root := filepath.Join(s.Dir, "bin", id)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	before := s.tool(id).version
	if before == rel.version {
		fmt.Fprintf(w, "%s %s is already installed.\n", info.name, before)
		return nil
	}
	tmp, err := os.MkdirTemp(root, ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	fmt.Fprintf(w, "Downloading %s %s from %s\n", info.name, rel.version, rel.address)
	res, err := fetch(ctx, rel.address)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	file := filepath.Join(tmp, "download")
	f, err := os.OpenFile(file, os.O_CREATE|os.O_RDWR|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, sum), &progress{r: res.Body, all: res.ContentLength, w: w, next: 10}); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != rel.sum {
		return fmt.Errorf("the download is damaged: its checksum is %s instead of %s", got, rel.sum)
	}
	ready := filepath.Join(tmp, "ready")
	if rel.packed {
		if _, err := f.Seek(0, 0); err != nil {
			return err
		}
		fmt.Fprintln(w, "Unpacking it")
		if err := unpack(f, ready); err != nil {
			return err
		}
	} else if err := errors.Join(os.MkdirAll(ready, 0o755), os.Rename(file, filepath.Join(ready, info.bin))); err != nil {
		return err
	}
	if err := os.Chmod(ready, 0o755); err != nil {
		return err
	}
	to := filepath.Join(root, rel.version)
	os.RemoveAll(to)
	if err := os.Rename(ready, to); err != nil {
		return err
	}
	link := filepath.Join(tmp, "link")
	if err := errors.Join(os.Symlink(rel.version, link), os.Rename(link, filepath.Join(root, "current"))); err != nil {
		return err
	}
	if before != "" { // agents that are at work keep what they have open
		os.RemoveAll(filepath.Join(root, before))
	}
	fmt.Fprintln(w, "Finished.")
	return nil
}

type progress struct {
	r        io.Reader
	w        io.Writer
	got, all int64
	next     int64
}

func (p *progress) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.got += int64(n)
	for p.all > 0 && p.got*100/p.all >= p.next && p.next <= 100 {
		fmt.Fprintf(p.w, "%d%%\n", p.next)
		p.next += 10
	}
	return n, err
}

// unpack leaves out what is only for talking to Codex.
func unpack(r io.Reader, dir string) error {
	z, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(h.Name)
		if h.Typeflag != tar.TypeReg || strings.HasPrefix(name, "codex-resources/voice") {
			continue
		}
		if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		f, err := root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)&0o755|0o644)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, t)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
}

// Update is a newer version of an agent's program.
type Update struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
}

// Updates looks for newer versions of what is installed.
func (s *Service) Updates(ctx context.Context) ([]Update, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	out := []Update{}
	var errs []error
	for _, id := range []string{"claude", "codex"} {
		have := s.tool(id).version
		if have == "" {
			continue
		}
		rel, err := tools[id].latest(ctx, s)
		if err != nil {
			errs = append(errs, err)
		} else if rel.version != have {
			out = append(out, Update{id, tools[id].name, have, rel.version})
		}
	}
	return out, errors.Join(errs...)
}

// Version is that of an installed program, or empty.
func (s *Service) Version(id string) string { return s.tool(id).version }
