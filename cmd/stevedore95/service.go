package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v4/host"

	"github.com/GAMER-H2/stevedore95"
	catalogfiles "github.com/GAMER-H2/stevedore95/catalog"
	"github.com/GAMER-H2/stevedore95/internal/account"
	"github.com/GAMER-H2/stevedore95/internal/agents"
	"github.com/GAMER-H2/stevedore95/internal/backup"
	"github.com/GAMER-H2/stevedore95/internal/basics"
	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/hub"
	"github.com/GAMER-H2/stevedore95/internal/jobs"
	"github.com/GAMER-H2/stevedore95/internal/network"
	"github.com/GAMER-H2/stevedore95/internal/packages"
	"github.com/GAMER-H2/stevedore95/internal/parity"
	"github.com/GAMER-H2/stevedore95/internal/power"
	"github.com/GAMER-H2/stevedore95/internal/programs"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/server"
	"github.com/GAMER-H2/stevedore95/internal/sftp"
	"github.com/GAMER-H2/stevedore95/internal/shares"
	"github.com/GAMER-H2/stevedore95/internal/stats"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/tailscale"
	"github.com/GAMER-H2/stevedore95/internal/updater"
	"github.com/GAMER-H2/stevedore95/internal/viewer"
	"github.com/GAMER-H2/stevedore95/packaging"
	"github.com/GAMER-H2/stevedore95/web"
)

const (
	units         = "/etc/systemd/system"
	upgradeSocket = "/run/stevedore95-upgrade.sock"
)

