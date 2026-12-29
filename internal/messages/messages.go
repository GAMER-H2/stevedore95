// Package messages holds what the users of the server write to each other: channels that everyone sees, with threads,
// pinned messages and small pictures. All of it is in memory, and in one file for each channel.
package messages

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// General is the channel that is always there.
const General = "general"

const (
	maxText = 4000 // letters in a message
	page    = 60   // messages at a time
)

// Agent is the AI agent that wrote a message.
type Agent struct {
	Kind  string `json:"kind"`  // claude, codex or local
	Model string `json:"model"` // empty for the usual one
	For   string `json:"for"`   // the user who called it
}

// Name is how an agent is called in the chat.
func (a Agent) Name() string {
	if a.Model == "" {
		return a.Kind
	}
	return a.Model
}

// Mention is a name after an @ in the text.
type Mention struct {
	Name  string `json:"name"`
	User  string `json:"user,omitempty"`
	Agent string `json:"agent,omitempty"` // its kind
}

// Asked is what an agent wants to do. State says what came of it.
type Asked struct {
	Tool   string `json:"tool"`
	Text   string `json:"text"`
	Reason string `json:"reason,omitempty"`
	State  string `json:"state"` // ask, allowed, refused
}

type Message struct {
	N      int    `json:"n"` // counts up in its channel
	By     string `json:"by,omitempty"`
	Name   string `json:"name,omitempty"` // of the author, at that time
	Agent  *Agent `json:"agent,omitempty"`
	Text   string `json:"text,omitempty"`
	Image  string `json:"image,omitempty"`
	Thread int    `json:"thread,omitempty"` // the message it belongs to, for answers in a thread
	Pinned bool   `json:"pinned,omitempty"`
	// Failed is the text of an agent that couldn't answer.
	Failed   bool      `json:"failed,omitempty"`
	Mentions []Mention `json:"mentions,omitempty"`
	Asked    *Asked    `json:"asked,omitempty"`
	Opened   string    `json:"opened,omitempty"` // a conversation in the Agents program of the user who called
	Time     time.Time `json:"time,omitzero"`
	Deleted  bool      `json:"deleted,omitempty"`
	// Replies are counted when it is sent to the desktop.
	Replies int    `json:"replies,omitempty"`
	Channel string `json:"channel,omitempty"`

	rev int64
}

// To reports whether a message is meant for one user in particular.
func (m *Message) To(user string) bool {
	return m.Agent != nil && m.Agent.For == user || slices.ContainsFunc(m.Mentions, func(x Mention) bool { return x.User == user })
}

// WithAgents reports whether a message is from or to an agent.
func (m *Message) WithAgents() bool {
	return m.Agent != nil || slices.ContainsFunc(m.Mentions, func(x Mention) bool { return x.Agent != "" })
}

type channel struct {
	Name    string    `json:"name"`
	By      string    `json:"by"`
	Created time.Time `json:"created"`

	list []*Message // number n is at n-1
}

// Working is an agent that is thinking about an answer.
type Working struct {
	ID      string `json:"id"`
	Channel string `json:"channel"`
	Thread  int    `json:"thread"`
	Agent   Agent  `json:"agent"`
}

type Service struct {
	Dir string

	mu       sync.Mutex
	rev      int64
	channels []*channel
	read     map[string]map[string]int // by user, then channel or channel/thread
	working  []Working
	changed  chan struct{}
	images   sync.Mutex
}

type saved struct {
	Channels []*channel                `json:"channels"`
	Read     map[string]map[string]int `json:"read"`
}

func (s *Service) index() string            { return filepath.Join(s.Dir, "channels.json") }
func (s *Service) file(name string) string  { return filepath.Join(s.Dir, name+".jsonl") }
func (s *Service) image(name string) string { return filepath.Join(s.Dir, "images", name) }
func key(channel string, thread int) string {
	if thread == 0 {
		return channel
	}
	return channel + "/" + strconv.Itoa(thread)
}

