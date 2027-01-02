// Package agents runs AI agents: Claude Code and Codex, also with models on this network.
//
// They are the programs their makers publish, and each user signs in to them as in a terminal. A thread is one
// conversation. Its agent either works in a sandbox, a container with nothing but its folder and the internet, or as the
// terminal account with root rights, which is for admins.
package agents

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/account"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

type Service struct {
	Run run.Runner
	Has func(name string) bool
	// Account is who agents with access to the server run as. It also owns what sandboxed ones write.
	Account func() (*account.Account, error)
	// Stacks is the folder with the apps.
	Stacks func() string
	// Model is the address of a server with local models, if the user set one. Without it, Ollama is found by itself.
	Model func() string
	// May checks again whether a user can use agents, and this folder. beyond is for what only admins can give: access
	// to the server, or to an address in its network.
	May func(user, folder string, beyond bool) error
	// Dir has the programs, the homes for the sandboxes and the copies of projects. Data has the conversations, and
	// Sockets is for as long as the server runs.
	Dir, Data, Sockets string
	// Keep are more folders that no sandbox may get.
	Keep []string
	// Exe is this program, which also runs inside the sandboxes.
	Exe string
	// Guide is the text file that explains Stevedore95 to agents.
	Guide string
	Peer  func(*net.UnixConn) (int, error)
	// ClaudeReleases and CodexReleases are other places to download from, for tests.
	ClaudeReleases, CodexReleases string
	// Name is what a user is called in the log.
	Name func(id string) string
	// Pretend plays the agents, for the simulated server.
	Pretend func(ctx context.Context, t Thread) *exec.Cmd

	env    []string     // more variables for the agents, for tests
	found  atomic.Int64 // when Ollama was there last, in seconds
	looked atomic.Int64
	ready  atomic.Bool
	root   rootDoor
	mu     sync.Mutex
	list   map[string]*live
	models map[string][]Model
	chats  map[string]chan struct{} // one message at a time in each
}

// Start reads the conversations.
func (s *Service) Start(ctx context.Context) error {
	if err := os.MkdirAll(s.Data, 0o700); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list, s.models = map[string]*live{}, map[string][]Model{}
	if raw, err := os.ReadFile(filepath.Join(s.Data, "models")); err == nil {
		json.Unmarshal(raw, &s.models)
	}
	files, _ := filepath.Glob(filepath.Join(s.Data, "*.json"))
	for _, f := range files {
		l, err := load(s.Data, strings.TrimSuffix(filepath.Base(f), ".json"))
		if err != nil {
			log.Printf("a conversation with an agent can't be read: %s: %v", f, err)
			continue
		}
		if l.State == Working || l.State == Waiting {
			l.State = Stopped
			l.note(Note, "Stevedore95 was restarted while the agent was working.")
			l.save()
		}
		s.list[l.ID] = l
	}
	if s.Pretend == nil && s.Has("docker") {
		go s.sweep(ctx)
	}
	go func() {
		<-ctx.Done()
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, l := range s.list {
			l.mu.Lock()
			if l.stop != nil {
				go l.stop()
			}
			l.mu.Unlock()
		}
	}()
	return nil
}

func (s *Service) home(user string) string { return filepath.Join(s.Dir, "homes", user) }

func (l *live) now() Thread {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.Thread
}

// ErrNone is the answer for a conversation that was deleted, or that somebody else has.
var ErrNone = errors.New("this conversation doesn't exist any more")

func (s *Service) get(user, id string) (*live, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l := s.list[id]; l != nil && l.User == user {
		return l, nil
	}
	return nil, ErrNone
}

// quiet is get, for what can't be done while the agent works.
func (s *Service) quiet(user, id string) (*live, error) {
	l, err := s.get(user, id)
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stop != nil {
		return nil, errors.New("wait until the agent has finished, or stop it")
	}
	return l, nil
}

