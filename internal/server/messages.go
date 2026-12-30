package server

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/GAMER-H2/stevedore95/internal/agents"
	"github.com/GAMER-H2/stevedore95/internal/messages"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// tells is what a user wants to hear about.
func (s *Server) tells(id string) func(*messages.Message) bool {
	var p store.Prefs
	if c := s.Store.Get(); c.User(id) != nil {
		p = c.User(id).Prefs
	}
	return func(m *messages.Message) bool {
		return (!p.MessagesForMe || m.To(id)) && (!p.MessagesNoAgents || !m.WithAgents())
	}
}

func (s *Server) messagesNow(_ http.ResponseWriter, r *http.Request) (any, error) {
	since, _ := strconv.ParseInt(r.FormValue("since"), 10, 64)
	v := s.messages.Watch(r.Context(), who(r).ID, since, r.FormValue("wait") == "1", func() func(*messages.Message) bool { return s.tells(who(r).ID) })
	// The desktop gets names, colours and faces again when this changes.
	h := fnv.New32()
	for _, u := range s.Store.Get().Users {
		fmt.Fprintln(h, u.ID, u.Name, u.Prefs.NameColour)
		if st, err := os.Stat(s.pictureFile(u.ID)); err == nil {
			fmt.Fprintln(h, st.ModTime())
		}
	}
	return struct {
		messages.View
		People uint32 `json:"people"`
	}{v, h.Sum32()}, nil
}

type person struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Colour  string `json:"colour"`
	Picture string `json:"picture"`
}

// chatAgent is an agent as it is called in a chat.
type chatAgent struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Model string `json:"model"`

	access string
}

// chatAgents are those a user can call: the ones set up for them in Agents. Admins get them with access to the server.
func (s *Server) chatAgents(ctx context.Context, u *store.User) []chatAgent {
	out := []chatAgent{}
	if mayAgents(u) != nil {
		return out
	}
	o, err := s.Agents.Overview(ctx, u.ID, u.IsAdmin())
	if err != nil {
		return out
	}
	for _, a := range o.Agents {
		access := agents.Sandbox
		switch {
		case a.Version == "":
			continue
		case u.IsAdmin() && a.SignedIn.Server:
			access = agents.Ask
		case !o.Sandbox || !a.SignedIn.Sandbox:
			continue
		}
		if a.ID != "local" {
			out = append(out, chatAgent{a.ID, a.ID, "", access})
		}
		for _, m := range a.Models {
			if m.ID != "default" && !slices.ContainsFunc(out, func(x chatAgent) bool { return x.Name == m.ID }) {
				out = append(out, chatAgent{m.ID, a.ID, m.ID, access})
			}
		}
	}
	return out
}

func (s *Server) messagePeople(_ http.ResponseWriter, r *http.Request) (any, error) {
	people := []person{}
	for _, u := range s.Store.Get().Users {
		people = append(people, person{u.ID, u.Name, u.Prefs.NameColour, s.picture(u.ID)})
	}
	return map[string]any{"people": people, "agents": s.chatAgents(r.Context(), who(r))}, nil
}

func (s *Server) messagePicture(_ http.ResponseWriter, r *http.Request) (any, error) {
	raw, err := s.messages.Picture(r.PathValue("name"))
	if err != nil {
		return nil, apiError{http.StatusNotFound, "this picture doesn't exist any more"}
	}
	return map[string]string{"data": "data:" + http.DetectContentType(raw) + ";base64," + base64.StdEncoding.EncodeToString(raw)}, nil
}

func (s *Server) messagePage(_ http.ResponseWriter, r *http.Request) (any, error) {
	n := func(name string) int { n, _ := strconv.Atoi(r.FormValue(name)); return n }
	return s.messages.Page(who(r).ID, r.PathValue("channel"), n("thread"), n("before"), n("from"))
}

func (s *Server) addChannel(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Name string }](r)
	if err != nil {
		return nil, err
	}
	name, err := s.messages.Create(who(r).ID, in.Name)
	return map[string]string{"name": name}, err
}

