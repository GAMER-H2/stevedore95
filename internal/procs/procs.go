// Package procs lists the programs running on the server for Task Manager.
package procs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

type Process struct {
	PID       int32   `json:"pid"`
	Name      string  `json:"name"`
	User      string  `json:"user"`
	CPU       float64 `json:"cpu"` // percent of the whole server
	Mem       uint64  `json:"mem"`
	Command   string  `json:"command"`
	Container string  `json:"container,omitempty"` // ID
	Started   int64   `json:"started"`
	Kernel    bool    `json:"kernel"`
}

type seen struct {
	started int64
	cpu     float64
}

// Lister measures CPU use between calls. Several viewers share one measurement.
type Lister struct {
	mu   sync.Mutex
	at   time.Time
	prev map[int32]seen
	last []Process
}

const freshFor = 1500 * time.Millisecond

func (l *Lister) List(ctx context.Context) ([]Process, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.at) < freshFor && l.last != nil {
		return l.last, nil
	}
	if l.prev == nil || time.Since(l.at) > 30*time.Second { // nothing recent to compare with
		if _, err := l.scan(ctx); err != nil {
			return nil, err
		}
		select {
		case <-time.After(500 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	out, err := l.scan(ctx)
	if err == nil {
		l.last = out
	}
	return out, err
}

func (l *Lister) scan(ctx context.Context) ([]Process, error) {
	list, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	secs := now.Sub(l.at).Seconds() * float64(runtime.NumCPU())
	next := make(map[int32]seen, len(list))
	out := make([]Process, 0, len(list))
	for _, p := range list {
		started, err := p.CreateTimeWithContext(ctx)
		if err != nil {
			continue // it ended in the meantime
		}
		v := Process{PID: p.Pid, Started: started}
		v.Name, _ = p.NameWithContext(ctx)
		if t, err := p.TimesWithContext(ctx); err == nil {
			used := t.User + t.System
			next[p.Pid] = seen{started, used}
			if old, ok := l.prev[p.Pid]; ok && old.started == started && secs > 0 {
				v.CPU = min(100, max(0, (used-old.cpu)/secs*100))
			}
		}
		if m, err := p.MemoryInfoWithContext(ctx); err == nil && m != nil {
			v.Mem = m.RSS
		}
		if v.User, err = p.UsernameWithContext(ctx); err != nil { // accounts inside containers have no name here
			if ids, err := p.UidsWithContext(ctx); err == nil && len(ids) > 0 {
				v.User = fmt.Sprint(ids[0])
			}
		}
		v.Command, _ = p.CmdlineWithContext(ctx)
		v.Kernel = v.Command == "" && v.Mem == 0
		v.Container = container(p.Pid)
		out = append(out, v)
	}
	l.prev, l.at = next, now
	return out, nil
}

var cgroupRe = regexp.MustCompile(`docker[-/]([0-9a-f]{64})`)

func container(pid int32) string {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil {
		return ""
	}
	if m := cgroupRe.FindSubmatch(raw); m != nil {
		return string(m[1])
	}
	return ""
}

// End stops a process. started guards against the number having been reused.
func End(ctx context.Context, pid int32, started int64, force bool) error {
	if pid <= 1 || int(pid) == os.Getpid() {
		return errors.New("the server needs this process to run")
	}
	p, err := process.NewProcessWithContext(ctx, pid)
	if err != nil {
		return errors.New("this process has already ended")
	}
	if now, err := p.CreateTimeWithContext(ctx); err != nil || now != started {
		return errors.New("this process has already ended")
	}
	if cmd, _ := p.CmdlineWithContext(ctx); strings.TrimSpace(cmd) == "" {
		if m, err := p.MemoryInfoWithContext(ctx); err == nil && m != nil && m.RSS == 0 {
			return errors.New("this is part of the Linux kernel and can't be ended")
		}
	}
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	return p.SendSignalWithContext(ctx, sig)
}
