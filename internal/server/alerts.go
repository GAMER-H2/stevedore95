package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/backup"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/notify"
	"github.com/GAMER-H2/stevedore95/internal/packages"
	"github.com/GAMER-H2/stevedore95/internal/shares"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// watch is what the background checks remember between rounds.
type watching struct {
	mu      sync.Mutex // one round at a time
	open    atomic.Int64
	sharing atomic.Pointer[string]  // the last problem with Samba
	seen    map[string]time.Time    // computers that are connected, by ID
	health  map[string]healthCheck  // by disk serial or path
	asked   time.Time               // when health was last read
	now     atomic.Pointer[[]alert] // for the Alerts window
	tried   map[string]time.Time    // alerts that couldn't be sent
	emptied time.Time               // when old items of the Recycle Bin were last deleted
}

type healthCheck struct {
	disk   string // model and name
	health disks.Health
}

type alert struct {
	ID        string    `json:"id"`
	Level     string    `json:"level"` // warning or error
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	Since     time.Time `json:"since"`
	Dismissed bool      `json:"dismissed"`
}

// Background runs schedules and checks until ctx ends.
func (s *Server) Background(ctx context.Context) {
	s.recover()
	s.startSFTP()
	go func() {
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				s.Sweep(now)
			}
		}
	}()
	// The service for sharing is gone after a restart with NixOS.
	if s.Packages.Kind() == packages.Nix || s.Shares != nil && s.Shares.Outdated() {
		go s.sharingChanged()
	}
	go func() {
		for { // soon after starting, when the network is there
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
				s.CheckDue(ctx, time.Now())
			}
		}
	}()
	t := time.NewTimer(2 * time.Minute) // disks and services settle first
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.Tick(ctx)
			t.Reset(time.Minute)
		}
	}
}

// recover marks work that a restart or power cut interrupted, so that it runs again.
func (s *Server) recover() {
	s.Store.Update(func(c *store.Config) error {
		fix := func(r *store.Run) {
			if r.Status == "running" {
				r.Status, r.Message = "interrupted", "Interrupted when the server or Stevedore95 restarted."
			}
		}
		for i := range c.Backups {
			fix(&c.Backups[i].Last)
		}
		if c.Parity != nil {
			fix(&c.Parity.Sync)
			fix(&c.Parity.Scrubbed)
		}
		return nil
	})
}

// Tick is one round: start what is due, then look for problems.
func (s *Server) Tick(ctx context.Context) {
	s.watch.mu.Lock()
	defer s.watch.mu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("background check: %v", r)
		}
	}()
	s.startDue(ctx, time.Now())
	s.look(ctx)
	if time.Since(s.watch.asked) > 30*time.Minute {
		s.checkHealth(ctx)
	}
	s.expire()
	s.report(ctx, s.problems(ctx, time.Now()))
}

func (s *Server) startDue(ctx context.Context, now time.Time) {
	c := s.Store.Get()
	for _, b := range c.Backups {
		if !backup.Due(b.Schedule, b.Paused, b.Added, b.Last, now) || s.busy("backup") {
			continue
		}
		if b.Last.Status == "waiting" && b.Mount != "" {
			// Look quietly whether the disk is back, instead of failing every minute.
			if gone, err := s.Disks.Missing([]string{b.Mount}); err != nil || gone != "" && !s.plugged(ctx, b.Mount) {
				continue
			}
		} else if b.Last.Status == "waiting" && now.Minute()%15 != 0 {
			continue
		}
		s.startBackup(b)
	}
	if p := c.Parity; p != nil && !s.busy("parity") {
		if backup.Due(p.Schedule, false, p.Added, p.Sync, now) {
			s.startSync(false)
		} else if p.Scrub && p.Sync.Status == "done" && min(now.Sub(p.Scrubbed.Started), now.Sub(p.Added)) > 7*24*time.Hour-2*time.Hour &&
			now.Sub(p.Sync.Finished) < time.Hour { // right after an update, once a week
			s.startScrub(false)
		}
	}
}

// plugged reports whether the disk for a mount point is connected.
func (s *Server) plugged(ctx context.Context, mountpoint string) bool {
	return s.Disks.Connected(ctx, mountpoint)
}

func (s *Server) checkHealth(ctx context.Context) {
	s.watch.asked = time.Now()
	if !s.Disks.Has("smartctl") {
		return
	}
	o, err := s.Disks.Glance(ctx)
	if err != nil {
		return
	}
	now := map[string]healthCheck{}
	for _, d := range o.Disks {
		key := cmp.Or(d.Serial, d.Path)
		h, err := s.Disks.Health(ctx, d.Path, true)
		if old, ok := s.watch.health[key]; ok && (err != nil || h.Asleep) {
			now[key] = old // a sleeping disk isn't woken; what it said before still holds
		} else if err == nil && !h.Asleep {
			now[key] = healthCheck{strings.TrimSpace(d.Model + " (" + d.Name + ")"), h}
		}
	}
	s.watch.health = now
}