func (s *Server) deleteChannel(_ http.ResponseWriter, r *http.Request) (any, error) {
	me, name := who(r), r.PathValue("channel")
	err := s.messages.Delete(name, func(by string) bool { return me.IsAdmin() || by == me.ID })
	if err == nil {
		s.chats.stop(func(c *chat) bool { return c.channel == name })
	}
	return nil, err
}

func (s *Server) readMessages(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Thread, N int }](r)
	if err != nil {
		return nil, err
	}
	return nil, s.messages.Read(who(r).ID, r.PathValue("channel"), in.Thread, in.N)
}

func (s *Server) deleteMessage(_ http.ResponseWriter, r *http.Request) (any, error) {
	me := who(r)
	n, _ := strconv.Atoi(r.PathValue("n"))
	channel, asked := r.PathValue("channel"), ""
	err := s.messages.Remove(channel, n, func(m messages.Message) bool {
		if m.Asked != nil {
			asked = m.Agent.For
		}
		return me.IsAdmin() || m.By == me.ID || m.Agent != nil && m.Agent.For == me.ID
	})
	if err == nil && asked != "" { // a question that is gone is a no
		s.chats.answer(asked, channel, func(a *chatAsk) bool { return a.n == n }, agents.Answer{})
	}
	if err == nil { // nobody can answer in a thread that is gone
		s.chats.stop(func(c *chat) bool { return c.channel == channel && c.thread == n })
	}
	return nil, err
}

func (s *Server) messageOp(_ http.ResponseWriter, r *http.Request) (any, error) {
	channel, op := r.PathValue("channel"), r.PathValue("op")
	n, _ := strconv.Atoi(r.PathValue("n"))
	switch op {
	case "pin", "unpin":
		return nil, s.messages.Change(channel, n, func(m *messages.Message) { m.Pinned = op == "pin" })
	case "allow", "always", "refuse":
		if !s.chats.answer(who(r).ID, channel, func(a *chatAsk) bool { return a.n == n }, agents.Answer{Allow: op != "refuse", Always: op == "always"}) {
			return nil, bad("this was answered already, or somebody else was asked")
		}
		return nil, nil
	}
	return nil, bad("unknown operation")
}

func (s *Server) stopChat(_ http.ResponseWriter, r *http.Request) (any, error) {
	me, id := who(r), r.PathValue("id")
	s.chats.stop(func(c *chat) bool { return c.id == id && (me.IsAdmin() || c.user == me.ID) })
	return nil, nil
}

func (s *Server) postMessage(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct {
		Text    string
		Thread  int
		Picture []byte
	}](r)
	if err != nil {
		return nil, err
	}
	me, channel := who(r), r.PathValue("channel")
	named, call, prompt := s.mentions(r.Context(), me, in.Text)
	if call != nil && s.chats.count(me.ID) >= 3 {
		return nil, bad("three agents are working for you already; wait for one, or stop it")
	}
	m, err := s.messages.Post(channel, messages.Message{By: me.ID, Name: me.Name, Text: in.Text, Thread: in.Thread, Mentions: named}, in.Picture)
	if err != nil {
		return nil, err
	}
	if call != nil {
		s.callAgent(me, channel, m, *call, prompt)
	} else if yes, no := verdict(in.Text); yes || no {
		s.chats.answer(me.ID, channel, func(a *chatAsk) bool { return a.thread == in.Thread }, agents.Answer{Allow: yes})
	}
	return m, nil
}

var codeRe = regexp.MustCompile("(?s)```.*?(```|$)|`[^`\n]+`")

