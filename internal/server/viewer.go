package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/exec"
	"strconv"
	"strings"

	"github.com/coder/websocket"

	"github.com/GAMER-H2/stevedore95/internal/account"
	"github.com/GAMER-H2/stevedore95/internal/viewer"
)

// AsTerminalUser prepares programs that run as the terminal account.
func (s *Server) AsTerminalUser(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	a, err := account.Find(s.Store.Get().Settings.TerminalUser)
	if err != nil {
		return nil, err
	}
	return a.Command(ctx, name, args...), nil
}

// viewerDesk is the connection that shows the windows of graphical programs on a desktop, and
// with sound=1 another one that plays their sound.
func (s *Server) viewerDesk(w http.ResponseWriter, r *http.Request) {
	u := s.auth.redeem(r.FormValue("ticket"))
	if u == nil || !u.IsAdmin() {
		http.Error(w, "please log in", http.StatusForbidden)
		return
	}
	ws, err := websocket.Accept(w, r, nil) // rejects other origins
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go s.whileAdmin(ctx, cancel, u.ID)
	if name := r.FormValue("desk"); r.FormValue("sound") == "1" {
		s.Viewer.ServeSound(ctx, ws, u.ID, name)
	} else {
		s.Viewer.Serve(ctx, ws, u.ID, name)
	}
}

func (s *Server) viewerRun(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Command string }](r)
	if err != nil {
		return nil, err
	}
	if in.Command = strings.TrimSpace(in.Command); in.Command == "" {
		return nil, bad("which program?")
	}
	log.Printf("%q is started in the Viewer by %s", in.Command, who(r).Name)
	cmd, err := s.AsTerminalUser(context.Background(), "/bin/sh", "-c", in.Command)
	if err != nil {
		return nil, err
	}
	return nil, needsViewer(s.Viewer.Run(cmd, who(r).ID))
}

func (s *Server) viewerEnd(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		return nil, bad("bad program")
	}
	return nil, s.Viewer.End(id)
}

func (s *Server) startGraphical(_ http.ResponseWriter, r *http.Request) (any, error) {
	p, err := s.program(who(r), r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if p.Graphical == "" {
		return nil, bad("this program doesn't open windows of its own")
	}
	in, err := body[struct{ File string }](r)
	if err != nil {
		return nil, err
	}
	cmd, err := s.Programs.Shell(context.Background(), p, p.Graphical, in.File)
	if err != nil {
		return nil, err
	}
	return nil, needsViewer(s.Viewer.Run(cmd, who(r).ID))
}

// needsViewer gives the missing package a status of its own, so that the desktop offers to install it.
func needsViewer(err error) error {
	if errors.Is(err, viewer.ErrMissing) {
		return apiError{http.StatusFailedDependency, err.Error()}
	}
	return err
}
