package agents

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// An agent in a sandbox has no network. All it finds is a proxy that passes on what goes to the internet, and refuses
// this server and everything else in the house. The proxy is a socket in the container, which "agent-relay" there makes
// into the usual port.

const (
	relayPort = "127.0.0.1:3128"
	// modelHost is how a sandbox calls the server with the local models.
	modelHost = "model.internal"
)

var shared = netip.MustParsePrefix("100.64.0.0/10") // also Tailscale
var nat64 = netip.MustParsePrefix("64:ff9b::/16")

// outside reports whether an address is on the internet. own are the networks this server is in.
func outside(a netip.Addr, own []netip.Prefix) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || shared.Contains(a) || nat64.Contains(a) || a.Is4() && a.As4()[0] == 0 {
		return false
	}
	for _, p := range own {
		if p.Masked().Contains(a) {
			return false
		}
	}
	return true
}

func ownNetworks() []netip.Prefix {
	var out []netip.Prefix
	list, _ := net.InterfaceAddrs()
	for _, a := range list {
		if n, ok := a.(*net.IPNet); ok {
			if p, err := netip.ParsePrefix(n.String()); err == nil {
				if p.Addr().Is4In6() {
					p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
				}
				out = append(out, p)
			}
		}
	}
	return out
}

var errInside = errors.New("the sandbox only reaches the internet, not this server or its network")

// egress is the proxy. model is the address of the local models, or empty.
type egress struct {
	model string
	own   func() []netip.Prefix
}

// dial looks up the name itself and connects to the address it checked, so that the name can't change in between.
func (e *egress) dial(ctx context.Context, _, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	own := e.own()
	err = errInside
	for _, ip := range ips {
		if !outside(ip, own) {
			continue
		}
		var c net.Conn
		if c, err = (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(ip.Unmap().String(), port)); err == nil {
			return c, nil
		}
	}
	return nil, err
}

func (e *egress) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	refuse := func(err error) {
		status := http.StatusBadGateway
		if errors.Is(err, errInside) {
			status = http.StatusForbidden
		}
		http.Error(w, err.Error(), status)
	}
	if r.Method != http.MethodConnect {
		p := &httputil.ReverseProxy{FlushInterval: -1, Transport: &http.Transport{DialContext: e.dial, DisableKeepAlives: true},
			Rewrite:      func(p *httputil.ProxyRequest) {},
			ErrorHandler: func(_ http.ResponseWriter, _ *http.Request, err error) { refuse(err) }}
		if r.URL.Hostname() == modelHost && e.model != "" {
			to, err := url.Parse(e.model)
			if err != nil {
				refuse(err)
				return
			}
			p.Transport = &http.Transport{DisableKeepAlives: true}
			p.Rewrite = func(p *httputil.ProxyRequest) {
				p.Out.URL.Scheme, p.Out.URL.Host, p.Out.Host = to.Scheme, to.Host, to.Host
				p.Out.URL.Path = strings.TrimSuffix(to.Path, "/") + p.In.URL.Path
			}
		} else if !r.URL.IsAbs() || r.URL.Scheme != "http" {
			http.Error(w, "this is a proxy", http.StatusBadRequest)
			return
		}
		p.ServeHTTP(w, r)
		return
	}
	there, err := e.dial(r.Context(), "tcp", r.Host)
	if err != nil {
		refuse(err)
		return
	}
	defer there.Close()
	here, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer here.Close()
	io.WriteString(here, "HTTP/1.1 200 Connection established\r\n\r\n")
	join(here, buf, there)
}

// join passes data between two connections until both directions have ended.
func join(a net.Conn, fromA io.Reader, b net.Conn) {
	done := make(chan struct{}, 2)
	pass := func(to net.Conn, from io.Reader) {
		io.Copy(to, from)
		if c, ok := to.(interface{ CloseWrite() error }); ok {
			c.CloseWrite()
		}
		done <- struct{}{}
	}
	go pass(b, fromA)
	go pass(a, b)
	<-done
	<-done
}

// Relay is what runs in the container: "stevedore95 agent-relay SOCKET COMMAND...". It returns the exit code.
func Relay(args []string) int {
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "agent-relay:", err)
		return 1
	}
	if len(args) < 2 {
		return fail(errors.New("a socket and a command are needed"))
	}
	l, err := net.Listen("tcp", relayPort)
	if err != nil {
		return fail(err)
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				s, err := net.Dial("unix", args[0])
				if err != nil {
					return
				}
				defer s.Close()
				join(c, c, s)
			}()
		}
	}()
	cmd := exec.Command(args[1], args[2:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return fail(err)
	}
	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() {
		for s := range sig {
			if s != syscall.SIGINT { // which the terminal sends to both
				cmd.Process.Signal(s)
			}
		}
	}()
	cmd.Wait()
	return max(cmd.ProcessState.ExitCode(), 0)
}