// Start reads all messages.
func (s *Service) Start() error {
	if err := os.MkdirAll(filepath.Join(s.Dir, "images"), 0o700); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// It goes on from the time, so that a desktop that was open before notices.
	s.rev, s.changed = time.Now().UnixMilli(), make(chan struct{})
	var old saved
	raw, err := os.ReadFile(s.index())
	if err == nil {
		err = json.Unmarshal(raw, &old)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.channels, s.read = old.Channels, old.Read
	if s.read == nil {
		s.read = map[string]map[string]int{}
	}
	if s.find(General) == nil {
		s.channels = append([]*channel{{Name: General, Created: time.Now()}}, s.channels...)
	}
	for _, c := range s.channels {
		if err := s.load(c); err != nil {
			log.Printf("messages in %s: %v", c.Name, err)
		}
	}
	go s.crushOld()
	return nil
}

// crushOld makes pictures smaller that are from before the size they have now.
func (s *Service) crushOld() {
	files, _ := os.ReadDir(filepath.Join(s.Dir, "images"))
	for _, f := range files {
		raw, err := s.Picture(f.Name())
		if err != nil {
			continue
		}
		if c, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil || c.Width <= side && c.Height <= side {
			continue
		}
		small, _, err := Crush(raw)
		if err == nil {
			s.mu.Lock()
			if _, err = os.Stat(s.image(f.Name())); err == nil { // it may have been deleted meanwhile
				err = store.WriteFile(s.image(f.Name()), small, 0o600)
			}
			s.mu.Unlock()
		}
		if err != nil {
			log.Printf("the picture %s can't be made smaller: %v", f.Name(), err)
		}
	}
}

func (s *Service) load(c *channel) error {
	f, err := os.Open(s.file(c.Name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		m := &Message{}
		if json.Unmarshal(lines.Bytes(), m) != nil || m.N < 1 || m.N > len(c.list)+1000 {
			continue
		}
		if m.Asked != nil && m.Asked.State == "ask" { // the agent that asked is gone
			m.Asked.State = "refused"
		}
		for len(c.list) < m.N {
			c.list = append(c.list, &Message{N: len(c.list) + 1, Deleted: true})
		}
		c.list[m.N-1] = m
	}
	return lines.Err()
}

// The caller of these holds the lock.

func (s *Service) find(name string) *channel {
	if i := slices.IndexFunc(s.channels, func(c *channel) bool { return c.Name == name }); i >= 0 {
		return s.channels[i]
	}
	return nil
}

func (s *Service) touch() int64 {
	s.rev++
	close(s.changed)
	s.changed = make(chan struct{})
	return s.rev
}

func (s *Service) save() error {
	raw, _ := json.Marshal(saved{s.channels, s.read})
	return store.WriteFile(s.index(), raw, 0o600)
}

// keep adds a message to the file. A later line replaces an earlier one with the same number.
func (s *Service) keep(c *channel, m *Message) error {
	f, err := os.OpenFile(s.file(c.Name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(m)
	_, err = f.Write(append(raw, '\n'))
	m.rev = s.touch()
	return errors.Join(err, f.Close())
}

func (c *channel) get(n int) *Message {
	if n < 1 || n > len(c.list) || c.list[n-1].Deleted {
		return nil
	}
	return c.list[n-1]
}

var (
	errChannel = errors.New("this channel doesn't exist any more")
	errMessage = errors.New("this message doesn't exist any more")
)

func (s *Service) message(name string, n int) (*channel, *Message, error) {
	c := s.find(name)
	if c == nil {
		return nil, nil, errChannel
	}
	m := c.get(n)
	if m == nil {
		return nil, nil, errMessage
	}
	return c, m, nil
}

var channelRe = regexp.MustCompile(`^[\p{L}\p{M}\p{N}][\p{L}\p{M}\p{N}_-]{0,29}$`)

// Create makes a channel, and returns its name as it is written here.
func (s *Service) Create(by, name string) (string, error) {
	name = strings.Join(strings.Fields(strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "#"))), "-")
	if !channelRe.MatchString(name) {
		return "", errors.New("the name can have up to 30 letters, numbers, - and _")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.find(name) != nil {
		return "", errors.New("there already is a channel with this name")
	}
	if len(s.channels) >= 200 {
		return "", errors.New("there are too many channels")
	}
	s.channels = append(s.channels, &channel{Name: name, By: by, Created: time.Now()})
	s.touch()
	return name, s.save()
}

// Delete removes a channel with everything in it. may says whether this user can.
func (s *Service) Delete(name string, may func(by string) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.find(name)
	switch {
	case c == nil:
		return errChannel
	case name == General:
		return errors.New("this channel is always there")
	case !may(c.By):
		return errors.New("only admins and the one who made a channel can delete it")
	}
	s.channels = slices.DeleteFunc(s.channels, func(x *channel) bool { return x == c })
	for _, marks := range s.read {
		maps.DeleteFunc(marks, func(k string, _ int) bool { return k == name || strings.HasPrefix(k, name+"/") })
	}
	for _, m := range c.list {
		if m.Image != "" {
			os.Remove(s.image(m.Image))
		}
	}
	err := os.Remove(s.file(name))
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	s.touch()
	return errors.Join(err, s.save())
}

// Post adds a message. Its number and time are set here.
func (s *Service) Post(channel string, m Message, picture []byte) (Message, error) {
	m.Text = strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(m.Text, "\r\n", "\n"), "?"))
	if m.Text == "" && len(picture) == 0 && m.Asked == nil {
		return m, errors.New("the message is empty")
	}
	if utf8.RuneCountInString(m.Text) > maxText {
		if m.Agent == nil {
			return m, errors.New("the message is too long")
		}
		m.Text = string([]rune(m.Text)[:maxText-3]) + "..."
	}
	if len(picture) > 0 {
		s.images.Lock() // these take memory
		small, ext, err := Crush(picture)
		s.images.Unlock()
		if err != nil {
			return m, err
		}
		m.Image = newID() + ext
		if err := store.WriteFile(s.image(m.Image), small, 0o600); err != nil {
			return m, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.find(channel)
	err := errChannel
	if c != nil {
		if first := c.get(m.Thread); m.Thread != 0 && (first == nil || first.Thread != 0) {
			err = errMessage
		} else {
			m.N, m.Time = len(c.list)+1, time.Now()
			p := &m
			if err = s.keep(c, p); err == nil {
				c.list = append(c.list, p)
				if first != nil { // it has one more answer now
					first.rev = p.rev
				}
				if m.By != "" { // who writes has read what is above
					s.mark(m.By, key(channel, m.Thread), m.N)
				}
				return s.shown(c, p), nil
			}
		}
	}
	if m.Image != "" {
		os.Remove(s.image(m.Image))
	}
	return m, err
}

// Talk returns what was said to an agent with an @ in a channel or thread since then, and what it answered, up to a
// message. A thread goes on from the channel above it. may says whose talks with the agent count.
func (s *Service) Talk(channel string, thread, before int, with Agent, since time.Time, may func(user string) bool) []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.find(channel)
	if c == nil {
		return nil
	}
	out, letters := []Message{}, 0
	for _, m := range slices.Backward(c.list[:min(before-1, len(c.list))]) {
		if m.Deleted || m.Failed || m.Thread != thread && (m.Thread != 0 || m.N > thread) || m.Time.Before(since) {
			continue
		}
		user := m.By
		if m.Agent != nil {
			if user = m.Agent.For; m.Agent.Kind != with.Kind || m.Agent.Model != with.Model {
				continue
			}
		} else if i := slices.IndexFunc(m.Mentions, func(x Mention) bool { return x.Agent != "" }); i < 0 || m.Mentions[i].Agent != with.Kind || m.Mentions[i].Name != with.Name() {
			continue
		}
		if !may(user) {
			continue
		}
		if letters += len(m.Text); m.Asked != nil {
			letters += len(m.Asked.Text)
		}
		if len(out) == 60 || letters > 16000 {
			break
		}
		out = append(out, *m)
	}
	slices.Reverse(out)
	return out
}

// Change edits a message that is there.
func (s *Service) Change(channel string, n int, fn func(*Message)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, m, err := s.message(channel, n)
	if err != nil {
		return err
	}
	fn(m)
	return s.keep(c, m)
}

// Remove deletes a message, and the thread that begins with it. The file is written anew, so that nothing is left.
func (s *Service) Remove(channel string, n int, may func(Message) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, m, err := s.message(channel, n)
	if err != nil {
		return err
	}
	if !may(*m) {
		return errors.New("only admins and the one who wrote a message can delete it")
	}
	var out strings.Builder
	rev := s.touch()
	for i, x := range c.list {
		if x.N == n || x.Thread == n {
			if x.Image != "" {
				os.Remove(s.image(x.Image))
			}
			x = &Message{N: x.N, Deleted: true, rev: rev, Thread: x.Thread}
			c.list[i] = x
			if first := c.get(m.Thread); first != nil {
				first.rev = rev
			}
		}
		raw, _ := json.Marshal(x)
		out.Write(append(raw, '\n'))
	}
	return store.WriteFile(s.file(channel), []byte(out.String()), 0o600)
}

// mark remembers how far somebody has read.
func (s *Service) mark(user, at string, n int) error {
	marks := s.marks(user)
	if marks[at] >= n {
		return nil
	}
	marks[at] = n
	return s.save()
}

// marks are those of a user. For a new one, everything up to now counts as read.
func (s *Service) marks(user string) map[string]int {
	if s.read[user] == nil {
		s.read[user] = map[string]int{}
		for _, c := range s.channels {
			s.read[user][c.Name] = len(c.list)
		}
	}
	return s.read[user]
}

func (s *Service) Read(user, channel string, thread, n int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.find(channel)
	if c == nil || n > len(c.list) || thread != 0 && c.get(thread) == nil {
		return nil
	}
	if s.marks(user)[key(channel, thread)] < n {
		s.touch()
	}
	return s.mark(user, key(channel, thread), n)
}

// threads are the first messages that have answers, and who takes part in them.
func (c *channel) threads() map[int]map[string]bool {
	out := map[int]map[string]bool{}
	for _, m := range c.list {
		if m.Thread == 0 || m.Deleted {
			continue
		}
		in := out[m.Thread]
		if in == nil {
			in = map[string]bool{}
			if first := c.get(m.Thread); first != nil {
				in[first.By] = true
			}
			out[m.Thread] = in
		}
		in[m.By] = true
		for _, x := range m.Mentions {
			in[x.User] = true
		}
	}
	return out
}

// unread are the messages somebody hasn't seen. Those in threads count for the ones who take part.
func (s *Service) unread(c *channel, user string) []*Message {
	marks, threads := s.marks(user), c.threads()
	out := []*Message{}
	for _, m := range c.list {
		at := marks[key(c.Name, m.Thread)]
		if m.Deleted || m.By == user || m.N <= at || m.Thread != 0 && !threads[m.Thread][user] {
			continue
		}
		out = append(out, m)
	}
	return out
}

func (s *Service) shown(c *channel, m *Message) Message {
	out := *m
	out.Channel = c.Name
	if m.Thread == 0 && !m.Deleted {
		for _, x := range c.list[m.N:] {
			if x.Thread == m.N && !x.Deleted {
				out.Replies++
			}
		}
	}
	return out
}

// Channel is one as it is in the list.
type Channel struct {
	Name   string `json:"name"`
	By     string `json:"by"`
	Unread int    `json:"unread"`
	News   int    `json:"news"` // of the unread ones, those the user wants to be told about
}

// View is what the desktop needs to stay up to date.
type View struct {
	Rev      int64     `json:"rev"`
	Reset    bool      `json:"reset"` // too much has changed: get everything again
	Channels []Channel `json:"channels"`
	Working  []Working `json:"working"`
	Messages []Message `json:"messages"` // that are new or changed
	News     []Message `json:"news"`     // the new ones to tell the user about
}

// Rev counts everything that happens.
func (s *Service) Rev() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rev
}

// Touch makes everyone look again.
func (s *Service) Touch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.touch()
}

