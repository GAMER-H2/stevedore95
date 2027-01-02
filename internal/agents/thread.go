package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// How far an agent can reach.
const (
	Sandbox = "sandbox" // only its folder and the internet
	Ask     = "ask"     // the whole server, but each change waits for a yes
	Full    = "full"    // the whole server
)

// What a thread is doing.
const (
	Idle    = "idle"
	Working = "working"
	Waiting = "waiting" // for an answer
	Failed  = "failed"
	Stopped = "stopped"
)

// Thread is one conversation with an agent.
type Thread struct {
	ID     string `json:"id"`
	User   string `json:"user"`
	Title  string `json:"title"`
	Agent  string `json:"agent"`
	Model  string `json:"model"`
	Effort string `json:"effort"`
	Access string `json:"access"`
	// ModelServer is used instead of the one in the settings, if it is set.
	ModelServer string `json:"modelServer,omitempty"`
	// Chat is the place in Messages where the agent answers. These threads aren't in the list.
	Chat string `json:"chat,omitempty"`
	// Before is what was said before the first message, for a thread that began in Messages.
	Before string `json:"before,omitempty"`
	// Server threads are about the server itself rather than a project.
	Server bool   `json:"server"`
	Folder string `json:"folder"` // that was chosen; empty for a thread that only has a folder of its own
	Work   string `json:"work"`   // where the agent works: the folder, or a copy of it
	// Branch is set if the agent works in a copy, made from the commit Base.
	Branch   string    `json:"branch,omitempty"`
	Base     string    `json:"base,omitempty"`
	Session  string    `json:"session"` // what the agent's own program calls this conversation
	State    string    `json:"state"`
	Queue    []string  `json:"queue,omitempty"`   // messages for when the agent has finished
	QueueBy  []string  `json:"queueBy,omitempty"` // users, for each of them
	Shared   []Share   `json:"shared,omitempty"`
	Archived bool      `json:"archived"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`

	// For the one who asks: whether it is theirs, who it belongs to, and whether they can take part.
	Mine  bool   `json:"mine"`
	Owner string `json:"owner,omitempty"`
	Part  bool   `json:"part"`
}

// Kinds of items in a conversation.
const (
	User  = "user"
	Text  = "text"
	Tool  = "tool"
	Note  = "note"  // from Stevedore95
	Error = "error" // from the agent's program
)

// Item is one thing in a conversation. It can change until it is done.
type Item struct {
	N      int       `json:"n"`
	Rev    int       `json:"rev"`
	Kind   string    `json:"kind"`
	Text   string    `json:"text"`             // Markdown, or the command, path or search of a tool
	Tool   string    `json:"tool,omitempty"`   // command, edit, read, search, web, agent, plan, or its own name
	Output string    `json:"output,omitempty"` // of a command, or the change as a diff
	State  string    `json:"state,omitempty"`  // running, ask, done, failed, refused
	Asked  *Question `json:"asked,omitempty"`
	Time   time.Time `json:"time"`
	By     string    `json:"by,omitempty"` // the name of who wrote it, if that isn't whose conversation it is

	id string // of the agent's program
}

// Question is what the agent wants to know. Without choices, it is whether it may use the tool.
type Question struct {
	Reason    string   `json:"reason,omitempty"`
	Questions []Choice `json:"questions,omitempty"`
}

type Choice struct {
	Text    string   `json:"text"`
	Options []string `json:"options"`
	Many    bool     `json:"many"`
}

// Answer is what the user said to a question.
type Answer struct {
	Item    int
	Allow   bool
	Always  bool // for the rest of what it is doing now
	Answers map[string]string
}

const maxOutput = 24 << 10

func shorten(s string) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\r\n", "\n"), "?")
	if len(s) <= maxOutput {
		return s
	}
	return strings.ToValidUTF8(s[:maxOutput/2], "") + "\n[...]\n" + strings.ToValidUTF8(s[len(s)-maxOutput/2:], "")
}

// live is a thread in memory.
type live struct {
	dir string

	mu      sync.Mutex
	Thread  // guarded by mu, as is everything below
	items   []*Item
	rev     int
	changed chan struct{} // closed at the next change
	stop    func()        // set while the agent works
	ended   chan struct{}
	asks    map[int]chan Answer
	always  bool
	gone    bool
}

func (l *live) file(ext string) string { return filepath.Join(l.dir, l.ID+ext) }

// touch tells those who watch. The caller holds the lock.
func (l *live) touch() {
	l.rev++
	if l.changed != nil {
		close(l.changed)
	}
	l.changed = make(chan struct{})
}

// save writes the thread without its items. The caller holds the lock.
func (l *live) save() {
	if l.gone {
		return
	}
	l.touch()
	raw, _ := json.Marshal(l.Thread)
	store.WriteFile(l.file(".json"), raw, 0o600)
}

func (l *live) set(fn func(*Thread)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fn(&l.Thread)
	l.Updated = time.Now()
	l.save()
}

func (l *live) state(s string) { l.set(func(t *Thread) { t.State = s }) }

// keep writes an item. A later line with the same number replaces an earlier one. The caller holds the lock.
func (l *live) keep(it *Item) {
	if l.gone {
		return
	}
	raw, _ := json.Marshal(it)
	store.Append(l.file(".jsonl"), raw)
}

func (l *live) add(it Item) *Item {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.touch()
	it.N, it.Rev, it.Time = len(l.items)+1, l.rev, time.Now()
	it.Output = shorten(it.Output)
	p := &it
	l.items = append(l.items, p)
	if it.State != "running" {
		l.keep(p)
	}
	return p
}

// change edits an item. It is written to the disk once it isn't running any more.
func (l *live) change(it *Item, fn func(*Item)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fn(it)
	it.Output = shorten(it.Output)
	l.touch()
	it.Rev = l.rev
	if it.State != "running" {
		l.keep(it)
	}
}

// find looks for an item by what the agent's program calls it.
func (l *live) find(id string) *Item {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, it := range slices.Backward(l.items) {
		if it.id == id && id != "" {
			return it
		}
	}
	return nil
}

func (l *live) note(kind, text string) { l.add(Item{Kind: kind, Text: text}) }

// load reads a thread from the disk.
func load(dir, id string) (*live, error) {
	l := &live{dir: dir}
	raw, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &l.Thread); err != nil {
		return nil, err
	}
	for len(l.QueueBy) < len(l.Queue) { // from before they could be shared
		l.QueueBy = append(l.QueueBy, l.User)
	}
	return l, store.Lines(l.file(".jsonl"), func(line []byte) {
		var it Item
		if json.Unmarshal(line, &it) != nil || it.N < 1 || it.N > len(l.items)+1000 {
			return
		}
		for len(l.items) < it.N { // an item that wasn't finished when the power went out leaves a gap
			l.items = append(l.items, &Item{N: len(l.items) + 1, Kind: Note})
		}
		it.Rev = 0
		if it.State == "ask" || it.State == "running" {
			it.State = "failed"
		}
		l.items[it.N-1] = &it
	})
}

// View is what the desktop gets: the thread and the items that changed since it last asked.
type View struct {
	Thread
	Rev   int    `json:"rev"`
	Items []Item `json:"items"`
}

func (l *live) view(since int) View {
	v := View{Thread: l.Thread, Rev: l.rev, Items: []Item{}}
	v.Queue = slices.Clone(l.Queue)
	for _, it := range l.items {
		if (since < 0 || it.Rev > since) && !(it.Kind == Note && it.Text == "") {
			v.Items = append(v.Items, *it)
		}
	}
	return v
}