func ago(t, now time.Time) string {
	if d := int(now.Sub(t).Hours() / 24); d != 1 {
		return fmt.Sprintf("%d days", d)
	}
	return "1 day"
}

// problems lists everything that needs attention right now.
func (s *Server) problems(ctx context.Context, now time.Time) []alert {
	out := []alert{}
	add := func(id, level, title, text string) {
		out = append(out, alert{ID: id, Level: level, Title: title, Text: text})
	}
	c := s.Store.Get()

	for key, h := range s.watch.health {
		switch h.health.Verdict {
		case "fail":
			add("health:"+key, "error", "Disk failing: "+h.disk, h.health.Reason)
		case "warn":
			add("health:"+key, "warning", "Disk needs attention: "+h.disk, h.health.Reason)
		}
		if limit := map[bool]int{true: 80, false: 60}[h.health.NVMe]; h.health.Temp >= limit {
			add("hot:"+key, "warning", "Disk is hot: "+h.disk, fmt.Sprintf("It is %d°C. Check the fans and the airflow.", h.health.Temp))
		}
	}
	for name, text := range s.Disks.Unwell() {
		add("raid:"+name, "error", "RAID array "+name+" has a disk missing", text+" Open My Computer to replace the disk.")
	}

	ejected := map[string]bool{} // backup disks that are supposed to be away
	for _, b := range c.Backups {
		if b.Mount != "" {
			ejected[b.Mount] = true
		}
	}
	if gone, err := s.Disks.Absent(); err == nil {
		for _, p := range gone {
			if !ejected[p] {
				add("mount:"+p, "error", "Disk missing: "+p, "The disk that belongs at "+p+" isn't mounted. It may have failed or come loose. If it is gone for good, open My Computer to forget it.")
			}
		}
	}
	if o, err := s.Disks.Glance(ctx); err == nil {
		done := map[string]bool{}
		full := func(at string, used, free uint64) {
			if total := used + free; !done[at] && total > 0 && free*100/total < 5 {
				add("full:"+at, "warning", "Almost full: "+at, fmt.Sprintf("Only %.1f GB is free on %s.", float64(free)/1e9, at))
			}
			done[at] = true
		}
		for _, p := range o.Pools {
			if p.Mounted {
				full(p.Mountpoint, p.Used, p.Free)
			}
		}
		for _, d := range o.Volumes() {
			if len(d.Mounts) > 0 && d.Pool == "" && !strings.HasPrefix(d.Mounts[0], "/boot") {
				full(d.Mounts[0], d.Used, d.Free)
			}
		}
		for _, z := range o.ZFS {
			if z.Health != "ONLINE" {
				add("zfs:"+z.Name, "error", "ZFS pool "+z.Name+" is "+strings.ToLower(z.Health), `Run "zpool status" in a terminal to see what is wrong.`)
			}
		}
	}

	for _, b := range c.Backups {
		switch b.Last.Status {
		case "failed":
			add("backup:"+b.ID, "error", "Backup failed: "+b.Name, b.Last.Message)
		case "partial":
			add("backup:"+b.ID, "warning", "Backup incomplete: "+b.Name, b.Last.Message)
		}
		since := b.Success
		if since.IsZero() {
			since = b.Added
		}
		if period := b.Schedule.Period(); !b.Paused && period > 0 && now.Sub(since) > 2*period+24*time.Hour && b.Last.Status != "running" {
			add("late:"+b.ID, "warning", "Backup overdue: "+b.Name, "It hasn't worked for "+ago(since, now)+". "+b.Last.Message)
		}
	}
	if p := c.Parity; p != nil {
		switch p.Sync.Status {
		case "blocked":
			add("sync", "warning", "Protection was not updated", p.Sync.Message+".")
		case "failed":
			add("sync", "error", "Protection could not be updated", p.Sync.Message)
		}
		if p.Damaged {
			add("damage", "error", "Damaged files found", "A check found damage on the protected disks. Open Disk Protection and choose Repair.")
		} else if p.Scrubbed.Status == "failed" {
			add("scrub", "warning", "The protected disks could not be checked", p.Scrubbed.Message)
		}
	}
	for _, p := range c.Computers {
		last := p.Last
		if last.IsZero() {
			last = p.Added
		}
		if p.WarnDays > 0 && now.Sub(last) > time.Duration(p.WarnDays)*24*time.Hour {
			add("computer:"+p.ID, "warning", p.Name+" hasn't backed up for "+ago(last, now), "Check that it is on, connected to your network, and that its backup program is running.")
		}
		if p.LimitGB > 0 && p.Used > int64(p.LimitGB)<<30 {
			add("limit:"+p.ID, "warning", p.Name+" is over its backup limit", fmt.Sprintf("It uses %.0f GB of %d GB. Raise the limit, or let its backup program keep fewer old versions.", float64(p.Used)/(1<<30), p.LimitGB))
		}
	}
	if s.Shares != nil && shares.Active(c) {
		if msg := s.watch.sharing.Load(); msg != nil && *msg != "" {
			add("sharing", "error", "File sharing has a problem", *msg)
		} else if !s.Shares.Running(ctx) {
			add("sharing", "error", "File sharing has stopped", "Other computers can't open the shared folders. Open File Sharing to start it again.")
		}
	}
	slices.SortStableFunc(out, func(a, b alert) int { return cmp.Or(cmp.Compare(a.Level, b.Level), cmp.Compare(a.ID, b.ID)) })
	return out
}

