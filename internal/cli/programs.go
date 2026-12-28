package cli

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/GAMER-H2/stevedore95/examples"
	"github.com/GAMER-H2/stevedore95/internal/programs"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/themes"
)

const programsHelp = `  programs                      lists the programs others made that you installed
  programs install ADDRESS      a repository or folder on GitHub, an archive, or a folder on this server
  programs update NAME          gets it from the same address again
  programs remove NAME          keeps what it saved, unless you add --data
  programs logs NAME            what its service printed
  programs new FOLDER           starts a program of your own from an example
  programs check FOLDER         checks a program without installing it

install and update ask first; --yes answers that. docs/programs.md explains how to make one.`

type program struct {
	store.Manifest
	Source    string
	Installed time.Time
	State     string
}

func (t *Tool) programs(args []string) error {
	yes, data := false, false
	rest := []string{}
	for _, a := range args {
		switch a {
		case "--yes", "-y":
			yes = true
		case "--data":
			data = true
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) == 2 && rest[0] == "new" {
		return t.newProgram(rest[1])
	}
	if len(rest) == 2 && rest[0] == "check" {
		m, scripts, err := programs.Inspect(rest[1])
		if err != nil {
			return err
		}
		t.describe(m, m.Packages.String(), scripts, "")
		fmt.Fprintln(t.Out, "\nEverything is fine. Install it with: sudo stevedore95 programs install", rest[1])
		return nil
	}
	if len(rest) == 2 && rest[0] == "install" {
		return t.install(rest[1], yes)
	}
	var list []program
	if err := t.call("GET", "/api/programs", nil, &list); err != nil {
		return err
	}
	if len(rest) == 0 || len(rest) == 1 && rest[0] == "list" {
		if t.json {
			return t.show(list)
		}
		if len(list) == 0 {
			fmt.Fprintln(t.Out, "No programs were added. Add one with: sudo stevedore95 programs install ADDRESS")
			return nil
		}
		rows := [][]string{{"NAME", "TITLE", "VERSION", "SERVICE", "ADDRESS"}}
		for _, p := range list {
			if p.Theme != nil {
				continue // "themes" lists them
			}
			rows = append(rows, []string{p.ID, p.Name, p.Version, cmp.Or(p.State, "-"), p.Source})
		}
		t.table(rows)
		return nil
	}
	if len(rest) != 2 {
		return usage("which program?")
	}
	for _, p := range list {
		if !strings.EqualFold(p.ID, rest[1]) && !strings.EqualFold(p.Name, rest[1]) {
			continue
		}
		switch rest[0] {
		case "update":
			return t.install(p.Source, yes)
		case "remove":
			q := ""
			if data {
				q = "?data=1"
			}
			return t.start("DELETE", "/api/programs/"+url.PathEscape(p.ID)+q, nil)
		case "logs":
			var v struct{ State, Log string }
			if err := t.call("GET", "/api/programs/"+url.PathEscape(p.ID)+"/log", nil, &v); err != nil {
				return err
			}
			fmt.Fprint(t.Out, v.Log)
			fmt.Fprintln(t.Err, "The service is:", cmp.Or(v.State, "not part of this program"))
			return nil
		}
		return usage("I don't know that command for programs")
	}
	return fmt.Errorf("there is no program called %s; \"stevedore95 programs\" lists them", rest[1])
}

func (t *Tool) describe(m store.Manifest, packages string, scripts []programs.Script, account string) {
	kind := "has a window on the desktop"
	if m.Theme != nil {
		kind = "adds a look for the desktop, which every user can pick in Settings > Appearance"
	} else if m.Terminal != "" {
		kind = "runs in a terminal window: " + m.Terminal
	} else if m.Graphical != "" {
		kind = "opens its own windows in the Viewer: " + m.Graphical
	}
	fmt.Fprintf(t.Out, "%s %s%s\n%s\n\n  - %s\n", m.Name, m.Version, yes(m.Author != "", ", by "+m.Author), m.Description, kind)
	if packages != "" {
		fmt.Fprintln(t.Out, "  - installs these packages:", packages)
	}
	if m.Service != nil {
		fmt.Fprintln(t.Out, "  - keeps a service running:", m.Service.Command)
	}
	if m.Root {
		fmt.Fprintln(t.Out, "  - runs as root, so it can change everything on this server")
	} else if account != "" {
		fmt.Fprintln(t.Out, "  - runs as the account", account)
	}
	for _, s := range scripts {
		fmt.Fprintf(t.Out, "  - has an %s script:\n\n    %s\n\n", s.Name, strings.ReplaceAll(strings.TrimSpace(s.Text), "\n", "\n    "))
	}
}

func (t *Tool) install(source string, yes bool) error {
	if !strings.Contains(source, "://") && !strings.HasPrefix(source, "github.com/") {
		full, err := filepath.Abs(source)
		if err != nil {
			return err
		}
		source = full
	}
	var l programs.Look
	if err := t.call("POST", "/api/programs/look", map[string]string{"source": source}, &l); err != nil {
		return err
	}
	t.describe(l.Manifest, strings.Join(l.Packages, ", "), l.Scripts, l.Account)
	if l.Current != "" {
		fmt.Fprintln(t.Out, "\nThis replaces version", l.Current)
	}
	if l.Other != "" {
		fmt.Fprintln(t.Out, "The installed one came from another address:", l.Other)
	}
	if !yes {
		if !term.IsTerminal(int(t.In.Fd())) {
			return errors.New("add --yes to install it")
		}
		ask := "Only install programs if you trust their author. Install it? [y/N] "
		if l.Manifest.Theme != nil {
			ask = "Install it? [y/N] "
		}
		fmt.Fprint(t.Out, "\n"+ask)
		in, _ := bufio.NewReader(t.In).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(in)); a != "y" && a != "yes" {
			return errors.New("nothing was changed")
		}
	}
	return t.start("POST", "/api/programs/install", map[string]string{"token": l.Token})
}

var notID = regexp.MustCompile(`[^a-z0-9]+`)

func (t *Tool) newProgram(dir string) error {
	return t.copyExample(dir, examples.Files, "programs/notes", "notes", "programs")
}

// copyExample starts a program or theme with the files of another one, under a name of its own.
var called = regexp.MustCompile(`("name": )"[^"]*"`)

// ownName calls a copy like its folder.
func ownName(raw []byte, id string) []byte {
	return called.ReplaceAll(raw, []byte(`${1}"`+strings.ToUpper(id[:1])+id[1:]+`"`))
}

func (t *Tool) copyExample(dir string, files fs.FS, from, old, command string) error {
	id := strings.Trim(notID.ReplaceAllString(strings.ToLower(filepath.Base(dir)), "-"), "-")
	if _, err := os.Stat(filepath.Join(dir, store.ManifestFile)); err == nil {
		return errors.New("there already is something in " + dir)
	}
	if len(id) < 2 || len(id) > 30 {
		return errors.New("the name of the folder needs 2 to 30 letters or digits")
	}
	err := fs.WalkDir(files, from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		to := filepath.Join(dir, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		raw, err := fs.ReadFile(files, p)
		if err != nil {
			return err
		}
		if d.Name() == store.ManifestFile {
			raw = []byte(strings.Replace(string(raw), `"id": "`+old+`"`, `"id": "`+id+`"`, 1))
			if themes.Builtin(old) { // two with one name would be hard to tell apart
				raw = ownName(raw, id)
			}
		}
		return os.WriteFile(to, raw, 0o644)
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(t.Out, "%s has an example now. Change it, then try it with:\n  sudo stevedore95 %s install %s\n", dir, command, dir)
	return nil
}
