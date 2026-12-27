package network

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Wifi is a wireless network nearby.
type Wifi struct {
	Name   string `json:"name"`
	Signal int    `json:"signal"` // percent
	Secure bool   `json:"secure"`
}

func (s *Service) wifiReady(l Link) bool {
	return l.manager == nm || l.manager == netplan && s.Has("wpa_supplicant")
}

// Scan looks for wireless networks. Without the program iw it finds none, and the name has to be typed.
func (s *Service) Scan(ctx context.Context, name string) ([]Wifi, error) {
	l, err := s.find(ctx, name)
	if err != nil {
		return nil, err
	}
	if !l.Wifi {
		return nil, errors.New("this isn't a Wi-Fi card")
	}
	s.wake(ctx)
	out := []Wifi{}
	if l.manager == nm {
		raw, err := s.Run.Output(ctx, "nmcli", "-t", "-f", "SSID,SIGNAL,SECURITY", "device", "wifi", "list", "ifname", name, "--rescan", "yes")
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if f := split(line); len(f) == 3 {
				signal, _ := strconv.Atoi(f[1])
				out = append(out, Wifi{f[0], signal, f[2] != "" && f[2] != "--"})
			}
		}
	} else if s.Has("iw") {
		if _, err := s.Run.Output(ctx, "ip", "link", "set", name, "up"); err != nil {
			return nil, err
		}
		raw, err := s.Run.Output(ctx, "iw", "dev", name, "scan")
		if err != nil {
			return nil, err
		}
		out = parseScan(string(raw))
	}
	// One line for each name, with the strongest signal.
	slices.SortStableFunc(out, func(a, b Wifi) int { return cmp.Or(b.Signal-a.Signal, strings.Compare(a.Name, b.Name)) })
	seen := map[string]bool{"": true}
	return slices.DeleteFunc(out, func(w Wifi) bool { was := seen[w.Name]; seen[w.Name] = true; return was }), nil
}

var escaped = regexp.MustCompile(`\\x[0-9a-f]{2}`)

func parseScan(raw string) []Wifi {
	out := []Wifi{}
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(line, "BSS ") {
			out = append(out, Wifi{})
			continue
		}
		if len(out) == 0 {
			continue
		}
		w := &out[len(out)-1]
		k, v, _ := strings.Cut(strings.TrimPrefix(line, "\t"), ":")
		switch k {
		case "SSID":
			// Letters outside ASCII come as \xc3\xa9.
			w.Name = escaped.ReplaceAllStringFunc(strings.TrimPrefix(v, " "), func(x string) string {
				b, _ := strconv.ParseUint(x[2:], 16, 8)
				return string([]byte{byte(b)})
			})
			if strings.Trim(w.Name, "\x00") == "" {
				w.Name = "" // hidden
			}
		case "signal":
			dbm, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), " dBm"), 64)
			w.Signal = min(100, max(0, int(2*(dbm+100))))
		case "RSN", "WPA":
			w.Secure = true
		case "capability":
			w.Secure = w.Secure || strings.Contains(v, "Privacy")
		}
	}
	return out
}

func (s *Service) wake(ctx context.Context) {
	if s.Has("rfkill") {
		s.Run.Output(ctx, "rfkill", "unblock", "wifi") // it may not be blocked at all
	}
}

var errWifi = errors.New("couldn't connect; check the password, and that the network is in reach")

// Join connects to a wireless network. The password isn't written to the log.
func (s *Service) Join(ctx context.Context, w io.Writer, name, ssid, password string) error {
	if ssid == "" || len(ssid) > 32 {
		return errors.New("enter the name of the Wi-Fi network")
	}
	if password != "" && (len(password) < 8 || len(password) > 63) {
		return errors.New("a Wi-Fi password has 8 to 63 characters")
	}
	l, err := s.find(ctx, name)
	if err != nil {
		return err
	}
	if !l.Wifi || !s.wifiReady(l) {
		return errors.New("this Wi-Fi card can't be set up here")
	}
	fmt.Fprintf(w, "Connecting %s to %s\n", name, ssid)
	s.wake(ctx)
	if l.manager == nm {
		before := s.connections(ctx)
		args := []string{"--wait", "45", "device", "wifi", "connect", ssid, "ifname", name}
		if password != "" {
			args = append(args, "password", password)
		}
		if _, err := s.Run.Output(ctx, "nmcli", args...); err != nil {
			fmt.Fprintln(w, err)
			for _, id := range s.connections(ctx) {
				if !slices.Contains(before, id) { // it stays behind, with the wrong password
					s.Run.Output(ctx, "nmcli", "connection", "delete", id)
				}
			}
			return errWifi
		}
		return s.await(ctx, name, 20*time.Second)
	}
	point := map[string]any{}
	if password != "" {
		point["password"] = password
	}
	file := filepath.Join(s.Netplan, "90-stevedore95-"+name+".yaml")
	old, _ := os.ReadFile(file)
	err = s.plan(ctx, file, "wifis", cmp.Or(l.id, name), map[string]any{"dhcp4": true, "optional": true, "access-points": map[string]any{ssid: point}})
	if err == nil {
		if err = s.await(ctx, name, 45*time.Second); err == nil {
			return nil
		}
	}
	fmt.Fprintln(w, err)
	if old != nil {
		os.WriteFile(file, old, 0o600)
	} else {
		os.Remove(file)
	}
	s.Run.Output(ctx, "netplan", "apply")
	return errWifi
}

func (s *Service) connections(ctx context.Context) []string {
	raw, _ := s.Run.Output(ctx, "nmcli", "-g", "UUID", "connection")
	return strings.Fields(string(raw))
}