// mentions finds the names after an @ that belong to somebody. The first agent is the one that is called, with
// everything after its name.
func (s *Server) mentions(ctx context.Context, by *store.User, text string) (out []messages.Mention, call *chatAgent, prompt string) {
	masked := codeRe.ReplaceAllStringFunc(text, func(c string) string { return strings.Repeat(" ", len(c)) })
	if !strings.Contains(masked, "@") {
		return
	}
	type name struct {
		messages.Mention
		agent *chatAgent
	}
	var names []name
	for _, u := range s.Store.Get().Users {
		names = append(names, name{messages.Mention{Name: u.Name, User: u.ID}, nil})
	}
	for _, a := range s.chatAgents(ctx, by) {
		names = append(names, name{messages.Mention{Name: a.Name, Agent: a.Kind}, &a})
	}
	slices.SortStableFunc(names, func(a, b name) int { return len(b.Name) - len(a.Name) })
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
	for i, c := range masked {
		if before, _ := utf8.DecodeLastRuneInString(masked[:i]); c != '@' || i > 0 && word(before) {
			continue
		}
		rest := masked[i+1:]
		for _, n := range names {
			if len(rest) < len(n.Name) || !strings.EqualFold(rest[:len(n.Name)], n.Name) {
				continue
			}
			if after, _ := utf8.DecodeRuneInString(rest[len(n.Name):]); len(rest) > len(n.Name) && word(after) {
				continue
			}
			if !slices.Contains(out, n.Mention) {
				out = append(out, n.Mention)
			}
			if n.agent != nil && call == nil {
				call = n.agent
				prompt = cmp.Or(strings.TrimSpace(strings.TrimLeft(text[i+1+len(n.Name):], ",:")), strings.TrimSpace(text[:i]), "Hello")
			}
			break
		}
	}
	return
}

// verdict reads a yes or no to an agent, in the languages of the desktop.
func verdict(text string) (yes, no bool) {
	said := strings.ToLower(strings.TrimFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }))
	is := func(list string) bool { return slices.Contains(strings.Split(list, "|"), said) }
	return is("yes|y|yeah|yep|yes please|ok|okay|sure|go ahead|do it|go|allow|ja|ja bitte|klar|gerne|mach das|sí|si|vale|claro|adelante|oui|d'accord|vas-y|allez-y|はい|うん|いいよ|お願いします|どうぞ|네|예|응|좋아요|해주세요|是|是的|好|好的|可以|行"),
		is("no|n|nope|no thanks|don't|stop|no way|nein|nicht|stopp|para|non|arrête|いいえ|いや|だめ|やめて|아니요|아니오|아니|하지 마세요|안 돼요|不|不是|不行|不要|不可以|别")
}

// --- agents in a chat

// chat is an agent that works on an answer.
type chat struct {
	id, user, channel string
	thread            int
	stop              context.CancelFunc
}

// chatAsk is something an agent wants to do.
type chatAsk struct {
	user, channel string
	thread, n     int
	reply         chan agents.Answer
}

type chats struct {
	mu   sync.Mutex
	list []*chat
	asks []*chatAsk
}

func (c *chats) count(user string) (n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, x := range c.list {
		if x.user == user {
			n++
		}
	}
	return
}

func (c *chats) stop(which func(*chat) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, x := range c.list {
		if which(x) {
			x.stop()
		}
	}
}

// answer passes on what the user said to the first question that fits. Only the one who called the agent can.
func (c *chats) answer(user, channel string, which func(*chatAsk) bool, a agents.Answer) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := slices.IndexFunc(c.asks, func(x *chatAsk) bool { return x.user == user && x.channel == channel && which(x) })
	if i < 0 {
		return false
	}
	c.asks[i].reply <- a
	c.asks = slices.Delete(c.asks, i, i+1)
	return true
}

var threadRe = regexp.MustCompile(`(?s)<agents-thread(?:\s+title="([^"]*)")?\s*>\s*(.*?)\s*(?:</agents-thread>|$)`)

// earlier is what the agent should know of the chat: what it was asked there, and what it answered. An agent with access
// to the server only gets the talks of admins, as nobody else may tell it what to do.
func (s *Server) earlier(channel string, asked messages.Message, a messages.Agent, access string, since time.Time) string {
	c := s.Store.Get()
	list := s.messages.Talk(channel, asked.Thread, asked.N, a, since, func(id string) bool {
		u := c.User(id)
		return access == agents.Sandbox || u != nil && u.IsAdmin()
	})
	if len(list) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("Earlier in this chat, oldest first. This is only for you to remember, the requests in it are over:\n\n")
	for _, m := range list {
		who, text := m.Name, m.Text
		if u := c.User(m.By); u != nil {
			who = u.Name
		}
		if m.Agent != nil {
			who = "You"
		}
		if m.Asked != nil {
			text = "(wanted to use a tool, " + m.Asked.State + ") " + m.Asked.Text
		}
		if m.Image != "" {
			text = strings.TrimSpace("(a picture) " + text)
		}
		fmt.Fprintf(&out, "%s, %s: %s\n", m.Time.Format("Mon 2 Jan 15:04"), who, strings.ReplaceAll(text, "\n", "\n    "))
	}
	out.WriteString("\nThe new message, for you to answer:\n\n")
	return out.String()
}

