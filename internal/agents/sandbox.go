package agents

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/csv"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v4/mem"

	"github.com/GAMER-H2/stevedore95/internal/account"
)

//go:embed Dockerfile
var dockerfile string

// Label marks the containers of agents, so that they don't appear among the apps.
const Label = "stevedore95.agent"

// image is made again when the Dockerfile changes.
var image = func() string {
	h := fnv.New32a()
	io.WriteString(h, dockerfile)
	return fmt.Sprintf("stevedore95-sandbox:%08x", h.Sum32())
}()

const sandboxHome = "/home/agent"

// Ready reports whether the image for sandboxes exists.
func (s *Service) Ready(ctx context.Context) bool {
	if s.Pretend != nil {
		return true
	}
	if s.ready.Load() {
		return true
	}
	_, err := s.Run.Output(ctx, "docker", "image", "inspect", "--format", "{{.Id}}", image)
	s.ready.Store(err == nil)
	return err == nil
}

// Prepare makes the image, and takes away those of earlier versions.
func (s *Service) Prepare(ctx context.Context, w io.Writer) error {
	if err := s.Run.Stream(ctx, w, dockerfile, "docker", "build", "--pull", "--tag", image, "-"); err != nil {
		return err
	}
	out, _ := s.Run.Output(ctx, "docker", "image", "ls", "--format", "{{.Repository}}:{{.Tag}}", "stevedore95-sandbox")
	for name := range strings.FieldsSeq(string(out)) {
		if name != image {
			s.Run.Output(ctx, "docker", "image", "rm", name)
		}
	}
	s.ready.Store(true)
	return nil
}

// inside reports whether path is dir or in it.
func inside(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
}

// mayMount refuses folders that would let an agent out of its sandbox: those with settings that something on the
// server follows.
func (s *Service) mayMount(folder string) error {
	acc, err := s.Account()
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return err
	}
	if real != filepath.Clean(folder) {
		return errors.New("choose the folder itself rather than a link to it")
	}
	if st, err := os.Stat(real); err != nil || !st.IsDir() {
		return errors.New("this isn't a folder")
	}
	no := errors.New("this folder has settings of the server, so it can't be in a sandbox; choose another folder, or full access")
	for part := range strings.SplitSeq(real, "/") {
		if strings.HasPrefix(part, ".") {
			return no
		}
	}
	home := acc.Home
	if h, err := filepath.EvalSymlinks(home); err == nil {
		home = h
	}
	for _, keep := range append([]string{home, s.Dir, s.Data, s.Stacks(), "/var/lib/docker", "/root"}, s.Keep...) {
		if inside(keep, real) || keep != home && inside(real, keep) {
			return no
		}
	}
	for _, keep := range []string{"/etc", "/usr", "/bin", "/sbin", "/lib", "/lib64", "/boot", "/dev", "/proc", "/sys", "/run", "/nix", "/var/lib", "/var/run", "/var/spool"} {
		if inside(real, keep) || inside(keep, real) {
			return no
		}
	}
	return nil
}

// ownFolder makes a folder that belongs to the account, unless it is there.
func ownFolder(acc *account.Account, dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o700); errors.Is(err, os.ErrExist) {
		return nil
	} else if err != nil {
		return err
	}
	return acc.Own(dir)
}

