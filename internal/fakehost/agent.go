package fakehost

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/account"
	"github.com/GAMER-H2/stevedore95/internal/agents"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

const pretendEnv = "STEVEDORE95_PRETEND_AGENT"

// Agents makes the service for AI agents. The program that calls it plays the agent too, so it has to begin with
// IfAgent.
func (h *Host) Agents(st *store.Store, may func(user, folder string, beyond bool) error) *agents.Service {
	exe, _ := os.Executable()
	return &agents.Service{Run: h, Has: func(string) bool { return true }, May: may, Exe: exe, Peer: nil,
		Account: func() (*account.Account, error) {
			u, err := user.Current()
			if err != nil {
				return nil, err
			}
			home := filepath.Join(h.Root, "home/user")
			return &account.Account{Name: u.Username, Home: home, UID: os.Getuid(), GID: os.Getgid()}, os.MkdirAll(home, 0o755)
		},
		Stacks: func() string { return st.Get().Settings.StacksDir }, Model: func() string { return st.Get().Settings.ModelServer },
		Dir: filepath.Join(h.Root, "opt/agents"), Data: filepath.Join(h.Root, "agents"), Sockets: filepath.Join(h.Root, "run"),
		Pretend: func(ctx context.Context, t agents.Thread) *exec.Cmd {
			cmd := exec.CommandContext(ctx, exe)
			cmd.Env = append(os.Environ(), pretendEnv+"="+strconv.Itoa(int(h.Delay/time.Millisecond)))
			return cmd
		}}
}

// IfAgent plays an agent instead of the program, if that was started as one. It speaks like Claude Code, does what lines
// such as "run: ls" in the message say, and otherwise shows a bit of everything.
func IfAgent() {
	delay, err := strconv.Atoi(os.Getenv(pretendEnv))
	if err != nil {
		return
	}
	defer os.Exit(1) // never go on as the program itself, which would start more of them
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 1<<20)
	say := func(v map[string]any) {
		v["session_id"] = "pretend"
		raw, _ := json.Marshal(v)
		fmt.Println(string(raw))
	}
	next := func() map[string]any {
		if !in.Scan() {
			os.Exit(1)
		}
		m := map[string]any{}
		json.Unmarshal(in.Bytes(), &m)
		return m
	}
	n := 0
	message := func(kind string, block map[string]any) {
		say(map[string]any{"type": kind, "message": map[string]any{"content": []any{block}}})
	}
	text := func(s string) {
		for word := range strings.SplitAfterSeq(s, " ") {
			say(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": word}}})
			time.Sleep(time.Duration(delay) * time.Millisecond / 20)
		}
		message("assistant", map[string]any{"type": "text", "text": s})
	}
	use := func(tool string, input map[string]any, do func(answer map[string]any) (string, error)) {
		n++
		id := "tool" + strconv.Itoa(n)
		message("assistant", map[string]any{"type": "tool_use", "id": id, "name": tool, "input": input})
		say(map[string]any{"type": "control_request", "request_id": id, "request": map[string]any{"subtype": "can_use_tool", "tool_name": tool, "input": input, "tool_use_id": id}})
		m := next()
		response, _ := m["response"].(map[string]any)
		answer, _ := response["response"].(map[string]any)
		out, err := "The user refused.", error(os.ErrPermission)
		if answer["behavior"] == "allow" {
			time.Sleep(time.Duration(delay) * time.Millisecond)
			out, err = do(answer)
		}
		message("user", map[string]any{"type": "tool_result", "tool_use_id": id, "content": out, "is_error": err != nil})
	}
	run := func(line string) {
		use("Bash", map[string]any{"command": line}, func(map[string]any) (string, error) {
			out, err := exec.Command("sh", "-c", line).CombinedOutput()
			return string(out), err
		})
	}
	write := func(name, content string) {
		use("Write", map[string]any{"file_path": name, "content": content}, func(map[string]any) (string, error) {
			return "Written.", os.WriteFile(name, []byte(content), 0o644)
		})
	}
	for {
		m := next()
		if m["type"] != "user" {
			say(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "response": map[string]any{"models": []any{map[string]any{"value": "opus", "displayName": "Opus"}, map[string]any{"value": "sonnet", "displayName": "Sonnet"}}}}})
			continue
		}
		said, _ := m["message"].(map[string]any)["content"].(string)
		known := false
		for line := range strings.Lines(said) {
			what, rest, ok := strings.Cut(strings.TrimRight(line, "\r\n"), ": ")
			if !ok {
				continue
			}
			switch what {
			case "say":
				text(rest)
			case "repeat": // everything it was told
				text(said)
			case "run":
				run(rest)
			case "write":
				name, content, _ := strings.Cut(rest, " ")
				write(name, content+"\n")
			case "wait":
				ms, _ := strconv.Atoi(rest)
				time.Sleep(time.Duration(ms) * time.Millisecond)
			case "ask":
				use("AskUserQuestion", map[string]any{"questions": []any{map[string]any{"question": rest, "options": []any{map[string]any{"label": "Blue"}, map[string]any{"label": "Green"}}}}}, func(a map[string]any) (string, error) {
					raw, _ := json.Marshal(a["updatedInput"].(map[string]any)["answers"])
					text("You said " + string(raw))
					return "", nil
				})
			case "fail":
				say(map[string]any{"type": "result", "is_error": true, "result": rest})
				os.Exit(1)
			default:
				continue
			}
			known = true
		}
		if !known {
			text("This is a **simulated agent**. I'll look around first.")
			run("ls")
			write("notes.md", "# Notes\n\n"+said+"\n")
			text("Finished. This is what I did:\n\n1. Looked at the files with `ls`\n2. Wrote your message to `notes.md`\n\n```sh\ncat notes.md\n```\n\n| File | Change |\n| --- | --- |\n| notes.md | new |\n")
		}
		say(map[string]any{"type": "result", "is_error": false, "result": ""})
	}
}
