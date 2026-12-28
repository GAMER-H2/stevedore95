package cli

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/programs"
	"golang.org/x/term"
)

type web struct {
	URL, Scheme, Host, Path string
	Port                    int
}

type container struct {
	ID, Name, Image, State, Status, Health, Stack, Title string
	Ports                                                []string
	Web                                                  *web
	Update                                               bool
}

type stack struct {
	Name, Title, State, Dir string
	Managed, Update         bool
	Containers              []container
}

type apps struct {
	Stacks     []stack
	Containers []container // outside of any app
	Error      string
}

func (a apps) all() []container {
	out := slices.Clone(a.Containers)
	for _, s := range a.Stacks {
		out = append(out, s.Containers...)
	}
	slices.SortFunc(out, func(a, b container) int { return cmp.Compare(a.Name, b.Name) })
	return slices.CompactFunc(out, func(a, b container) bool { return a.ID == b.ID })
}

func (t *Tool) load() (apps, error) {
	var a apps
	err := t.call("GET", "/api/apps", nil, &a)
	if err == nil && a.Error != "" {
		err = errors.New(a.Error)
	}
	return a, err
}

func yes(b bool, text string) string {
	if b {
		return text
	}
	return ""
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func size(n uint64) string {
	f, i := float64(n), 0
	for ; f >= 1024 && i < 5; i++ {
		f /= 1024
	}
	return fmt.Sprintf("%.*f %s", yesInt(i > 2, 1, 0), f, []string{"bytes", "KB", "MB", "GB", "TB", "PB"}[i])
}

func yesInt(b bool, x, y int) int {
	if b {
		return x
	}
	return y
}

func when(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Local().Format("2006-01-02 15:04")
}

type updater struct {
	Version, Package, Failed, Command string
	Release                           *struct {
		Version, Notes, Page string
		Newer                bool
	}
	Packages   []struct{ Security bool }
	Programs   []programs.Update
	PackagesAt time.Time
	Reboot     bool
}

type alert struct {
	ID, Level, Title, Text string
	Since                  time.Time
	Dismissed              bool
}

type system struct {
	System struct {
		Hostname, OS, Kernel, Arch, CPU string
		Cores                           int
	}
	Version, DockerError string
	Docker               *struct{ ServerVersion string }
	Listening            []string
}

func (t *Tool) status(args []string) error {
	if err := none(args); err != nil {
		return err
	}
	var s system
	var now struct {
		CPU, Load                                      float64
		MemUsed, MemTotal, DiskUsed, DiskTotal, Uptime uint64
	}
	var u updater
	var al struct{ Alerts []alert }
	var js []job
	for path, out := range map[string]any{"/api/system": &s, "/api/stats": &now, "/api/updater": &u, "/api/alerts": &al, "/api/jobs": &js} {
		if err := t.call("GET", path, nil, out); err != nil {
			return err
		}
	}
	a, dockerErr := t.load()
	running := slices.DeleteFunc(js, func(j job) bool { return j.Status != "running" })
	open := slices.DeleteFunc(al.Alerts, func(a alert) bool { return a.Dismissed })
	if t.json {
		return t.show(map[string]any{"version": s.Version, "listening": s.Listening, "system": s.System, "now": now, "updates": u, "alerts": open, "jobs": running, "apps": a.Stacks, "dockerError": s.DockerError})
	}
	up := time.Duration(now.Uptime) * time.Second
	rows := [][]string{
		{"Stevedore95", s.Version + ", at " + strings.Join(addresses(s.Listening), " and ")},
		{"Server", fmt.Sprintf("%s, %s, up for %d days and %d hours", s.System.Hostname, s.System.OS, int(up.Hours())/24, int(up.Hours())%24)},
		{"Load", fmt.Sprintf("CPU %.0f%%, memory %s of %s, system disk %s of %s", now.CPU, size(now.MemUsed), size(now.MemTotal), size(now.DiskUsed), size(now.DiskTotal))},
	}
	if dockerErr != nil {
		rows = append(rows, []string{"Apps", dockerErr.Error()})
	} else {
		run := 0
		for _, s := range a.Stacks {
			run += yesInt(s.State == "running", 1, 0)
		}
		all := a.all()
		up := len(slices.DeleteFunc(slices.Clone(all), func(c container) bool { return c.State != "running" }))
		rows = append(rows, []string{"Apps", fmt.Sprintf("%d of %d running; %d of %s", run, len(a.Stacks), up, count(len(all), "container", "containers"))})
	}
	for _, j := range running {
		rows = append(rows, []string{"Busy", j.Title})
	}
	rows = append(rows, []string{"Updates", updates(u, a)})
	if len(open) == 0 {
		rows = append(rows, []string{"Alerts", "none"})
	}
	for _, a := range open {
		rows = append(rows, []string{"Alert", a.Title})
	}
	t.table(rows)
	return nil
}

func addresses(listening []string) []string {
	name, _ := os.Hostname()
	out := []string{}
	for _, l := range listening {
		if host, port, ok := cut(l); ok {
			if host == "" || host == "::" || host == "0.0.0.0" {
				host = name
			}
			out = append(out, "http://"+host+yes(port != "80", ":"+port))
		}
	}
	return out
}

func cut(addr string) (host, port string, ok bool) {
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return "", "", false
	}
	return strings.Trim(addr[:i], "[]"), addr[i+1:], true
}

