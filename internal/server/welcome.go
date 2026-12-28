package server

import (
	"context"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/basics"
	"github.com/GAMER-H2/stevedore95/internal/network"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// welcome says whether the Setup Wizard opens by itself.
func (s *Server) welcome(http.ResponseWriter, *http.Request) (any, error) {
	return map[string]bool{"show": s.Store.Get().Welcome}, nil
}

func (s *Server) saveWelcome(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Show bool }](r)
	if err != nil {
		return nil, err
	}
	return nil, s.Store.Update(func(c *store.Config) error { c.Welcome = in.Show; return nil })
}

func (s *Server) basics(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.Basics.Status(r.Context(), r.FormValue("zone")), nil
}

func (s *Server) doBasics(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[basics.Wish](r)
	if err != nil {
		return nil, err
	}
	in.Name = strings.ToLower(strings.TrimSpace(in.Name))
	if err := in.Check(); err != nil {
		return nil, bad(err.Error())
	}
	if s.Updater.Upgrading() {
		return nil, bad("the system is being upgraded; wait for that to finish")
	}
	old := s.Basics.Status(r.Context(), "").Host
	return s.Jobs.Start("Setting up the server", "packages", func(ctx context.Context, w io.Writer) error {
		err := s.Basics.Do(ctx, w, in)
		if slices.Contains(in.Items, basics.Name) && s.Basics.Status(ctx, "").Host == in.Name {
			// The desktop is called like the server, unless somebody chose another name for it.
			if err := s.Store.Update(func(c *store.Config) error {
				if c.Settings.ServerName == old {
					c.Settings.ServerName = in.Name
				}
				return nil
			}); err != nil {
				log.Print(err)
			}
		}
		return err
	})
}

func (s *Server) network(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.Network.Status(r.Context())
}

func (s *Server) networkOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	type wish struct {
		network.Fixed
		SSID     string
		Password string
	}
	in, err := body[wish](r)
	if err != nil {
		return nil, err
	}
	switch r.PathValue("op") {
	case "fix":
		return s.Network.Fix(r.Context(), in.Fixed)
	case "keep":
		return nil, s.Network.Keep("")
	case "scan":
		return s.Network.Scan(r.Context(), in.Link)
	case "connect":
		return s.Jobs.Start("Connecting to the network", "network", func(ctx context.Context, w io.Writer) error {
			return s.Network.Connect(ctx, in.Link)
		})
	case "join":
		return s.Jobs.Start("Connecting to Wi-Fi", "network", func(ctx context.Context, w io.Writer) error {
			return s.Network.Join(ctx, w, in.Link, in.SSID, in.Password)
		})
	}
	return nil, bad("unknown operation")
}

// keepAddress is opened at the server's new address, which proves that it works. The
// browser isn't logged in there, so the address carries a secret made for this change.
func (s *Server) keepAddress(w http.ResponseWriter, r *http.Request) {
	if err := s.Network.Keep(r.PathValue("token")); err != nil {
		log.Printf("confirming the new address: %v", err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
