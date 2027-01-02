package server

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/power"
	"github.com/GAMER-H2/stevedore95/internal/procs"
	"github.com/GAMER-H2/stevedore95/internal/stats"
)

func (s *Server) system(_ http.ResponseWriter, r *http.Request) (any, error) {
	out := map[string]any{"system": stats.Describe(r.Context()), "version": s.Version, "root": os.Geteuid() == 0, "timezone": timezone()}
	if who(r).IsAdmin() {
		out["listening"] = s.Listening
	}
	info, err := s.Docker.Engine.Info(r.Context())
	if err != nil {
		out["dockerError"] = err.Error()
	} else {
		out["docker"] = info
	}
	return out, nil
}

func (s *Server) power(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Action string
		consent
	}](r)
	if err != nil {
		return nil, err
	}
	if in.Action != "reboot" && in.Action != "poweroff" {
		return nil, bad("unknown action")
	}
	if err := s.mayStop(r, in.Action, in.consent); err != nil {
		return nil, err
	}
	for _, j := range s.Jobs.List() {
		if j.Status == "running" {
			return nil, errors.New("still busy: " + j.Title)
		}
	}
	log.Printf("%s requested by %s from %s", in.Action, who(r).Name, r.RemoteAddr)
	_, err = s.Run.Output(r.Context(), "systemctl", in.Action)
	return nil, err
}

type nowReply struct {
	stats.Now
	Power    power.State `json:"power"`
	Started  int64       `json:"started"`  // changes when Stevedore95 restarts
	Alerts   int         `json:"alerts"`   // that an admin hasn't dismissed
	Updates  *found      `json:"updates"`  // for admins
	Messages int64       `json:"messages"` // changes when something happens in Messages
}

func (s *Server) statsNow(_ http.ResponseWriter, r *http.Request) (any, error) {
	s.lastSeen.Store(time.Now().UnixMilli())
	state := power.Scheduled(power.ScheduleFile)
	if p := s.leaving.Load(); p != nil {
		state = *p
	}
	out := nowReply{Now: s.Stats.Now(r.Context()), Power: state, Started: s.started, Messages: s.messages.Rev()}
	if who(r).IsAdmin() {
		out.Alerts, out.Updates = int(s.watch.open.Load()), s.found()
	}
	return out, nil
}

func (s *Server) endProcess(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Started int64
		Force   bool
	}](r)
	if err != nil {
		return nil, err
	}
	pid, err := strconv.ParseInt(r.PathValue("pid"), 10, 32)
	if err != nil {
		return nil, bad("bad process number")
	}
	log.Printf("end process %d requested by %s", pid, who(r).Name)
	return nil, procs.End(r.Context(), int32(pid), in.Started, in.Force)
}

func timezone() string {
	if raw, err := os.ReadFile("/etc/timezone"); err == nil && strings.TrimSpace(string(raw)) != "" {
		return strings.TrimSpace(string(raw))
	}
	if l, err := os.Readlink("/etc/localtime"); err == nil {
		if _, zone, ok := strings.Cut(l, "zoneinfo/"); ok {
			return zone
		}
	}
	return "Etc/UTC"
}

func (s *Server) job(_ http.ResponseWriter, r *http.Request) (any, error) {
	j := s.Jobs.Get(r.PathValue("id"))
	if j == nil {
		return nil, apiError{http.StatusNotFound, "that job is gone; Stevedore95 may have restarted"}
	}
	from, _ := strconv.Atoi(r.FormValue("from"))
	return j.View(from), nil
}
