// Package power notices when the machine is about to restart or switch off,
// whoever asked for it: the desktop, a terminal, SSH or a timer.
package power

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/run"
)

const (
	Reboot   = "reboot"
	PowerOff = "poweroff"
	Service  = "service" // only Stevedore95 itself is restarting
)

// ScheduleFile is where systemd records "shutdown +5" and similar.
const ScheduleFile = "/run/systemd/shutdown/scheduled"

type State struct {
	Action string `json:"action,omitempty"`
	At     int64  `json:"at,omitempty"` // unix ms; 0 means it is happening now
}

// Scheduled reads a planned shutdown, if there is one.
func Scheduled(file string) State {
	raw, err := os.ReadFile(file)
	if err != nil {
		return State{}
	}
	var s State
	for _, line := range strings.Split(string(raw), "\n") {
		k, v, _ := strings.Cut(line, "=")
		switch k {
		case "USEC":
			us, _ := strconv.ParseInt(v, 10, 64)
			s.At = us / 1000
		case "MODE":
			switch strings.Trim(v, `"`) {
			case "reboot", "kexec", "soft-reboot":
				s.Action = Reboot
			case "poweroff", "halt":
				s.Action = PowerOff
			}
		}
	}
	if s.At == 0 || s.Action == "" {
		return State{}
	}
	return s
}

// Stopping explains why this service was told to stop, from systemd's queue.
func Stopping(ctx context.Context, r run.Runner) State {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, _ := r.Output(ctx, "systemctl", "list-jobs", "--no-legend", "--plain", "--no-pager")
	return State{Action: parseJobs(string(out))}
}

func parseJobs(out string) string {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line) // number, unit, type, state
		if len(f) < 3 || f[2] != "start" {
			continue
		}
		switch f[1] {
		case "reboot.target", "kexec.target", "soft-reboot.target":
			return Reboot
		case "poweroff.target", "halt.target":
			return PowerOff
		}
	}
	return Service
}
