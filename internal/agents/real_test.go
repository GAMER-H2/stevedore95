package agents

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/account"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/creack/pty"
)

func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "sudo" {
		os.Exit(Sudo(os.Args[1:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "agent-relay" {
		os.Exit(Relay(os.Args[2:]))
	}
	os.Exit(m.Run())
}

func service(t *testing.T) *Service {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "s95a-") // sockets need a short path
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	os.Chmod(root, 0o755)
	exe, _ := os.Executable()
	s := &Service{Run: run.Exec{}, Has: run.Has, Exe: exe, Guide: "/opt/stevedore95/AGENTS.md", Dir: root + "/agents", Data: root + "/data", Sockets: root + "/run",
		Account: func() (*account.Account, error) {
			a, err := account.Find(os.Getenv("STEVEDORE95_TEST_ACCOUNT"))
			if err != nil {
				return nil, err
			}
			a.Home = root + "/home"
			if os.Mkdir(a.Home, 0o700) == nil {
				err = a.Own(a.Home)
			}
			return a, err
		},
		Stacks: func() string { return root + "/stacks" }, Model: func() string { return "" }, May: func(string, string, bool) error { return nil },
		Peer: func(*net.UnixConn) (int, error) {
			a, err := account.Find(os.Getenv("STEVEDORE95_TEST_ACCOUNT"))
			return a.UID, err
		}}
	if err := s.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

func follow(t *testing.T, s *Service, id string, states ...string) View {
	t.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		v, err := s.Watch(context.Background(), "u", id, -1)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range states {
			if v.State == x {
				for _, it := range v.Items {
					t.Logf("%s %s %s %q %q", it.Kind, it.Tool, it.State, it.Text, it.Output)
				}
				return v
			}
		}
	}
	t.Fatal("too slow")
	return View{}
}

// STEVEDORE95_REAL_AGENTS is a folder with "claude" and "codex", as they are installed. The answers come from a server at
// STEVEDORE95_FAKE_API that does what lines such as "run: ls" in the message say. It needs Docker.
func real(t *testing.T) *Service {
	from, api := os.Getenv("STEVEDORE95_REAL_AGENTS"), os.Getenv("STEVEDORE95_FAKE_API")
	if from == "" {
		t.Skip("only with the real agents")
	}
	s := service(t)
	os.MkdirAll(filepath.Join(s.Dir, "bin"), 0o755)
	if out, err := exec.Command("cp", "-al", from+"/claude", from+"/codex", s.Dir+"/bin").CombinedOutput(); err != nil {
		if out, err = exec.Command("cp", "-a", from+"/claude", from+"/codex", s.Dir+"/bin").CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	s.Model = func() string { return api }
	return s
}

func project(t *testing.T, s *Service) string {
	a, _ := s.Account()
	dir := a.Home + "/project"
	cmd := a.Command(t.Context(), "sh", "-ec", `mkdir -p project && cd project && echo one > a.txt && git init -q -b main && git config user.name T && git config user.email t@localhost && git add . && git commit -qm first`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	return dir
}

func TestRealSandbox(t *testing.T) {
	s := real(t)
	if err := s.Prepare(t.Context(), os.Stderr); err != nil {
		t.Fatal(err)
	}
	dir := project(t, s)
	s.env = []string{"ANTHROPIC_BASE_URL=http://" + modelHost, "ANTHROPIC_API_KEY=sk-fake"}
	for _, agent := range []string{"claude", "local"} {
		server := ""
		if agent == "local" { // it has a server of its own, and the one in the settings is off
			server = s.Model()
			s.Model = func() string { return "http://127.0.0.1:1" }
		}
		t.Run(agent, func(t *testing.T) {
			v, err := s.Create("u", New{Agent: agent, ModelServer: server, Model: map[string]string{"local": "fake-local:7b"}[agent], Access: Sandbox, Folder: dir, Text: strings.Join([]string{
				"write: b.txt made by " + agent,
				"run: pwd; id -u; ls -A /home /opt; cat a.txt",
				"run: curl -sS -m 5 http://192.168.1.1/ 2>&1; curl -sS -o /dev/null -w 'outside %{http_code}\\n' -m 20 https://example.com; curl -sS -m 5 https://127.0.0.1:1/ 2>&1; ls /var/run/docker.sock 2>&1; echo fin",
				"say: Finished."}, "\n")})
			if err != nil {
				t.Fatal(err)
			}
			got := follow(t, s, v.ID, Idle, Failed)
			all := ""
			for _, it := range got.Items {
				all += it.Text + "\n" + it.Output + "\n"
			}
			for _, want := range []string{"/work/project", "one", "only reaches the internet", "outside 200", "No such file", "Finished."} {
				if !strings.Contains(all, want) {
					t.Errorf("%q is missing", want)
				}
			}
			if got.State != Idle || got.Session == "" {
				t.Error(got.Thread)
			}
			// It remembers the conversation, and its work comes back.
			if err := s.Send("u", v.ID, "say: Again"); err != nil {
				t.Fatal(err)
			}
			if again := follow(t, s, v.ID, Idle, Failed); again.State != Idle || again.Session != got.Session {
				t.Error(again.Thread)
			}
			if err := s.Commit(t.Context(), "u", v.ID, "From "+agent); err != nil {
				t.Fatal(err)
			}
			if err := s.Merge(t.Context(), "u", v.ID); err != nil {
				t.Fatal(err)
			}
			if raw, _ := os.ReadFile(dir + "/b.txt"); string(raw) != "made by "+agent+"\n" {
				t.Errorf("%q", raw)
			}
			v, _ = s.Create("u", New{Agent: agent, ModelServer: server, Model: map[string]string{"local": "fake-local:7b"}[agent], Access: Sandbox, Text: "run: sleep 100"})
			for {
				if x, _ := s.Watch(t.Context(), "u", v.ID, -1); len(x.Items) > 1 {
					break
				}
			}
			began := time.Now()
			s.Stop("u", v.ID)
			if x := follow(t, s, v.ID, Stopped); x.State != Stopped || time.Since(began) > 15*time.Second {
				t.Error("stopping took", time.Since(began))
			}
		})
	}
	if out, _ := s.Run.Output(t.Context(), "docker", "ps", "-aq", "--filter", "label="+Label+"="+s.mark()); len(out) > 0 {
		t.Error("containers are left:", string(out))
	}
}

// As root it also shows that agents can use sudo, and nobody else.
func TestRealServer(t *testing.T) {
	s := real(t)
	s.env = []string{"ANTHROPIC_BASE_URL=" + s.Model(), "ANTHROPIC_API_KEY=sk-fake"}
	for _, agent := range []string{"claude", "local"} {
		for _, access := range []string{Full, Ask} {
			t.Run(agent+" "+access, func(t *testing.T) {
				v, err := s.Create("u", New{Agent: agent, Model: map[string]string{"local": "fake-local:7b"}[agent], Access: access, Server: true, Text: "run: touch made-" + agent + "; id -un\nrun: sudo -n sh -c 'id -u; exit 3'; echo code $?\nsay: Finished."})
				if err != nil {
					t.Fatal(err)
				}
				for n := 0; access == Ask && n < 2; {
					x := follow(t, s, v.ID, Waiting, Failed)
					for _, it := range x.Items {
						if it.State == "ask" && s.Answer("u", v.ID, Answer{Item: it.N, Allow: n == 0}) == nil {
							n++
						}
					}
					if x.State == Failed {
						t.Fatal("it failed")
					}
				}
				x := follow(t, s, v.ID, Idle, Failed)
				if x.State != Idle || x.Items[1].State != "done" || x.Items[len(x.Items)-1].Text != "Finished." {
					t.Fatal("not as it should be")
				}
				if access == Ask && x.Items[2].State != "refused" {
					t.Error("it wasn't refused")
				}
				if os.Geteuid() == 0 && access == Full && !strings.Contains(x.Items[2].Output, "0\ncode 3") {
					t.Error("no sudo:", x.Items[2].Output)
				}
			})
		}
	}
	if os.Geteuid() == 0 && runtime.GOOS == "linux" {
		s.root.mu.Lock()
		defer s.root.mu.Unlock()
		if len(s.root.keys) != 0 {
			t.Error("keys are left")
		}
	}
}

// The real downloads, and that signing in gets as far as the address to open.
// In a chat, agents ask in the sandbox too, and each answer begins anew.
func TestRealChat(t *testing.T) {
	s := real(t)
	if err := s.Prepare(t.Context(), os.Stderr); err != nil {
		t.Fatal(err)
	}
	for _, access := range []string{Sandbox, Ask} {
		s.env = []string{"ANTHROPIC_BASE_URL=" + map[string]string{Sandbox: "http://" + modelHost, Ask: s.Model()}[access], "ANTHROPIC_API_KEY=sk-fake"}
		for _, agent := range []string{"claude", "local"} {
			t.Run(agent+" "+access, func(t *testing.T) {
				in := New{Agent: agent, Model: map[string]string{"local": "fake-local:7b"}[agent], Access: access, Server: access == Ask, Text: "run: touch one; echo made one\nrun: touch two; echo made two\nsay: Finished."}
				asked := []string{}
				say := func() string {
					ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
					defer cancel()
					text, err := s.Chat(ctx, "u", "the channel #general", time.Hour, in, func(_ context.Context, it Item) Answer {
						asked = append(asked, it.Text)
						return Answer{Allow: len(asked) == 1}
					})
					if err != nil {
						t.Fatal(err)
					}
					return text
				}
				text := say()
				if len(asked) != 2 || !strings.Contains(asked[0], "touch one") || !strings.Contains(asked[1], "touch two") {
					t.Errorf("asked %q, said %q", asked, text)
				}
				in.Text = "say: Again"
				if text := say(); text != "Again" {
					t.Errorf("%q", text)
				}
				if l := s.threads("u", false); len(l) != 0 {
					t.Error("it is among the conversations", l)
				}
				var all []string
				for _, x := range s.threads("u", true) {
					if x.Agent != agent || x.Access != access {
						continue
					}
					v, _ := s.Watch(t.Context(), "u", x.ID, -1)
					for _, it := range v.Items {
						all = append(all, it.State+" "+it.Output)
					}
				}
				if got := strings.Join(all, "\n"); !strings.Contains(got, "made one") || strings.Contains(got, "made two") {
					t.Error(got)
				}
			})
		}
	}
}

func TestRealInstall(t *testing.T) {
	if os.Getenv("STEVEDORE95_REAL_AGENTS") == "" {
		t.Skip("only with the real agents")
	}
	s := service(t)
	for _, id := range []string{"claude", "codex"} {
		if err := s.Install(t.Context(), os.Stderr, id); err != nil {
			t.Fatal(err)
		}
		if v := s.tool(id); v.path == "" || v.version == "" {
			t.Error(id, v)
		}
	}
	if err := s.Prepare(t.Context(), os.Stderr); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"claude": "https://claude.", "codex": "https://auth.openai.com/"} {
		for _, sandbox := range []bool{false, true} {
			cmd, end, err := s.Terminal("u", "login", "", id, sandbox)
			if err != nil {
				t.Fatal(err)
			}
			f, err := pty.Start(cmd)
			if err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(20*time.Second, func() { f.Close() })
			got, b := "", make([]byte, 4096)
			for !strings.Contains(got, want) {
				n, err := f.Read(b)
				if got += string(b[:n]); err != nil {
					t.Errorf("%s, sandbox %v: %v %q", id, sandbox, err, got)
					break
				}
			}
			cmd.Process.Kill()
			cmd.Wait()
			end()
		}
	}
}
