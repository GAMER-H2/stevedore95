// Package updater installs new versions of Stevedore95 and looks for updates of the system.
package updater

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
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/packaging"
)

// Repo is where the releases are. A test build can point it elsewhere.
var Repo = "https://api.github.com/repos/GAMER-H2/stevedore95"

const (
	asset   = "stevedore95.tar.gz"
	maxSize = 300 << 20
)

type Service struct {
	Run     run.Runner
	Has     func(string) bool
	API     string // of the repository, normally Repo
	Version string // that is running
	Exe     string // the installed program
	Unit    string // its systemd service file
	Data    string // the settings folder
	Socket  string // where a running upgrade of the system is reached
	Demo    string // runs instead of an upgrade on the simulated server
}

type Release struct {
	Version   string    `json:"version"`
	Notes     string    `json:"notes"`
	Page      string    `json:"page"`
	Published time.Time `json:"published"`
	Newer     bool      `json:"newer"` // than the version that is running
	file      string
	digest    string
}

func get(ctx context.Context, url, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "stevedore95")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach GitHub: %w", err)
	}
	if res.StatusCode == 200 {
		return res, nil
	}
	res.Body.Close()
	switch res.StatusCode {
	case 403, 429:
		return nil, errors.New("GitHub gets too many requests from your network; try again in an hour")
	case 404:
		return nil, errors.New("no release was found")
	}
	return nil, fmt.Errorf("GitHub answered %s", res.Status)
}

// Latest asks GitHub for the newest release.
func (s *Service) Latest(ctx context.Context) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	res, err := get(ctx, s.API+"/releases/latest", "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var in struct {
		Tag       string    `json:"tag_name"`
		Body      string    `json:"body"`
		Page      string    `json:"html_url"`
		Published time.Time `json:"published_at"`
		Assets    []struct{ Name, URL, Digest string }
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&in); err != nil {
		return nil, fmt.Errorf("can't read GitHub's answer: %w", err)
	}
	r := &Release{Version: in.Tag, Notes: in.Body, Page: in.Page, Published: in.Published, Newer: newer(in.Tag, s.Version)}
	for _, a := range in.Assets {
		if a.Name == asset {
			r.file, r.digest = a.URL, strings.TrimPrefix(a.Digest, "sha256:")
		}
	}
	return r, nil
}

var versionRe = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)`)

func number(v string) (n [3]int, ok bool) {
	m := versionRe.FindStringSubmatch(v)
	if m == nil {
		return n, false
	}
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1])
	}
	return n, true
}

// newer compares a release with what runs now, such as "v0.2.0", "v0.2.0-3-gabc1234"
// for a build made after it, or only a commit for one from before the first release.
func newer(release, running string) bool {
	a, ok := number(release)
	if !ok {
		return false
	}
	b, ok := number(running)
	if !ok {
		return true
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// Package returns the name of the system package that installed Stevedore95, if
// one did. The package manager then has to do the updates.
func (s *Service) Package(ctx context.Context) string {
	if !s.Has("dpkg-query") {
		return ""
	}
	raw, err := s.Run.Output(ctx, "dpkg-query", "-S", s.Exe)
	if err != nil {
		return ""
	}
	name, _, _ := strings.Cut(string(raw), ":")
	return strings.TrimSpace(name)
}

func (s *Service) failed() string { return filepath.Join(s.Data, "update-failed") }

// Failed names the version that didn't start and was undone, if the last update did that.
func (s *Service) Failed() string {
	raw, _ := os.ReadFile(s.failed())
	return strings.TrimSpace(string(raw))
}

// restartScript starts the new version, and puts the old one back if it doesn't
// keep running. It runs outside the service, because it stops the service.
const restartScript = `sleep 3
exe=$1 unit=$2 data=$3 version=$4
systemctl restart stevedore95
sleep 12
if systemctl is-active --quiet stevedore95 && [ "$(systemctl show -p NRestarts --value stevedore95)" = 0 ]; then
  rm -f "$exe.old" "$unit.old" "$data/config.json.old"
  exit 0