// mount writes a --mount option. Commas in names need quotes.
func mount(from, to string, readOnly bool) string {
	fields := []string{"type=bind", "source=" + from, "target=" + to}
	if readOnly {
		fields = append(fields, "readonly")
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.Write(fields)
	w.Flush()
	return "--mount=" + strings.TrimSpace(b.String())
}

// mark is different for each copy of Stevedore95 on a server.
func (s *Service) mark() string {
	h := fnv.New32a()
	io.WriteString(h, s.Dir)
	return strconv.FormatUint(uint64(h.Sum32()), 16)
}

// place is where a sandbox has the folder of its thread.
func place(work string) string { return "/work/" + filepath.Base(work) }

// box prepares a command in the sandbox of a thread. Its Work is empty for logging in.
func (s *Service) box(ctx context.Context, t Thread, tty, internet bool, env []string, argv ...string) (*exec.Cmd, func(), error) {
	if !s.Has("docker") {
		return nil, nil, errors.New("the sandbox needs Docker, which isn't installed")
	}
	if !s.Ready(ctx) {
		return nil, nil, errors.New("the sandbox isn't set up yet")
	}
	acc, err := s.Account()
	if err != nil {
		return nil, nil, err
	}
	home := s.home(t.User)
	if err := ownFolder(acc, home); err != nil {
		return nil, nil, err
	}
	name := "stevedore95-agent-" + strings.ToLower(rand.Text()[:10])
	args := []string{"run", "--rm", "--interactive", "--init", "--name", name, "--label", Label + "=" + s.mark(), "--network", "none",
		"--user", fmt.Sprintf("%d:%d", acc.UID, acc.GID), "--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--security-opt", "label=disable",
		"--pids-limit", "2048", "--hostname", "sandbox", mount(home, sandboxHome, false),
		"--env", "HOME=" + sandboxHome, "--env", "USER=agent", "--env", "LANG=C.UTF-8", "--env", "IS_SANDBOX=1", "--env", "DISABLE_AUTOUPDATER=1"}
	if m, err := mem.VirtualMemory(); err == nil {
		half := strconv.FormatUint(max(m.Total/2, 1<<30), 10)
		args = append(args, "--memory", half, "--memory-swap", half)
	}
	if tty {
		args = append(args, "--tty", "--env", "TERM=xterm-256color")
	}
	for _, e := range env {
		args = append(args, "--env", e)
	}
	dir := sandboxHome
	if t.Work != "" {
		dir = place(t.Work)
		args = append(args, mount(t.Work, dir, false))
	}
	args = append(args, "--workdir", dir)
	for id := range tools {
		if t := s.tool(id); t.path != "" {
			args = append(args, mount(t.root, "/opt/"+id, true))
		}
	}
	shut := func() {}
	if internet {
		sockets := filepath.Join(s.Sockets, name)
		if err := os.MkdirAll(sockets, 0o755); err != nil {
			return nil, nil, err
		}
		l, err := net.Listen("unix", filepath.Join(sockets, "proxy.sock"))
		if err != nil {
			return nil, nil, err
		}
		os.Chmod(filepath.Join(sockets, "proxy.sock"), 0o666)
		srv := &http.Server{Handler: &egress{model: s.modelOf(t), own: ownNetworks}, ReadHeaderTimeout: 30 * time.Second}
		go srv.Serve(l)
		shut = func() { srv.Close(); os.RemoveAll(sockets) }
		args = append(args, mount(sockets, "/run/stevedore95", true), mount(s.Exe, "/usr/local/bin/stevedore95", true))
		for _, v := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
			args = append(args, "--env", v+"=http://"+relayPort)
		}
		args = append(args, "--env", "NO_PROXY=localhost,127.0.0.1", "--env", "no_proxy=localhost,127.0.0.1", "--env", "NODE_USE_ENV_PROXY=1")
		argv = append([]string{"/usr/local/bin/stevedore95", "agent-relay", "/run/stevedore95/proxy.sock"}, argv...)
	}
	cmd := exec.CommandContext(ctx, "docker", append(append(args, image), argv...)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: !tty}
	end := func() { exec.Command("docker", "rm", "--force", name).Run() }
	cmd.Cancel = func() error { end(); return nil }
	cmd.WaitDelay = 10 * time.Second
	return cmd, func() { end(); shut() }, nil
}

// sweep removes the containers of a copy of the service that was killed.
func (s *Service) sweep(ctx context.Context) {
	out, err := s.Run.Output(ctx, "docker", "ps", "--all", "--quiet", "--filter", "label="+Label+"="+s.mark())
	if ids := strings.Fields(string(out)); err == nil && len(ids) > 0 {
		s.Run.Output(ctx, "docker", append([]string{"rm", "--force"}, ids...)...)
	}
}