func updates(u updater, a apps) string {
	out := []string{}
	if u.Release != nil && u.Release.Newer {
		out = append(out, "Stevedore95 "+u.Release.Version)
	}
	n := 0
	for _, s := range a.Stacks {
		n += yesInt(s.Update, 1, 0)
	}
	if n > 0 {
		out = append(out, count(n, "app", "apps"))
	}
	if len(u.Programs) > 0 {
		out = append(out, count(len(u.Programs), "program or theme", "programs and themes"))
	}
	if len(u.Packages) > 0 {
		out = append(out, count(len(u.Packages), "system package", "system packages"))
	}
	if u.Reboot {
		out = append(out, "the server needs a restart")
	}
	if len(out) == 0 {
		return "none"
	}
	return strings.Join(out, ", ")
}

func (t *Tool) apps(args []string) error {
	if len(args) == 1 && args[0] == "check" {
		if err := t.call("POST", "/api/updates", nil, nil); err != nil {
			return err
		}
		args = nil
	}
	a, err := t.load()
	if err != nil {
		return err
	}
	if len(args) == 0 || len(args) == 1 && args[0] == "list" {
		if t.json {
			return t.show(a.Stacks)
		}
		if len(a.Stacks) == 0 {
			fmt.Fprintln(t.Out, "No apps are installed.")
			return nil
		}
		rows := [][]string{{"NAME", "TITLE", "STATE", "CONTAINERS", "PORTS", "UPDATE"}}
		for _, s := range a.Stacks {
			up, ports := 0, []string{}
			for _, c := range s.Containers {
				up += yesInt(c.State == "running", 1, 0)
				ports = append(ports, c.Ports...)
			}
			rows = append(rows, []string{s.Name, s.Title, s.State, fmt.Sprintf("%d of %d", up, len(s.Containers)), short(ports), yes(s.Update, "available")})
		}
		t.table(rows)
		return nil
	}
	if len(args) == 2 && args[0] == "update" && args[1] == "--all" {
		done := 0
		var failed []error
		for _, s := range a.Stacks {
			if s.Update {
				done++
				failed = append(failed, t.start("POST", "/api/stacks/"+url.PathEscape(s.Name)+"/update", nil))
			}
		}
		if done == 0 {
			fmt.Fprintln(t.Out, "No app has an update. \"stevedore95 apps check\" looks again.")
		}
		return errors.Join(failed...)
	}
	if len(args) < 2 {
		return usage("which app?")
	}
	i := slices.IndexFunc(a.Stacks, func(s stack) bool { return strings.EqualFold(s.Name, args[1]) || strings.EqualFold(s.Title, args[1]) })
	if i < 0 {
		return fmt.Errorf("there is no app called %s; \"stevedore95 apps\" lists them", args[1])
	}
	s := a.Stacks[i]
	if args[0] == "logs" {
		if len(s.Containers) == 1 {
			return t.exec("docker", append(append([]string{"logs", "--tail", "200"}, args[2:]...), s.Containers[0].ID)...)
		}
		return t.exec("docker", append([]string{"compose", "-p", s.Name, "logs", "--tail", "200"}, args[2:]...)...)
	}
	action := map[string]string{"start": "up", "stop": "stop", "restart": "restart", "update": "update"}[args[0]]
	if action == "" || len(args) > 2 {
		return usage("I don't know that command for apps")
	}
	return t.start("POST", "/api/stacks/"+url.PathEscape(s.Name)+"/"+action, nil)
}

func short(ports []string) string {
	ports = slices.Clone(ports)
	slices.Sort(ports)
	return strings.Join(slices.Compact(ports), ", ")
}

func (t *Tool) containers(args []string) error {
	if err := none(args); err != nil {
		return err
	}
	a, err := t.load()
	if err != nil {
		return err
	}
	all := a.all()
	if t.json {
		return t.show(all)
	}
	rows := [][]string{{"NAME", "APP", "STATE", "IMAGE", "PORTS", "UPDATE"}}
	for _, c := range all {
		rows = append(rows, []string{c.Name, cmp.Or(c.Stack, "-"), c.State + yes(c.Health != "" && c.Health != "healthy", " ("+c.Health+")"), c.Image, short(c.Ports), yes(c.Update, "available")})
	}
	t.table(rows)
	return nil
}

