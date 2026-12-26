package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/shirou/gopsutil/v4/host"

	catalogfiles "github.com/GAMER-H2/stevedore95/catalog"
	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/jobs"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/server"
	"github.com/GAMER-H2/stevedore95/internal/stats"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/web"
)

var version = "dev"

func main() {
	if err := start(); err != nil {
		fmt.Fprintln(os.Stderr, "stevedore95:", err)
		os.Exit(1)
	}
}

func start() error {
	paths := disks.SystemPaths
	listen := flag.String("listen", ":9595", "address to listen on")
	data := flag.String("data", "/var/lib/stevedore95", "folder for Stevedore95's own settings")
	stacks := flag.String("stacks", "/opt/stacks", "apps folder used on first run")
	account := flag.String("user", "", "terminal account used on first run")
	socket := flag.String("docker", "/var/run/docker.sock", "Docker socket")
	cert := flag.String("tls-cert", "", "certificate file; turns on HTTPS together with -tls-key")
	key := flag.String("tls-key", "", "private key file")
	flag.StringVar(&paths.Fstab, "fstab", paths.Fstab, "fstab file (for development)")
	flag.StringVar(&paths.MountInfo, "mountinfo", paths.MountInfo, "mount table (for development)")
	showVersion := flag.Bool("version", false, "print the version")
	resetPassword := flag.Bool("reset-password", false, "forget the password and print a new setup code; stop the service first")
	initOnly := flag.Bool("init", false, "create the settings, print the setup code and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return nil
	}

	name, _ := os.Hostname()
	st, err := store.Open(*data, store.Settings{ServerName: name, StacksDir: *stacks, MediaDir: "/srv/media",
		TerminalUser: *account, Background: "#008080", Pattern: "none", Clock24: true})
	if err != nil {
		return err
	}
	if *resetPassword {
		if err := st.Update(func(c *store.Config) error { c.PasswordHash = ""; clear(c.Sessions); return nil }); err != nil {
			return err
		}
	}
	code, err := server.EnsureSetupCode(st)
	if err != nil {
		return err
	}
	if code != "" {
		log.Printf("No password set yet. Setup code: %s", code)
	}
	if *resetPassword || *initOnly {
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

	runner := run.Exec{}
	srv := &server.Server{
		Store:   st,
		Docker:  &docker.Service{Engine: docker.NewEngine(*socket), Run: runner, Store: st},
		Disks:   &disks.Manager{Run: runner, Paths: paths, Kernel: kernel, Has: run.Has, Usage: disks.Statfs},
		Files:   &files.Browser{Run: runner, MountInfo: paths.MountInfo},
		Jobs:    jobs.New(),
		Stats:   sampler,
		Run:     runner,
		Catalog: apps,
		Assets:  assets,
		Icons:   &server.IconCache{Dir: filepath.Join(*data, "icons")},
		Version: version,
	}
	hs := &http.Server{Addr: *listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		wait, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		hs.Shutdown(wait)
	}()
	log.Printf("Stevedore95 %s listening on %s", version, *listen)
	if *cert != "" || *key != "" {
		err = hs.ListenAndServeTLS(*cert, *key)
	} else {
		err = hs.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