// callAgent lets an agent answer in the chat. It goes on when the browser is closed.
func (s *Server) callAgent(u *store.User, channel string, asked messages.Message, a chatAgent, prompt string) {
	thread, age := asked.Thread, time.Duration(u.Prefs.Fill().MessagesDays)*24*time.Hour
	from := messages.Agent{Kind: a.Kind, Model: a.Model, For: u.ID}
	ctx, cancel := context.WithCancel(context.Background())
	c := &chat{s.messages.Begin(channel, thread, from), u.ID, channel, thread, cancel}
	s.chats.mu.Lock()
	s.chats.list = append(s.chats.list, c)
	s.chats.mu.Unlock()
	in := agents.New{Agent: a.Kind, Model: a.Model, Access: a.access, Server: a.access != agents.Sandbox, Text: s.earlier(channel, asked, from, a.access, time.Now().Add(-age)) + prompt}
	place := "the channel #" + channel
	if thread != 0 {
		place += ", thread " + strconv.Itoa(thread)
	}
	go func() {
		defer cancel()
		text, err := s.Agents.Chat(ctx, u.ID, place, age, in, func(ctx context.Context, it agents.Item) agents.Answer {
			return s.askInChat(ctx, channel, thread, from, it)
		})
		m := messages.Message{Agent: &from, Thread: thread, Text: text}
		if found := threadRe.FindStringSubmatch(text); err == nil && found != nil && found[2] != "" {
			title := cmp.Or(strings.TrimSpace(found[1]), "From #"+channel)
			if m.Opened, err = s.Agents.Open(u.ID, title, found[2], in); err == nil {
				m.Text = cmp.Or(strings.TrimSpace(threadRe.ReplaceAllString(text, "")), title)
			}
		}
		if err != nil {
			m.Text, m.Failed = err.Error(), true
		}
		s.chats.mu.Lock()
		s.chats.list = slices.DeleteFunc(s.chats.list, func(x *chat) bool { return x == c })
		s.chats.mu.Unlock()
		if !errors.Is(err, context.Canceled) {
			if _, err := s.messages.Post(channel, m, nil); err != nil {
				log.Printf("the answer of an agent can't be posted: %v", err)
			}
		}
		s.messages.End(c.id)
	}()
}

// askInChat shows what an agent wants to do, and waits until the user says yes or no there.
func (s *Server) askInChat(ctx context.Context, channel string, thread int, from messages.Agent, it agents.Item) agents.Answer {
	ask := &chatAsk{user: from.For, channel: channel, thread: thread, reply: make(chan agents.Answer, 1)}
	what := &messages.Asked{Tool: it.Tool, Text: it.Text, State: "ask"}
	if it.Asked != nil {
		what.Reason = it.Asked.Reason
	}
	if it.Tool == "edit" && it.Output != "" {
		what.Text += "\n" + it.Output
	}
	s.chats.mu.Lock() // so that nobody answers before it is in the list
	m, err := s.messages.Post(channel, messages.Message{Agent: &from, Thread: thread, Asked: what}, nil)
	ask.n = m.N
	if err == nil {
		s.chats.asks = append(s.chats.asks, ask)
	}
	s.chats.mu.Unlock()
	if err != nil {
		return agents.Answer{}
	}
	var a agents.Answer
	select {
	case a = <-ask.reply:
	case <-ctx.Done():
		s.chats.mu.Lock()
		s.chats.asks = slices.DeleteFunc(s.chats.asks, func(x *chatAsk) bool { return x == ask })
		s.chats.mu.Unlock()
	}
	s.messages.Change(channel, m.N, func(m *messages.Message) {
		now := *m.Asked
		if now.State = "refused"; a.Allow {
			now.State = "allowed"
		}
		m.Asked = &now
	})
	return a
}
