package server

import (
	"context"
	"io"
	"net/http"

	"github.com/GAMER-H2/stevedore95/internal/tailscale"
)

func (s *Server) tailscale(_ http.ResponseWriter, r *http.Request) (any, error) {
	st, err := s.Tailscale.Status(r.Context())
	return struct {
		tailscale.Status
		// Here is set if this browser comes over Tailscale, and would lose the connection.
		Here bool `json:"here"`
	}{st, tailscale.Over(r.RemoteAddr)}, err
}

func (s *Server) tailscaleOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	switch r.PathValue("op") {
	case "install":
		return s.Jobs.Start("Installing Tailscale", "packages", s.Tailscale.Install)
	case "start":
		return s.Jobs.Start("Starting Tailscale", "tailscale", func(ctx context.Context, w io.Writer) error { return s.Tailscale.StartDaemon(ctx, w) })
	case "up":
		return nil, s.Tailscale.Up(r.Context())
	case "down":
		return nil, s.Tailscale.Down(context.WithoutCancel(r.Context())) // the answer may not arrive any more
	case "signout":
		return nil, s.Tailscale.SignOut(context.WithoutCancel(r.Context()))
	case "offer":
		in, err := body[struct{ Home, Exit bool }](r)
		if err != nil {
			return nil, err
		}
		return nil, s.Tailscale.Offer(r.Context(), in.Home, in.Exit)
	}
	return nil, bad("unknown operation")
}
