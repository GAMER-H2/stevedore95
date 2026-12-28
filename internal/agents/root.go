package agents

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
)

// Agents with access to the server run as the terminal account, like the Terminal. They find a "sudo" in front of the
// real one that needs no password: it is this program, and asks the service to run the command. Only processes that got
// the key of a thread can use it, and only while that thread is at work.

const (
	keyEnv    = "STEVEDORE95_AGENT_KEY"
	socketEnv = "STEVEDORE95_AGENT_SOCKET"
)

type rootRequest struct {
	Key  string
	Dir  string
	Args []string
	Term string
}

type rootDoor struct {
	mu   sync.Mutex
	keys map[string]string // the user each key was made for
	l    net.Listener
}

// open makes a key for as long as an agent works. dir gets the socket and the sudo.
func (d *rootDoor) open(s *Service, user string) (env []string, shut func(), err error) {
	bin := filepath.Join(s.Sockets, "bin")
	socket := filepath.Join(s.Sockets, "root.sock")
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.l == nil {
		if err := os.MkdirAll(bin, 0o755); err != nil {
			return nil, nil, err
		}
		os.Remove(filepath.Join(bin, "sudo"))
		if err := os.Symlink(s.Exe, filepath.Join(bin, "sudo")); err != nil {
			return nil, nil, err
		}
		os.Remove(socket)
		l, err := net.Listen("unix", socket)
		if err != nil {
			return nil, nil, err
		}
		if err := os.Chmod(socket, 0o666); err != nil {
			return nil, nil, err
		}
		d.l, d.keys = l, map[string]string{}
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				go d.serve(s, c.(*net.UnixConn))
			}
		}()
	}
	key := rand.Text()
	d.keys[key] = user
	if s.Name != nil {
		d.keys[key] = s.Name(user)
	}
	return []string{keyEnv + "=" + key, socketEnv + "=" + socket, "PATH_FIRST=" + bin}, func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		delete(d.keys, key)
	}, nil
}

func (d *rootDoor) serve(s *Service, c *net.UnixConn) {
	defer c.Close()
	say := func(code int, text string) { json.NewEncoder(c).Encode(rootAnswer{code, text}) }
	acc, err := s.Account()
	if err != nil {
		return
	}
	if uid, err := s.Peer(c); err != nil || uid != acc.UID && uid != 0 {
		say(1, "this isn't for you")
		return
	}
	raw, oob := make([]byte, 256<<10), make([]byte, syscall.CmsgSpace(3*4))
	n, on, _, _, err := c.ReadMsgUnix(raw, oob)
	if err != nil {
		return
	}
	var files []*os.File
	defer func() {
		for _, f := range files {
			f.Close()
		}
	}()
	if msgs, err := syscall.ParseSocketControlMessage(oob[:on]); err == nil {
		for _, m := range msgs {
			fds, _ := syscall.ParseUnixRights(&m)
			for _, fd := range fds {
				syscall.CloseOnExec(fd)
				files = append(files, os.NewFile(uintptr(fd), "stdio"))
			}
		}
	}
	var in rootRequest
	if json.Unmarshal(raw[:n], &in) != nil || len(files) != 3 || len(in.Args) == 0 {
		say(1, "bad request, or the command is too long")
		return
	}
	d.mu.Lock()
	user, ok := d.keys[in.Key]
	d.mu.Unlock()
	if !ok {
		say(1, "the agent isn't at work any more")
		return
	}
	log.Printf("an agent of %s runs as root: %s", user, strings.Join(in.Args, " "))
	cmd := rootCommand(in.Args)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = in.Dir, files[0], files[1], files[2]
	cmd.Env = []string{"HOME=/root", "USER=root", "LOGNAME=root", "SHELL=/bin/sh", "LANG=C.UTF-8", "TERM=" + in.Term, "SUDO_USER=" + acc.Name,
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/run/wrappers/bin:/run/current-system/sw/bin"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		say(127, "sudo: "+err.Error())
		return
	}
	go func() { // the other side going away is Ctrl+C, or the end of the agent
		io.Copy(io.Discard, c)
		syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}()
	cmd.Wait()
	code := cmd.ProcessState.ExitCode()
	if code < 0 {
		code = 1
	}
	say(code, "")
}

// rootCommand leaves the options to the real sudo, which asks root for nothing. Without one, the usual options are
// skipped.
func rootCommand(args []string) *exec.Cmd {
	for _, p := range []string{"/usr/bin/sudo", "/run/wrappers/bin/sudo", "/bin/sudo"} {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return exec.Command(p, args...)
		}
	}
	for len(args) > 1 && (slices.Contains([]string{"-n", "-E", "-H", "-S", "--"}, args[0])) {
		args = args[1:]
	}
	return exec.Command(args[0], args[1:]...)
}

type rootAnswer struct {
	Code int
	Text string
}

// Sudo is this program under the name "sudo".
func Sudo(args []string) int {
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "sudo:", err)
		return 1
	}
	key, socket := os.Getenv(keyEnv), os.Getenv(socketEnv)
	if key == "" || socket == "" {
		return fail(errors.New("this one is only for agents"))
	}
	if len(args) == 0 {
		return fail(errors.New("a command is needed"))
	}
	c, err := net.Dial("unix", socket)
	if err != nil {
		return fail(err)
	}
	defer c.Close()
	dir, _ := os.Getwd()
	raw, _ := json.Marshal(rootRequest{key, dir, args, os.Getenv("TERM")})
	if _, _, err := c.(*net.UnixConn).WriteMsgUnix(raw, syscall.UnixRights(0, 1, 2), nil); err != nil {
		return fail(err)
	}
	signal.Ignore(syscall.SIGPIPE)
	var a rootAnswer
	if err := json.NewDecoder(c).Decode(&a); err != nil {
		return fail(err)
	}
	if a.Text != "" {
		fmt.Fprintln(os.Stderr, a.Text)
	}
	return a.Code
}
