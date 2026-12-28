package fakehost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/GAMER-H2/stevedore95/internal/basics"
	"github.com/GAMER-H2/stevedore95/internal/network"
)

// Fresh is the part of the simulated server that the Setup Wizard sets up.
type Fresh struct {
	h *Host
	// Programs that are installed. All others exist.
	Missing map[string]bool
	// Offline is a server without a network: nothing is plugged in, but Wi-Fi is there.
	Offline bool
	// Password of the Wi-Fi network "Home".
	Password string
	Zone     string
	NTP      bool
	Name     string
	Free     uint64 // unused on the system disk
	Fixes    bool
	Masked   bool
	// Broken makes netplan refuse everything.
	Broken bool

	wifi    bool
	address string // fixed, of the cable
	air     string // fixed, of the Wi-Fi
}

// Fresh makes this a server that was just installed.
func (h *Host) Fresh() (*Fresh, *network.Service, *basics.Service, error) {
	f := &Fresh{h: h, Zone: "Etc/UTC", NTP: true, Name: "ubuntu", Free: 380 << 30, Password: "password",
		Missing: map[string]bool{"nmcli": true, "avahi-daemon": true, "sshd": true, "unattended-upgrade": true, "ping": true, "docker": true}}
	h.fresh = f
	for _, d := range []string{"etc/netplan", "etc/apt/apt.conf.d", "sys/class/net/eth0/device", "sys/class/net/wlan0/device", "sys/class/net/wlan0/phy80211", "sys/class/dmi/id", "usr/share/zoneinfo"} {
		if err := os.MkdirAll(filepath.Join(h.Root, d), 0o755); err != nil {
			return nil, nil, nil, err
		}
	}
	err := errors.Join(os.WriteFile(filepath.Join(h.Root, "sys/class/dmi/id/chassis_type"), []byte("10\n"), 0o644),
		os.WriteFile(filepath.Join(h.Root, "etc/hosts"), []byte("127.0.0.1 localhost\n127.0.1.1 ubuntu\n"), 0o644))
	has := func(name string) bool { h.mu.Lock(); defer h.mu.Unlock(); return !f.Missing[name] }
	return f, &network.Service{Run: h, Has: has, Sys: filepath.Join(h.Root, "sys/class/net"), Netplan: filepath.Join(h.Root, "etc/netplan"),
			Pending: filepath.Join(h.Root, "network-before.json"), Wait: time.Minute,
			Reach: func(context.Context) (bool, bool) {
				on := false
				f.Set(func(f *Fresh) { on = !f.Offline || f.wifi })
				return on, on
			}},
		&basics.Service{Run: h, Has: has, Packages: h.Packages(has), Root: h.Root, Docker: []byte("#!/bin/sh\n")}, err
}

// Set changes something while the server runs.
func (f *Fresh) Set(fn func(*Fresh)) {
	f.h.mu.Lock()
	defer f.h.mu.Unlock()
	fn(f)
}

// Ready makes it a server where everything is done.
func (f *Fresh) Ready() {
	f.Set(func(f *Fresh) {
		f.Missing = map[string]bool{"nmcli": true}
		f.Zone, f.Free, f.Fixes, f.Masked, f.address = "Europe/London", 0, true, true, "10.0.0.10/24"
		for _, u := range []string{"docker", "ssh", "avahi-daemon"} {
			f.h.active[u] = true
		}
	})
}

