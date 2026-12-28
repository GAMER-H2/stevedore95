package main

import (
	"cmp"
	"context"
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

	"github.com/creack/pty"
	"github.com/shirou/gopsutil/v4/host"

	"github.com/GAMER-H2/stevedore95"
	catalogfiles "github.com/GAMER-H2/stevedore95/catalog"
	"github.com/GAMER-H2/stevedore95/internal/backup"
	"github.com/GAMER-H2/stevedore95/internal/basics"
	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/cli"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/jobs"
	"github.com/GAMER-H2/stevedore95/internal/network"
	"github.com/GAMER-H2/stevedore95/internal/parity"
	"github.com/GAMER-H2/stevedore95/internal/power"
	"github.com/GAMER-H2/stevedore95/internal/programs"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/server"
	"github.com/GAMER-H2/stevedore95/internal/shares"
	"github.com/GAMER-H2/stevedore95/internal/stats"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/tailscale"
	"github.com/GAMER-H2/stevedore95/internal/updater"
	"github.com/GAMER-H2/stevedore95/internal/viewer"
	"github.com/GAMER-H2/stevedore95/web"
)

var version = "dev"

const (
	dataDir       = "/var/lib/stevedore95"
	controlSocket = "/run/stevedore95.sock"
)

func main() {
	args := os.Args[1:]
	// Without anything, a person gets the help and systemd gets the service.
	if _, _, err := pty.Getsize(os.Stdout); len(args) == 0 && err == nil {
		args = []string{"help"}
	}
	if len(args) > 0 && (cli.Known(args[0]) || args[0] == "--help" || !strings.HasPrefix(args[0], "-")) {
		tool := cli.Tool{Socket: cmp.Or(os.Getenv("STEVEDORE95_SOCKET"), controlSocket), Version: version, Data: dataDir, Out: os.Stdout, Err: os.Stderr, In: os.Stdin,
			Password: func(name, password string) (string, error) {
				st, err := store.Open(dataDir, store.Settings{})
				if err != nil {
					return "", err
				}
				return server.ResetPassword(st, name, password)
			}}
		os.Exit(tool.Main(args))
	}
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, "stevedore95:", err)
		os.Exit(1)
	}
}

