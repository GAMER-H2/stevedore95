// Package jobs runs long operations that outlive the browser tab that started them.
package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"
	"time"
)

var ErrBusy = errors.New("another operation is already running on this item; wait for it to finish")

const (
	maxLog  = 512 << 10
	maxJobs = 50
	timeout = 6 * time.Hour
)

type Job struct {
	mu      sync.Mutex
	id      string
	title   string
	key     string
	log     []byte
	dropped int
	status  string // running, done, failed
	err     string
	started time.Time
}

type View struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Status  string    `json:"status"`
	Error   string    `json:"error,omitempty"`
	Started time.Time `json:"started"`
	Log     string    `json:"log"`
	Next    int       `json:"next"`
}

func (j *Job) Write(p []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.log = append(j.log, p...)
	if over := len(j.log) - maxLog; over > 0 {
		j.log = append([]byte(nil), j.log[over:]...)
		j.dropped += over
	}
	return len(p), nil
}

// View returns the job with log output from absolute offset from.
func (j *Job) View(from int) View {
	j.mu.Lock()
	defer j.mu.Unlock()
	start := min(max(from-j.dropped, 0), len(j.log))
	return View{ID: j.id, Title: j.title, Status: j.status, Error: j.err, Started: j.started,
		Log: string(j.log[start:]), Next: j.dropped + len(j.log)}
}

type Manager struct {
	mu   sync.Mutex
	jobs map[string]*Job
}

func New() *Manager { return &Manager{jobs: map[string]*Job{}} }

// Start runs fn in the background. Only one job per key runs at a time.
func (m *Manager) Start(title, key string, fn func(context.Context, io.Writer) error) (View, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.key == key && j.View(0).Status == "running" {
			return View{}, ErrBusy
		}
	}
	m.prune()
	b := make([]byte, 8)
	rand.Read(b)
	j := &Job{id: hex.EncodeToString(b), title: title, key: key, status: "running", started: time.Now()}
	m.jobs[j.id] = j
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		err := safely(func() error { return fn(ctx, j) })
		j.mu.Lock()
		defer j.mu.Unlock()
		j.status = "done"
		if err != nil {
			j.status, j.err = "failed", err.Error()
		}
	}()
	return j.View(0), nil
}

func safely(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
		}
	}()
	return fn()
}

func (m *Manager) Get(id string) *Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.jobs[id]
}

// List returns jobs without their logs, newest first.
func (m *Manager) List() []View {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []View{}
	for _, j := range m.jobs {
		v := j.View(0)
		v.Log = ""
		out = append(out, v)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Started.After(out[b].Started) })
	return out
}

func (m *Manager) prune() {
	for len(m.jobs) >= maxJobs {
		var oldest *Job
		for _, j := range m.jobs {
			if j.View(0).Status != "running" && (oldest == nil || j.started.Before(oldest.started)) {
				oldest = j
			}
		}
		if oldest == nil {
			return
		}
		delete(m.jobs, oldest.id)
	}
}
