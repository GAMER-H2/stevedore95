package network

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// Fixed is an address that stays the same.
type Fixed struct {
	Link    string   `json:"link"`
	Address string   `json:"address"`
	Prefix  int      `json:"prefix"`
	Gateway string   `json:"gateway"`
	DNS     []string `json:"dns"`
}

// Change is a new address on trial.
type Change struct {
	Address string    `json:"address"`
	Until   time.Time `json:"until"`   // then the old one comes back
	Applied bool      `json:"applied"` // it is in use now
	Token   string    `json:"token"`   // confirms it from the new address, where nobody is logged in yet
}

type change struct {
	Change
	undo  undo
	timer *time.Timer
}

// undo is what brings the old settings back. It is kept in a file.
type undo struct {
	File   string            `json:"file,omitempty"`   // netplan: the file to take away
	ID     string            `json:"id,omitempty"`     // NetworkManager: the connection
	Values map[string]string `json:"values,omitempty"` // and its old settings
}

// The settings of NetworkManager that a fixed address touches. The method comes first,
// because "auto" and an empty address belong together.
var fields = []string{"ipv4.method", "ipv4.addresses", "ipv4.gateway", "ipv4.dns", "ipv4.ignore-auto-dns"}

func (f Fixed) check() error {
	ip, err := netip.ParseAddr(strings.TrimSpace(f.Address))
	if err != nil || !ip.Is4() {
		return errors.New("the address has to look like 192.0.2.10")
	}
	if f.Prefix < 8 || f.Prefix > 30 {
		return errors.New("the size of the network has to be between 8 and 30")
	}
	home := netip.PrefixFrom(ip, f.Prefix).Masked()
	last := home.Addr().As4()
	for i := f.Prefix; i < 32; i++ {
		last[i/8] |= 1 << (7 - i%8)
	}
	if ip == home.Addr() || ip == netip.AddrFrom4(last) {
		return errors.New("this address stands for the whole network; choose another one")
	}
	gate, err := netip.ParseAddr(f.Gateway)
	if err != nil || !home.Contains(gate) {
		return errors.New("the router has to be in the same network as the server")
	}
	if gate == ip {
		return errors.New("this is the address of the router")
	}
	if len(f.DNS) == 0 {
		return errors.New("enter at least one DNS server, for example the address of the router")
	}
	for _, d := range f.DNS {
		if a, err := netip.ParseAddr(d); err != nil || a.Zone() != "" {
			return fmt.Errorf("this isn't the address of a DNS server: %s", d)
		}
	}
	return nil
}

// Fix gives a card a fixed address, on trial. It returns before the change is made, so
// that the answer still arrives; Keep has to follow, or the old address comes back.
func (s *Service) Fix(ctx context.Context, f Fixed) (*Change, error) {
	if err := f.check(); err != nil {
		return nil, err
	}
	l, err := s.find(ctx, f.Link)
	if err != nil {
		return nil, err
	}
	if !l.Change {
		return nil, errors.New("the address of this network card can't be changed here")
	}
	if f.Address != l.Address && s.Has("ping") {
		if _, err := s.Run.Output(ctx, "ping", "-c", "2", "-W", "1", "-I", l.Name, f.Address); err == nil {
			return nil, errors.New("another device already uses this address")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.change != nil {
		return nil, errors.New("another change is still waiting to be confirmed")
	}
	c := &change{Change: Change{Address: f.Address, Token: rand.Text()}}
	var apply func(context.Context) error
	if l.manager == nm {
		c.undo = undo{ID: l.id, Values: map[string]string{}}
		for _, k := range fields {
			raw, err := s.Run.Output(ctx, "nmcli", "-g", k, "connection", "show", l.id)
			if err != nil {
				return nil, err
			}
			c.undo.Values[k] = strings.TrimSpace(string(raw))
		}
		v4 := []string{}
		for _, d := range f.DNS {
			if netip.MustParseAddr(d).Is4() {
				v4 = append(v4, d)
			}
		}
		values := map[string]string{"ipv4.method": "manual", "ipv4.addresses": fmt.Sprintf("%s/%d", f.Address, f.Prefix), "ipv4.gateway": f.Gateway, "ipv4.dns": strings.Join(v4, ","), "ipv4.ignore-auto-dns": "yes"}
		apply = func(ctx context.Context) error { return s.modify(ctx, l.id, values) }
	} else {
		kind := "ethernets"
		if l.Wifi {
			kind = "wifis"
		}
		c.undo = undo{File: filepath.Join(s.Netplan, "99-stevedore95-"+l.Name+".yaml")}
		if _, err := os.Stat(c.undo.File); err == nil {
			return nil, fmt.Errorf("there are settings from before in %s; remove that file first", c.undo.File)
		}
		apply = func(ctx context.Context) error {
			return s.plan(ctx, c.undo.File, kind, l.id, map[string]any{
				"dhcp4": false, "addresses": []string{fmt.Sprintf("%s/%d", f.Address, f.Prefix)},
				"routes":      []any{map[string]any{"to": "default", "via": f.Gateway}},
				"nameservers": map[string]any{"addresses": f.DNS}})
		}
	}
	raw, _ := json.Marshal(c.undo)
	if err := store.WriteFile(s.Pending, raw, 0o600); err != nil {
		return nil, err
	}
	c.Until = time.Now().Add(s.Wait)
	s.change, s.undone = c, ""
	c.timer = time.AfterFunc(s.Wait, func() { s.takeBack(c, "time") })
	time.AfterFunc(500*time.Millisecond, func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := apply(ctx); err != nil {
			log.Printf("the fixed address couldn't be set: %v", err)
			s.takeBack(c, err.Error())
			return
		}
		s.mu.Lock()
		c.Applied = true
		s.mu.Unlock()
	})
	out := c.Change
	return &out, nil
}

// Keep confirms the new address. Without a token, the caller is known to be an admin.
func (s *Service) Keep(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.change
	if c == nil || token != "" && token != c.Token {
		return errors.New("there is no change to confirm; the old address may be back already")
	}
	if !c.Applied {
		return errors.New("the new address isn't in use yet")
	}
	if err := os.Remove(s.Pending); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	c.timer.Stop()
	s.change = nil
	return nil
}

func (s *Service) takeBack(c *change, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.change != c {
		return // confirmed in time
	}
	c.timer.Stop()
	s.change, s.undone = nil, why
	s.restore(c.undo)
}

func (s *Service) restore(u undo) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var err error
	if u.File != "" {
		if err = os.Remove(u.File); err == nil || errors.Is(err, os.ErrNotExist) {
			_, err = s.Run.Output(ctx, "netplan", "apply")
		}
	} else {
		err = s.modify(ctx, u.ID, u.Values)
	}
	if err != nil {
		log.Printf("the old network settings couldn't be brought back: %v", err)
		return // the file stays, so the next start tries again
	}
	os.Remove(s.Pending)
}

