package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Model is one that an agent offers.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// engine is a program that is an agent.
type engine interface {
	args(t Thread, instructions string) []string
	// talk gives the program one message and follows it until it has answered.
	talk(*talk) error
	login() []string
	// resume goes on with the conversation in a terminal.
	resume(Thread) []string
}

// talk is a message to an agent, and all that comes back.
type talk struct {
	*live
	ctx                     context.Context
	thread                  Thread // as it was at the start
	dir, text, instructions string
	models                  func([]Model)
	failed                  string

	out   io.WriteCloser
	in    *bufio.Reader
	write sync.Mutex
}

func (c *talk) send(v any) {
	raw, _ := json.Marshal(v)
	c.write.Lock()
	defer c.write.Unlock()
	c.out.Write(append(raw, '\n')) // if it is gone, reading fails too
}

// read takes the next line. What it doesn't understand of it is left out.
func (c *talk) read(v any) error {
	for {
		line, err := c.in.ReadBytes('\n')
		if err != nil {
			return errEnded
		}
		var odd *json.UnmarshalTypeError
		if err := json.Unmarshal(line, v); err == nil || errors.As(err, &odd) {
			return nil
		}
	}
}

var errEnded = errors.New("ended")

func (c *talk) session(id string) {
	c.mu.Lock()
	known := c.Session == id
	c.mu.Unlock()
	if !known && id != "" {
		c.set(func(t *Thread) { t.Session = id })
	}
}

// done is the end of the answer. Questions nobody answered are void.
func (c *talk) done() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for n, a := range c.asks {
		close(a)
		delete(c.asks, n)
	}
}

// allowed reports whether the agent may use a tool, and waits for the user if the thread is one that asks. it is the
// tool in the conversation, or nil if it isn't there yet.
func (c *talk) allowed(it *Item, tool Item, reason string) bool {
	c.mu.Lock()
	free := c.thread.Access != Ask || c.always
	c.mu.Unlock()
	if free {
		return true
	}
	if it == nil {
		tool.State = "running"
		it = c.add(tool)
	}
	a, ok := c.wait(it, &Question{Reason: reason})
	return ok && a.Allow
}

func (c *talk) choose(it *Item, list []Choice) map[string]string {
	if it == nil {
		it = c.add(Item{Kind: Tool, Tool: "question", State: "running"})
	}
	if a, ok := c.wait(it, &Question{Questions: list}); ok && a.Allow {
		return a.Answers
	}
	return nil
}

func (c *talk) wait(it *Item, q *Question) (Answer, bool) {
	ch := make(chan Answer, 1)
	c.mu.Lock()
	if c.asks == nil {
		c.asks = map[int]chan Answer{}
	}
	c.asks[it.N] = ch
	c.mu.Unlock()
	c.change(it, func(it *Item) { it.State, it.Asked = "ask", q })
	c.state(Waiting)
	var a Answer
	ok := false
	select {
	case a, ok = <-ch:
	case <-c.ctx.Done():
	}
	c.change(it, func(it *Item) {
		it.Asked = nil
		if it.State = "refused"; ok && a.Allow {
			it.State = "running"
		}
		for _, q := range q.Questions {
			it.Text += q.Text + "\n" + a.Answers[q.Text] + "\n"
		}
	})
	c.mu.Lock()
	delete(c.asks, it.N)
	c.always = c.always || a.Always
	last := len(c.asks) == 0 && c.State == Waiting
	c.mu.Unlock()
	if last && c.ctx.Err() == nil {
		c.state(Working)
	}
	return a, ok
}

// tail keeps the end of what a program says about its problems.
type tail struct {
	mu  sync.Mutex
	raw []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.raw = append(t.raw, p...)
	if len(t.raw) > 4000 {
		t.raw = append([]byte(nil), t.raw[len(t.raw)-4000:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(strings.ToValidUTF8(string(t.raw), "?"))
}

// exchange starts the program and has the talk with it.
func exchange(e engine, cmd *exec.Cmd, c *talk) error {
	var problems tail
	cmd.Stderr = &problems
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	c.out, c.in = in, bufio.NewReaderSize(out, 64<<10)
	err = e.talk(c)
	in.Close() // it ends when there is nothing more to do
	done := make(chan struct{})
	go func() {
		io.Copy(io.Discard, c.in)
		cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second): // something it left running holds it up
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
	}
	if errors.Is(err, errEnded) {
		err = errors.New("the agent's program ended by itself")
		if s := problems.String(); s != "" {
			err = errors.New(s)
		}
	}
	return err
}
