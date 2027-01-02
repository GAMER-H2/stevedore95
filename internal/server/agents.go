package server

import (
	"context"
	"io"
	"net/http"
	"os/exec"
	"strconv"

	"github.com/GAMER-H2/stevedore95/internal/agents"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

func mayAgents(u *store.User) error {
	if u == nil || !u.IsAdmin() && !u.Agents {
		return forbidden("your account can't use agents; ask an admin")
	}
	return nil
}

// AgentsMay is asked before each thing an agent does for a user, as rights can be taken away.
func (s *Server) AgentsMay(user, folder string, beyond bool) error {
	c := s.Store.Get()
	u := c.User(user)
	if err := mayAgents(u); err != nil {
		return err
	}
	if beyond && !u.IsAdmin() {
		return forbidden("only admins can give an agent access to the server")
	}
	if folder == "" {
		return nil
	}
	return allow(u, folder, write)
}

// withAgents opens an address to those who may use agents.
func withAgents(h handler) handler {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := mayAgents(who(r)); err != nil {
			return nil, err
		}
		return h(w, r)
	}
}

func (s *Server) agentsNow(_ http.ResponseWriter, r *http.Request) (any, error) {
	o, err := s.Agents.Overview(r.Context(), who(r).ID, who(r).IsAdmin())
	return struct {
		agents.Overview
		People []partner `json:"people"`
	}{o, s.partners(who(r).ID)}, err
}

// partner is somebody a conversation can be shared with.
type partner struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
}

func (s *Server) partners(me string) []partner {
	out := []partner{}
	for _, u := range s.Store.Get().Users {
		if u.ID != me && mayAgents(&u) == nil {
			out = append(out, partner{u.ID, u.Name, u.IsAdmin()})
		}
	}
	return out
}

func (s *Server) agentShare(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ People []agents.Share }](r)
	if err != nil {
		return nil, err
	}
	return nil, s.Agents.Share(who(r).ID, r.PathValue("id"), in.People)
}

func (s *Server) agentUnshare(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, s.Agents.Unshare(who(r).ID, r.PathValue("id"))
}

func (s *Server) agentLook(_ http.ResponseWriter, r *http.Request) (any, error) {
	if err := allow(who(r), r.FormValue("folder"), write); err != nil {
		return nil, err
	}
	return s.Agents.Look(r.FormValue("folder")), nil
}

// agentModels lists the local models at an address that isn't in the settings.
func (s *Server) agentModels(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.Agents.ModelsAt(r.Context(), r.FormValue("address"))
}

// agentSetup installs what agents need: "claude" or "codex", or the "sandbox".
func (s *Server) agentSetup(_ http.ResponseWriter, r *http.Request) (any, error) {
	title, what := map[string]string{"claude": "Installing Claude Code", "codex": "Installing Codex", "sandbox": "Setting up the sandbox"}[r.PathValue("what")], r.PathValue("what")
	if title == "" {
		return nil, bad("unknown agent")
	}
	return s.Jobs.Start(title, "agents:"+what, func(ctx context.Context, w io.Writer) error {
		if what == "sandbox" {
			return s.Agents.Prepare(ctx, w)
		}
		return s.Agents.Install(ctx, w, what)
	})
}

func (s *Server) agentCreate(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[agents.New](r)
	if err != nil {
		return nil, err
	}
	return s.Agents.Create(who(r).ID, in)
}

func (s *Server) agentWatch(_ http.ResponseWriter, r *http.Request) (any, error) {
	since, err := strconv.Atoi(r.FormValue("since"))
	if err != nil {
		since = -1
	}
	return s.Agents.Watch(r.Context(), who(r).ID, r.PathValue("id"), since)
}

func (s *Server) agentEdit(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[agents.Edit](r)
	if err != nil {
		return nil, err
	}
	return nil, s.Agents.Edit(who(r).ID, r.PathValue("id"), in)
}

func (s *Server) agentDelete(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, s.Agents.Delete(r.Context(), who(r).ID, r.PathValue("id"))
}

func (s *Server) agentChanges(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.Agents.Changes(r.Context(), who(r).ID, r.PathValue("id"))
}

func (s *Server) agentOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Text string
		agents.Answer
	}](r)
	if err != nil {
		return nil, err
	}
	user, id, a := who(r).ID, r.PathValue("id"), s.Agents
	// Git goes on when the browser doesn't wait for it.
	ctx := context.WithoutCancel(r.Context())
	switch op := r.PathValue("op"); op {
	case "send":
		return nil, a.Send(user, id, in.Text)
	case "stop":
		return nil, a.Stop(user, id)
	case "answer":
		return nil, a.Answer(user, id, in.Answer)
	case "commit":
		return nil, a.Commit(ctx, user, id, in.Text)
	case "save":
		return nil, a.Save(ctx, user, id)
	case "merge":
		return nil, a.Merge(ctx, user, id)
	case "push", "t3":
		if !who(r).IsAdmin() { // they use the keys and logins of the terminal account
			return nil, forbidden("only admins can do that")
		}
		if op == "t3" {
			return nil, a.ToT3(ctx, user, id)
		}
		return nil, a.Push(ctx, user, id)
	}
	return nil, bad("unknown operation")
}

// agentTerminal prepares what a Terminal window of an agent runs.
func (s *Server) agentTerminal(u *store.User, r *http.Request) (*exec.Cmd, func(), error) {
	if err := mayAgents(u); err != nil {
		return nil, nil, err
	}
	what, sandbox := r.FormValue("do"), r.FormValue("sandbox") == "1"
	if what == "login" && !sandbox && !u.IsAdmin() {
		return nil, nil, forbidden("only admins can do that")
	}
	return s.Agents.Terminal(u.ID, what, r.FormValue("id"), r.FormValue("agent"), sandbox)
}