// start is the service, and the few flags that installing and updating need.
func start() error {
	listen := flag.String("listen", ":80,:9595", "addresses to listen on, separated by commas; one that is taken is skipped")
	data := flag.String("data", dataDir, "folder for Stevedore95's own settings")
	stacks := flag.String("stacks", "/opt/stacks", "apps folder used on first run")
	account := flag.String("user", "", "terminal account used on first run")
	control := flag.String("control", controlSocket, "socket for the command line tool; empty turns it off")
	socket := flag.String("docker", "/var/run/docker.sock", "Docker socket")
	cert := flag.String("tls-cert", "", "certificate file; turns on HTTPS together with -tls-key")
	key := flag.String("tls-key", "", "private key file")
	showVersion := flag.Bool("version", false, "print the version")
	initOnly := flag.Bool("init", false, "create the settings, print the setup code and exit")
	holdUpgrade := flag.String("hold-upgrade", "", "used by the Updater: upgrade the system with this command")
	restartNeeded := flag.Bool("restart-needed", false, "end without an error if updates wait for a restart of the server")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return nil
	}

	if *restartNeeded {
		if !(&packages.Service{Run: run.Exec{}, Has: run.Has, Root: "/"}).RestartNeeded() {
			os.Exit(1)
		}
		return nil
	}
	if *holdUpgrade != "" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return (&updater.Service{Socket: upgradeSocket, Exe: exe}).Hold(*holdUpgrade)
	}

	name, _ := os.Hostname()
	st, err := store.Open(*data, store.Settings{ServerName: name, StacksDir: *stacks, MediaDir: "/srv/media", TerminalUser: *account})
	if err != nil {
		return err
	}
	code, err := server.EnsureSetupCode(st)
	if err != nil {
		return err
	}
	if code != "" {
		log.Printf("No account yet. Setup code: %s", code)
	}
	if *initOnly {
		return nil
	}

	if err := writeGuide(); err != nil {
		log.Printf("The guide for AI agents can't be written: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv, err := newServer(st, *data, *socket)
	if err != nil {
		return err
	}
	go srv.Stats.Run(ctx)
	go srv.Network.Recover()
	if err := srv.Viewer.Start(ctx); err != nil {
		log.Printf("Graphical programs can't be shown: %v", err)
	}
	handler := srv.Handler()
	go srv.Background(ctx)
	srv.Programs.Start(ctx)
	if err := srv.Agents.Start(ctx); err != nil {
		log.Printf("Agents can't be used: %v", err)
	}
	hs := &http.Server{Handler: handler, ConnContext: server.ConnContext, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		srv.Leave(power.Stopping(context.Background(), srv.Run))
		wait, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		hs.Shutdown(wait)
	}()
	if *cert != "" || *key != "" {
		pair, err := tls.LoadX509KeyPair(*cert, *key)
		if err != nil {
			return err
		}
		srv.TLS = &tls.Config{Certificates: []tls.Certificate{pair}}
	}
	listeners, err := listenAll(*listen)
	if err != nil {
		return err
	}
	for _, l := range listeners {
		srv.Listening = append(srv.Listening, l.Addr().String())
	}
	failed := make(chan error, len(listeners))
	if *control != "" {
		if l, err := server.ListenControl(*control); err != nil {
			log.Printf("The command line tool can't be used: %v", err)
		} else {
			go hs.Serve(l)
		}
	}
	for _, l := range listeners {
		log.Printf("Stevedore95 %s listening on %s", version, l.Addr())
		go func() {
			if *cert != "" || *key != "" {
				failed <- hs.ServeTLS(l, *cert, *key)
			} else {
				failed <- hs.Serve(l)
			}
		}()
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newServer puts the parts of the service together. Nothing runs yet.
func newServer(st *store.Store, data, dockerSocket string) (*server.Server, error) {
	apps, err := catalog.Load(catalogfiles.Files)
	if err != nil {
		return nil, err
	}
	assets, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	in := func(name string) string { return filepath.Join(data, name) }
	kernel, _ := host.KernelVersion()
	runner := run.Exec{}
	paths := disks.SystemPaths
	system := &packages.Service{Run: runner, Has: run.Has, Root: "/", Account: func() string { return st.Get().Settings.TerminalUser }}
	manager := &disks.Manager{Run: runner, Paths: paths, Kernel: kernel, Has: run.Has, Usage: disks.Statfs}
	shareUnits := units
	if system.Kind() == packages.Nix { // it makes the other folder from its configuration
		shareUnits = "/run/systemd/system"
	}
	srv := &server.Server{
		Version: version, Data: data, Home: server.HomeOf,
		Store: st, Run: runner, Catalog: apps, Assets: assets,
		Docker:   &docker.Service{Engine: docker.NewEngine(dockerSocket), Run: runner, Store: st},
		Disks:    manager,
		Files:    &files.Browser{Run: runner, MountInfo: paths.MountInfo},
		Jobs:     jobs.New(),
		Stats:    &stats.Sampler{},
		Hub:      hub.New(),
		Packages: system,
		Updater:  &updater.Service{Run: runner, API: updater.Repo, Version: version, Exe: exe, Unit: units + "/stevedore95.service", Data: data, Socket: upgradeSocket},
		Shares: &shares.Service{Run: runner, Store: st, Has: run.Has, Packages: system, Dir: in("samba"), Units: shareUnits,
			FSType: func(path string) string { mt, _ := manager.MountOf(path); return mt.FSType }},
		SFTP:      &sftp.Service{Addr: ":" + sftp.Port, Key: in("sftp-key")},
		Backups:   &backup.Service{Run: runner, Disks: manager, SSH: in("ssh")},
		Parity:    &parity.Service{Run: runner, Disks: manager, Dir: in("snapraid")},
		Programs:  &programs.Service{Store: st, Run: runner, Packages: system, Dir: optDir + "/programs", Private: in("programs"), Version: version},
		Tailscale: &tailscale.Service{Run: runner, Has: run.Has, Sockets: tailscale.Sockets, Installer: tailscale.Installer, Sysctl: "/etc/sysctl.d"},
		Network:   &network.Service{Run: runner, Has: run.Has, Sys: "/sys/class/net", Netplan: "/etc/netplan", Pending: in("network-before.json"), Reach: network.Reach, Wait: 2 * time.Minute},
		Basics:    &basics.Service{Run: runner, Has: run.Has, Packages: system, Root: "/", Docker: stevedore95.Installer, Zoned: func(l *time.Location) { time.Local = l }},
	}
	srv.Agents = &agents.Service{Run: runner, Has: run.Has, Account: func() (*account.Account, error) { return account.Find(st.Get().Settings.TerminalUser) },
		Stacks: func() string { return st.Get().Settings.StacksDir }, Model: func() string { return st.Get().Settings.ModelServer }, May: srv.AgentsMay,
		Dir: optDir + "/agents", Data: in("agents"), Sockets: "/run/stevedore95-agents", Keep: []string{optDir, data}, Exe: exe, Guide: optDir + "/AGENTS.md", Peer: server.Peer,
		Name: func(id string) string {
			c := st.Get()
			if u := c.User(id); u != nil {
				return u.Name
			}
			return id
		}}
	srv.Viewer = &viewer.Service{Command: srv.AsTerminalUser, Has: run.Has, Private: "/run/stevedore95-viewer"}
	return srv, nil
}

// writeGuide puts the guide for AI agents where they can find it, in the words of this version.
func writeGuide() error {
	if err := os.MkdirAll(optDir, 0o755); err != nil {
		return err
	}
	return store.WriteFile(filepath.Join(optDir, "AGENTS.md"), packaging.Guide(version), 0o644)
}

// listenAll opens every address it can. Port 80 may belong to another web
// server, and the desktop must stay reachable on the other port then.
func listenAll(addrs string) ([]net.Listener, error) {
	var out []net.Listener
	var errs []error
	for _, a := range strings.Split(addrs, ",") {
		l, err := net.Listen("tcp", strings.TrimSpace(a))
		if err != nil {
			log.Printf("Not using %s: %v", a, err)
			errs = append(errs, err)
			continue
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}
