// Package packages installs and lists programs with whatever package manager the
// server's Linux has. It is the only place that knows about their differences: the
// rest of the code asks for a tool, such as Samba, and gets the right packages.
//
// To support another Linux, add its kind here, its packages in tools.go, and how
// its updates are listed and installed in updates.go.
package packages

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/run"
)

// The kinds of package manager.
const (
	Apt    = "apt"    // Debian, Ubuntu
	Dnf    = "dnf"    // Fedora, AlmaLinux, Rocky Linux, RHEL
	Zypper = "zypper" // openSUSE, SUSE
	Pacman = "pacman" // Arch Linux
	Nix    = "nix"    // NixOS, which installs from its configuration
)

var kinds = []struct{ kind, program, ids string }{
	{Apt, "apt-get", "debian ubuntu"},
	{Dnf, "dnf", "fedora rhel centos"},
	{Zypper, "zypper", "suse opensuse sles"},
	{Pacman, "pacman", "arch"},
	{Nix, "nixos-rebuild", "nixos"},
}

type Service struct {
	Run run.Runner
	Has func(program string) bool
	// Root is "/", except in tests.
	Root string
	// Account is the terminal account. Helpers for the packages of Arch users refuse to run as root.
	Account func() string

	once sync.Once
	sys  system

	mu        sync.Mutex // one installation at a time
	refreshed time.Time  // when apt last got new lists
}

// system is what doesn't change while the server runs.
type system struct {
	kind    string
	release map[string]string // /etc/os-release
}

func (s *Service) path(p string) string { return filepath.Join(s.Root, p) }

func (s *Service) system() system {
	s.once.Do(func() {
		s.sys.release = map[string]string{}
		raw, _ := os.ReadFile(s.path("etc/os-release"))
		for l := range strings.Lines(string(raw)) {
			if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
				s.sys.release[k] = strings.Trim(v, `"'`)
			}
		}
		s.sys.kind = s.find()
	})
	return s.sys
}

func (s *Service) find() string {
	ids := strings.Fields(s.sys.release["ID"] + " " + s.sys.release["ID_LIKE"])
	for _, k := range kinds {
		// The name of the system goes first: some have the package managers of others too.
		if s.Has(k.program) && slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(strings.Fields(k.ids), id) }) {
			if k.kind != Nix && s.sealed() {
				return ""
			}
			return k.kind
		}
	}
	if s.sealed() {
		return ""
	}
	for _, k := range kinds {
		if s.Has(k.program) {
			return k.kind
		}
	}
	return ""
}

// sealed reports whether the system is replaced as a whole, such as Fedora CoreOS and openSUSE MicroOS.
func (s *Service) sealed() bool {
	return errors.Is(syscall.Access(s.path("usr"), 2), syscall.EROFS)
}

// Kind is the kind of package manager, or "" if there is none that is known.
func (s *Service) Kind() string { return s.system().kind }

// Linux is the name of the system, for messages.
func (s *Service) Linux() string {
	if n := s.system().release["NAME"]; n != "" {
		return n
	}
	return "this Linux"
}

// Install adds the packages with these names.
func (s *Service) Install(ctx context.Context, w io.Writer, names ...string) error {
	switch s.Kind() {
	case Apt:
		// A new server is often busy with its first updates, so it waits for those.
		wait := []string{"-o", "DPkg::Lock::Timeout=600"}
		s.mu.Lock()
		defer s.mu.Unlock()
		if time.Since(s.refreshed) > 10*time.Minute {
			if err := s.Run.Stream(ctx, w, "", "apt-get", append(wait, "update", "-q")...); err != nil {
				fmt.Fprintln(w, "Note: the package lists couldn't be refreshed.") // the packages may be there all the same
			} else {
				s.refreshed = time.Now()
			}
		}
		return s.Run.Stream(ctx, w, "", "apt-get", append(append(wait, "install", "-y", "-q", "--no-install-recommends", "--no-remove"), names...)...)
	case Dnf:
		return s.Run.Stream(ctx, w, "", "dnf", append([]string{"install", "-y", "--setopt=install_weak_deps=False"}, names...)...)
	case Zypper:
		return s.Run.Stream(ctx, w, "", "zypper", append([]string{"--non-interactive", "install", "--no-recommends"}, names...)...)
	case Pacman:
		if err := s.Run.Stream(ctx, w, "", "pacman", append([]string{"-S", "--noconfirm", "--needed"}, names...)...); err != nil {
			// Refreshing the lists without upgrading everything is what breaks this system.
			return fmt.Errorf("%w. If a file or database was not found, upgrade the system in the Updater first, then try again", err)
		}
		return nil
	case Nix:
		return errors.New("NixOS installs packages from its configuration: add " + strings.Join(names, ", ") + " to environment.systemPackages, or turn on services.stevedore95")
	}
	return errors.New("no supported package manager was found, so install these yourself: " + strings.Join(names, " "))
}

// Owner returns the name of the package a file came with, if one did.
func (s *Service) Owner(ctx context.Context, file string) string {
	var raw []byte
	var err error
	switch s.Kind() {
	case Apt:
		raw, err = s.Run.Output(ctx, "dpkg-query", "-S", file)
	case Dnf, Zypper:
		raw, err = s.Run.Output(ctx, "rpm", "-qf", "--qf", "%{NAME}", file)
	case Pacman:
		raw, err = s.Run.Output(ctx, "pacman", "-Qqo", file)
	case Nix:
		if strings.HasPrefix(file, "/nix/store/") {
			return "stevedore95"
		}
	}
	if err != nil {
		return ""
	}
	name, _, _ := strings.Cut(strings.TrimSpace(string(raw)), ":")
	return name
}