// Busy is the title of a thread that is at work, or empty.
func (s *Service) Busy() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.list {
		l.mu.Lock()
		stop, title := l.stop, l.Title
		l.mu.Unlock()
		if stop != nil {
			return title
		}
	}
	return ""
}

// Agent is one that a thread can use.
type Agent struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"` // empty if it isn't installed
	// SignedIn tells it for the sandbox and for the server, which don't share a login: a sandboxed agent could leave
	// something behind in its settings.
	SignedIn struct {
		Sandbox bool `json:"sandbox"`
		Server  bool `json:"server"`
	} `json:"signedIn"`
	Models []Model `json:"models"`
}

type Overview struct {
	Agents  []Agent `json:"agents"`
	Docker  bool    `json:"docker"`
	Sandbox bool    `json:"sandbox"` // is set up
	Account string  `json:"account"`
	// ModelServer is where local models are looked for. Only admins see it.
	ModelServer string   `json:"modelServer"`
	T3          bool     `json:"t3"` // T3 Code is there
	Threads     []Thread `json:"threads"`
}

func exists(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.Mode().IsRegular() && st.Size() > 2
}

func (s *Service) Overview(ctx context.Context, user string, admin bool) (Overview, error) {
	acc, err := s.Account()
	if err != nil {
		return Overview{}, err
	}
	o := Overview{Docker: s.Pretend != nil || s.Has("docker"), Threads: s.threads(user, false)}
	o.Sandbox = o.Docker && s.Ready(ctx)
	if admin {
		o.Account, o.T3 = acc.Name, s.t3(acc) != ""
	}
	s.mu.Lock()
	claudeModels, codexModels := s.models["claude"], s.models["codex"]
	s.mu.Unlock()
	if len(claudeModels) == 0 {
		claudeModels = []Model{{"opus", "Opus"}, {"sonnet", "Sonnet"}, {"haiku", "Haiku"}}
	}
	for _, x := range []struct {
		id, name, file string
		models         []Model
	}{{"claude", "Claude Code", ".claude/.credentials.json", claudeModels}, {"codex", "Codex", ".codex/auth.json", codexModels}} {
		a := Agent{ID: x.id, Name: x.name, Version: s.tool(x.id).version, Models: append([]Model{}, x.models...)}
		a.SignedIn.Sandbox = s.Pretend != nil || exists(filepath.Join(s.home(user), x.file))
		a.SignedIn.Server = s.Pretend != nil || exists(filepath.Join(acc.Home, x.file))
		if s.Pretend != nil {
			a.Version = "0.0.0"
		}
		o.Agents = append(o.Agents, a)
	}
	at := s.model()
	if admin {
		o.ModelServer = at
	}
	if at != "" || admin { // who can use another address for a conversation
		a := Agent{ID: "local", Name: "Local model", Version: o.Agents[1].Version, Models: []Model{}}
		if at != "" {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			if list, err := s.localModels(ctx, at); err == nil {
				a.Models = list
			}
		}
		a.SignedIn.Sandbox, a.SignedIn.Server = true, true
		o.Agents = append(o.Agents, a)
	}
	return o, nil
}

// threads are those of a user and those that are shared with them, with or without the ones behind Messages.
func (s *Service) threads(user string, chats bool) []Thread {
	s.mu.Lock()
	all := []*live{}
	for _, l := range s.list {
		all = append(all, l)
	}
	s.mu.Unlock()
	out := []Thread{}
	for _, l := range all {
		l.mu.Lock()
		t, mine := l.Thread, l.sees(user)
		l.mu.Unlock()
		if mine && (chats || t.Chat == "") {
			t = s.as(t, user)
			t.Session, t.Queue, t.QueueBy, t.Before = "", nil, nil, ""
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b Thread) int { return b.Updated.Compare(a.Updated) })
	return out
}

const ollama = "127.0.0.1:11434"

