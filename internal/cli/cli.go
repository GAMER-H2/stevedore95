// Package cli is the command line tool: "stevedore95 status" and so on. It asks
// the running service through its control socket.
package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// Tool is one call of the program.
type Tool struct {
	Socket  string // of the running service
	Version string // of this file
	Data    string // folder with the settings
	Guide   []byte // for AI agents
	Out     io.Writer
	Err     io.Writer
	In      *os.File
	// Password sets an account's password; a blank one becomes a random one.
	Password func(name, password string) (string, error)
	// Sounds adds the system sounds in a folder and returns their names.
	Sounds func(from string) ([]string, error)

	json bool
	http *http.Client
}

type command struct {
	name string
	args string
	help string
	more string
	run  func(t *Tool, args []string) error
}

var commands []command

func init() { // here, because help lists them all
	commands = []command{
		{"status", "", "Shows how the server and Stevedore95 are doing", "", (*Tool).status},
		{"apps", "[COMMAND NAME]", "Lists the apps, or controls one", appsHelp, (*Tool).apps},
		{"containers", "", "Lists every Docker container, and which app it belongs to", "", (*Tool).containers},
		{"programs", "[COMMAND NAME]", "Lists the programs that others made, or adds and removes them", programsHelp, (*Tool).programs},
		{"themes", "[COMMAND NAME]", "Lists the themes, or adds and removes them", themesHelp, (*Tool).themes},
		{"run", "COMMAND", "Runs a graphical program and shows its windows on the desktop", runHelp, (*Tool).run},
		{"viewer", "[COMMAND]", "Shows the graphical programs that are open, or ends one", viewerHelp, (*Tool).viewer},
		{"backups", "[run NAME]", "Lists the backups, or starts one", "", (*Tool).backups},
		{"alerts", "[check]", "Lists what needs attention, or looks again now", "", (*Tool).alerts},
		{"jobs", "[ID]", "Lists what Stevedore95 is doing, or shows the output of one job", "", (*Tool).jobs},
		{"update", "[check]", "Updates Stevedore95, or only looks for updates", "", (*Tool).update},
		{"start", "", "Starts the service", "", service("start")},
		{"stop", "", "Stops the service. Apps keep running", "", service("stop")},
		{"restart", "", "Restarts the service. Apps keep running", "", service("restart")},
		{"logs", "[-f] [-n LINES]", "Shows the log of the service; -f follows it", "", (*Tool).logs},
		{"users", "", "Lists the user accounts", "", (*Tool).users},
		{"password", "NAME", "Gives a user a new password", "\"owner\" works for the owner. This also works while the service is stopped.\nThe user is logged out everywhere.", (*Tool).password},
		{"sounds", "FOLDER", "Adds the system sounds in a folder", "Files with the classic Windows names, such as DING.WAV, are matched to events by themselves.", (*Tool).sounds},
		{"doctor", "", "Looks for common problems", "", (*Tool).doctor},
		{"api", "METHOD PATH [JSON]", "Sends a request to the service, for scripts", apiHelp, (*Tool).api},
		{"agents", "", "Prints the guide for AI agents that work on this server", "", func(t *Tool, _ []string) error { _, err := t.Out.Write(t.Guide); return err }},
		{"version", "", "Shows the version", "", func(t *Tool, _ []string) error { fmt.Fprintln(t.Out, t.Version); return nil }},
	}
}

const appsHelp = `  apps                  lists them
  apps start NAME       starts an app; also stop, restart and update
  apps update --all     updates every app that has an update
  apps check            looks for updates
  apps logs NAME [-f]   shows its log; -f follows it`

const apiHelp = `Everything the desktop does goes through these addresses, as the owner.

  api GET /api/disks
  api PUT /api/stacks/web '{"compose": "...", "env": "", "deploy": true}'

An answer with "id" and "status" is a job; "stevedore95 jobs ID" shows its output.`

// Known reports whether the program was called as a command line tool.
func Known(arg string) bool {
	return arg == "help" || slices.ContainsFunc(commands, func(c command) bool { return c.name == arg })
}

// Main runs a command and returns the exit code.
func (t *Tool) Main(args []string) int {
	t.http = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", t.Socket)
	}}}
	rest := []string{}
	for i, a := range args {
		if a == "--json" && args[0] != "run" {
			t.json = true
		} else if (a == "--help" || a == "-h") && args[0] != "run" {
			t.help(args[:1])
			return 0
		} else {
			rest = append(rest, args[i])
		}
	}
	if len(rest) == 0 || rest[0] == "help" {
		if len(rest) > 1 {
			t.help(rest[1:2])
		} else {
			t.help(nil)
		}
		return 0
	}
	for _, c := range commands {
		if c.name == rest[0] {
			err := c.run(t, rest[1:])
			if err == nil {
				return 0
			}
			var code *exec.ExitError
			if errors.As(err, &code) {
				return max(code.ExitCode(), 1)
			}
			fmt.Fprintln(t.Err, "stevedore95:", err)
			var u usage
			if errors.As(err, &u) {
				t.help([]string{c.name})
				return 2
			}
			return 1
		}
	}
	fmt.Fprintf(t.Err, "stevedore95: there is no command %q; \"stevedore95 help\" lists them all\n", rest[0])
	return 2
}

