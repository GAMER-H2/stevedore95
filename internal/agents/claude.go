package agents

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// claude talks to Claude Code, in the way its own SDK does: a line of JSON for each message.
type claude struct{}

func (claude) args(t Thread, instructions string) []string {
	a := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--permission-mode", "manual", "--permission-prompt-tool", "stdio", // everything it wants to do is answered here
		"--disallowedTools", "CronCreate,CronDelete,CronList,ScheduleWakeup,EnterWorktree,ExitWorktree", // it ends after each answer
		"--append-system-prompt", instructions}
	if t.Session != "" {
		a = append(a, "--resume", t.Session)
	}
	if t.Model != "" {
		a = append(a, "--model", t.Model)
	}
	if t.Effort != "" {
		a = append(a, "--effort", t.Effort)
	}
	return a
}

func (claude) login() []string          { return []string{"auth", "login"} }
func (claude) resume(t Thread) []string { return []string{"--resume", t.Session} }

type claudeBlock struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input"`
	ToolUse string          `json:"tool_use_id"`
	Content json.RawMessage `json:"content"`
	IsError bool            `json:"is_error"`
}

type claudeMessage struct {
	Type    string  `json:"type"`
	Subtype string  `json:"subtype"`
	Session string  `json:"session_id"`
	Parent  *string `json:"parent_tool_use_id"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	Event struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	RequestID string `json:"request_id"`
	Request   struct {
		Subtype     string          `json:"subtype"`
		Tool        string          `json:"tool_name"`
		Input       json.RawMessage `json:"input"`
		ToolUse     string          `json:"tool_use_id"`
		Description string          `json:"description"`
	} `json:"request"`
	Response struct {
		Response struct {
			Models []struct {
				Value string `json:"value"`
				Name  string `json:"displayName"`
			} `json:"models"`
		} `json:"response"`
	} `json:"response"`
	Result  string   `json:"result"`
	IsError bool     `json:"is_error"`
	Errors  []string `json:"errors"`
}

func (claude) talk(c *talk) error {
	c.send(map[string]any{"type": "control_request", "request_id": "init", "request": map[string]any{"subtype": "initialize"}})
	c.send(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": c.text}})
	var text *Item // that is being written
	for {
		var m claudeMessage
		if err := c.read(&m); err != nil {
			return err
		}
		if m.Session != "" {
			c.session(m.Session)
		}
		if m.Parent != nil && m.Type != "control_request" {
			continue // helpers of the agent report to it, not to the user
		}
		switch m.Type {
		case "control_response":
			var list []Model
			for _, x := range m.Response.Response.Models {
				if x.Value != "default" {
					list = append(list, Model{x.Value, x.Name})
				}
			}
			c.models(list)
		case "stream_event":
			if m.Event.Delta.Type == "text_delta" {
				if text == nil {
					text = c.add(Item{Kind: Text, State: "running"})
				}
				c.change(text, func(it *Item) { it.Text += m.Event.Delta.Text })
			}
		case "assistant":
			for _, b := range blocks(m.Message.Content) {
				switch b.Type {
				case "text":
					if text == nil {
						text = c.add(Item{Kind: Text, State: "running"})
					}
					c.change(text, func(it *Item) { it.Text, it.State = b.Text, "" })
					text = nil
				case "tool_use":
					it := claudeTool(b.Name, b.Input)
					it.id, it.State = b.ID, "running"
					c.add(it)
				}
			}
		case "user":
			for _, b := range blocks(m.Message.Content) {
				if it := c.find(b.ToolUse); b.Type == "tool_result" && it != nil {
					c.change(it, func(it *Item) {
						if it.State != "refused" {
							it.State = "done"
							if b.IsError {
								it.State = "failed"
							}
						}
						if it.Tool != "edit" && it.Tool != "read" && it.Tool != "plan" || b.IsError && it.Output == "" {
							it.Output = plain(b.Content)
						}
					})
				}
			}
		case "control_request":
			if m.Request.Subtype != "can_use_tool" {
				c.send(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "error", "request_id": m.RequestID, "error": "not supported"}})
				continue
			}
			go func() { // more than one can wait
				answer := map[string]any{"behavior": "allow", "updatedInput": m.Request.Input}
				if m.Request.Tool == "AskUserQuestion" {
					if a := c.choose(c.find(m.Request.ToolUse), choices(m.Request.Input)); a != nil {
						in := map[string]any{}
						json.Unmarshal(m.Request.Input, &in)
						in["answers"] = a
						answer["updatedInput"] = in
					} else {
						answer = map[string]any{"behavior": "deny", "message": "The user didn't answer."}
					}
				} else if !c.allowed(c.find(m.Request.ToolUse), claudeTool(m.Request.Tool, m.Request.Input), m.Request.Description) {
					answer = map[string]any{"behavior": "deny", "message": "The user doesn't want this. Ask what to do instead."}
				}
				c.send(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": m.RequestID, "response": answer}})
			}()
		case "result":
			c.done()
			if m.IsError {
				why := strings.TrimSpace(m.Result)
				if why == "" {
					why = strings.Join(m.Errors, "\n")
				}
				return fmt.Errorf("%s", why)
			}
			return nil
		}
	}
}

func blocks(raw json.RawMessage) []claudeBlock {
	var list []claudeBlock
	json.Unmarshal(raw, &list) // a message that is only text has nothing to show here
	return list
}

// plain is the text of a tool's answer.
func plain(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []string
	for _, b := range blocks(raw) {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func choices(raw json.RawMessage) []Choice {
	var in struct {
		Questions []struct {
			Question    string
			MultiSelect bool
			Options     []struct{ Label, Description string }
		}
	}
	json.Unmarshal(raw, &in)
	out := []Choice{}
	for _, q := range in.Questions {
		c := Choice{Text: q.Question, Many: q.MultiSelect, Options: []string{}}
		for _, o := range q.Options {
			c.Options = append(c.Options, o.Label)
		}
		out = append(out, c)
	}
	return out
}

func claudeTool(name string, raw json.RawMessage) Item {
	var in struct {
		Command, Description, FilePath, NotebookPath, Pattern, Path, URL, Query, Content, Prompt, Plan string
		OldString, NewString                                                                           string
		Edits                                                                                          []struct{ OldString, NewString string }
		Todos                                                                                          []struct{ Content, Status string }
	}
	json.Unmarshal(camel(raw), &in)
	it := Item{Kind: Tool}
	switch name {
	case "Bash":
		it.Tool, it.Text = "command", in.Command
	case "Write":
		it.Tool, it.Text, it.Output = "edit", in.FilePath, diff("", in.Content)
	case "Edit":
		it.Tool, it.Text, it.Output = "edit", in.FilePath, diff(in.OldString, in.NewString)
	case "MultiEdit":
		it.Tool, it.Text = "edit", in.FilePath
		for _, e := range in.Edits {
			it.Output += diff(e.OldString, e.NewString)
		}
	case "NotebookEdit":
		it.Tool, it.Text = "edit", in.NotebookPath
	case "Read":
		it.Tool, it.Text = "read", in.FilePath
	case "Grep", "Glob":
		it.Tool, it.Text = "search", strings.TrimSpace(in.Pattern+" "+in.Path)
	case "WebFetch", "WebSearch":
		it.Tool, it.Text = "web", in.URL+in.Query
	case "Task", "Agent":
		it.Tool, it.Text = "agent", in.Description
	case "AskUserQuestion":
		it.Tool = "question"
	case "ExitPlanMode":
		it.Tool, it.Text = "plan", in.Plan
	case "TodoWrite":
		it.Tool = "plan"
		for _, t := range in.Todos {
			mark := map[string]string{"completed": "[x]", "in_progress": "[>]"}[t.Status]
			if mark == "" {
				mark = "[ ]"
			}
			it.Text += mark + " " + t.Content + "\n"
		}
	default:
		it.Tool, it.Text = name, summary(raw)
	}
	return it
}

// camel turns names such as file_path into those of the fields above, which ignore upper and lower case.
func camel(raw json.RawMessage) []byte {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	var fix func(any) any
	fix = func(v any) any {
		switch v := v.(type) {
		case map[string]any:
			out := map[string]any{}
			for k, x := range v {
				out[strings.ReplaceAll(k, "_", "")] = fix(x)
			}
			return out
		case []any:
			for i := range v {
				v[i] = fix(v[i])
			}
		}
		return v
	}
	out, _ := json.Marshal(fix(v))
	return out
}

// summary is one line about the input of a tool that isn't known here.
func summary(raw json.RawMessage) string {
	in := map[string]any{}
	json.Unmarshal(raw, &in)
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(in)) {
		if s, ok := in[k].(string); ok && s != "" {
			parts = append(parts, k+": "+s)
		}
	}
	s := strings.Join(strings.Fields(strings.Join(parts, ", ")), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "..."
	}
	return s
}

func diff(old, now string) string {
	var b strings.Builder
	for _, x := range []struct{ mark, text string }{{"-", old}, {"+", now}} {
		if x.text == "" {
			continue
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(x.text, "\n"), "\n") {
			b.WriteString(x.mark + line + "\n")
		}
	}
	return b.String()
}