type backup struct {
	ID, Name, Dest string
	Sources        []string
	Paused         bool
	Last           struct {
		Status, Message string
		Started         time.Time
	}
	Success time.Time
}

func (t *Tool) backups(args []string) error {
	var v struct{ Backups []backup }
	if err := t.call("GET", "/api/backups", nil, &v); err != nil {
		return err
	}
	list := v.Backups
	if len(args) == 2 && args[0] == "run" {
		i := slices.IndexFunc(list, func(b backup) bool { return strings.EqualFold(b.Name, args[1]) })
		if i < 0 {
			return fmt.Errorf("there is no backup called %s", args[1])
		}
		return t.start("POST", "/api/backups/"+list[i].ID+"/run", nil)
	}
	if err := none(args); err != nil {
		return err
	}
	if t.json {
		return t.show(list)
	}
	if len(list) == 0 {
		fmt.Fprintln(t.Out, "No backups are set up.")
		return nil
	}
	rows := [][]string{{"NAME", "LAST RUN", "RESULT", "LAST COMPLETE"}}
	for _, b := range list {
		rows = append(rows, []string{b.Name, when(b.Last.Started), cmp.Or(b.Last.Status, "-") + yes(b.Paused, " (paused)") + yes(b.Last.Message != "", ": "+b.Last.Message), when(b.Success)})
	}
	t.table(rows)
	return nil
}

func (t *Tool) alerts(args []string) error {
	var v struct{ Alerts []alert }
	method, path := "GET", "/api/alerts"
	if len(args) == 1 && args[0] == "check" {
		method, path = "POST", "/api/alerts/check"
	} else if err := none(args); err != nil {
		return err
	}
	if err := t.call(method, path, nil, &v); err != nil {
		return err
	}
	if t.json {
		return t.show(v.Alerts)
	}
	if len(v.Alerts) == 0 {
		fmt.Fprintln(t.Out, "Nothing needs attention.")
	}
	for _, a := range v.Alerts {
		fmt.Fprintf(t.Out, "%s: %s%s\n  %s\n  Since %s\n", strings.ToUpper(a.Level), a.Title, yes(a.Dismissed, " (dismissed)"), strings.ReplaceAll(a.Text, "\n", "\n  "), when(a.Since))
	}
	return nil
}

func (t *Tool) jobs(args []string) error {
	if len(args) == 1 {
		var j job
		if err := t.call("GET", "/api/jobs/"+url.PathEscape(args[0]), nil, &j); err != nil {
			return err
		}
		return t.follow(j)
	}
	if err := none(args); err != nil {
		return err
	}
	var js []job
	if err := t.call("GET", "/api/jobs", nil, &js); err != nil {
		return err
	}
	if t.json {
		return t.show(js)
	}
	if len(js) == 0 {
		fmt.Fprintln(t.Out, "Nothing has run since Stevedore95 started.")
		return nil
	}
	rows := [][]string{{"ID", "STARTED", "STATUS", "TITLE"}}
	for _, j := range js {
		rows = append(rows, []string{j.ID, when(j.Started), j.Status, j.Title + yes(j.Error != "", ": "+j.Error)})
	}
	t.table(rows)
	return nil
}

