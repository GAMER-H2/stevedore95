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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/packaging"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		release, running string
		want             bool
	}{
		{"v0.2.0", "v0.1.0", true}, {"v0.10.0", "v0.9.3", true}, {"v1.0.0", "v0.9.9", true}, {"v0.1.1", "v0.1.0-4-gabc1234-dirty", true},
		{"v0.1.0", "v0.1.0", false}, {"v0.1.0", "v0.1.0-4-gabc1234", false}, {"v0.1.0", "v0.2.0", false},
		{"v0.1.0", "aca5881", true}, {"v0.1.0", "dev", true}, {"nightly", "v0.1.0", false}, {"", "aca5881", false},
	} {
		if got := newer(c.release, c.running); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.release, c.running, got)
		}
	}
}

func TestParsePackages(t *testing.T) {
	got := parsePackages([]byte(`NOTE: This is only a simulation!
Reading package lists...
The following packages will be upgraded:
  fwupd libc6
Inst fwupd [1.9.31] (2.0.20 Ubuntu:24.04/noble-updates, Ubuntu:24.04/noble-security [amd64])
Inst libc6 [2.39-0ubuntu8.4] (2.39-0ubuntu8.6 Ubuntu:24.04/noble-updates [amd64]) [libc6:amd64 on libc-bin:amd64]
Inst linux-image-6.8.0-163-generic (6.8.0-163.163 Ubuntu:24.04/noble-updates [amd64])
Conf fwupd (2.0.20 Ubuntu:24.04/noble-updates [amd64])
`))
	want := []Package{{"fwupd", "1.9.31", "2.0.20", true}, {"libc6", "2.39-0ubuntu8.4", "2.39-0ubuntu8.6", false}, {"linux-image-6.8.0-163-generic", "", "6.8.0-163.163", false}}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}

type fakeRun struct {
	version  string
	commands []string
	fail     string
}

func (f *fakeRun) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	f.commands = append(f.commands, filepath.Base(name)+" "+strings.Join(args, " "))
	if name == f.fail {
		return nil, errors.New("failed")
	}
	if len(args) == 1 && args[0] == "-version" {
		return []byte(f.version + "\n"), nil
	}
	return nil, nil
}

func (f *fakeRun) Stream(ctx context.Context, _ io.Writer, _, name string, args ...string) error {
	_, err := f.Output(ctx, name, args...)
	return err
}

// release packs files the way `make release` does.
func release(t *testing.T, files map[string]string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for name, text := range files {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(text))}); err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, text)
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

func TestInstall(t *testing.T) {
	program := "stevedore95/stevedore95-linux-" + runtime.GOARCH
	unit := "stevedore95/stevedore95.service"
	good := map[string]string{program: "new program", unit: "new unit"}
	for _, c := range []struct {
		name, digest, says, unit string
		files                    map[string]string
		err, wantUnit            string
	}{
		{name: "good", says: "v0.2.0", files: good, wantUnit: "new unit"},
		{name: "own service file", says: "v0.2.0", files: good, unit: "mine", wantUnit: "mine"},
		{name: "damaged", says: "v0.2.0", files: good, digest: strings.Repeat("0", 64), err: "damaged"},
		{name: "no checksum", says: "v0.2.0", files: good, digest: "none", err: "no complete download"},
		{name: "other version", says: "v0.3.0", files: good, err: "instead of"},
		{name: "other processor", says: "v0.2.0", files: map[string]string{unit: "new unit"}, err: "this processor"},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := release(t, c.files)
			sum := sha256.Sum256(raw)
			if c.digest == "" {
				c.digest = hex.EncodeToString(sum[:])
			}
			var url string
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					w.WriteHeader(404)
				} else if r.URL.Path == "/releases/latest" {
					json.NewEncoder(w).Encode(map[string]any{"tag_name": "v0.2.0", "body": "notes", "assets": []map[string]string{{"name": "other", "url": url + "/x"}, {"name": asset, "url": url + "/file", "digest": "sha256:" + c.digest}}})
				} else {
					w.Write(raw)
				}
			}))
			defer ts.Close()
			url = ts.URL

			dir := t.TempDir()
			run := &fakeRun{version: c.says}
			s := &Service{Run: run, Has: func(string) bool { return true }, API: url, Version: "v0.1.0", Exe: dir + "/exe", Unit: dir + "/unit", Data: dir}
			old := string(packaging.Unit)
			if c.unit != "" {
				old = c.unit
			}
			for name, text := range map[string]string{s.Exe: "old program", s.Unit: old, dir + "/config.json": "{}", dir + "/update-failed": "v0.1.9"} {
				if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			rel, err := s.Latest(t.Context())
			if err != nil || !rel.Newer || rel.Notes != "notes" {
				t.Fatal(rel, err)
			}
			err = s.Install(t.Context(), io.Discard, rel)
			read := func(p string) string { raw, _ := os.ReadFile(p); return string(raw) }
			if _, e := os.Stat(s.Exe + ".new"); e == nil {
				t.Error("left the download behind")
			}
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatal(err)
				}
				if read(s.Exe) != "old program" || read(s.Unit) != old || strings.Contains(strings.Join(run.commands, "\n"), "system") {
					t.Fatal("something was changed", run.commands)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if read(s.Exe) != "new program" || read(s.Exe+".old") != "old program" || read(s.Unit) != c.wantUnit || read(dir+"/config.json.old") != "{}" || s.Failed() != "" {
				t.Fatal("not swapped")
			}
			if last := run.commands[len(run.commands)-1]; !strings.HasPrefix(last, "systemd-run ") || !strings.HasSuffix(last, " v0.2.0") {
				t.Fatal(run.commands)
			}
		})
	}
}

func TestPick(t *testing.T) {
	s := &Service{Has: func(p string) bool { return p == "apt" || p == "nala" }}
	for want, got := range map[string]string{"": "apt", "nala": "nala", "aptitude": "apt"} {
		if s.Pick(want) != got {
			t.Errorf("Pick(%q) = %q", want, s.Pick(want))
		}
	}
}
