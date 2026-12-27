// Package tailscale installs Tailscale and manages this server's connection.
// It talks to the running tailscaled the same way the tailscale command does,
// so a setup made by hand is shown as it is, and settings it doesn't know stay.
package tailscale

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/run"
)

// Installer is Tailscale's own script. It picks the packages for this system.
const Installer = "https://tailscale.com/install.sh"

const mainServer = "https://controlplane.tailscale.com"

type Service struct {
	Run run.Runner
	Has func(program string) bool
	// Sockets are where tailscaled may listen. The first one that is there is used.
	Sockets []string
	// Installer is the address of the script that installs it.
	Installer string
	// Sysctl is the folder for kernel settings, usually /etc/sysctl.d.
	Sysctl string
	// Home finds the network this server is in; tests replace it.
	Home func() (network netip.Prefix, device string)
}

// Sockets are the usual places, also of the snap.
var Sockets = []string{"/run/tailscale/tailscaled.sock", "/var/run/tailscale/tailscaled.sock", "/var/snap/tailscale/common/socket/tailscaled.sock"}

type State string

const (
	Missing    State = "missing"    // not installed
	Stopped    State = "stopped"    // the service doesn't run
	SignIn     State = "signin"     // needs somebody to sign in
	Approve    State = "approve"    // an admin of the network has to let it in
	Off        State = "off"        // signed in, but disconnected
	Connecting State = "connecting" // for a moment
	On         State = "on"
)

type Status struct {
	State State `json:"state"`
	// URL is where to sign in. It takes a moment to appear after Up.
	URL     string     `json:"url,omitempty"`
	Version string     `json:"version,omitempty"`
	Name    string     `json:"name,omitempty"` // in the network, such as "server.tail1234.ts.net"
	IPs     []string   `json:"ips"`
	Network string     `json:"network,omitempty"`
	Account string     `json:"account,omitempty"`
	Expires *time.Time `json:"expires,omitempty"` // of the sign-in; not set if it doesn't end
	Devices int        `json:"devices"`           // others in the network
	Health  []string   `json:"health"`
	// Server is set if another server than Tailscale's manages the network, such as Headscale.
	Server string `json:"server,omitempty"`

	// HomeNet is the network this server is in, such as "10.0.0.0/24".
	HomeNet string `json:"homeNet,omitempty"`
	Home    Offer  `json:"home"` // other devices may reach HomeNet through this server
	Exit    Offer  `json:"exit"` // other devices may reach the internet through this server
}

// Offer is something other devices can use, once an admin of the network has allowed it.
type Offer struct {
	On      bool `json:"on"`
	Allowed bool `json:"allowed"`
}

// status is the part we need of what tailscaled answers.
type status struct {
	Version        string
	BackendState   string
	AuthURL        string
	TailscaleIPs   []netip.Addr
	Health         []string
	Self           *peer
	CurrentTailnet *struct{ Name string }
	Peer           map[string]struct{ ShareeNode bool }
	User           map[string]struct{ LoginName string }
}

type peer struct {
	DNSName        string
	UserID         json.Number
	KeyExpiry      *time.Time
	ExitNodeOption bool
	AllowedIPs     []netip.Prefix
	PrimaryRoutes  []netip.Prefix
}

type prefs struct {
	ControlURL      string
	WantRunning     bool
	AdvertiseRoutes []netip.Prefix
}

var exitRoutes = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")}

var errNotRunning = errors.New("Tailscale isn't running")