// Recover takes back a change that wasn't confirmed before Stevedore95 or the server stopped.
func (s *Service) Recover() {
	raw, err := os.ReadFile(s.Pending)
	if err != nil {
		return
	}
	var u undo
	if err := json.Unmarshal(raw, &u); err != nil {
		log.Printf("%s: %v", s.Pending, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.undone = "time"
	s.restore(u)
}

func (s *Service) modify(ctx context.Context, id string, values map[string]string) error {
	args := []string{"connection", "modify", id}
	for _, k := range fields {
		args = append(args, k, values[k])
	}
	if _, err := s.Run.Output(ctx, "nmcli", args...); err != nil {
		return err
	}
	_, err := s.Run.Output(ctx, "nmcli", "--wait", "40", "connection", "up", id)
	return err
}

// plan adds settings of a card in a file of our own, which netplan merges with the others.
// The file goes away again if netplan doesn't accept it.
func (s *Service) plan(ctx context.Context, file, kind, id string, settings map[string]any) error {
	raw, err := yaml.Marshal(map[string]any{"network": map[string]any{"version": 2, kind: map[string]any{id: settings}}})
	if err != nil {
		return err
	}
	if err := store.WriteFile(file, append([]byte("# Made by Stevedore95.\n"), raw...), 0o600); err != nil {
		return err
	}
	if _, err := s.Run.Output(ctx, "netplan", "generate"); err != nil {
		return errors.Join(err, os.Remove(file))
	}
	_, err = s.Run.Output(ctx, "netplan", "apply")
	return err
}

// Connect asks the router for an address, on a card nobody set up yet.
func (s *Service) Connect(ctx context.Context, name string) error {
	l, err := s.find(ctx, name)
	if err != nil {
		return err
	}
	switch {
	case l.Wifi:
		return errors.New("choose a Wi-Fi network first")
	case l.manager == nm:
		_, err = s.Run.Output(ctx, "nmcli", "--wait", "30", "device", "connect", name)
	case l.manager == netplan && l.id == "":
		err = s.plan(ctx, filepath.Join(s.Netplan, "90-stevedore95-"+name+".yaml"), "ethernets", name, map[string]any{"dhcp4": true, "optional": true})
	case l.manager == netplan:
		_, err = s.Run.Output(ctx, "netplan", "apply")
	default:
		return errors.New("this network card is set up in a way that can't be changed here")
	}
	if err != nil {
		return err
	}
	return s.await(ctx, name, 20*time.Second)
}

// await waits until a card has an address.
func (s *Service) await(ctx context.Context, name string, limit time.Duration) error {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(time.Second) {
		links, err := s.links(ctx)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(links, func(l Link) bool { return l.Name == name && l.Address != "" }) {
			return nil
		}
	}
	return errors.New("no address came from the router; check the cable, and that the router is on")
}
