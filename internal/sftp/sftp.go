// Package sftp opens the folders of the server to the file managers of Linux, for Instant Mount. Unlike file sharing
// over SMB, it can tell them what is a shortcut. It isn't SSH: nobody gets a shell through it.
package sftp

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io/fs"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Port is ours, as 22 belongs to the SSH server of the system.
const Port = "2295"

// How something is used.
type How int

const (
	Read How = iota
	Write
	Remove
)

type Service struct {
	Files *files.Browser
	Addr  string // where it listens
	Key   string // the file that proves to computers that this is the same server as before
	// Login gives the ID of a user, or an error.
	Login func(ip, name, password string) (string, error)
	// Allow says whether a user may do something with a path.
	Allow func(user, path string, how How) error
	// Roots are the folders a user was given; all is set for admins.
	Roots func(user string) (list []string, all bool)
	// Mac is where a file is on a Mac, for new shortcuts.
	Mac func(user, path string) string

	mu    sync.Mutex
	l     net.Listener
	conns map[net.Conn]string // the user, once logged in
}

// Start listens, unless it does already.
func (s *Service) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.l != nil {
		return nil
	}
	key, err := s.key()
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	conf := &ssh.ServerConfig{MaxAuthTries: 4, ServerVersion: "SSH-2.0-Stevedore95", PasswordCallback: func(c ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		ip, _, _ := net.SplitHostPort(c.RemoteAddr().String())
		id, err := s.Login(ip, c.User(), string(password))
		return &ssh.Permissions{Extensions: map[string]string{"user": id}}, err
	}}
	conf.AddHostKey(key)
	s.l, s.conns = l, map[net.Conn]string{}
	go s.serve(l, conf)
	return nil
}

// Stop ends all connections too.
func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.l == nil {
		return
	}
	s.l.Close()
	for c := range s.conns {
		c.Close()
	}
	s.l = nil
}

// Port is where it listens now.
func (s *Service) Port() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.l == nil {
		return ""
	}
	_, port, _ := net.SplitHostPort(s.l.Addr().String())
	return port
}

func (s *Service) key() (ssh.Signer, error) {
	raw, err := os.ReadFile(s.Key)
	if errors.Is(err, fs.ErrNotExist) {
		_, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		block, err := ssh.MarshalPrivateKey(private, "Stevedore95")
		if err != nil {
			return nil, err
		}
		raw = pem.EncodeToMemory(block)
		if err := store.WriteFile(s.Key, raw, 0o600); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return ssh.ParsePrivateKey(raw)
}

func (s *Service) serve(l net.Listener, conf *ssh.ServerConfig) {
	strangers := make(chan struct{}, 50) // connections that haven't logged in
	for {
		c, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		} else if err != nil {
			time.Sleep(time.Second)
			continue
		}
		select {
		case strangers <- struct{}{}:
			go s.connection(l, c, conf, sync.OnceFunc(func() { <-strangers }))
		default:
			c.Close()
		}
	}
}

func (s *Service) connection(l net.Listener, c net.Conn, conf *ssh.ServerConfig, known func()) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("sftp: %v", r)
		}
	}()
	defer known()
	defer c.Close()
	if !s.note(l, c, "") {
		return
	}
	defer func() { s.mu.Lock(); delete(s.conns, c); s.mu.Unlock() }()
	c.SetDeadline(time.Now().Add(3 * time.Minute)) // the file manager asks for the password while it is connected
	conn, channels, requests, err := ssh.NewServerConn(c, conf)
	if err != nil {
		return
	}
	c.SetDeadline(time.Time{})
	known()
	user := conn.Permissions.Extensions["user"]
	s.note(l, c, user)
	go ssh.DiscardRequests(requests)
	for n := range channels {
		if n.ChannelType() != "session" {
			n.Reject(ssh.UnknownChannelType, "")
			continue
		}
		if ch, in, err := n.Accept(); err == nil {
			go s.session(ch, in, user)
		}
	}
}

// note keeps a connection for Stop. It is false if that has happened.
func (s *Service) note(l net.Listener, c net.Conn, user string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.l != l {
		return false
	}
	s.conns[c] = user
	return true
}

func (s *Service) session(ch ssh.Channel, in <-chan *ssh.Request, user string) {
	defer ch.Close()
	started := false
	for r := range in {
		ok := r.Type == "subsystem" && len(r.Payload) > 4 && string(r.Payload[4:]) == "sftp" && !started
		r.Reply(ok, nil)
		if ok {
			started = true
			go func() {
				defer ch.Close()
				h := &session{s, user}
				sftp.NewRequestServer(ch, sftp.Handlers{FileGet: h, FilePut: h, FileCmd: h, FileList: h}).Serve()
				ch.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
			}()
		}
	}
}
