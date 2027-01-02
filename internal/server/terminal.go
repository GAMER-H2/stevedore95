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
	kind, id := r.FormValue("kind"), r.FormValue("id")
	// Each part of this can fail, which has to be known before the connection is made.
	prepare := func() (cmd *exec.Cmd, end func(), err error) {
		switch {
		case kind == "host":
			dir := r.FormValue("dir")
			if dir != "" {
				if dir, err = files.Clean(dir); err != nil {
					return nil, nil, err
				}
			}
			cmd, err = term.HostShell(s.Store.Get().Settings.TerminalUser, dir, s.Viewer.Env(u.ID))
		case kind == "program":
			var p store.Program
			if p, err = s.programTerminal(u, id); err != nil {
				return nil, nil, err
			}
			if cmd, err = s.Programs.Shell(context.Background(), p, p.Terminal, r.FormValue("file")); err == nil {
				cmd.SysProcAttr.Setpgid = false // it gets a session of its own
				cmd.Env = append(append(cmd.Env, "TERM=xterm-256color"), s.Viewer.Env(u.ID)...)
			}
		case kind == "agent":
			cmd, end, err = s.agentTerminal(u, r)
		case !containerID.MatchString(id):
			err = errors.New("bad container")
		case kind == "exec":
			cmd = exec.Command("docker", "exec", "-it", id, "sh", "-c", "command -v bash >/dev/null && exec bash || exec sh")
		case kind == "logs":
			cmd = exec.Command("docker", "logs", "--follow", "--tail", "500", id)
		default:
			err = errors.New("bad terminal")
		}
		return cmd, end, err
	}
	cols, _ := strconv.ParseUint(r.FormValue("cols"), 10, 16)
	rows, _ := strconv.ParseUint(r.FormValue("rows"), 10, 16)
	size := term.Size{Cols: uint16(cols), Rows: uint16(rows)}

	// It belongs to a session and goes on with that, except for logs, which are there anyway.
	var shell *term.Shell
	var done func()
	var err error
	desk, name, anew := r.FormValue("session"), r.FormValue("shell"), false
	switch {
	case kind == "upgrade":
	case kind != "logs" && name != "" && len(name) < 64 && s.Desks.Of(desk, u.ID):
		shell, done, err = s.Desks.Shell(desk, name, kind, size, func() (*exec.Cmd, func(), error) { anew = true; return prepare() })
	default:
		var cmd *exec.Cmd
		var end func()
		if cmd, end, err = prepare(); err == nil {
			shell, err = term.Start(cmd, size)
			done = func() {
				if shell != nil {
					shell.End()
				}
				if end != nil {
					end()
				}
			}
			if err != nil {
				done()
			}
		}
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if done != nil {
		defer done()
	}
	ws, err := websocket.Accept(w, r, nil) // rejects other origins
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go s.while(ctx, cancel, u.ID, kind == "agent")
	if kind == "upgrade" {
		socket, err := s.upgrade(r.FormValue("again") == "1")
		if err == nil {
			err = term.Join(ctx, ws, socket, size)
		}
		if err != nil {
			ws.Close(websocket.StatusInternalError, err.Error()[:min(len(err.Error()), 120)]) // the most a close can carry
		}
		return
	}
	if anew && r.FormValue("again") == "1" { // the browser expected the one from before
		ws.Write(ctx, websocket.MessageText, []byte(`{"anew":true}`))
	}
	shell.Serve(ctx, ws, size)
}

// closeTerminal is for a window that was closed.
func (s *Server) closeTerminal(_ http.ResponseWriter, r *http.Request) (any, error) {
	if desk := r.PathValue("session"); s.Desks.Of(desk, who(r).ID) {
		s.Desks.EndShell(desk, r.PathValue("shell"))
	}
	return nil, nil
}
