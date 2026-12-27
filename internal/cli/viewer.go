package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"github.com/GAMER-H2/stevedore95/internal/viewer"
)

const runHelp = `The program runs here, as you: its messages appear in this terminal and Ctrl+C
ends it. Its windows open on the desktop of every admin. Terminals on the
desktop don't need this: just type the name of the program there.

  stevedore95 run xeyes
  stevedore95 run gimp picture.png &`

const viewerHelp = `  viewer                lists the graphical programs that are open
  viewer install        installs what the Viewer needs (the packages xvfb and pulseaudio)
  viewer end NUMBER     ends a program; what isn't saved is lost`

func init() {
	checks = append(checks, func(t *Tool, line func(bool, string, string)) {
		var v viewer.Status
		if t.call("GET", "/api/viewer", nil, &v) != nil {
			return
		}
		text := "ready for graphical programs"
		if !v.Installed {
			text = "not installed, which only matters for graphical programs; install it with: sudo stevedore95 viewer install"
		} else if v.Display == "" {
			text = "it found no free display; look at: stevedore95 logs"
		}
		if v.Installed && v.Display != "" && !v.Sound {
			text += ", but without sound; add it with: sudo stevedore95 viewer install"
		}
		line(!v.Installed || v.Display != "", "Viewer", text)
	})
}

func (t *Tool) run(args []string) error {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	} else if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		t.help([]string{"run"})
		return nil
	}
	if len(args) == 0 {
		return usage("which program?")
	}
	path, err := exec.LookPath(args[0])
	if err != nil {
		return fmt.Errorf("there is no program called %s", args[0])
	}
	var v viewer.Status
	if err := t.call("GET", "/api/viewer", nil, &v); err != nil {
		return err
	}
	if !v.Installed {
		return errors.New("the Viewer needs the package xvfb; install it with: sudo stevedore95 viewer install")
	}
	if v.Display == "" {
		return errors.New("the Viewer isn't available; look at: stevedore95 logs")
	}
	if v.Desks == 0 {
		fmt.Fprintln(t.Err, "Open Stevedore95 in a browser as an admin to see the window.")
	}
	env := []string{}
	for _, e := range os.Environ() {
		// Programs would rather use a screen of their own, if this account has one.
		if name, _, _ := strings.Cut(e, "="); name != "DISPLAY" && name != "WAYLAND_DISPLAY" && name != "XAUTHORITY" && name != "XDG_SESSION_TYPE" {
			env = append(env, e)
		}
	}
	return syscall.Exec(path, args, append(env, v.Env...))
}

func (t *Tool) viewer(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "install":
		return t.start("POST", "/api/tools/viewer", nil)
	case len(args) == 2 && args[0] == "end":
		id, err := strconv.Atoi(args[1])
		if err != nil {
			return usage("which number?")
		}
		return t.call("DELETE", "/api/viewer/"+strconv.Itoa(id), nil, nil)
	case len(args) > 0:
		return usage("I don't know that command for the Viewer")
	}
	var v viewer.Status
	if err := t.call("GET", "/api/viewer", nil, &v); err != nil {
		return err
	}
	if t.json {
		return t.show(v)
	}
	if !v.Installed {
		fmt.Fprintln(t.Out, "The Viewer needs the package xvfb. Install it with: sudo stevedore95 viewer install")
		return nil
	}
	if !v.Sound {
		fmt.Fprintln(t.Err, "Programs are silent. Add sound with: sudo stevedore95 viewer install")
	}
	if len(v.Programs) == 0 {
		fmt.Fprintf(t.Out, "No graphical programs are open. The display is %s.\n", v.Display)
		return nil
	}
	rows := [][]string{{"NUMBER", "NAME", "PROCESS", "WINDOWS"}}
	for _, p := range v.Programs {
		rows = append(rows, []string{strconv.Itoa(p.ID), p.Name, strconv.Itoa(p.PID), strings.Join(p.Windows, " | ")})
	}
	t.table(rows)
	return nil
}