func (s *Service) view(user string, since int64, tell func(*Message) bool) View {
	v := View{Rev: s.rev, Channels: []Channel{}, Working: slices.Clone(s.working), Messages: []Message{}, News: []Message{}}
	if v.Working == nil {
		v.Working = []Working{}
	}
	for _, c := range s.channels {
		x := Channel{Name: c.Name, By: c.By}
		for _, m := range s.unread(c, user) {
			x.Unread++
			if tell(m) {
				x.News++
				if since > 0 && m.rev > since {
					v.News = append(v.News, s.shown(c, m))
				}
			}
		}
		v.Channels = append(v.Channels, x)
		for _, m := range c.list {
			if since > 0 && m.rev > since {
				v.Messages = append(v.Messages, s.shown(c, m))
			}
		}
	}
	if v.Reset = len(v.Messages) > 300; v.Reset {
		v.Messages, v.News = []Message{}, []Message{}
	}
	return v
}

// Watch returns what changed since then, and waits for up to 25 seconds until something does.
// tell gives what says whether the user wants to hear about a message.
func (s *Service) Watch(ctx context.Context, user string, since int64, wait bool, tell func() func(*Message) bool) View {
	timer := time.NewTimer(25 * time.Second)
	defer timer.Stop()
	for {
		tell := tell() // their settings may have changed meanwhile
		s.mu.Lock()
		v, changed := s.view(user, since, tell), s.changed
		s.mu.Unlock()
		if v.Rev != since || !wait {
			return v
		}
		select {
		case <-changed:
		case <-timer.C:
			return v
		case <-ctx.Done():
			return v
		}
	}
}

