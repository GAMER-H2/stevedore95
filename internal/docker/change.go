package docker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// AppSetup is what the Properties of an app show about its container.
type AppSetup struct {
	Autostart bool `json:"autostart"`
	// Containers is how many the app has. They start together.
	Containers int `json:"containers"`
	// Setup is missing if there is no compose file to change, and Why says so.
	Setup    *Setup   `json:"setup"`
	Why      string   `json:"why,omitempty"`
	Networks []string `json:"networks"`
	Stamp    string   `json:"stamp"`
	// Found are its web pages without the changes of the user, which are in Shortcut.
	Found    []Page         `json:"found"`
	Shortcut store.Shortcut `json:"shortcut"`
}

var errChanged = errors.New("the compose file has changed in the meantime; open this window again")

func (s *Service) app(ctx context.Context, name string) (Container, *Stack, error) {
	stacks, list, err := s.Snapshot(ctx)
	if err != nil {
		return Container{}, nil, err
	}
	i := slices.IndexFunc(list, func(c Container) bool { return c.Name == name })
	if i < 0 {
		return Container{}, nil, notFound{"there is no app called " + name}
	}
	if j := slices.IndexFunc(stacks, func(st Stack) bool { return st.Name == list[i].Stack }); j >= 0 && list[i].Stack != "" {
		return list[i], &stacks[j], nil
	}
	return list[i], nil, nil
}

// Setup tells how the container of an app is set up.
func (s *Service) Setup(ctx context.Context, name string) (AppSetup, error) {
	c, st, err := s.app(ctx, name)
	if err != nil {
		return AppSetup{}, err
	}
	policy, err := s.Engine.restartPolicy(ctx, c.ID)
	if err != nil {
		return AppSetup{}, err
	}
	out := AppSetup{Autostart: starts(policy), Containers: 1, Networks: []string{}, Found: slices.Concat([]Page{}, c.found), Shortcut: s.Store.Get().Shortcuts[name]}
	if st == nil {
		out.Why = "This container wasn't made from a compose file, so its settings can't be changed here."
		return out, nil
	}
	out.Containers = len(st.Containers)
	src, err := s.Source(*st)
	if err != nil {
		out.Why = err.Error()
		return out, nil
	}
	set, err := src.Setup(c.Service)
	if err != nil {
		out.Why = err.Error()
		return out, nil
	}
	out.Setup, out.Stamp = &set, src.Stamp()
	if list, err := s.Engine.networks(ctx); err == nil {
		out.Networks = slices.DeleteFunc(list, func(n string) bool { return n == st.Name+"_default" })
	}
	return out, nil
}

// Change writes a new setup of a container into its compose file. What it returns applies it, and is nil if nothing
// changed. If that fails, the old files come back.
func (s *Service) Change(ctx context.Context, name string, now Setup, stamp string, busy func(port int) bool) (Stack, func(context.Context, io.Writer) error, error) {
	c, st, err := s.app(ctx, name)
	if err != nil {
		return Stack{}, nil, err
	}
	if st == nil {
		return Stack{}, nil, errByHand
	}
	old, err := s.Source(*st)
	if err != nil {
		return *st, nil, err
	}
	if old.Stamp() != stamp {
		return *st, nil, errChanged
	}
	src, err := old.With(c.Service, now)
	if err != nil || src == old {
		return *st, nil, err
	}
	was, err := old.Setup(c.Service)
	if err != nil {
		return *st, nil, err
	}
	if now.Network != "host" {
		used, err := s.UsedPorts(ctx)
		if err != nil {
			return *st, nil, err
		}
		if err := FreePorts(now.Ports, was.Ports, used, busy); err != nil {
			return *st, nil, err
		}
	}
	if err := s.SaveSource(ctx, *st, src); err != nil {
		return *st, nil, err
	}
	return *st, func(ctx context.Context, w io.Writer) error {
		err := s.Do(ctx, w, *st, "apply")
		if err == nil {
			return nil
		}
		fmt.Fprintf(w, "\nThis didn't work, so the old settings are put back.\n")
		ctx = context.WithoutCancel(ctx)
		if e := s.SaveSource(ctx, *st, old); e != nil {
			return errors.Join(err, e)
		}
		return errors.Join(err, s.Do(ctx, w, *st, "apply"))
	}, nil
}

// FreePorts checks the ports in now that aren't in was. busy asks for those of programs outside Docker.
func FreePorts(now, was []PortMap, used map[int]string, busy func(port int) bool) error {
	had, seen := map[string]bool{}, map[string]bool{}
	for _, p := range was {
		had[p.Host+"/"+p.Protocol] = true
	}
	for _, p := range now {
		key := p.Host + "/" + p.Protocol
		n, err := strconv.Atoi(p.Host[strings.LastIndexByte(p.Host, ':')+1:])
		if err != nil { // none, or a range
			continue
		}
		if seen[key] {
			return fmt.Errorf("port %d is entered twice", n)
		}
		if seen[key] = true; had[key] || p.Protocol != "tcp" {
			continue
		}
		if who := used[n]; who != "" {
			return fmt.Errorf("port %d is already used by %s", n, who)
		}
		if busy != nil && busy(n) {
			return fmt.Errorf("port %d is already used by %s", n, "another program on this server")
		}
	}
	return nil
}

// SetAutostart changes whether an app starts with the server, in its compose file and for the containers it has now. It returns the new
// stamp of the files.
func (s *Service) SetAutostart(ctx context.Context, name string, on bool, stamp string) (string, error) {
	c, st, err := s.app(ctx, name)
	if err != nil {
		return "", err
	}
	policy := "no"
	if on {
		policy = "unless-stopped"
	}
	if st == nil || !st.Managed {
		return "", s.Engine.setRestartPolicy(ctx, c.ID, policy)
	}
	skip := map[string]bool{}
	for _, x := range st.Containers { // it did its work and ended, which it would do again and again
		if on && st.State == "partial" && x.State == "exited" && strings.HasPrefix(x.Status, "Exited (0)") && x.Name != name {
			skip[x.Service] = true
		}
	}
	src, err := s.Source(*st)
	if err != nil {
		return "", err
	}
	if stamp != "" && src.Stamp() != stamp {
		return "", errChanged
	}
	src, _, err = src.Autostart(on, skip)
	if err != nil {
		return "", err
	}
	if err := s.SaveSource(ctx, *st, src); err != nil {
		return "", err
	}
	for _, x := range st.Containers {
		set, err := s.Engine.restartPolicy(ctx, x.ID)
		if err != nil {
			return "", err
		}
		root, svc, v, err := src.service(x.Service)
		if err != nil || root == nil || starts(v.value(find(svc, "restart"))) != on || starts(set) == on {
			continue
		}
		if err := s.Engine.setRestartPolicy(ctx, x.ID, policy); err != nil {
			return "", err
		}
	}
	return src.Stamp(), nil
}

// Networks lists those that an app can join.
func (s *Service) Networks(ctx context.Context) ([]string, error) { return s.Engine.networks(ctx) }
