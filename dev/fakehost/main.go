// Command fakehost runs the Stevedore95 desktop against a simulated server, so
// the interface can be developed on any machine. Log in as "admin" with "password".
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	catalogfiles "github.com/GAMER-H2/stevedore95/catalog"
	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/fakehost"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/hub"
	"github.com/GAMER-H2/stevedore95/internal/jobs"
	"github.com/GAMER-H2/stevedore95/internal/server"
	"github.com/GAMER-H2/stevedore95/internal/sftp"
	"github.com/GAMER-H2/stevedore95/internal/stats"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/updater"
	"github.com/GAMER-H2/stevedore95/internal/viewer"
	"github.com/GAMER-H2/stevedore95/web"
	"golang.org/x/crypto/bcrypt"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	fakehost.IfAgent()
	listen := flag.String("listen", "127.0.0.1:9595", "address")
	compose := flag.String("compose", "", "docker-compose program used to validate files")
	api := flag.String("api", updater.Repo, "where to look for releases of Stevedore95")
	control := flag.String("control", "", "socket for the command line tool; use it with STEVEDORE95_SOCKET")
	xvfb := flag.String("xvfb", "Xvfb", "program that is the screen for graphical programs")
	fresh := flag.Bool("fresh", false, "a server that was just installed, for the Setup Wizard; without it, that wizard has nothing to do")
	offline := flag.Bool("offline", false, "with -fresh: a server without internet; the password of the Wi-Fi is \"password\"")
	data := flag.String("data", "", "folder to keep everything in, to start again with the same; without it, a new one in /tmp")
	flag.Parse()
	os.Setenv("HISTFILE", "/dev/null") // the Terminal is a real shell, and must not write to the history of whoever runs this
	// Unix socket paths have a short length limit, so keep this one short.
	root := *data
	var err error
	if root == "" {
		root, err = os.MkdirTemp("/tmp", "s95-")
		check(err)
	}
	h, err := fakehost.New(root)
	check(err)
	h.ComposeBin, h.Delay, h.Outdated = *compose, 700*time.Millisecond, []string{"radarr", "jellyfin", "vaultwarden", "immich-server", "home-assistant"}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	check(h.ServeDocker(ctx))
	apps, err := catalog.Load(catalogfiles.Files)
	check(err)
	st, err := store.Open(filepath.Join(h.Root, "data"), store.Settings{ServerName: "homeserver", StacksDir: filepath.Join(h.Root, "opt/stacks"),
		MediaDir: filepath.Join(h.Root, "srv/media")})
	check(err)
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	check(err)
	check(st.Update(func(c *store.Config) error {
		c.Welcome = *fresh
		if len(c.Users) > 0 {
			return nil
		}
		c.Users = []store.User{store.NewUser("admin", store.Owner, string(hash))}
		return nil
	}))
	for _, a := range apps {
		switch a.ID {
		case "jellyfin", "sonarr", "radarr", "immich", "home-assistant", "vaultwarden":
			values := map[string]string{}
			for _, in := range a.Inputs {
				if in.Type != "password" {
					values[in.Key] = strings.ReplaceAll(in.Default, "{{media}}", filepath.Join(h.Root, "srv/media"))
				}
			}
			env, err := a.Env(values, nil)
			check(err)
			dir := filepath.Join(h.Root, "opt/stacks", a.ID)
			check(os.MkdirAll(dir, 0o755))
			check(os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600))
			check(h.AddStack(a.ID, a.Compose))
		}
	}
	h.AddContainer("dockge", "louislam/dockge:1", "running", "healthy", [2]int{5001, 5001})
	h.AddContainer("uptime-kuma", "louislam/uptime-kuma:1", "running", "unhealthy", [2]int{3001, 3001})
	// One with two web pages that are really there.
	check(twoPages(ctx, h))
	h.AddContainer("old-nextcloud", "nextcloud:27", "exited", "", [2]int{8080, 80})

	sampler := &stats.Sampler{}
	go sampler.Run(ctx)
	assets, err := fs.Sub(web.Dist, "dist")
	check(err)
	manager := h.Disks()
	share, back, par := h.Storage(st, manager)
	srv := &server.Server{Store: st, Shares: share, Backups: back, Parity: par, Docker: &docker.Service{Engine: docker.NewEngine(h.Socket), Run: h, Store: st}, Disks: manager,
		Files: &files.Browser{Run: h, MountInfo: h.Paths().MountInfo, Extra: h.Here()}, Jobs: jobs.New(), Stats: sampler, Run: h, Catalog: apps, Assets: assets,
		Data: h.Root, Version: "dev (simulated server)"}
	srv.SFTP = &sftp.Service{Addr: "127.0.0.1:0", Key: filepath.Join(h.Root, "sftp-key")}
	srv.Home = func(string) (string, error) {
		home := filepath.Join(h.Root, "home/user")
		return home, os.MkdirAll(home, 0o755)
	}
	var pretend *fakehost.Tailscale
	srv.Tailscale, pretend = h.Tailscale(ctx)
	pretend.SignIn = 8 * time.Second
	var bare *fakehost.Fresh
	bare, srv.Network, srv.Basics, err = h.Fresh()
	check(err)
	if *fresh {
		bare.Set(func(f *fakehost.Fresh) { f.Offline = *offline })
	} else {
		bare.Ready()
	}
	srv.Packages, srv.Hub = h.Packages(nil), hub.New()
	srv.Updater = h.Updater("v0.1.0")
	srv.Updater.API = *api
	srv.Updater.Demo = `echo "This is where the package manager runs."; printf "Do you want to continue? [Y/n] "; read x; for i in 1 2 3 4; do echo "Unpacking package $i"; sleep 1; done; echo Finished.`
	srv.Programs = h.Programs(st, srv.Version)
	srv.Programs.Start(ctx)
	srv.Agents = h.Agents(st, srv.AgentsMay)
	check(srv.Agents.Start(ctx))
	check(sampleProject(filepath.Join(h.Root, "home/user/recipes")))
	srv.Viewer = &viewer.Service{Command: srv.AsTerminalUser, Has: func(n string) bool { _, err := exec.LookPath(n); return err == nil }, Private: filepath.Join(h.Root, "viewer"), Xvfb: *xvfb}
	check(srv.Viewer.Start(ctx))
	handler := srv.Handler()
	go srv.Background(ctx)
	log.Printf("Simulated server at http://%s (user: admin, password: password), files in %s", *listen, h.Root)
	srv.Listening = []string{*listen}
	hs := &http.Server{Addr: *listen, Handler: handler, ConnContext: server.ConnContext}
	if *control != "" {
		l, err := server.ListenControl(*control)
		check(err)
		go hs.Serve(l)
	}
	go func() {
		<-ctx.Done()
		srv.Flush()
		time.Sleep(300 * time.Millisecond) // for the Viewer to stop its screen
		os.Exit(0)
	}()
	check(hs.ListenAndServe())
}

func twoPages(ctx context.Context, h *fakehost.Host) error {
	ports := [][2]int{}
	for i, title := range []string{"Photo Frame", "Photo Frame Admin"} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
		page := fmt.Sprintf("<!DOCTYPE html><title>%s</title><h1>%s</h1>", title, title)
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, page)
		})}
		go srv.Serve(l)
		go func() { <-ctx.Done(); srv.Close() }()
		ports = append(ports, [2]int{l.Addr().(*net.TCPAddr).Port, 8080 + i})
	}
	h.AddContainer("photo-frame", "example/photo-frame:1", "running", "", ports...)
	return nil
}

// sampleProject is a Git repository for the agents to work on.
func sampleProject(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Recipes\n\nA list of recipes.\n"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"init", "--quiet", "--initial-branch=main"}, {"add", "."}, {"-c", "user.name=Demo", "-c", "user.email=demo@localhost", "commit", "--quiet", "-m", "First version"},
		{"remote", "add", "origin", "https://github.com/example/recipes.git"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			log.Printf("no sample project for agents: %s", out)
			return nil
		}
	}
	return nil
}