func (s *Service) socket() string {
	for _, p := range s.Sockets {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// call asks tailscaled for something.
func (s *Service) call(ctx context.Context, method, path string, in, out any) error {
	sock := s.socket()
	if sock == "" {
		return errNotRunning
	}
	c := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, "unix", sock)
		if err != nil {
			return nil, errNotRunning
		}
		return c, nil
	}}}
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	// This name is the only one it accepts.
	r, err := http.NewRequestWithContext(ctx, method, "http://local-tailscaled.sock/localapi/v0/"+path, body)
	if err != nil {
		return err
	}
	res, err := c.Do(r)
	if errors.Is(err, errNotRunning) {
		return errNotRunning
	} else if err != nil {
		return fmt.Errorf("Tailscale doesn't answer: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		var e struct{ Error string }
		if json.Unmarshal(raw, &e) != nil || e.Error == "" {
			e.Error = strings.TrimSpace(string(raw))
		}
		return fmt.Errorf("Tailscale refused: %s", e.Error)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (s *Service) home() (netip.Prefix, string) {
	if s.Home != nil {
		return s.Home()
	}
	return homeNet()
}

// homeNet is the private network that the way to the internet goes through.
func homeNet() (netip.Prefix, string) {
	c, err := net.Dial("udp4", "1.1.1.1:53") // sends nothing
	if err != nil {
		return netip.Prefix{}, ""
	}
	defer c.Close()
	me := c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
	devices, err := net.Interfaces()
	if err != nil || !me.IsPrivate() {
		return netip.Prefix{}, ""
	}
	for _, d := range devices {
		addrs, _ := d.Addrs()
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr() == me {
				return p.Masked(), d.Name
			}
		}
	}
	return netip.Prefix{}, ""
}

func (s *Service) Status(ctx context.Context) (Status, error) {
	out := Status{State: Missing, IPs: []string{}, Health: []string{}}
	var st status
	if err := s.call(ctx, "GET", "status", nil, &st); errors.Is(err, errNotRunning) {
		if s.Has("tailscale") {
			out.State = Stopped
		}
		return out, nil
	} else if err != nil {
		return out, err
	}
	var p prefs
	if err := s.call(ctx, "GET", "prefs", nil, &p); err != nil {
		return out, err
	}
	out.Version, _, _ = strings.Cut(st.Version, "-")
	switch st.BackendState {
	case "NeedsLogin":
		out.State, out.URL = SignIn, st.AuthURL
	case "NeedsMachineAuth":
		out.State = Approve
	case "Running":
		out.State, out.Health = On, append(out.Health, st.Health...)
	case "Stopped":
		out.State = Off
	case "NoState":
		// It just started, or nobody ever signed in.
		if out.State = Connecting; !p.WantRunning {
			out.State = SignIn
		}
	default:
		out.State = Connecting
	}
	if p.ControlURL != "" && p.ControlURL != mainServer && p.ControlURL != "https://login.tailscale.com" {
		out.Server = p.ControlURL
	}
	for _, ip := range st.TailscaleIPs {
		out.IPs = append(out.IPs, ip.String())
	}
	if st.CurrentTailnet != nil {
		out.Network = st.CurrentTailnet.Name
	}
	for _, d := range st.Peer {
		if !d.ShareeNode {
			out.Devices++
		}
	}
	net, _ := s.home()
	if net.IsValid() {
		out.HomeNet = net.String()
		out.Home.On = slices.Contains(p.AdvertiseRoutes, net)
	}
	out.Exit.On = slices.Contains(p.AdvertiseRoutes, exitRoutes[0])
	if me := st.Self; me != nil && out.State != SignIn {
		out.Name = strings.TrimSuffix(me.DNSName, ".")
		out.Account = st.User[me.UserID.String()].LoginName
		if me.KeyExpiry != nil && !me.KeyExpiry.IsZero() {
			out.Expires = me.KeyExpiry
		}
		out.Exit.Allowed = out.Exit.On && (me.ExitNodeOption || slices.Contains(me.AllowedIPs, exitRoutes[0]))
		out.Home.Allowed = out.Home.On && (slices.Contains(me.AllowedIPs, net) || slices.Contains(me.PrimaryRoutes, net))
	}
	return out, nil
}

// edit changes some settings. Each needs a second field that says so.
func (s *Service) edit(ctx context.Context, change map[string]any) error {
	in := map[string]any{}
	for k, v := range change {
		in[k], in[k+"Set"] = v, true
	}
	return s.call(ctx, "PATCH", "prefs", in, nil)
}

// Up connects. If somebody has to sign in, Status has the address soon after.
func (s *Service) Up(ctx context.Context) error {
	st, err := s.Status(ctx)
	if err != nil {
		return err
	}
	if st.State == Missing || st.State == Stopped {
		return errNotRunning
	}
	if err := s.edit(ctx, map[string]any{"WantRunning": true}); err != nil {
		return err
	}
	if st.State == SignIn && st.URL == "" {
		if st.Server != "" {
			// It goes on talking to the server it started with, unless it starts again.
			var all map[string]any
			if err := s.call(ctx, "GET", "prefs", nil, &all); err != nil {
				return err
			}
			if err := s.call(ctx, "POST", "start", map[string]any{"UpdatePrefs": all}, nil); err != nil {
				return err
			}
		}
		return s.call(ctx, "POST", "login-interactive", nil, nil)
	}
	return nil
}

// Down disconnects. The server stays signed in.
func (s *Service) Down(ctx context.Context) error {
	return s.edit(ctx, map[string]any{"WantRunning": false})
}

// SignOut also takes the server out of the network.
func (s *Service) SignOut(ctx context.Context) error {
	var p prefs
	if err := s.call(ctx, "GET", "prefs", nil, &p); err != nil {
		return err
	}
	if err := s.call(ctx, "POST", "logout", nil, nil); err != nil {
		return err
	}
	if p.ControlURL != "" && p.ControlURL != mainServer {
		// Signing in again should go to the same server as before.
		return s.edit(ctx, map[string]any{"ControlURL": p.ControlURL})
	}
	return nil
}

// Offer changes what other devices can use this server for. Other routes, made by hand, stay.
func (s *Service) Offer(ctx context.Context, home, exit bool) error {
	var p prefs
	if err := s.call(ctx, "GET", "prefs", nil, &p); err != nil {
		return err
	}
	net, device := s.home()
	if home && !net.IsValid() {
		return errors.New("this server isn't in a home network")
	}
	routes := slices.DeleteFunc(slices.Clone(p.AdvertiseRoutes), func(r netip.Prefix) bool { return r == net || slices.Contains(exitRoutes, r) })
	if home {
		routes = append(routes, net)
	}
	if exit {
		routes = append(routes, exitRoutes...)
	}
	if home || exit {
		if err := s.forward(ctx, exit, device); err != nil {
			return err
		}
	}
	return s.edit(ctx, map[string]any{"AdvertiseRoutes": routes})
}

// forward lets the kernel pass on what isn't meant for this server.
func (s *Service) forward(ctx context.Context, v6 bool, device string) error {
	path := filepath.Join(s.Sysctl, "99-stevedore95-tailscale.conf")
	if old, _ := os.ReadFile(path); !v6 && strings.Contains(string(old), "ipv6") {
		return nil // an exit node needed more before; nothing is taken back
	}
	text := "# Made by Stevedore95: lets Tailscale pass on traffic for other devices.\nnet.ipv4.ip_forward = 1\n"
	if v6 {
		if raw, err := os.ReadFile("/proc/sys/net/ipv6/conf/" + device + "/accept_ra"); device != "" && err == nil && strings.TrimSpace(string(raw)) == "1" {
			// With forwarding on, 1 would mean to forget the router, and with it IPv6.
			text += "net/ipv6/conf/" + device + "/accept_ra = 2\n"
		}
		text += "net.ipv6.conf.all.forwarding = 1\n"
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return err
	}
	_, err := s.Run.Output(ctx, "sysctl", "-p", path)
	return err
}

// Install runs Tailscale's own installer.
func (s *Service) Install(ctx context.Context, w io.Writer) error {
	r, err := http.NewRequestWithContext(ctx, "GET", s.Installer, nil)
	if err != nil {
		return err
	}
	res, err := (&http.Client{Timeout: time.Minute}).Do(r)
	if err != nil {
		return fmt.Errorf("Tailscale's installer couldn't be downloaded: %w", err)
	}
	defer res.Body.Close()
	script, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != 200 || !bytes.HasPrefix(script, []byte("#!/bin/sh")) {
		return fmt.Errorf("Tailscale's installer couldn't be downloaded: %s", res.Status)
	}
	f, err := os.CreateTemp("", "tailscale-*.sh")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(script)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := s.Run.Stream(ctx, w, "", "sh", f.Name()); err != nil {
		return err
	}
	return s.StartDaemon(ctx, w)
}

// StartDaemon starts the service, now and with the server.
func (s *Service) StartDaemon(ctx context.Context, w io.Writer) error {
	if err := s.Run.Stream(ctx, w, "", "systemctl", "enable", "--now", "tailscaled"); err != nil {
		return err
	}
	for range 50 { // until it can be asked
		if st, err := s.Status(ctx); err == nil && st.State != Stopped && st.State != Missing {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return errors.New("Tailscale didn't start")
}

// Over reports whether an address belongs to a Tailscale network.
func Over(remote string) bool {
	a, err := netip.ParseAddrPort(remote)
	if err != nil {
		return false
	}
	ip := a.Addr().Unmap()
	return netip.MustParsePrefix("100.64.0.0/10").Contains(ip) || netip.MustParsePrefix("fd7a:115c:a1e0::/48").Contains(ip)
}