// model is the address of the server for local models, or empty.
func (s *Service) model() string {
	if at := s.Model(); at != "" || s.Pretend != nil {
		return at
	}
	now := time.Now().Unix()
	if last := s.looked.Load(); now-last > 20 && s.looked.CompareAndSwap(last, now) {
		if c, err := net.DialTimeout("tcp", ollama, 300*time.Millisecond); err == nil {
			c.Close()
			s.found.Store(now)
		}
	}
	if now-s.found.Load() < 60 {
		return "http://" + ollama
	}
	return ""
}

// modelOf is the address that a thread uses.
func (s *Service) modelOf(t Thread) string { return cmp.Or(t.ModelServer, s.model()) }

// ModelAddress checks an address of local models that somebody typed. It can be empty.
func ModelAddress(at string) (string, error) {
	at = strings.TrimRight(strings.TrimSpace(at), "/")
	if at == "" {
		return "", nil
	}
	if u, err := url.Parse(at); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return "", errors.New("the address of the local models must start with http:// or https://")
	}
	return strings.TrimSuffix(at, "/v1"), nil
}

func (s *Service) localModels(ctx context.Context, at string) ([]Model, error) {
	raw, err := fetchText(ctx, at+"/v1/models")
	if err != nil {
		return nil, err
	}
	var m struct{ Data []struct{ ID string } }
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	out := []Model{}
	for _, d := range m.Data {
		out = append(out, Model{d.ID, d.ID})
	}
	return out, nil
}

// ModelsAt lists the models of a server that isn't in the settings.
func (s *Service) ModelsAt(ctx context.Context, at string) ([]Model, error) {
	at, err := ModelAddress(at)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	list, err := s.localModels(ctx, at)
	if err != nil {
		return nil, errors.New("no server for models answers at this address")
	}
	if len(list) == 0 {
		return nil, errors.New("the server at this address has no models yet")
	}
	return list, nil
}

func (s *Service) learn(agent string, list []Model) {
	if len(list) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.Equal(s.models[agent], list) {
		return
	}
	s.models[agent] = list
	raw, _ := json.Marshal(s.models)
	store.WriteFile(filepath.Join(s.Data, "models"), raw, 0o600)
}

// Look tells what a thread could do with a folder.
type Look struct {
	Git   bool   `json:"git"`
	Boxed string `json:"boxed"` // why it can't be in a sandbox
}

func (s *Service) Look(folder string) Look {
	l := Look{Git: hasGit(folder)}
	if l.Git {
		return l // it is copied
	}
	if err := s.mayMount(folder); err != nil {
		l.Boxed = err.Error()
	}
	return l
}

// New is what a thread is started with.
type New struct {
	Agent, Model, Effort, Access, Folder, Text, ModelServer string
	Server, Copy                                            bool

	chat, before string
}

func title(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if r := []rune(strings.TrimSpace(line)); len(r) > 60 {
		return strings.TrimSpace(string(r[:57])) + "..."
	} else if len(r) > 0 {
		return string(r)
	}
	return "New conversation"
}

var efforts = []string{"", "low", "medium", "high", "xhigh", "max"}

