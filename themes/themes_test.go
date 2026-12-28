package themes_test

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/themes"
)

func TestBuiltinThemesAreComplete(t *testing.T) {
	icons := map[string]string{}
	for i, id := range themes.IDs {
		m, files := themes.Manifest(id), themes.Folder(id)
		if m.ID != id || m.Theme == nil {
			t.Fatal(id, "has the wrong manifest")
		}
		for _, f := range []string{m.Theme.CSS, m.Theme.Title, m.Theme.Preview, m.Icon} {
			if st, err := fs.Stat(files, f); err != nil || st.Size() < 200 {
				t.Error(id, f, "is missing or empty")
			}
		}
		own := themes.Icons(files, m.Theme.Icons)
		if i == 0 {
			icons = own
		}
		if len(own) < 40 || len(own) != len(icons) {
			t.Error(id, "has", len(own), "icons, the first theme", len(icons))
		}
		if odd := themes.Unknown(files, m.Theme.Icons); len(odd) > 0 {
			t.Error(id, "has icons the other one doesn't:", odd)
		}
		css, _ := fs.ReadFile(files, m.Theme.CSS)
		for _, u := range regexp.MustCompile(`url\(([^)"]+)\)`).FindAllStringSubmatch(string(css), -1) {
			if strings.HasPrefix(u[1], "%23") {
				continue // inside a drawing
			}
			if _, err := fs.Stat(files, path.Clean(u[1])); err != nil {
				t.Error(id, "uses", u[1], "which isn't there")
			}
		}
	}
	if first := themes.Stamp(); len(first) != 12 || themes.Stamp() != first {
		t.Error("the stamp changes")
	}
}