func (t *Tool) update(args []string) error {
	look := len(args) == 1 && (args[0] == "check" || args[0] == "--check")
	if !look {
		if err := none(args); err != nil {
			return err
		}
	}
	if err := t.call("POST", "/api/updater/release", nil, nil); err != nil {
		return err
	}
	if look {
		for _, p := range []string{"/api/updater/packages", "/api/updates", "/api/updater/programs"} {
			if err := t.call("POST", p, nil, nil); err != nil {
				fmt.Fprintln(t.Err, err)
			}
		}
	}
	var u updater
	if err := t.call("GET", "/api/updater", nil, &u); err != nil {
		return err
	}
	if look {
		a, _ := t.load()
		if t.json {
			return t.show(map[string]any{"stevedore95": u.Release, "packages": len(u.Packages), "programs": u.Programs, "apps": slices.DeleteFunc(a.Stacks, func(s stack) bool { return !s.Update })})
		}
		new := u.Release != nil && u.Release.Newer
		fmt.Fprintln(t.Out, "Stevedore95:", u.Version, yes(!new, "is the newest version"))
		if new {
			fmt.Fprintf(t.Out, "  %s is available; install it with: sudo stevedore95 update\n  %s\n", u.Release.Version, strings.ReplaceAll(strings.TrimSpace(u.Release.Notes), "\n", "\n  "))
		}
		names := []string{}
		for _, s := range a.Stacks {
			if s.Update {
				names = append(names, s.Name)
			}
		}
		fmt.Fprintln(t.Out, "Apps:", cmp.Or(strings.Join(names, ", "), "no updates"))
		if len(names) > 0 {
			fmt.Fprintln(t.Out, "  Install them with: sudo stevedore95 apps update --all")
		}
		names = names[:0]
		for _, p := range u.Programs {
			names = append(names, p.ID+" "+p.To)
		}
		fmt.Fprintln(t.Out, "Programs and themes:", cmp.Or(strings.Join(names, ", "), "no updates"))
		if len(names) > 0 {
			fmt.Fprintln(t.Out, "  Install them with: sudo stevedore95 programs update NAME, or themes update NAME")
		}
		fmt.Fprintln(t.Out, "System packages:", len(u.Packages))
		if len(u.Packages) > 0 && u.Command != "" {
			fmt.Fprintln(t.Out, "  Install them with the Updater on the desktop, or with:", u.Command)
		}
		return nil
	}
	if u.Release == nil || !u.Release.Newer {
		fmt.Fprintln(t.Out, u.Version, "is the newest version.")
		return nil
	}
	want := u.Release.Version
	if err := t.start("POST", "/api/updater/install", nil); err != nil {
		return err
	}
	// The service restarts a few seconds later, and goes back if that fails.
	for range 60 {
		time.Sleep(time.Second)
		var s system
		if t.call("GET", "/api/system", nil, &s) == nil && s.Version == want {
			fmt.Fprintln(t.Out, "Stevedore95", want, "is running.")
			return nil
		}
		if t.call("GET", "/api/updater", nil, &u) == nil && u.Failed == want {
			return fmt.Errorf("%s didn't start on this server, so %s is running again", want, u.Version)
		}
	}
	return errors.New("the new version didn't answer in time; look at: stevedore95 logs")
}

func (t *Tool) users(args []string) error {
	if err := none(args); err != nil {
		return err
	}
	var list []struct{ Name, Role string }
	if err := t.call("GET", "/api/users", nil, &list); err != nil {
		return err
	}
	if t.json {
		return t.show(list)
	}
	rows := [][]string{{"NAME", "TYPE"}}
	for _, u := range list {
		rows = append(rows, []string{u.Name, u.Role})
	}
	t.table(rows)
	return nil
}

func (t *Tool) password(args []string) error {
	if len(args) != 1 {
		return usage("whose password?")
	}
	if err := root(); err != nil {
		return err
	}
	var typed string
	if fd := int(t.In.Fd()); term.IsTerminal(fd) {
		read := func(ask string) (string, error) {
			fmt.Fprint(t.Err, ask)
			raw, err := term.ReadPassword(fd)
			fmt.Fprintln(t.Err)
			return string(raw), err
		}
		var err error
		if typed, err = read("New password (blank for a random one): "); err != nil {
			return err
		}
		if typed != "" {
			again, err := read("Again: ")
			if err != nil {
				return err
			}
			if again != typed {
				return errors.New("the passwords are different, so nothing was changed")
			}
		}
	}
	set, err := t.Password(args[0], typed)
	if err != nil {
		return err
	}
	if typed == "" {
		fmt.Fprintln(t.Out, "New password:", set)
	} else {
		fmt.Fprintln(t.Out, "The password was changed.")
	}
	return nil
}

func root() error {
	if os.Geteuid() != 0 {
		return apiError{403, "this needs sudo"}
	}
	return nil
}

func (t *Tool) sounds(args []string) error {
	if len(args) != 1 {
		return usage("which folder?")
	}
	if err := root(); err != nil {
		return err
	}
	added, err := t.Sounds(args[0])
	for _, name := range added {
		fmt.Fprintln(t.Out, "Added", name)
	}
	return err
}

// api passes a request on as it is.
func (t *Tool) api(args []string) error {
	if len(args) < 2 || len(args) > 3 || !strings.HasPrefix(args[1], "/api/") {
		return usage("give a method and an address, such as: GET /api/stats")
	}
	var in json.RawMessage
	if len(args) == 3 {
		if in = json.RawMessage(args[2]); !json.Valid(in) {
			return usage("this isn't JSON: " + args[2])
		}
	}
	var out json.RawMessage
	if err := t.call(strings.ToUpper(args[0]), args[1], in, &out); err != nil {
		return err
	}
	var b bytes.Buffer
	if err := json.Indent(&b, out, "", "  "); err != nil {
		return err
	}
	fmt.Fprintln(t.Out, strings.TrimSpace(b.String()))
	return nil
}