func simple(s string) bool {
	return len(s) < 100 && !strings.HasPrefix(s, "-") && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

func (s *Service) engine(t Thread) (engine, string, error) {
	switch {
	case t.Agent == "claude" || s.Pretend != nil:
		return claude{}, "claude", nil
	case t.Agent == "codex":
		return codex{}, "codex", nil
	case t.Agent == "local":
		at := s.modelOf(t)
		if at == "" {
			return nil, "", errors.New("there is no server for local models in Settings")
		}
		if t.Access == Sandbox {
			at = "http://" + modelHost
		}
		return codex{local: at}, "codex", nil
	}
	return nil, "", errors.New("unknown agent")
}

func (s *Service) may(t Thread) error {
	return s.May(t.User, t.Folder, t.Access != Sandbox || t.ModelServer != "")
}

// check looks at everything that may have changed since the thread was made.
func (s *Service) check(t Thread) error {
	if err := s.may(t); err != nil {
		return err
	}
	if t.Access == Sandbox && t.Work == t.Folder {
		return s.mayMount(t.Folder)
	}
	return nil
}

// Create starts a conversation.
func (s *Service) Create(user string, in New) (Thread, error) {
	l, err := s.make(user, in)
	if err != nil {
		return Thread{}, err
	}
	s.send(l, user, in.Text)
	return s.as(l.now(), user), nil
}

func (s *Service) make(user string, in New) (*live, error) {
	if strings.TrimSpace(in.Text) == "" {
		return nil, errors.New("tell the agent what to do")
	}
	if !slices.Contains([]string{Sandbox, Ask, Full}, in.Access) || !slices.Contains(efforts, in.Effort) || !simple(in.Model) {
		return nil, errors.New("unknown setting for the agent")
	}
	if in.Agent == "local" && in.Model == "" {
		return nil, errors.New("choose a model")
	}
	acc, err := s.Account()
	if err != nil {
		return nil, err
	}
	if in.ModelServer, err = ModelAddress(in.ModelServer); err != nil {
		return nil, err
	}
	if in.Agent != "local" {
		in.ModelServer = ""
	}
	now := time.Now()
	t := Thread{ID: strings.ToLower(rand.Text()[:16]), User: user, Title: title(in.Text), Agent: in.Agent, Model: in.Model, Effort: in.Effort,
		Access: in.Access, ModelServer: in.ModelServer, Server: in.Server, Chat: in.chat, Before: in.before, State: Idle, Created: now, Updated: now}
	if _, _, err := s.engine(t); err != nil {
		return nil, err
	}
	switch {
	case in.Server:
		if in.Access == Sandbox {
			return nil, errors.New("an agent in a sandbox can't manage the server")
		}
		t.Work = acc.Home
	case in.Folder == "":
		t.Work = filepath.Join(s.Dir, "work", t.ID, "files")
	default:
		t.Folder = filepath.Clean(in.Folder)
		if st, err := os.Stat(t.Folder); err != nil || !st.IsDir() {
			return nil, errors.New("this isn't a folder")
		}
		t.Work = t.Folder
		if hasGit(t.Folder) && (in.Copy || in.Access == Sandbox) {
			t.Work = filepath.Join(s.Dir, "work", t.ID, filepath.Base(t.Folder))
		}
	}
	if err := s.check(t); err != nil {
		return nil, err
	}
	l := &live{dir: s.Data, Thread: t}
	s.mu.Lock()
	s.list[t.ID] = l
	s.mu.Unlock()
	l.set(func(*Thread) {})
	return l, nil
}

// Send gives the agent another message. One that is at work gets it afterwards.
func (s *Service) Send(user, id, text string) error {
	l, err := s.join(user, id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("the message is empty")
	}
	if err := s.check(l.now()); err != nil {
		return err
	}
	s.send(l, user, text)
	return nil
}

func (s *Service) send(l *live, user, text string) {
	l.mu.Lock()
	if l.gone {
		l.mu.Unlock()
		return
	}
	if l.stop != nil {
		l.Queue, l.QueueBy = append(l.Queue, text), append(l.QueueBy, user)
		l.save()
		l.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.stop, l.ended, l.always = cancel, make(chan struct{}), false
	l.State, l.Archived, l.Updated = Working, false, time.Now()
	l.save()
	l.mu.Unlock()
	item := Item{Kind: User, Text: text}
	t := l.now()
	if user != t.User {
		item.By = s.called(user)
	}
	l.add(item)
	go func() {
		err := s.work(ctx, l, s.from(t, user, text))
		stopped := ctx.Err() != nil
		cancel()
		if err != nil && !stopped {
			l.note(Error, err.Error())
		} else if stopped {
			l.note(Note, "Stopped.")
		}
		l.mu.Lock()
		for _, it := range l.items {
			if it.State == "running" || it.State == "ask" {
				it.State, it.Asked = "failed", nil
				if it.Kind == Text {
					it.State = ""
				}
				it.Rev = l.rev + 1
				l.keep(it)
			}
		}
		// What one person wrote meanwhile is one message. What others wrote waits for the next answer.
		next, by := "", ""
		if n := len(l.Queue); err == nil && n > 0 && len(l.QueueBy) == n {
			by = l.QueueBy[0]
			to := 1
			for to < n && l.QueueBy[to] == by {
				to++
			}
			next = strings.Join(l.Queue[:to], "\n\n")
			l.Queue, l.QueueBy = slices.Clone(l.Queue[to:]), slices.Clone(l.QueueBy[to:])
		}
		l.State = Idle
		if stopped {
			l.State = Stopped
		} else if err != nil {
			l.State = Failed
		}
		l.stop = nil
		l.Updated = time.Now()
		l.save()
		close(l.ended)
		l.mu.Unlock()
		if next != "" {
			s.next(l, by, next)
		}
	}()
}

const (
	aboutAll = "You are used through Agents, a program of Stevedore95, which is a web desktop for home servers. The user reads your answers in a small window that shows Markdown. " +
		"The program you run in ends after each answer, so nothing you leave running in the background continues."
	aboutSandbox = " You are in a sandbox: a container with only the current folder, and a home folder for your own settings. It reaches the internet through a proxy (HTTP_PROXY), " +
		"but not this server, its network, or Docker. There is no sudo; install what you need in the folder, or with npm and pip in your home."
	aboutCopy = " The current folder is a copy of the user's Git project on a branch of its own. The user sees your changes in the window and can commit, merge or push them there. " +
		"Commit when you have finished something, unless the project's rules say otherwise."
	aboutServer = " You have access to the user's real server. sudo works without a password, and everything it runs is logged. Before you work on the server itself (apps, Docker, disks, sharing, users, " +
		"programs or themes for the desktop), read {guide} and follow its rules. Tell the user before you do something that can't be undone, or that interrupts apps, the network or the server."
)

func (s *Service) instructions(t Thread) string {
	text := aboutAll
	if t.Chat != "" {
		text = s.aboutChat(t)
	}
	if t.Access == Sandbox {
		text += aboutSandbox
	} else {
		text += strings.ReplaceAll(aboutServer, "{guide}", s.Guide)
	}
	if t.Branch != "" {
		text += aboutCopy
	}
	return text
}

// command prepares the program of a thread's agent, with args for it.
func (s *Service) command(ctx context.Context, t Thread, id string, tty bool, args []string) (*exec.Cmd, func(), error) {
	if s.Pretend != nil {
		cmd := s.Pretend(ctx, t)
		cmd.Dir = t.Work
		return cmd, func() {}, nil
	}
	have := s.tool(id)
	if have.path == "" {
		return nil, nil, errors.New(tools[id].name + " isn't installed yet")
	}
	if t.Access == Sandbox {
		return s.box(ctx, t, tty, true, s.env, append([]string{"/opt/" + id + "/" + tools[id].bin}, args...)...)
	}
	return s.onServer(ctx, t, append([]string{have.path}, args...))
}

// onServer prepares a command of the terminal account that has a sudo without password.
func (s *Service) onServer(ctx context.Context, t Thread, argv []string) (*exec.Cmd, func(), error) {
	acc, err := s.Account()
	if err != nil {
		return nil, nil, err
	}
	env, shut, err := s.root.open(s, t.User)
	if err != nil {
		return nil, nil, err
	}
	cmd := acc.Command(ctx, argv[0], argv[1:]...)
	cmd.Dir = t.Work
	if shell := os.Getenv("SHELL"); shell != "" && os.Geteuid() != 0 {
		cmd.Env = append(cmd.Env, "SHELL="+shell)
	} else if exists("/bin/bash") {
		cmd.Env = append(cmd.Env, "SHELL=/bin/bash")
	}
	cmd.Env = append(cmd.Env, "DISABLE_AUTOUPDATER=1")
	cmd.Env = append(cmd.Env, s.env...)
	for _, e := range env {
		if first, ok := strings.CutPrefix(e, "PATH_FIRST="); ok {
			for _, old := range cmd.Env {
				if p, ok := strings.CutPrefix(old, "PATH="); ok {
					e = "PATH=" + first + ":" + p
				}
			}
		}
		cmd.Env = append(cmd.Env, e)
	}
	return cmd, shut, nil
}

// work is one message and the answer to it.
func (s *Service) work(ctx context.Context, l *live, text string) error {
	t := l.now()
	e, id, err := s.engine(t)
	if err != nil {
		return err
	}
	if err := s.prepare(ctx, l); err != nil {
		return err
	}
	t = l.now()
	if err := s.check(t); err != nil {
		return err
	}
	if t.Before != "" && t.Session == "" {
		text = "You wrote this earlier, in the chat of the server:\n\n" + t.Before + "\n\nThe user now says:\n\n" + text
	}
	about := s.instructions(t)
	cmd, end, err := s.command(ctx, t, id, false, e.args(t, about))
	if err != nil {
		return err
	}
	defer end()
	dir := t.Work
	if t.Access == Sandbox {
		dir = place(t.Work)
	}
	return exchange(e, cmd, &talk{live: l, ctx: ctx, thread: t, dir: dir, text: text, instructions: about, models: func(m []Model) { s.learn(t.Agent, m) }})
}

// prepare makes the folder of a new thread.
func (s *Service) prepare(ctx context.Context, l *live) error {
	t := l.now()
	if t.Work == t.Folder || t.Server {
		return nil
	}
	if _, err := os.Stat(t.Work); err == nil {
		return nil
	}
	if t.Folder == "" {
		acc, err := s.Account()
		if err != nil {
			return err
		}
		return errors.Join(ownFolder(acc, filepath.Dir(t.Work)), ownFolder(acc, t.Work))
	}
	if t.Branch != "" {
		return errors.New("the copy of the project is gone")
	}
	if err := s.fork(ctx, &t); err != nil {
		return err
	}
	l.set(func(x *Thread) { x.Branch, x.Base = t.Branch, t.Base })
	return nil
}

// next sends what was written while the agent was at work, if that is still allowed.
func (s *Service) next(l *live, user, text string) {
	if t := l.now(); s.partOf(t, user) && s.check(t) == nil {
		s.send(l, user, text)
		return
	}
	l.set(func(t *Thread) { t.Queue, t.QueueBy = nil, nil })
}

// Stop ends what the agent is doing. The conversation can go on.
func (s *Service) Stop(user, id string) error {
	l, err := s.join(user, id)
	if err != nil {
		return err
	}
	l.mu.Lock()
	stop, ended := l.stop, l.ended
	l.mu.Unlock()
	if stop == nil {
		return nil
	}
	stop()
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
	}
	return nil
}

// Answer answers a question of the agent.
func (s *Service) Answer(user, id string, a Answer) error {
	l, err := s.join(user, id)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ch := l.asks[a.Item]
	if ch == nil {
		return errors.New("this was answered already")
	}
	delete(l.asks, a.Item)
	ch <- a
	return nil
}

// Edit are the settings of a thread that can change. What is nil stays.
type Edit struct {
	Title, Model, Effort, Access, ModelServer *string
	Archived                                  *bool
}

func (s *Service) Edit(user, id string, e Edit) error {
	l, err := s.get(user, id)
	if err != nil {
		return err
	}
	if e.Effort != nil && !slices.Contains(efforts, *e.Effort) || e.Model != nil && !simple(*e.Model) {
		return errors.New("unknown setting for the agent")
	}
	if e.Title != nil && strings.TrimSpace(*e.Title) == "" {
		return errors.New("the conversation needs a name")
	}
	t := l.now()
	if e.Access != nil && *e.Access != t.Access && (t.Access == Sandbox || *e.Access != Ask && *e.Access != Full) {
		return errors.New("a conversation can't move in or out of the sandbox; start a new one")
	}
	when := t.Updated
	change := func(t *Thread) {
		for to, from := range map[*string]*string{&t.Title: e.Title, &t.Model: e.Model, &t.Effort: e.Effort, &t.Access: e.Access, &t.ModelServer: e.ModelServer} {
			if from != nil {
				*to = strings.TrimSpace(*from)
			}
		}
	}
	if e.ModelServer != nil {
		at, err := ModelAddress(*e.ModelServer)
		if err != nil {
			return err
		}
		if at != "" && t.Agent != "local" {
			return errors.New("unknown setting for the agent")
		}
		e.ModelServer = &at
	}
	if e.Access != nil || e.ModelServer != nil {
		change(&t)
		if err := s.may(t); err != nil {
			return err
		}
	}
	l.set(func(t *Thread) {
		change(t)
		if e.Archived != nil {
			t.Archived = *e.Archived
		}
	})
	l.mu.Lock()
	l.Updated = when // these don't make it the newest conversation
	l.save()
	l.mu.Unlock()
	return nil
}

// Delete removes a conversation, and the copy of the project it had. Branches that were saved stay in the project.
func (s *Service) Delete(ctx context.Context, user, id string) error {
	l, err := s.get(user, id)
	if err != nil {
		return err
	}
	s.Stop(user, id)
	l.mu.Lock()
	l.gone = true
	l.touch()
	t := l.Thread
	l.mu.Unlock()
	s.mu.Lock()
	delete(s.list, id)
	s.mu.Unlock()
	if t.Branch != "" && t.Access != Sandbox {
		if _, err := s.git(ctx, t.Folder, "worktree", "remove", "--force", t.Work); err != nil {
			log.Printf("the worktree %s can't be removed: %v", t.Work, err)
		}
	}
	errs := []error{os.RemoveAll(filepath.Join(s.Dir, "work", t.ID))}
	for _, ext := range []string{".json", ".jsonl"} {
		if err := os.Remove(l.file(ext)); !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Forget removes everything of a user who was deleted.
func (s *Service) Forget(ctx context.Context, user string) {
	for _, t := range s.threads(user, true) {
		if !t.Mine {
			s.Unshare(user, t.ID)
			continue
		}
		if err := s.Delete(ctx, user, t.ID); err != nil {
			log.Printf("a conversation with an agent can't be deleted: %v", err)
		}
	}
	os.RemoveAll(s.home(user))
}

// Watch returns what changed in a conversation, and waits a while until something does.
func (s *Service) Watch(ctx context.Context, user, id string, since int) (View, error) {
	l, err := s.see(user, id)
	if err != nil {
		return View{}, err
	}
	timer := time.NewTimer(25 * time.Second)
	defer timer.Stop()
	for {
		l.mu.Lock()
		if l.gone || !l.sees(user) {
			l.mu.Unlock()
			return View{}, ErrNone
		}
		if since > l.rev { // the service was started again
			since = -1
		}
		if l.changed == nil {
			l.changed = make(chan struct{})
		}
		v, changed := l.view(since), l.changed
		l.mu.Unlock()
		v.Thread = s.as(v.Thread, user)
		if v.Rev != since {
			return v, nil
		}
		select {
		case <-changed:
			time.Sleep(60 * time.Millisecond) // letters come one by one
		case <-timer.C:
			return v, nil
		case <-ctx.Done():
			return v, nil
		}
	}
}

// Terminal prepares a program for the Terminal window: "login" for an agent, or "resume" and "shell" for a thread.
func (s *Service) Terminal(user, what, id, agent string, sandbox bool) (*exec.Cmd, func(), error) {
	ctx := context.Background()
	if s.Pretend != nil {
		return exec.Command("sh", "-c", `echo "This is where $1 runs."; exec sh`, "sh", what), func() {}, nil
	}
	t := Thread{User: user, Agent: agent, Access: Full}
	if sandbox {
		t.Access = Sandbox
	}
	var cmd *exec.Cmd
	var end func()
	var err error
	if what == "login" {
		e, bin, err := s.engine(t)
		if err != nil {
			return nil, nil, err
		}
		if s.tool(bin).path == "" {
			return nil, nil, errors.New(tools[bin].name + " isn't installed yet")
		}
		acc, err := s.Account()
		if err != nil {
			return nil, nil, err
		}
		t.Work = acc.Home
		if sandbox {
			t.Work = ""
		}
		cmd, end, err = s.command(ctx, t, bin, true, e.login())
		if err != nil {
			return nil, nil, err
		}
	} else {
		l, err := s.quiet(user, id)
		if err != nil {
			return nil, nil, err
		}
		t = l.now()
		if err := s.check(t); err != nil {
			return nil, nil, err
		}
		if _, err := os.Stat(t.Work); err != nil {
			return nil, nil, errors.New("the folder of this conversation is gone")
		}
	}
	switch what {
	case "login":
	case "resume":
		e, bin, err := s.engine(t)
		if err != nil {
			return nil, nil, err
		}
		if t.Session == "" {
			return nil, nil, errors.New("the agent hasn't answered yet")
		}
		if cmd, end, err = s.command(ctx, t, bin, true, e.resume(t)); err != nil {
			return nil, nil, err
		}
	case "shell":
		if t.Access == Sandbox {
			cmd, end, err = s.box(ctx, t, true, true, nil, "bash")
		} else {
			cmd, end, err = s.onServer(ctx, t, []string{"/bin/sh", "-c", "command -v bash >/dev/null && exec bash || exec sh"})
		}
		if err != nil {
			return nil, nil, err
		}
	default:
		return nil, nil, errors.New("unknown terminal")
	}
	if cmd.SysProcAttr != nil { // it gets a session of its own
		cmd.SysProcAttr.Setpgid = false
	}
	if cmd.Env != nil {
		cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	}
	return cmd, end, nil
}

func (s *Service) t3(acc *account.Account) string {
	for _, dir := range []string{filepath.Join(acc.Home, ".local/bin"), "/usr/local/bin", "/usr/bin"} {
		if st, err := os.Stat(filepath.Join(dir, "t3")); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return filepath.Join(dir, "t3")
		}
	}
	return ""
}

// ToT3 goes on with a conversation in T3 Code: it starts a thread there with what was said last.
func (s *Service) ToT3(ctx context.Context, user, id string) error {
	l, err := s.quiet(user, id)
	if err != nil {
		return err
	}
	t := l.now()
	acc, err := s.Account()
	if err != nil {
		return err
	}
	bin := s.t3(acc)
	if bin == "" {
		return errors.New("T3 Code isn't installed for the account " + acc.Name)
	}
	folder := t.Folder
	var more []string
	if t.Branch != "" {
		if err := s.save(ctx, t); err != nil {
			return err
		}
		more = []string{"--worktree", t.Branch}
	} else if t.Access == Sandbox {
		return errors.New("only work on a Git project can leave the sandbox this way")
	} else if folder == "" {
		folder = t.Work
	}
	asked, said := "", ""
	l.mu.Lock()
	for _, it := range l.items {
		switch it.Kind {
		case User:
			asked = it.Text
		case Text:
			said = it.Text
		}
	}
	l.mu.Unlock()
	message := "Go on with work that another agent did here. Read what is there first, then wait for instructions.\n\nThe last request was:\n" + shorten(asked) + "\n\nThe last answer was:\n" + shorten(said)
	do := func(args ...string) error {
		cmd := acc.Command(ctx, bin, args...)
		cmd.Dir = folder
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Credential: cmd.SysProcAttr.Credential}
		_, err := output(cmd)
		return err
	}
	do("project", "add", folder) // it may be there already
	return do(append(append([]string{"thread", "start", "--title=" + t.Title}, more...), "--", folder, message)...)
}
