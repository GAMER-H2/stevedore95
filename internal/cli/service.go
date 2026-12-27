package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const unit = "stevedore95"

func service(verb string) func(*Tool, []string) error {
	return func(t *Tool, args []string) error {
		if len(args) > 0 {
			return fmt.Errorf("this controls Stevedore95 itself; for an app, use: stevedore95 apps %s %s", verb, args[0])
		}
		if err := root(); err != nil {
			return err
		}
		if err := t.exec("systemctl", verb, unit); err != nil {
			return err
		}
		if verb == "stop" {
			fmt.Fprintln(t.Out, "Stevedore95 is stopped. It starts again with the server, or with: sudo stevedore95 start")
			return nil
		}
		for range 40 {
			var s system
			if t.call("GET", "/api/system", nil, &s) == nil {
				fmt.Fprintln(t.Out, "Stevedore95", s.Version, "is running at", strings.Join(addresses(s.Listening), " and "))
				return nil
			}
			time.Sleep(250 * time.Millisecond)
		}
		return errors.New("Stevedore95 didn't answer; look at: stevedore95 logs")
	}
}

func (t *Tool) logs(args []string) error {
	return t.exec("journalctl", append([]string{"-u", unit, "-n", "100", "--no-pager"}, args...)...)
}

func output(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(raw)), err
}

// doctor checks the usual suspects, also when the service doesn't run.
func (t *Tool) doctor(args []string) error {
	if err := none(args); err != nil {
		return err
	}
	bad := 0
	line := func(ok bool, what, text string) {
		mark := "ok     "
		if !ok {
			mark = "PROBLEM"
			bad++
		}
		fmt.Fprintf(t.Out, "%s  %-14s %s\n", mark, what, text)
	}
	state, _ := output("systemctl", "is-active", unit)
	boot, _ := output("systemctl", "is-enabled", unit)
	line(state == "active", "Service", cmp.Or(state, "unknown")+", at startup: "+cmp.Or(boot, "unknown"))
	restarts, _ := output("systemctl", "show", "-p", "NRestarts", "--value", unit)
	if restarts != "" && restarts != "0" {
		line(false, "Crashes", "it was started again "+restarts+" times by itself; look at: stevedore95 logs")
	}

	var s system
	err := t.call("GET", "/api/system", nil, &s)
	if err != nil {
		line(false, "Connection", err.Error())
	} else {
		line(s.Version == t.Version, "Version", s.Version+yes(s.Version != t.Version, " is running, but "+t.Version+" is installed; restart it with: sudo stevedore95 restart"))
		line(len(s.Listening) > 0, "Addresses", strings.Join(addresses(s.Listening), ", "))
		if s.Docker != nil {
			line(true, "Docker", s.Docker.ServerVersion)
		} else {
			line(false, "Docker", s.DockerError)
		}
	}
	if v, err := output("docker", "compose", "version", "--short"); err != nil {
		line(false, "Compose", "the compose plugin of Docker is missing")
	} else {
		line(true, "Compose", v)
	}
	if err == nil {
		var u updater
		if t.call("GET", "/api/updater", nil, &u) == nil {
			line(u.Failed == "", "Last update", yes(u.Failed != "", u.Failed+" didn't start, so it was undone")+yes(u.Failed == "", "fine"))
			if u.Reboot {
				line(false, "Restart", "the server needs a restart to finish updates")
			}
		}
		var al struct{ Alerts []alert }
		if t.call("GET", "/api/alerts", nil, &al) == nil {
			for _, a := range al.Alerts {
				if !a.Dismissed {
					line(false, "Alert", a.Title)
				}
			}
		}
	}
	if os.Geteuid() == 0 {
		f, err := os.CreateTemp(t.Data, ".doctor-*")
		if err == nil {
			_, err = f.Write(make([]byte, 1<<20))
			err = errors.Join(err, f.Close(), os.Remove(f.Name()))
		}
		line(err == nil, "Settings", cmp.Or(yes(err == nil, t.Data+" can be written"), fmt.Sprint(err)))
	}
	for _, x := range checks {
		x(t, line)
	}
	if log, err := output("journalctl", "-u", unit, "-p", "warning", "-n", "5", "--since", "-1d", "--no-pager", "-q"); err == nil && log != "" {
		io.WriteString(t.Out, "\nThe latest warnings:\n"+log+"\n")
	}
	if bad > 0 {
		return fmt.Errorf("%s found", count(bad, "problem", "problems"))
	}
	fmt.Fprintln(t.Out, "\nNo problems found.")
	return nil
}

// checks are added by the features they belong to.
var checks []func(t *Tool, line func(ok bool, what, text string))