fi
systemctl stop stevedore95
mv -f "$exe.old" "$exe"
[ ! -f "$unit.old" ] || mv -f "$unit.old" "$unit"
[ ! -f "$data/config.json.old" ] || mv -f "$data/config.json.old" "$data/config.json"
echo "$version" > "$data/update-failed"
systemctl daemon-reload
systemctl reset-failed stevedore95
systemctl start stevedore95`

// Install downloads a release, checks it and restarts into it.
func (s *Service) Install(ctx context.Context, w io.Writer, r *Release) error {
	if r.file == "" || len(r.digest) != 64 {
		return errors.New("this release has no complete download")
	}
	fmt.Fprintln(w, "Downloading", r.Version)
	res, err := get(ctx, r.file, "application/octet-stream")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil {
		return fmt.Errorf("the download was cut off: %w", err)
	}
	if sum := sha256.Sum256(raw); len(raw) > maxSize || hex.EncodeToString(sum[:]) != r.digest {
		return errors.New("the download is damaged, so nothing was changed; try again")
	}
	fmt.Fprintln(w, "The download is complete and its checksum is right.")
	exe, unit, err := unpack(raw)
	if err != nil {
		return err
	}

	// Next to the old one, so that swapping them is a single step.
	fresh := s.Exe + ".new"
	if err := store.WriteFile(fresh, exe, 0o755); err != nil {
		return err
	}
	defer os.Remove(fresh)
	out, err := s.Run.Output(ctx, fresh, "-version")
	if err != nil {
		return fmt.Errorf("the new version doesn't run on this server, so nothing was changed: %w", err)
	}
	if got := strings.TrimSpace(string(out)); got != r.Version {
		return fmt.Errorf("the download says it is %s instead of %s, so nothing was changed", got, r.Version)
	}

	if err := copyFile(s.Exe, s.Exe+".old", 0o755); err != nil {
		return err
	}
	if err := copyFile(filepath.Join(s.Data, "config.json"), filepath.Join(s.Data, "config.json.old"), 0o600); err != nil {
		return err
	}
	os.Remove(s.failed())
	os.Remove(s.Unit + ".old")
	if cur, err := os.ReadFile(s.Unit); err == nil && !bytes.Equal(cur, unit) {
		if bytes.Equal(cur, packaging.Unit) {
			if err := errors.Join(store.WriteFile(s.Unit+".old", cur, 0o644), store.WriteFile(s.Unit, unit, 0o644)); err != nil {
				return err
			}
		} else {
			fmt.Fprintln(w, "You changed the service file, so it stays as it is:", s.Unit)
		}
	}
	if err := os.Rename(fresh, s.Exe); err != nil {
		return err
	}
	if err := s.Run.Stream(ctx, w, "", "systemctl", "daemon-reload"); err != nil {
		return err
	}
	if _, err := s.Run.Output(ctx, "systemd-run", "--collect", "--unit=stevedore95-update", "--", "/bin/sh", "-c", restartScript, "sh", s.Exe, s.Unit, s.Data, r.Version); err != nil {
		return err
	}
	fmt.Fprintln(w, "Restarting. If the new version doesn't start, the old one comes back by itself.")
	return nil
}

// unpack takes the program for this processor and the service file from a release.
func unpack(raw []byte) (exe, unit []byte, err error) {
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, nil, err
	}
	t := tar.NewReader(z)
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		switch h.Name {
		case "stevedore95/stevedore95-linux-" + runtime.GOARCH:
			exe, err = io.ReadAll(io.LimitReader(t, maxSize))
		case "stevedore95/stevedore95.service":
			unit, err = io.ReadAll(io.LimitReader(t, 1<<20))
		}
		if err != nil {
			return nil, nil, err
		}
	}
	if len(exe) == 0 || len(unit) == 0 {
		return nil, nil, fmt.Errorf("the release has nothing for this processor (%s)", runtime.GOARCH)
	}
	return exe, unit, nil
}

func copyFile(from, to string, mode fs.FileMode) error {
	raw, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return store.WriteFile(to, raw, mode)
}