// report remembers new problems, forgets solved ones and sends both out.
func (s *Server) report(ctx context.Context, list []alert) {
	c := s.Store.Get()
	known := c.Known
	if known == nil {
		known = map[string]store.Known{}
	}
	changed := false
	now := time.Now()
	current := map[string]bool{}
	type message struct {
		id, title, text string
		urgent          bool
	}
	var send []message
	if s.watch.tried == nil {
		s.watch.tried = map[string]time.Time{}
	}
	wanted := notify.On(c.Notify)
	for i := range list {
		a := &list[i]
		current[a.ID] = true
		k, ok := known[a.ID]
		if !ok {
			k, changed = store.Known{Since: now, Title: a.Title}, true
			known[a.ID] = k
		}
		a.Since, a.Dismissed = k.Since, k.Dismissed
		if wanted && !k.Sent && !k.Dismissed && !(c.Notify.Quiet && a.Level != "error") && now.Sub(s.watch.tried[a.ID]) > 10*time.Minute {
			send = append(send, message{a.ID, a.Title, a.Text, a.Level == "error"})
		}
	}
	for id, k := range known {
		if !current[id] {
			delete(known, id)
			changed = true
			if k.Sent && wanted {
				send = append(send, message{"", "Solved: " + k.Title, "This no longer needs attention.", false})
			}
		}
	}
	for _, m := range send {
		err := notify.Send(ctx, c.Notify, c.Settings.ServerName, m.title, m.text, m.urgent)
		if err != nil {
			log.Printf("sending alert: %v", err)
			s.watch.tried[m.id] = now
		} else if k, ok := known[m.id]; ok {
			k.Sent = true
			known[m.id] = k
			changed = true
		}
	}
	if changed {
		s.Store.Update(func(c *store.Config) error {
			for id, k := range known { // it may have been dismissed in the meantime
				k.Dismissed = k.Dismissed || c.Known[id].Dismissed
				known[id] = k
			}
			c.Known = known
			return nil
		})
	}
	s.show(list)
}

func (s *Server) show(list []alert) {
	n := 0
	for _, a := range list {
		if !a.Dismissed {
			n++
		}
	}
	s.watch.now.Store(&list)
	s.watch.open.Store(int64(n))
}

func (s *Server) alerts(http.ResponseWriter, *http.Request) (any, error) {
	list := []alert{}
	if p := s.watch.now.Load(); p != nil {
		list = *p
	}
	n := s.Store.Get().Notify
	set := n.SMTPPassword != ""
	n.SMTPPassword = ""
	return map[string]any{"alerts": list, "notify": n, "passwordSet": set, "checked": s.watch.now.Load() != nil}, nil
}

func (s *Server) notifyForm(r *http.Request) (store.Notify, error) {
	in, err := body[store.Notify](r)
	if err != nil {
		return in, err
	}
	if in.SMTPPassword == "" { // shown as already set
		in.SMTPPassword = s.Store.Get().Notify.SMTPPassword
	}
	if in.SMTPHost == "" {
		in.SMTPPassword = ""
	}
	if err := notify.Check(in); err != nil {
		return in, bad(err.Error())
	}
	return in, nil
}

func (s *Server) saveNotify(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := s.notifyForm(r)
	if err != nil {
		return nil, err
	}
	return nil, s.Store.Update(func(c *store.Config) error { c.Notify = in; return nil })
}

func (s *Server) alertOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	switch r.PathValue("op") {
	case "check":
		s.watch.mu.Lock()
		s.checkHealth(r.Context())
		s.report(r.Context(), s.problems(r.Context(), time.Now()))
		s.watch.mu.Unlock()
		return s.alerts(nil, r)
	case "test":
		in, err := s.notifyForm(r)
		if err != nil {
			return nil, err
		}
		if !notify.On(in) {
			return nil, bad("enter where alerts should go first")
		}
		return nil, notify.Send(r.Context(), in, s.Store.Get().Settings.ServerName, "Test alert", "Alerts from this server will look like this.", false)
	case "dismiss":
		in, err := body[struct{ ID string }](r)
		if err != nil {
			return nil, err
		}
		err = s.Store.Update(func(c *store.Config) error {
			k, ok := c.Known[in.ID]
			if !ok {
				return errors.New("this alert is already gone")
			}
			k.Dismissed = true
			c.Known[in.ID] = k
			return nil
		})
		if p := s.watch.now.Load(); err == nil && p != nil {
			list := slices.Clone(*p)
			for i := range list {
				list[i].Dismissed = list[i].Dismissed || list[i].ID == in.ID
			}
			s.show(list)
		}
		return nil, err
	}
	return nil, bad("unknown operation")
}
