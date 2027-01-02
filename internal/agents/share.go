package agents

import (
	"errors"
	"slices"
	"strings"
)

// Share lets another user see a conversation. With Part, they can also write to the agent, answer its questions and stop it.
// The agent still works with the login and the rights of whoever started the conversation.
type Share struct {
	User string `json:"user"`
	Part bool   `json:"part"`
}

// sees reports whether a user may read a conversation. The caller holds the lock.
func (l *live) sees(user string) bool {
	return l.User == user || slices.ContainsFunc(l.Shared, func(x Share) bool { return x.User == user })
}

// see is get, for what people with whom a conversation is shared can do as well.
func (s *Service) see(user, id string) (*live, error) {
	s.mu.Lock()
	l := s.list[id]
	s.mu.Unlock()
	if l == nil {
		return nil, ErrNone
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.sees(user) {
		return nil, ErrNone
	}
	return l, nil
}

var errOnlyLook = errors.New("you can only look at this conversation")

// partOf reports whether a user may write in a conversation, by what was chosen for them and by what they may do anyway: a
// limited user can't get at the server, or at a folder of somebody else, through the agent of an admin.
func (s *Service) partOf(t Thread, user string) bool {
	if t.User == user {
		return true
	}
	i := slices.IndexFunc(t.Shared, func(x Share) bool { return x.User == user })
	return i >= 0 && t.Shared[i].Part && s.May(user, t.Folder, t.Access != Sandbox) == nil
}

// join is see, for those who take part.
func (s *Service) join(user, id string) (*live, error) {
	l, err := s.see(user, id)
	if err != nil {
		return nil, err
	}
	if !s.partOf(l.now(), user) {
		return nil, errOnlyLook
	}
	return l, nil
}

// called is the name of a user.
func (s *Service) called(user string) string {
	if s.Name == nil {
		return user
	}
	return s.Name(user)
}

// as is a conversation as a user gets it.
func (s *Service) as(t Thread, user string) Thread {
	t.Part, t.Shared = s.partOf(t, user), slices.Clone(t.Shared)
	if t.Owner = s.called(t.User); t.User != user {
		t.Mine, t.Session, t.ModelServer, t.Before = false, "", "", ""
		t.Shared = nil
	} else {
		t.Mine = true
	}
	return t
}

// Share says who else can see a conversation. The list replaces the one from before.
func (s *Service) Share(user, id string, with []Share) error {
	l, err := s.get(user, id)
	if err != nil {
		return err
	}
	if l.now().Chat != "" {
		return errors.New("this conversation belongs to Messages")
	}
	out := []Share{}
	for _, x := range with {
		if x.User == user || slices.ContainsFunc(out, func(y Share) bool { return y.User == x.User }) {
			continue
		}
		if err := s.May(x.User, "", false); err != nil {
			return errors.New("this user can't use agents")
		}
		out = append(out, x)
	}
	l.share(out)
	return nil
}

func (l *live) share(with []Share) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Shared = with
	l.save()
}

// Unshare takes a user out of a conversation that somebody shared with them.
func (s *Service) Unshare(user, id string) error {
	l, err := s.see(user, id)
	if err != nil {
		return err
	}
	l.share(slices.DeleteFunc(slices.Clone(l.now().Shared), func(x Share) bool { return x.User == user }))
	return nil
}

// from tells the agent who of several people wrote something.
func (s *Service) from(t Thread, user, text string) string {
	if user == t.User && !slices.ContainsFunc(t.Shared, func(x Share) bool { return x.Part }) {
		return text
	}
	return "[" + strings.Map(func(r rune) rune {
		if r == ']' || r == '\n' {
			return ' '
		}
		return r
	}, s.called(user)) + " writes:]\n" + text
}
