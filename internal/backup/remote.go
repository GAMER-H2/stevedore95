package backup

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

type remote struct {
	s   *Service
	at  store.Remote
	dir string
}

func checkRemote(r store.Remote) error {
	if !hostRe.MatchString(r.Host) {
		return errors.New("enter the computer's address")
	}
	if !userRe.MatchString(r.User) {
		return errors.New("enter a user name on the other computer")
	}
	if r.Port < 1 || r.Port > 65535 {
		return errors.New("the port must be from 1 to 65535")
	}
	return nil
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (s *Service) options(r store.Remote) []string {
	return []string{"-p", strconv.Itoa(r.Port), "-i", filepath.Join(s.SSH, "id_ed25519"), "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes",
		"-o", "UserKnownHostsFile=" + filepath.Join(s.SSH, "known_hosts"), "-o", "StrictHostKeyChecking=yes", "-o", "ConnectTimeout=15",
		"-o", "ServerAliveInterval=30", "-o", "ServerAliveCountMax=4"}
}

func (s *Service) sshArgs(r store.Remote) []string {
	return []string{"-e", "ssh " + strings.Join(s.options(r), " ")}
}

func (r remote) sh(ctx context.Context, command string) (string, error) {
	raw, err := r.s.Run.Output(ctx, "ssh", append(r.s.options(r.at), r.at.User+"@"+r.at.Host, command)...)
	return string(raw), err
}

func (r remote) path(name string) string { return quote(filepath.Join(r.dir, name)) }

func (r remote) target(parts ...string) string {
	host := r.at.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return r.at.User + "@" + host + ":" + filepath.Join(append([]string{r.dir}, parts...)...) + "/"
}

func (r remote) list(ctx context.Context) ([]string, error) {
	out, err := r.sh(ctx, "ls -1A "+quote(r.dir))
	return strings.Fields(out), err
}

func (r remote) mark(ctx context.Context, id string) error {
	_, err := r.sh(ctx, "mkdir -p "+quote(r.dir)+" && echo "+quote(id)+" > "+r.path(marker)+" && sync")
	return err
}

func (r remote) marked(ctx context.Context) (string, error) {
	out, err := r.sh(ctx, "cat "+r.path(marker)+" 2>/dev/null || true")
	return strings.TrimSpace(out), err
}

func (r remote) rename(ctx context.Context, from, to string) error {
	_, err := r.sh(ctx, "sync && mv "+r.path(from)+" "+r.path(to)+" && sync")
	return err
}

func (r remote) settle(ctx context.Context) error {
	_, err := r.sh(ctx, "sync")
	return err
}

func (r remote) remove(ctx context.Context, name string) error {
	_, err := r.sh(ctx, "rm -rf -- "+r.path(name))
	return err
}

// key returns this server's public key, making a pair the first time.
func (s *Service) key() (string, error) {
	path := filepath.Join(s.SSH, "id_ed25519")
	if raw, err := os.ReadFile(path + ".pub"); err == nil {
		return strings.TrimSpace(string(raw)), nil
	}
	if err := os.MkdirAll(s.SSH, 0o700); err != nil {
		return "", err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, "stevedore95")
	if err != nil {
		return "", err
	}
	if err := store.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		return "", err
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))) + " stevedore95"
	return line, store.WriteFile(path+".pub", []byte(line+"\n"), 0o644)
}

// Connect logs in to another computer once with a password and leaves this
// server's key there, so that later backups don't need the password.
func (s *Service) Connect(ctx context.Context, r store.Remote, password string) error {
	if err := checkRemote(r); err != nil {
		return err
	}
	pub, err := s.key()
	if err != nil {
		return err
	}
	var host ssh.PublicKey
	answer := func(_, _ string, questions []string, _ []bool) ([]string, error) {
		out := make([]string, len(questions))
		for i := range out {
			out[i] = password
		}
		return out, nil
	}
	conf := &ssh.ClientConfig{User: r.User, Timeout: 15 * time.Second,
		Auth: []ssh.AuthMethod{ssh.Password(password), ssh.KeyboardInteractive(answer)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			host = key
			return nil
		}}
	addr := net.JoinHostPort(r.Host, strconv.Itoa(r.Port))
	conn, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("can't reach %s: %w", r.Host, err)
	}
	conn.SetDeadline(time.Now().Add(40 * time.Second))
	sc, chans, reqs, err := ssh.NewClientConn(conn, addr, conf)
	if err != nil {
		conn.Close()
		if strings.Contains(err.Error(), "unable to authenticate") {
			return errors.New("the other computer refused that user name or password")
		}
		return err
	}
	client := ssh.NewClient(sc, chans, reqs)
	defer client.Close()
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	k := quote(pub)
	out, err := sess.CombinedOutput("umask 077; mkdir -p ~/.ssh && touch ~/.ssh/authorized_keys && { grep -qxF " + k + " ~/.ssh/authorized_keys || echo " + k +
		" >> ~/.ssh/authorized_keys; } && { command -v rsync >/dev/null || echo NO-RSYNC; }")
	if err != nil {
		return fmt.Errorf("couldn't set up the login on %s: %s", r.Host, strings.TrimSpace(string(out)))
	}
	if strings.Contains(string(out), "NO-RSYNC") {
		return fmt.Errorf("%s doesn't have rsync; install it there first", r.Host)
	}
	// Remember who answered, so that another computer can't take its place later.
	path := filepath.Join(s.SSH, "known_hosts")
	old, _ := os.ReadFile(path)
	name := knownhosts.Normalize(addr)
	var lines []string
	for _, l := range strings.Split(string(old), "\n") {
		if l != "" && !strings.HasPrefix(l, name+" ") {
			lines = append(lines, l)
		}
	}
	lines = append(lines, knownhosts.Line([]string{name}, host))
	return store.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}
