package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/GAMER-H2/stevedore95/examples"
	"github.com/GAMER-H2/stevedore95/internal/programs"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/themes"
)

const themesHelp = `  themes                        lists the themes; each user picks one in Settings > Appearance
  themes install ADDRESS        a repository or folder on GitHub, an archive, or a folder on this server
  themes update NAME            gets it from the same address again
  themes remove NAME            everyone who uses it gets Windows 95 back
  themes new FOLDER [NAME]      starts a theme of your own from an example, or from a copy of a built-in theme
  themes check FOLDER           checks a theme without installing it

install and update ask first; --yes answers that. docs/themes.md explains how to make one.`

var elsewhere = regexp.MustCompile(`(?i)url\(\s*["']?(https?:)?//|@import\b`)

func (t *Tool) themes(args []string) error {
	rest := []string{}
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			rest = append(rest, a)
		}
	}
	if len(rest) >= 2 && rest[0] == "new" && len(rest) <= 3 {
		return t.newTheme(rest[1], strings.Join(rest[2:], ""))
	}
	if len(rest) == 2 && rest[0] == "check" {
		return t.checkTheme(rest[1])
	}
	if len(rest) > 0 && rest[0] != "list" {
		if len(rest) != 2 || rest[0] != "install" && rest[0] != "update" && rest[0] != "remove" {
			return usage("I don't know that command for themes")
		}
		if themes.Builtin(rest[1]) {
			return errors.New("this theme is a part of Stevedore95")
		}
		return t.programs(args) // a theme is a program without commands
	}
	var list []struct {
		store.Manifest
		Builtin bool
		Source  string
	}
	if err := t.call("GET", "/api/themes", nil, &list); err != nil {
		return err
	}
	if t.json {
		return t.show(list)
	}
	rows := [][]string{{"NAME", "TITLE", "VERSION", "ADDRESS"}}
	for _, v := range list {
		if v.Builtin {
			v.Source = "(built in)"
		}
		rows = append(rows, []string{v.ID, v.Name, v.Version, v.Source})
	}
	t.table(rows)
	return nil
}

func (t *Tool) checkTheme(dir string) error {
	m, _, err := programs.Inspect(dir)
	if err != nil {
		return err
	}
	if m.Theme == nil {
		return errors.New(`this is a program, not a theme; use "programs check"`)
	}
	if themes.Builtin(m.ID) {
		return fmt.Errorf("%s is the ID of a theme that comes with Stevedore95; it needs another one", m.ID)
	}
	t.describe(m, "", nil, "")
	files := os.DirFS(dir)
	if m.Theme.Icons != "" {
		if odd := themes.Unknown(files, m.Theme.Icons); len(odd) > 0 {
			fmt.Fprintln(t.Out, "\nThe desktop has no icons with these names, so they are never shown:", strings.Join(odd, ", "))
		}
	}
	if m.Theme.CSS != "" {
		if raw, err := fs.ReadFile(files, m.Theme.CSS); err == nil && elsewhere.Match(raw) {
			fmt.Fprintln(t.Out, "\nNote: a theme can't load anything from other addresses, and @import doesn't work. Everything has to be in its folder.")
		}
	}
	fmt.Fprintln(t.Out, "\nEverything needed is there. Install it with: sudo stevedore95 themes install", dir)
	return nil
}

func (t *Tool) newTheme(dir, from string) error {
	if from == "" {
		return t.copyExample(dir, examples.Files, "themes/hotdog", "hotdog", "themes")
	}
	if !themes.Builtin(from) {
		return errors.New("only these can be copied: " + strings.Join(themes.IDs, ", "))
	}
	if filepath.Base(dir) == from {
		return errors.New("your theme needs a name of its own")
	}
	return t.copyExample(dir, themes.Files, from, from, "themes")
}