// Thread is one in the list above the messages.
type Thread struct {
	Message
	Unread bool `json:"unread"`
}

// Page is a part of a channel or thread, the newest first asked for.
type Page struct {
	First    *Message  `json:"first"` // of a thread
	Messages []Message `json:"messages"`
	More     bool      `json:"more"` // there are older ones
	Pinned   []Message `json:"pinned"`
	Threads  []Thread  `json:"threads"`
}

// Page returns the messages before one, or the last ones. With from, all since that one are in it.
func (s *Service) Page(user, channel string, thread, before, from int) (Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := Page{Messages: []Message{}, Pinned: []Message{}, Threads: []Thread{}}
	c := s.find(channel)
	if c == nil {
		return p, errChannel
	}
	if thread != 0 {
		first := c.get(thread)
		if first == nil {
			return p, errMessage
		}
		x := s.shown(c, first)
		p.First = &x
	}
	for _, m := range slices.Backward(c.list) {
		if m.Deleted || m.Thread != thread || before > 0 && m.N >= before {
			continue
		}
		if len(p.Messages) >= page && (from == 0 || m.N < from) {
			p.More = true
			break
		}
		p.Messages = append(p.Messages, s.shown(c, m))
	}
	slices.Reverse(p.Messages)
	if thread != 0 || before > 0 {
		return p, nil
	}
	fresh, last := map[int]bool{}, map[int]int{}
	for _, m := range s.unread(c, user) {
		fresh[m.Thread] = true
	}
	for _, m := range c.list {
		if m.Deleted {
			continue
		}
		if m.Pinned {
			p.Pinned = append(p.Pinned, s.shown(c, m))
		}
		last[m.Thread] = m.N
	}
	delete(last, 0)
	for n := range last {
		if m := c.get(n); m != nil {
			p.Threads = append(p.Threads, Thread{s.shown(c, m), fresh[n]})
		}
	}
	slices.SortFunc(p.Threads, func(a, b Thread) int { return last[b.N] - last[a.N] })
	return p, nil
}

// Picture opens the picture of a message.
func (s *Service) Picture(name string) ([]byte, error) {
	if name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return nil, fs.ErrNotExist
	}
	return os.ReadFile(s.image(name))
}

// Forget removes what is kept about a user. What they wrote stays.
func (s *Service) Forget(user string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.read, user)
	return s.save()
}

// Begin shows that an agent works on an answer. It returns an ID for End.
func (s *Service) Begin(channel string, thread int, a Agent) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := Working{newID(), channel, thread, a}
	s.working = append(s.working, w)
	s.touch()
	return w.ID
}

func (s *Service) End(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.working = slices.DeleteFunc(s.working, func(w Working) bool { return w.ID == id })
	s.touch()
}
