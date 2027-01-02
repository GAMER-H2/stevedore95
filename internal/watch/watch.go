// Package watch tells when something in a folder changes, no matter which program did it.
//
// The kernel reports changes, so a folder where nothing happens costs nothing. Only where it can't see everything, such
// as on network drives and merged drives, the time of the folder is looked at every few seconds as well.
package watch

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/unix"
)

type Service struct {
	// Quiet is how long to wait for more changes, Pause the least time between two reports of a folder, and Every how
	// often folders are looked at where the kernel can't see everything. Zero values are fine.
	Quiet, Pause, Every time.Duration

	mu   sync.Mutex
	w    *fsnotify.Watcher
	dirs map[string]*dir
	next int
	tick *time.Ticker
}

type dir struct {
	each  map[int]func()
	look  bool // at its time
	mod   time.Time
	last  time.Time
	timer *time.Timer
}

func or(d, usual time.Duration) time.Duration {
	if d == 0 {
		return usual
	}
	return d
}

// far reports whether others can change what is in a folder without the kernel noticing.
func far(path string) bool {
	var st unix.Statfs_t
	if unix.Statfs(path, &st) != nil {
		return true
	}
	switch uint32(st.Type) {
	case 0x65735546, 0x6969, 0xff534d42, 0xfe534d42, 0x517b, 0x01021997: // FUSE, NFS, SMB and 9P
		return true
	}
	return false
}

func kernel(path string) bool {
	for _, p := range []string{"/proc", "/sys", "/dev"} {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

func modified(path string) time.Time {
	st, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// Dir calls fn soon after something in a folder changed, until stop is called. The folder doesn't have to exist.
func (s *Service) Dir(path string, fn func()) (stop func()) {
	path = filepath.Clean(path)
	if kernel(path) {
		return func() {}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dirs == nil {
		s.dirs = map[string]*dir{}
		if w, err := fsnotify.NewWatcher(); err == nil {
			s.w = w
			go s.listen(w)
		}
	}
	d := s.dirs[path]
	if d == nil {
		d = &dir{each: map[int]func(){}, mod: modified(path)}
		s.dirs[path] = d
		d.look = !s.add(path) || far(path)
		s.poll()
	}
	s.next++
	id := s.next
	d.each[id] = fn
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if delete(d.each, id); len(d.each) > 0 || s.dirs[path] != d {
			return
		}
		delete(s.dirs, path)
		if d.timer != nil {
			d.timer.Stop()
		}
		if s.w != nil {
			s.w.Remove(path)
		}
		s.poll()
	}
}

func (s *Service) add(path string) bool { return s.w != nil && s.w.Add(path) == nil }

// poll starts or stops looking at folders. The caller holds the lock.
func (s *Service) poll() {
	need := false
	for _, d := range s.dirs {
		need = need || d.look
	}
	if !need && s.tick != nil {
		s.tick.Stop()
		s.tick = nil
	}
	if need && s.tick == nil {
		t := time.NewTicker(or(s.Every, 4*time.Second))
		s.tick = t
		go func() {
			for range t.C {
				if !s.looked(t) {
					return
				}
			}
		}()
	}
}

// looked compares the times of folders. Slow network drives mustn't hold up the rest, so that happens without the lock.
func (s *Service) looked(t *time.Ticker) bool {
	s.mu.Lock()
	if s.tick != t {
		s.mu.Unlock()
		return false
	}
	paths := []string{}
	for p, d := range s.dirs {
		if d.look {
			paths = append(paths, p)
		}
	}
	s.mu.Unlock()
	for _, p := range paths {
		mod := modified(p)
		s.mu.Lock()
		if d := s.dirs[p]; d != nil && !mod.Equal(d.mod) {
			if d.mod.IsZero() && s.add(p) && !far(p) { // it is there again
				d.look = false
				s.poll()
			}
			d.mod = mod
			s.changed(d)
		}
		s.mu.Unlock()
	}
	return true
}

func (s *Service) listen(w *fsnotify.Watcher) {
	for {
		select {
		case e, ok := <-w.Events:
			if !ok {
				return
			}
			if strings.HasPrefix(filepath.Base(e.Name), ".saving-") { // for a moment, while Notepad saves
				continue
			}
			s.mu.Lock()
			if d := s.dirs[e.Name]; d != nil && e.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
				w.Remove(e.Name) // the folder itself is gone; another one can take its place
				d.look, d.mod = true, time.Time{}
				s.poll()
				s.changed(d)
			}
			if d := s.dirs[filepath.Dir(e.Name)]; d != nil {
				s.changed(d)
			}
			s.mu.Unlock()
		case _, ok := <-w.Errors: // too much at once
			if !ok {
				return
			}
			s.mu.Lock()
			for _, d := range s.dirs {
				s.changed(d)
			}
			s.mu.Unlock()
		}
	}
}

// changed reports a folder a little later, and not too often. The caller holds the lock.
func (s *Service) changed(d *dir) {
	if d.timer != nil {
		return
	}
	wait := max(or(s.Quiet, 150*time.Millisecond), or(s.Pause, time.Second)-time.Since(d.last))
	d.timer = time.AfterFunc(wait, func() {
		s.mu.Lock()
		d.timer, d.last = nil, time.Now()
		each := []func(){}
		for _, fn := range d.each {
			each = append(each, fn)
		}
		s.mu.Unlock()
		for _, fn := range each {
			fn()
		}
	})
}
