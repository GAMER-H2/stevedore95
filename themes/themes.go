// Package themes holds the themes that come with Stevedore95. Each is a folder
// in the format that docs/themes.md explains, so "stevedore95 themes new" can
// also copy one to start from.
package themes

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

//go:embed windows-xp windows-7
var Files embed.FS

// IDs are in the order they are shown.
var IDs = []string{"windows-xp", "windows-7"}

func Builtin(id string) bool { return slices.Contains(IDs, id) }

var manifests = sync.OnceValue(func() map[string]store.Manifest {
	out := map[string]store.Manifest{}
	for _, id := range IDs {
		raw, err := Files.ReadFile(path.Join(id, store.ManifestFile))
		if err != nil {
			panic(err)
		}
		if out[id], err = store.ParseManifest(raw); err != nil {
			panic(id + ": " + err.Error())
		}
	}
	return out
})

func Manifest(id string) store.Manifest { return manifests()[id] }

// Folder has the files of one theme.
func Folder(id string) fs.FS {
	f, err := fs.Sub(Files, id)
	if err != nil {
		panic(err)
	}
	return f
}

// Stamp changes whenever a file of the built-in themes does, so that browsers can keep the files.
var Stamp = sync.OnceValue(func() string {
	h := sha256.New()
	fs.WalkDir(Files, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			raw, _ := Files.ReadFile(p)
			h.Write([]byte(p))
			h.Write(raw)
		}
		return err
	})
	return hex.EncodeToString(h.Sum(nil))[:12]
})

var pictures = []string{".svg", ".png", ".webp", ".jpg", ".jpeg", ".gif"}

func Picture(name string) bool { return slices.Contains(pictures, strings.ToLower(path.Ext(name))) }

// Icons finds the pictures in a theme's folder of icons, by the name of the
// icon they replace. Small versions are in the folder 16 and called "16/name".
func Icons(files fs.FS, dir string) map[string]string {
	out := map[string]string{}
	if dir == "" {
		return out
	}
	for _, sub := range []string{"", "16/"} {
		list, _ := fs.ReadDir(files, path.Join(dir, sub))
		for _, f := range list {
			if !f.IsDir() && Picture(f.Name()) {
				out[sub+strings.TrimSuffix(f.Name(), path.Ext(f.Name()))] = path.Join(dir, sub, f.Name())
			}
		}
	}
	return out
}

// Unknown lists the icons in a folder that the desktop doesn't have.
func Unknown(files fs.FS, dir string) []string {
	known := Icons(Folder(IDs[0]), Manifest(IDs[0]).Theme.Icons)
	out := []string{}
	for name := range Icons(files, dir) {
		if _, ok := known[strings.TrimPrefix(name, "16/")]; !ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}
