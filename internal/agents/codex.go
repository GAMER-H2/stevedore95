package agents

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// codex talks to the app server of Codex, as its extensions for editors do. local is the address of a model on this
// network, which it then uses instead of OpenAI's.
type codex struct{ local string }

const localProvider = "stevedore95"

func (x codex) settings() []string {
	own := []string{"-c", "allow_login_shell=false"} // which would lose the PATH with our sudo
	if x.local == "" {
		return own
	}
	p := "model_providers." + localProvider + "."
	return append(own, "-c", "model_provider="+strconv.Quote(localProvider), "-c", p+`name="Local"`, "-c", p+"base_url="+strconv.Quote(strings.TrimRight(x.local, "/")+"/v1"), "-c", p+`wire_api="responses"`)
}

func (x codex) args(Thread, string) []string { return append(x.settings(), "app-server") }
func (codex) login() []string                { return []string{"login", "--device-auth"} }
func (x codex) resume(t Thread) []string {
	a := append(x.settings(), "resume", t.Session)
	if t.Access == Sandbox { // which is one already
		a = append(a, "--sandbox", "danger-full-access")
	}
	return a
}

type codexItem struct {
	ID, Type, Text, Command, Status, Query, Server, Tool, Prompt, Path string
	AggregatedOutput                                                   string
	Arguments                                                          json.RawMessage
	Changes                                                            []struct {
		Path, Diff string
		Kind       struct{ Type string }
	}
}

type codexMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		Item      codexItem
		ItemID    string
		Delta     string
		Reason    string
		Command   string
		WillRetry bool
		Error     *codexError
		Turn      struct {
			ID, Status string
			Error      *codexError
		}
		Plan []struct{ Step, Status string }
	} `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *codexError     `json:"error"`
}

type codexError struct{ Message string }

func (x codex) talk(c *talk) error {
	call := func(id int, method string, params map[string]any) {
		c.send(map[string]any{"id": id, "method": method, "params": params})
	}
	call(1, "initialize", map[string]any{"clientInfo": map[string]any{"name": "stevedore95", "title": "Stevedore95", "version": "1"}})
	var plan *Item
	for {
		var m codexMessage
		if err := c.read(&m); err != nil {
			return err
		}
		if m.Method == "" { // the answer to a call
			if string(m.ID) != "4" && m.Error != nil {
				return errors.New(m.Error.Message)
			}
			switch string(m.ID) {
			case "1":
				c.send(map[string]any{"method": "initialized"})
				if x.local == "" {
					call(4, "model/list", map[string]any{})
				}
				policy := "never"
				if c.thread.Access == Ask {
					policy = "untrusted"
				}
				// The container is the sandbox, and the other two are meant to reach everything.
				p := map[string]any{"cwd": c.dir, "approvalPolicy": policy, "sandbox": "danger-full-access", "developerInstructions": c.instructions}
				if c.thread.Model != "" {
					p["model"] = c.thread.Model
				}
				if c.thread.Session != "" {
					p["threadId"], p["excludeTurns"] = c.thread.Session, true
					call(2, "thread/resume", p)
				} else {
					call(2, "thread/start", p)
				}
			case "2":
				var r struct{ Thread struct{ ID string } }
				json.Unmarshal(m.Result, &r)
				c.session(r.Thread.ID)
				p := map[string]any{"threadId": r.Thread.ID, "input": []any{map[string]any{"type": "text", "text": c.text, "text_elements": []any{}}}}
				if c.thread.Effort != "" {
					p["effort"] = c.thread.Effort
				}
				call(3, "turn/start", p)
			case "4":
				var r struct {
					Data []struct {
						Model, DisplayName string
						Hidden             bool
					}
				}
				json.Unmarshal(m.Result, &r)
				var list []Model
				for _, d := range r.Data {
					if !d.Hidden {
						list = append(list, Model{d.Model, d.DisplayName})
					}
				}
				c.models(list)
			}
			continue
		}
		p := m.Params
		switch m.Method {
		case "item/started", "item/completed":
			ended := m.Method == "item/completed"
			it, ok := x.item(p.Item)
			if !ok {
				continue
			}
			it.State = "running"
			if ended {
				it.State = map[string]string{"failed": "failed", "declined": "refused"}[p.Item.Status]
				if it.State == "" && it.Kind == Tool {
					it.State = "done"
				}
			}
			if old := c.find(p.Item.ID); old != nil {
				c.change(old, func(o *Item) { o.Text, o.State = it.Text, it.State; o.Output = it.Output })
			} else {
				it.id = p.Item.ID
				c.add(it)
			}
		case "item/agentMessage/delta":
			if it := c.find(p.ItemID); it != nil {
				c.change(it, func(it *Item) { it.Text += p.Delta })
			}
		case "item/commandExecution/outputDelta":
			if it := c.find(p.ItemID); it != nil {
				c.change(it, func(it *Item) { it.Output += p.Delta })
			}
		case "turn/plan/updated":
			text := ""
			for _, s := range p.Plan {
				mark := map[string]string{"completed": "[x]", "inProgress": "[>]"}[s.Status]
				if mark == "" {
					mark = "[ ]"
				}
				text += mark + " " + s.Step + "\n"
			}
			if plan == nil {
				plan = c.add(Item{Kind: Tool, Tool: "plan", State: "done"})
			}
			c.change(plan, func(it *Item) { it.Text = text })
		case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
			go func() {
				decision := "decline"
				if c.allowed(c.find(p.ItemID), Item{Kind: Tool, Tool: "command", Text: unwrap(p.Command)}, p.Reason) {
					decision = "accept"
				}
				c.send(map[string]any{"id": m.ID, "result": map[string]any{"decision": decision}})
			}()
		case "error":
			if p.Error != nil && !p.WillRetry {
				c.failed = p.Error.Message
			}
		case "turn/completed":
			c.done()
			if p.Turn.Status == "failed" {
				why := c.failed
				if p.Turn.Error != nil {
					why = p.Turn.Error.Message
				}
				return errors.New(why)
			}
			return nil
		default:
			if len(m.ID) > 0 {
				c.send(map[string]any{"id": m.ID, "error": map[string]any{"code": -32601, "message": "not supported"}})
			}
		}
	}
}

func (codex) item(i codexItem) (Item, bool) {
	it := Item{Kind: Tool}
	switch i.Type {
	case "agentMessage":
		it.Kind, it.Text = Text, i.Text
	case "commandExecution":
		it.Tool, it.Text, it.Output = "command", unwrap(i.Command), i.AggregatedOutput
	case "fileChange":
		it.Tool = "edit"
		var names []string
		for _, c := range i.Changes {
			names = append(names, c.Path)
			d := c.Diff
			if c.Kind.Type == "add" && !strings.HasPrefix(d, "@@") {
				d = diff("", d)
			}
			if len(i.Changes) > 1 {
				it.Output += "--- " + c.Path + "\n"
			}
			it.Output += strings.TrimSuffix(d, "\n") + "\n"
		}
		it.Text = strings.Join(names, ", ")
	case "webSearch":
		it.Tool, it.Text = "web", i.Query
	case "mcpToolCall", "dynamicToolCall":
		it.Tool, it.Text = strings.TrimPrefix(i.Server+" "+i.Tool, " "), summary(i.Arguments)
	case "collabAgentToolCall":
		it.Tool, it.Text = "agent", i.Prompt
	case "imageView":
		it.Tool, it.Text = "read", i.Path
	default:
		return it, false
	}
	return it, true
}

// words splits a line as a shell would.
func words(line string) []string {
	var out []string
	var b strings.Builder
	in, quote := false, rune(0)
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			if quote == '"' && !strings.ContainsRune("\"\\$`", r) {
				b.WriteRune('\\')
			}
			b.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped, in = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, in = r, true
		case r == ' ' || r == '\n' || r == '\t':
			if in {
				out = append(out, b.String())
				b.Reset()
			}
			in = false
		default:
			in = true
			b.WriteRune(r)
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
}

// unwrap takes a command out of the shell that Codex starts it with.
func unwrap(line string) string {
	if w := words(line); len(w) == 3 && strings.HasSuffix(w[0], "sh") && (w[1] == "-lc" || w[1] == "-c") {
		return w[2]
	}
	return line
}