// exec answers the commands of the wizard. It returns false for all others.
func (f *Fresh) exec(w io.Writer, name string, args []string) (bool, error) {
	type obj = map[string]any
	last := ""
	if len(args) > 0 {
		last = args[len(args)-1]
	}
	switch name {
	case "ip":
		if slices.Contains(args, "link") {
			return true, nil
		}
		eth, wlan := []obj{}, []obj{}
		routes := []obj{}
		if !f.Offline {
			ip, _, fixed := strings.Cut(f.address, "/")
			if !fixed {
				ip = "10.0.0.23"
			}
			eth = append(eth, obj{"family": "inet", "local": ip, "prefixlen": 24, "scope": "global", "dynamic": !fixed})
			routes = append(routes, obj{"dst": "default", "gateway": "10.0.0.1", "dev": "eth0", "protocol": map[bool]string{true: "static", false: "dhcp"}[fixed], "prefsrc": ip, "metric": 100})
		}
		if f.wifi {
			ip, _, fixed := strings.Cut(f.air, "/")
			if !fixed {
				ip = "10.0.0.24"
			}
			wlan = append(wlan, obj{"family": "inet", "local": ip, "prefixlen": 24, "scope": "global", "dynamic": !fixed})
			routes = append(routes, obj{"dst": "default", "gateway": "10.0.0.1", "dev": "wlan0", "protocol": map[bool]string{true: "static", false: "dhcp"}[fixed], "prefsrc": ip, "metric": 600})
		}
		up := func(on bool) []string {
			if on {
				return []string{"BROADCAST", "UP", "LOWER_UP"}
			}
			return []string{"BROADCAST", "UP"}
		}
		if slices.Contains(args, "route") {
			return true, json.NewEncoder(w).Encode(routes)
		}
		return true, json.NewEncoder(w).Encode([]obj{{"ifname": "lo", "flags": []string{"LOOPBACK", "UP", "LOWER_UP"}, "addr_info": []obj{{"family": "inet", "local": "127.0.0.1", "prefixlen": 8, "scope": "host"}}},
			{"ifname": "eth0", "flags": up(!f.Offline), "addr_info": eth}, {"ifname": "wlan0", "flags": up(f.wifi), "addr_info": wlan}, {"ifname": "docker0", "flags": up(false), "addr_info": []obj{}}})
	case "networkctl":
		file := "n/a"
		if last == "eth0" || f.wifi {
			file = "/run/systemd/network/10-netplan-" + last + ".network"
		}
		fmt.Fprintf(w, "● 2: %s\n                   Link File: /usr/lib/systemd/network/99-default.link\n                Network File: %s\n", last, file)
		return true, nil
	case "resolvectl":
		fmt.Fprintf(w, "Link 2 (%s): 10.0.0.1 fe80::1\n", last)
		return true, nil
	case "iw":
		io.WriteString(w, "BSS 02:00:00:00:01:00(on wlan0)\n\tcapability: ESS Privacy (0x0411)\n\tsignal: -48.00 dBm\n\tSSID: Home\n\tRSN:\t * Version: 1\nBSS 02:00:00:00:02:00(on wlan0)\n\tcapability: ESS (0x0401)\n\tsignal: -80.00 dBm\n\tSSID: Caf\\xc3\\xa9 Guests\nBSS 02:00:00:00:03:00(on wlan0)\n\tsignal: -70.00 dBm\n\tSSID: Home\n\tRSN:\t * Version: 1\nBSS 02:00:00:00:04:00(on wlan0)\n\tsignal: -50.00 dBm\n\tSSID: \n")
		return true, nil
	case "netplan":
		if f.Broken {
			io.WriteString(w, "Error in network definition")
			return true, errors.New("exit status 1")
		}
		if last == "apply" {
			return true, f.plan()
		}
		return true, nil
	case "timedatectl":
		yes := map[bool]string{true: "yes", false: "no"}
		switch args[0] {
		case "set-timezone":
			f.Zone = last
		case "set-ntp":
			f.NTP = true
		default:
			fmt.Fprintf(w, "Timezone=%s\nCanNTP=yes\nNTP=%s\n", f.Zone, yes[f.NTP])
		}
		return true, nil
	case "uname":
		fmt.Fprintln(w, f.Name)
		return true, nil
	case "hostnamectl":
		f.Name = last
		return true, nil
	case "findmnt":
		io.WriteString(w, "/dev/mapper/ubuntu--vg-ubuntu--lv ext4\n")
		return true, nil
	case "lvs":
		fmt.Fprintf(w, `{"report":[{"lv":[{"lv_path":"/dev/ubuntu-vg/ubuntu-lv","vg_name":"ubuntu-vg","lv_size":"%d","vg_free":"%d","lv_count":"1","segtype":"linear"}]}]}`, 480<<30-f.Free, f.Free)
		return true, nil
	case "lvextend":
		f.Free = 0
		return true, nil
	case "apt-config":
		if raw, _ := os.ReadFile(filepath.Join(f.h.Root, "etc/apt/apt.conf.d/20auto-upgrades")); f.Fixes || len(raw) > 0 {
			io.WriteString(w, "APT::Periodic::Unattended-Upgrade \"1\";\n")
		}
		return true, nil
	case "sh":
		if last == "docker" {
			f.Missing["docker"], f.h.active["docker"] = false, true
			io.WriteString(w, "Installing Docker...\n")
			return true, nil
		}
	case "apt-get":
		for pkg, program := range map[string]string{"avahi-daemon": "avahi-daemon", "openssh-server": "sshd", "unattended-upgrades": "unattended-upgrade"} {
			if slices.Contains(args, "install") && slices.Contains(args, pkg) {
				f.Missing[program] = false
				return true, nil
			}
		}
	case "systemctl":
		switch {
		case args[0] == "mask":
			f.Masked = true
			return true, nil
		case args[0] == "is-enabled":
			fmt.Fprintln(w, map[bool]string{true: "masked", false: "static"}[f.Masked])
			return true, nil
		}
	}
	return false, nil
}

// plan does what the files for netplan say.
func (f *Fresh) plan() error {
	f.address, f.air, f.wifi = "", "", false
	files, _ := filepath.Glob(filepath.Join(f.h.Root, "etc/netplan/*.yaml"))
	for _, file := range files {
		var conf struct {
			Network struct {
				Ethernets map[string]struct{ Addresses []string }
				Wifis     map[string]struct {
					Addresses []string
					Points    map[string]struct{ Password string } `yaml:"access-points"`
				}
			}
		}
		raw, err := os.ReadFile(file)
		if err == nil {
			err = yaml.Unmarshal(raw, &conf)
		}
		if err != nil {
			return err
		}
		if e := conf.Network.Ethernets["eth0"]; len(e.Addresses) > 0 {
			f.address = e.Addresses[0]
		}
		if w := conf.Network.Wifis["wlan0"]; len(w.Addresses) > 0 {
			f.air = w.Addresses[0]
		}
		if p, ok := conf.Network.Wifis["wlan0"].Points["Home"]; ok && p.Password == f.Password {
			f.wifi = true
		}
	}
	return nil
}
