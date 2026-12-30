package server

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"slices"

	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

func (s *Server) apps(_ http.ResponseWriter, r *http.Request) (any, error) {
	stacks, containers, err := s.Docker.Snapshot(r.Context())
	if !who(r).IsAdmin() { // no paths on the server, and nothing to manage
		for i := range stacks {
			stacks[i].Dir, stacks[i].Files, stacks[i].Managed, stacks[i].InStacks = "", []string{}, false, false
		}
	}
	out := map[string]any{"stacks": stacks, "containers": containers, "programs": s.programViews(who(r))}
	if err != nil {
		out["error"] = err.Error()
	}
	return out, nil
}

func (s *Server) containerAction(_ http.ResponseWriter, r *http.Request) (any, error) {
	if u := who(r); !u.IsAdmin() && (!u.RunApps || !slices.Contains([]string{"start", "stop", "restart"}, r.PathValue("action"))) {
		return nil, forbidden("your account can't do that; ask an admin")
	}
	return nil, s.Docker.Engine.Action(r.Context(), r.PathValue("id"), r.PathValue("action"))
}

func (s *Server) saveShortcut(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[store.Shortcut](r)
	if err != nil {
		return nil, err
	}
	if err := in.Check(); err != nil {
		return nil, bad(err.Error())
	}
	if in.Icon != "" && !validIcon(in.Icon) {
		return nil, bad("the icon must be a dashboard-icons name or an https:// address")
	}
	if !slices.Contains([]string{"", "window", "tab"}, in.Open) {
		return nil, bad("unknown setting for the app")
	}
	return nil, s.Store.Update(func(c *store.Config) error {
		if reflect.DeepEqual(in, store.Shortcut{}) {
			delete(c.Shortcuts, r.PathValue("name"))
		} else {
			c.Shortcuts[r.PathValue("name")] = in
		}
		return nil
	})
}

// changeApp changes the settings of an app's container in its compose file, and applies them.
func (s *Server) changeApp(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Setup docker.Setup
		Stamp string
	}](r)
	if err != nil {
		return nil, err
	}
	st, apply, err := s.Docker.Change(r.Context(), r.PathValue("name"), in.Setup, in.Stamp, portBusy)
	if err != nil || apply == nil {
		return nil, err
	}
	return s.stackJob("Applying changes to "+st.Title, st, func(ctx context.Context, w io.Writer) error {
		if err := s.ownFolders(st, in.Setup.Volumes); err != nil {
			return err
		}
		return apply(ctx, w)
	})
}

func (s *Server) autostart(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		On    bool
		Stamp string
	}](r)
	if err != nil {
		return nil, err
	}
	stamp, err := s.Docker.SetAutostart(r.Context(), r.PathValue("name"), in.On, in.Stamp)
	return map[string]string{"stamp": stamp}, err
}

type stackBody struct {
	Name string
	docker.Source
	Deploy bool
}

func (s *Server) stackJob(title string, st docker.Stack, fn func(context.Context, io.Writer) error) (any, error) {
	return s.Jobs.Start(title, "stack:"+st.Name, fn)
}

func (s *Server) createStack(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[stackBody](r)
	if err != nil {
		return nil, err
	}
	return s.create(r.Context(), in.Name, in.Name, in.Source)
}

func (s *Server) create(ctx context.Context, name, title string, src docker.Source) (any, error) {
	st, err := s.Docker.Create(ctx, name, src)
	if err != nil {
		return nil, err
	}
	return s.stackJob("Installing "+title, st, func(ctx context.Context, w io.Writer) error { return s.Docker.Do(ctx, w, st, "up") })
}

func (s *Server) stackSource(_ http.ResponseWriter, r *http.Request) (any, error) {
	st, err := s.Docker.Stack(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	return s.Docker.Source(st)
}

func (s *Server) saveStack(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[stackBody](r)
	if err != nil {
		return nil, err
	}
	st, err := s.Docker.Stack(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	if err := s.Docker.SaveSource(r.Context(), st, in.Source); err != nil || !in.Deploy {
		return nil, err
	}
	return s.stackJob("Applying changes to "+st.Title, st, func(ctx context.Context, w io.Writer) error { return s.Docker.Do(ctx, w, st, "up") })
}

func (s *Server) removeStack(_ http.ResponseWriter, r *http.Request) (any, error) {
	st, err := s.Docker.Stack(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	del := r.FormValue("files") == "1"
	if del {
		if err := s.Files.Removable(st.Dir); err != nil {
			return nil, err
		}
	}
	return s.stackJob("Removing "+st.Title, st, func(ctx context.Context, w io.Writer) error { return s.Docker.Remove(ctx, w, st, del) })
}

var verbs = map[string]string{"up": "Starting", "stop": "Stopping", "restart": "Restarting", "down": "Taking down", "update": "Updating"}

func (s *Server) stackAction(_ http.ResponseWriter, r *http.Request) (any, error) {
	action := r.PathValue("action")
	if verbs[action] == "" {
		return nil, bad("unknown action")
	}
	st, err := s.Docker.Stack(r.Context(), r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	return s.stackJob(verbs[action]+" "+st.Title, st, func(ctx context.Context, w io.Writer) error {
		if action == "update" { // a few at once: more would only share the same connection and disk
			select {
			case updating <- struct{}{}:
				defer func() { <-updating }()
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return s.Docker.Do(ctx, w, st, action)
	})
}

var updating = make(chan struct{}, 4)

func (s *Server) prune(http.ResponseWriter, *http.Request) (any, error) {
	return s.Jobs.Start("Deleting unused images", "prune", func(ctx context.Context, w io.Writer) error {
		return s.Run.Stream(ctx, w, "", "docker", "image", "prune", "--force") // untagged only: tagged images may be kept on purpose
	})
}
