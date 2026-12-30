package server

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/term"
	"github.com/coder/websocket"
)

// whileAdmin closes an open terminal soon after its user stops being an admin.
func (s *Server) whileAdmin(ctx context.Context, stop func(), id string) {
	s.while(ctx, stop, id, false)
}

// while is the same; with agents, it is enough that the user may use those.
func (s *Server) while(ctx context.Context, stop func(), id string, agents bool) {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			c := s.Store.Get()
			if u := c.User(id); u == nil || !u.IsAdmin() && (!agents || !u.Agents) {
				stop()
				return
			}
		}
	}
}

var containerID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

func (s *Server) terminal(w http.ResponseWriter, r *http.Request) {
	u := s.auth.redeem(r.FormValue("ticket"))
	if u == nil || !u.IsAdmin() && r.FormValue("kind") != "agent" {
		http.Error(w, "please log in", http.StatusForbidden)
		return
	}
	id := r.FormValue("id")
	var cmd *exec.Cmd
	var err error
	switch kind := r.FormValue("kind"); {
	case kind == "upgrade":
	case kind == "host":
		dir := r.FormValue("dir")
		if dir != "" {
			dir, err = files.Clean(dir)
		}
		if err == nil {
			cmd, err = term.HostShell(s.Store.Get().Settings.TerminalUser, dir, s.Viewer.Env(u.ID))
		}
	case kind == "program":
		var p store.Program
		if p, err = s.programTerminal(u, id); err == nil {
			if cmd, err = s.Programs.Shell(context.Background(), p, p.Terminal, r.FormValue("file")); err == nil {
				cmd.SysProcAttr.Setpgid = false // it gets a session of its own
				cmd.Env = append(append(cmd.Env, "TERM=xterm-256color"), s.Viewer.Env(u.ID)...)
			}
		}
	case kind == "agent":
		var end func()
		if cmd, end, err = s.agentTerminal(u, r); err == nil {
			defer end()
		}
	case !containerID.MatchString(id):
		err = errors.New("bad container")
	case kind == "exec":
		cmd = exec.Command("docker", "exec", "-it", id, "sh", "-c", "command -v bash >/dev/null && exec bash || exec sh")
	case kind == "logs":
		cmd = exec.Command("docker", "logs", "--follow", "--tail", "500", id)
	default:
		err = errors.New("bad terminal")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ws, err := websocket.Accept(w, r, nil) // rejects other origins
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	cols, _ := strconv.ParseUint(r.FormValue("cols"), 10, 16)
	rows, _ := strconv.ParseUint(r.FormValue("rows"), 10, 16)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go s.while(ctx, cancel, u.ID, r.FormValue("kind") == "agent")
	size := term.Size{Cols: uint16(cols), Rows: uint16(rows)}
	if r.FormValue("kind") == "upgrade" {
		socket, err := s.upgrade()
		if err == nil {
			err = term.Join(ctx, ws, socket, size)
		}
		if err != nil {
			ws.Close(websocket.StatusInternalError, err.Error()[:min(len(err.Error()), 120)]) // the most a close can carry
		}
		return
	}
	if err := term.Serve(ctx, ws, cmd, size); err != nil {
		ws.Close(websocket.StatusInternalError, "could not start: "+err.Error())
	}
}