// usage is a command that was typed wrongly; its help follows.
type usage string

func (u usage) Error() string { return string(u) }

func none(args []string) error {
	if len(args) > 0 {
		return usage("I don't know what to do with " + args[0])
	}
	return nil
}

func (t *Tool) help(names []string) {
	for _, c := range commands {
		if len(names) == 1 && c.name == names[0] {
			fmt.Fprintf(t.Out, "%s.\n\nstevedore95 %s %s\n", c.help, c.name, c.args)
			if c.more != "" {
				fmt.Fprintln(t.Out, "\n"+c.more)
			}
			return
		}
	}
	fmt.Fprintf(t.Out, "Controls Stevedore95 %s.\n\nstevedore95 COMMAND\n\n", t.Version)
	rows := [][]string{}
	for _, c := range commands {
		rows = append(rows, []string{"  " + strings.TrimSpace(c.name+" "+c.args), c.help})
	}
	t.table(rows)
	fmt.Fprintln(t.Out, "\nMost commands need sudo. The terminal account of Stevedore95 may look at status, apps,\ncontainers, alerts, jobs, programs, themes and viewer without it. Add --json for output\nthat scripts can read. AI agents: read \"stevedore95 agents\" first.")
}

var errOff = errors.New("the Stevedore95 service isn't running; start it with: sudo stevedore95 start")

type apiError struct {
	Status int
	Text   string
}

func (e apiError) Error() string {
	if e.Text == "this needs sudo" {
		return "this needs sudo: sudo stevedore95 " + strings.Join(os.Args[1:], " ")
	}
	return e.Text
}

// call asks the service. out may be nil.
func (t *Tool) call(method, path string, in, out any) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, "http://stevedore95"+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	res, err := t.http.Do(req)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return errOff
	}
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err = io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		var e struct{ Error string }
		json.Unmarshal(raw, &e)
		return apiError{res.StatusCode, cmp.Or(e.Error, res.Status)}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// show prints an answer as it is, for --json.
func (t *Tool) show(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	v = lower(v)
	e := json.NewEncoder(t.Out)
	e.SetIndent("", "  ")
	e.SetEscapeHTML(false)
	return e.Encode(v)
}

// lower writes the names of fields as the API does: MemUsed is memUsed, ID is id.
func lower(v any) any {
	switch v := v.(type) {
	case []any:
		for i := range v {
			v[i] = lower(v[i])
		}
	case map[string]any:
		out := map[string]any{}
		for k, x := range v {
			if k == strings.ToUpper(k) {
				k = strings.ToLower(k)
			} else {
				k = strings.ToLower(k[:1]) + k[1:]
			}
			out[k] = lower(x)
		}
		return out
	}
	return v
}

// table prints rows in columns. The first one is the heading.
func (t *Tool) table(rows [][]string) {
	width := map[int]int{}
	for _, r := range rows {
		for i, c := range r {
			width[i] = max(width[i], utf8.RuneCountInString(c))
		}
	}
	for _, r := range rows {
		line := ""
		for i, c := range r {
			line += c + strings.Repeat(" ", width[i]-utf8.RuneCountInString(c)+3)
		}
		fmt.Fprintln(t.Out, strings.TrimRight(line, " "))
	}
}

type job struct {
	ID, Title, Status, Error, Log string
	Started                       time.Time
	Next                          int
}

// follow prints the output of a job until it ends.
func (t *Tool) follow(j job) error {
	fmt.Fprintln(t.Err, j.Title)
	for from := 0; ; {
		if err := t.call("GET", fmt.Sprintf("/api/jobs/%s?from=%d", url.PathEscape(j.ID), from), nil, &j); err != nil {
			return err
		}
		io.WriteString(t.Out, j.Log)
		from = j.Next
		switch j.Status {
		case "done":
			return nil
		case "failed":
			return errors.New(j.Error)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// start asks for something that takes a while, and follows it.
func (t *Tool) start(method, path string, in any) error {
	var j job
	if err := t.call(method, path, in, &j); err != nil {
		return err
	}
	return t.follow(j)
}

// exec runs another program in this terminal.
func (t *Tool) exec(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = t.In, t.Out, t.Err
	return cmd.Run()
}