func start() error {
	paths := disks.SystemPaths
	listen := flag.String("listen", ":80,:9595", "addresses to listen on, separated by commas; one that is taken is skipped")
	data := flag.String("data", dataDir, "folder for Stevedore95's own settings")
	stacks := flag.String("stacks", "/opt/stacks", "apps folder used on first run")
	account := flag.String("user", "", "terminal account used on first run")
	control := flag.String("control", controlSocket, "socket for the command line tool; empty turns it off")
	socket := flag.String("docker", "/var/run/docker.sock", "Docker socket")
	flag.Bool("disk-changes", false, "no longer used: the owner can allow erasing disks in My Computer")
	cert := flag.String("tls-cert", "", "certificate file; turns on HTTPS together with -tls-key")
	key := flag.String("tls-key", "", "private key file")
	flag.StringVar(&paths.Fstab, "fstab", paths.Fstab, "fstab file (for development)")
	flag.StringVar(&paths.MountInfo, "mountinfo", paths.MountInfo, "mount table (for development)")
	showVersion := flag.Bool("version", false, "print the version")
	resetPassword := flag.String("reset-password", "", "give this user a new password and print it; \"owner\" works for the owner")
	listUsers := flag.Bool("list-users", false, "print the user accounts")
	addSounds := flag.String("sounds", "", "copy the system sounds in this folder and exit")
	initOnly := flag.Bool("init", false, "create the settings, print the setup code and exit")
	holdUpgrade := flag.String("hold-upgrade", "", "used by the Updater: upgrade the system with this package manager")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return nil
	}

	const upgradeSocket = "/run/stevedore95-upgrade.sock"
	if *holdUpgrade != "" {
		return (&updater.Service{Socket: upgradeSocket}).Hold(*holdUpgrade)
	}

	name, _ := os.Hostname()
	st, err := store.Open(*data, store.Settings{ServerName: name, StacksDir: *stacks, MediaDir: "/srv/media", TerminalUser: *account})
	if err != nil {
		return err
	}
	if *listUsers {
		for _, u := range st.Get().Users {
			fmt.Printf("%-32s %s\n", cmp.Or(u.Name, "(no name yet)"), u.Role)
		}
		return nil
	}
	if *resetPassword != "" {
		password, err := server.ResetPassword(st, *resetPassword, "")
		if err == nil {
			fmt.Printf("New password: %s\n", password)
		}
		return err
	}
	sounds := filepath.Join(*data, "sounds")
	if *addSounds != "" {
		added, err := server.AddSounds(st, sounds, *addSounds)
		for _, name := range added {
			fmt.Println("Added", name)
		}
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

	apps, err := catalog.Load(catalogfiles.Files)
	if err != nil {
		return err
	}
	assets, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		return err
	}
	kernel, _ := host.KernelVersion()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sampler := &stats.Sampler{}
	go sampler.Run(ctx)

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	runner := run.Exec{}
	manager := &disks.Manager{Run: runner, Paths: paths, Kernel: kernel, Has: run.Has, Usage: disks.Statfs}
	srv := &server.Server{
		Store:   st,
		Docker:  &docker.Service{Engine: docker.NewEngine(*socket), Run: runner, Store: st},
		Disks:   manager,
		Files:   &files.Browser{Run: runner, MountInfo: paths.MountInfo},
		Jobs:    jobs.New(),
		Stats:   sampler,
		Run:     runner,
		Catalog: apps,
		Assets:  assets,
		Icons:   &server.IconCache{Dir: filepath.Join(*data, "icons")},
		Version: version,
		Updater: &updater.Service{Run: runner, Has: run.Has, API: updater.Repo, Version: version, Exe: exe, Unit: "/etc/systemd/system/stevedore95.service", Data: *data, Socket: upgradeSocket},
		Shares: &shares.Service{Run: runner, Store: st, Has: run.Has, Dir: filepath.Join(*data, "samba"), Units: "/etc/systemd/system",
			FSType: func(path string) string { mt, _ := manager.MountOf(path); return mt.FSType }},
		Backups: &backup.Service{Run: runner, Disks: manager, SSH: filepath.Join(*data, "ssh")},
		Parity:  &parity.Service{Run: runner, Disks: manager, Dir: filepath.Join(*data, "snapraid")},

		Programs: &programs.Service{Store: st, Run: runner, Has: run.Has, Dir: "/opt/stevedore95/programs", Private: filepath.Join(*data, "programs"), Version: version},

		Wallpapers: filepath.Join(*data, "wallpapers"), Pictures: filepath.Join(*data, "pictures"),
		Sounds: sounds,
	}
	srv.Home = server.HomeOf
	srv.Tailscale = &tailscale.Service{Run: runner, Has: run.Has, Sockets: tailscale.Sockets, Installer: tailscale.Installer, Sysctl: "/etc/sysctl.d"}
	srv.Network = &network.Service{Run: runner, Has: run.Has, Sys: "/sys/class/net", Netplan: "/etc/netplan", Pending: filepath.Join(*data, "network-before.json"), Reach: network.Reach, Wait: 2 * time.Minute}
	go srv.Network.Recover()
	srv.Basics = &basics.Service{Run: runner, Has: run.Has, Root: "/", Docker: stevedore95.Installer, Zoned: func(l *time.Location) { time.Local = l }}
	srv.Viewer = &viewer.Service{Command: srv.AsTerminalUser, Has: run.Has, Private: "/run/stevedore95-viewer"}
	if err := srv.Viewer.Start(ctx); err != nil {
		log.Printf("Graphical programs can't be shown: %v", err)
	}
	handler := srv.Handler()
	go srv.Background(ctx)
	srv.Programs.Start(ctx)
	hs := &http.Server{Handler: handler, ConnContext: server.ConnContext, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		srv.Leave(power.Stopping(context.Background(), runner))
		wait, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		hs.Shutdown(wait)
	}()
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
