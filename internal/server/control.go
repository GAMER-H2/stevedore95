package server

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/user"
	"slices"
	"strconv"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// The command line tool talks to the service through a socket that every
// account on the server can open. The kernel says who is on the other end:
// root may do what the owner can, and the terminal account may look around and
// show things on the desktop. Everybody else is refused.

type peerKey struct{}

// ConnContext notes the account behind a connection to the control socket.
func ConnContext(ctx context.Context, c net.Conn) context.Context {
	if u, ok := c.(*net.UnixConn); ok {
		uid, err := Peer(u)
		if err != nil {
			uid = -1
		}
		return context.WithValue(ctx, peerKey{}, uid)
	}
	return ctx
}

// ListenControl opens the control socket, unless another copy is using it.
func ListenControl(path string) (net.Listener, error) {
	if c, err := net.Dial("unix", path); err == nil {
		c.Close()
		return nil, errors.New("another copy of Stevedore95 is running")
	}
	os.Remove(path) // left behind by a power cut
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	return l, os.Chmod(path, 0o666)
}

// These show no passwords, unlike most of what an admin can read.
var forTerminal = []string{"GET /api/system", "GET /api/stats", "GET /api/apps", "GET /api/updater", "GET /api/alerts", "GET /api/jobs", "GET /api/programs", "GET /api/themes", "GET /api/viewer"}

// caller is who a request comes from: a logged-in user, or an account on the server.
func (s *Server) caller(r *http.Request) (*store.User, error) {
	uid, local := r.Context().Value(peerKey{}).(int)
	if !local {
		if u := s.auth.user(bearer(r)); u != nil {
			return u, nil
		}
		return nil, apiError{http.StatusUnauthorized, "please log in"}
	}
	c := s.Store.Get()
	u := c.TheOwner()
	if u == nil { // before the setup
		n := store.NewUser("root", store.Owner, "")
		u = &n
	}
	if uid == 0 || uid == os.Geteuid() {
		return u, nil
	}
	if a, err := user.Lookup(c.Settings.TerminalUser); err == nil && a.Uid == strconv.Itoa(uid) && slices.Contains(forTerminal, r.Method+" "+r.URL.Path) {
		return u, nil
	}
	return nil, forbidden("this needs sudo")
}
