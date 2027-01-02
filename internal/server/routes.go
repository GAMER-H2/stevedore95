package server

import (
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/messages"
)

func (s *Server) Handler() http.Handler {
	s.auth = newAuth(s.Store, s.HashCost)
	s.icons = &iconCache{dir: filepath.Join(s.Data, "icons")}
	s.messages = &messages.Service{Dir: filepath.Join(s.Data, "messages")}
	if err := s.messages.Start(); err != nil {
		log.Printf("Messages can't be read: %v", err)
	}
	s.started = time.Now().UnixMilli()
	s.startLive()
	if s.Agents != nil && s.Agents.Name == nil {
		s.Agents.Name = func(id string) string {
			if u := s.user(id); u != nil {
				return u.Name
			}
			return id
		}
	}
	s.Disks.Needed = s.needed
	s.connectSFTP()
	mux := http.NewServeMux()
	open := func(p string, h handler) { mux.HandleFunc(p, wrap(h)) }
	// anyone is every logged-in user; api is admins only, so a new route is
	// closed to limited users unless it is opened on purpose.
	anyone := func(p string, h handler) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			u, err := s.caller(r)
			if err != nil {
				wrap(func(http.ResponseWriter, *http.Request) (any, error) { return nil, err })(w, r)
				return
			}
			wrap(h)(w, withUser(r, u))
		})
	}
	api := func(p string, h handler) {
		anyone(p, func(w http.ResponseWriter, r *http.Request) (any, error) {
			if !who(r).IsAdmin() {
				return nil, forbidden("only admins can do that")
			}
			return h(w, r)
		})
	}

	// logging on
	open("GET /api/session", s.session)
	open("POST /api/setup", s.setup)
	open("POST /api/login", s.login)
	anyone("POST /api/logout", s.logout)
	anyone("POST /api/password", s.password)
	anyone("POST /api/ticket", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return map[string]string{"ticket": s.auth.ticket(who(r).ID, digest(bearer(r)))}, nil
	})

	// everything that happens while the desktop is open, and the sessions this keeps
	mux.HandleFunc("GET /api/live", s.goLive)
	anyone("GET /api/sessions", s.sessions)
	anyone("DELETE /api/sessions/{id}", s.endSession)
	anyone("DELETE /api/sessions/{session}/terminals/{shell}", s.closeTerminal)
	api("GET /api/affected", s.affected)

	// settings and what each user sets up
	anyone("GET /api/settings", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return settings{s.Store.Get().Settings.Fill(), who(r).Prefs.Fill()}, nil
	})
	anyone("PUT /api/settings", s.saveSettings)
	anyone("GET /api/positions", func(_ http.ResponseWriter, r *http.Request) (any, error) { return who(r).Positions, nil })
	anyone("PUT /api/positions", s.savePositions)

	anyone("GET /api/wallpapers", s.wallpapers)
	anyone("POST /api/wallpapers", s.addWallpaper)
	anyone("POST /api/wallpapers/copy", s.copyWallpaper)
	anyone("DELETE /api/wallpapers/{name}", s.deleteWallpaper)
	anyone("GET /api/sounds", s.sounds)
	api("POST /api/sounds", s.addSound)
	api("POST /api/sounds/copy", s.copySounds)
	mux.HandleFunc("GET /api/sounds/{name}", s.sound)
	api("DELETE /api/sounds/{name}", s.deleteSound)
	anyone("POST /api/media", s.mediaLink)
	mux.HandleFunc("GET /api/media/{id}", s.serveMedia)
	anyone("GET /api/mines", s.mines)
	anyone("POST /api/mines", s.saveMines)

	// the server
	anyone("GET /api/stats", s.statsNow)
	anyone("GET /api/stats/history", func(http.ResponseWriter, *http.Request) (any, error) { return s.Stats.History(), nil })
	anyone("GET /api/system", s.system)
	api("POST /api/power", s.power)

	// apps
	anyone("GET /api/apps", s.apps)
	anyone("POST /api/containers/{id}/{action}", s.containerAction)
	anyone("POST /api/apps/{name}/window", s.appWindow)
	api("PUT /api/shortcuts/{name}", s.saveShortcut)
	api("GET /api/apps/{name}/setup", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return s.Docker.Setup(r.Context(), r.PathValue("name"))
	})
	api("PUT /api/apps/{name}/setup", s.changeApp)
	api("PUT /api/apps/{name}/autostart", s.autostart)
	api("GET /api/updater", s.updater)
	api("PUT /api/updater", s.saveUpdater)
	api("POST /api/updater/{op}", s.updaterOp)
	api("POST /api/updates", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.checkApps(r.Context()) })
	api("POST /api/stacks", s.createStack)
	api("GET /api/stacks/{name}", s.stackSource)
	api("PUT /api/stacks/{name}", s.saveStack)
	api("DELETE /api/stacks/{name}", s.removeStack)
	api("POST /api/stacks/{name}/{action}", s.stackAction)
	api("POST /api/prune", s.prune)

	api("GET /api/catalog", func(http.ResponseWriter, *http.Request) (any, error) { return s.catalogWithDefaults(), nil })
	api("POST /api/catalog/{id}", s.install)
	anyone("GET /api/icon", s.icon)
	api("GET /api/hub/search", s.hubSearch)
	api("GET /api/hub/by", s.hubBy)
	api("GET /api/hub/image", s.hubImage)
	api("GET /api/hub/setup", s.hubSetup)
	api("POST /api/hub/install", s.hubInstall)

	// users
	api("GET /api/users", s.users)
	api("POST /api/users", s.addUser)
	api("PUT /api/users/{id}", s.saveUser)
	api("DELETE /api/users/{id}", s.deleteUser)
	api("POST /api/users/{id}/transfer", s.transfer)
	anyone("PUT /api/users/{id}/picture", s.savePicture)
	anyone("DELETE /api/users/{id}/picture", s.deletePicture)

	anyone("GET /api/messages", s.messagesNow)
	anyone("GET /api/messages/people", s.messagePeople)
	anyone("GET /api/messages/pictures/{name}", s.messagePicture)
	anyone("POST /api/messages/stop/{id}", s.stopChat)
	anyone("POST /api/messages/channels", s.addChannel)
	anyone("DELETE /api/messages/channels/{channel}", s.deleteChannel)
	anyone("GET /api/messages/channels/{channel}", s.messagePage)
	anyone("POST /api/messages/channels/{channel}", s.postMessage)
	anyone("POST /api/messages/channels/{channel}/read", s.readMessages)
	anyone("POST /api/messages/channels/{channel}/{n}/{op}", s.messageOp)
	anyone("DELETE /api/messages/channels/{channel}/{n}", s.deleteMessage)

	// processes and jobs
	anyone("GET /api/usage", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.Docker.Usage(r.Context()) })
	api("GET /api/processes", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.procs.List(r.Context()) })
	api("POST /api/processes/{pid}/end", s.endProcess)

	api("GET /api/jobs", func(http.ResponseWriter, *http.Request) (any, error) { return s.Jobs.List(), nil })
	anyone("GET /api/jobs/{id}", s.job)
	anyone("POST /api/jobs/{id}/stop", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		if !who(r).IsAdmin() && !s.Jobs.Of(r.PathValue("id"), "files\n") {
			return nil, forbidden("only admins can do that")
		}
		return nil, s.Jobs.Stop(r.PathValue("id"))
	})

	// files
	anyone("GET /api/files", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		if err := allow(who(r), r.FormValue("path"), read); err != nil {
			return nil, err
		}
		return s.listing(who(r), r.FormValue("path"))
	})
	anyone("GET /api/files/disk", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		if err := allow(who(r), r.FormValue("path"), read); err != nil {
			return nil, err
		}
		disk, err := diskOf(r.FormValue("path"))
		return map[string]string{"disk": disk}, err
	})
	anyone("GET /api/desktop", s.desktop)
	anyone("GET /api/files/text", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		if err := allow(who(r), r.FormValue("path"), read); err != nil {
			return nil, err
		}
		at := int64(-1)
		if r.FormValue("at") != "" {
			var err error
			if at, err = strconv.ParseInt(r.FormValue("at"), 10, 64); err != nil || at < 0 {
				return nil, bad("bad place in the file")
			}
		}
		return s.Files.ReadAny(r.FormValue("path"), at)
	})
	anyone("PUT /api/files/text", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		t, err := body[files.Text](r)
		if err != nil {
			return nil, err
		}
		if err := allow(who(r), t.Path, write); err != nil {
			return nil, err
		}
		return s.Files.WriteText(t)
	})
	anyone("POST /api/files/upload", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query() // the body is the file, so it must not be parsed as a form
		if err := allow(who(r), q.Get("dir"), write); err != nil {
			return nil, err
		}
		return nil, s.Files.Upload(q.Get("dir"), q.Get("name"), r.Body)
	})
	anyone("POST /api/files/{op}", s.fileOp)
	anyone("GET /api/recycle", s.recycled)
	anyone("POST /api/recycle", s.recycle)
	anyone("POST /api/recycle/{op}", s.recycledOp)
	mux.HandleFunc("GET /api/files/download", s.download)

	// disks, sharing and backups
	api("GET /api/disks", s.disks)
	api("PUT /api/disks/erasing", s.setErasing)
	api("GET /api/disks/health", func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return s.Disks.Health(r.Context(), r.FormValue("device"), false)
	})
	api("POST /api/disks/{op}", s.diskOp)
	api("POST /api/tools/{name}", s.installTool)

	anyone("GET /api/shares", s.shares)
	api("PUT /api/shares", s.saveShare)
	anyone("DELETE /api/shares/{name}", s.deleteShare)
	anyone("POST /api/shares/mount", s.mount)
	anyone("POST /api/shares/password", s.sharePassword)
	api("POST /api/shares/{op}", s.shareOp)

	api("GET /api/computers", s.computers)
	api("POST /api/computers", s.addComputer)
	api("PUT /api/computers/{id}", s.saveComputer)
	api("DELETE /api/computers/{id}", s.deleteComputer)

	api("GET /api/backups", s.backups)
	api("PUT /api/backups", s.saveBackup)
	api("POST /api/backups/connect", s.connect)
	api("DELETE /api/backups/{id}", s.deleteBackup)
	api("GET /api/backups/{id}/versions", s.versions)
	api("POST /api/backups/{id}/{op}", s.backupOp)

	api("GET /api/parity", func(http.ResponseWriter, *http.Request) (any, error) {
		return map[string]any{"parity": s.Store.Get().Parity, "installed": s.Disks.Has("snapraid")}, nil
	})
	api("PUT /api/parity", s.saveParity)
	api("DELETE /api/parity", s.deleteParity)
	api("GET /api/parity/changes", s.parityChanges)
	api("POST /api/parity/{op}", s.parityOp)

	// alerts
	api("GET /api/alerts", s.alerts)
	api("PUT /api/alerts/notify", s.saveNotify)
	api("POST /api/alerts/{op}", s.alertOp)

	// programs and themes
	anyone("GET /api/programs", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.programViews(who(r)), nil })
	api("POST /api/programs/look", s.lookProgram)
	api("POST /api/programs/install", s.installProgram)
	api("DELETE /api/programs/{id}", s.removeProgram)
	api("GET /api/programs/{id}/log", s.programLog)
	anyone("POST /api/programs/{id}/open", s.openProgram)
	api("POST /api/programs/{id}/start", s.startGraphical)
	anyone("GET /api/programs/{id}/saved", s.programSaved)
	anyone("PUT /api/programs/{id}/saved", s.saveProgram)
	mux.HandleFunc("/program/{token}/{path...}", s.programPage)
	anyone("GET /api/themes", func(_ http.ResponseWriter, r *http.Request) (any, error) { return s.themeList(who(r).IsAdmin()), nil })
	open("GET /api/themes/{id}", s.theme) // also for the page to log on
	mux.HandleFunc("GET /themes/{id}/{stamp}/{path...}", s.themeFile)

	// agents
	agent := func(p string, h handler) { anyone(p, withAgents(h)) }
	agent("GET /api/agents", s.agentsNow)
	agent("GET /api/agents/look", s.agentLook)
	api("GET /api/agents/models", s.agentModels)
	api("POST /api/agents/setup/{what}", s.agentSetup)
	agent("POST /api/agents/threads", s.agentCreate)
	agent("GET /api/agents/threads/{id}", s.agentWatch)
	agent("PUT /api/agents/threads/{id}", s.agentEdit)
	agent("DELETE /api/agents/threads/{id}", s.agentDelete)
	agent("PUT /api/agents/threads/{id}/shared", s.agentShare)
	agent("DELETE /api/agents/threads/{id}/shared", s.agentUnshare)
	agent("GET /api/agents/threads/{id}/changes", s.agentChanges)
	agent("POST /api/agents/threads/{id}/{op}", s.agentOp)

	// terminal and graphical programs
	mux.HandleFunc("GET /api/terminal", s.terminal)
	mux.HandleFunc("GET /api/viewer/desk", s.viewerDesk)
	api("GET /api/viewer", func(http.ResponseWriter, *http.Request) (any, error) { return s.Viewer.Status(), nil })
	api("POST /api/viewer/run", s.viewerRun)
	api("DELETE /api/viewer/{id}", s.viewerEnd)

	// Setup Wizard, network and Tailscale
	api("GET /api/welcome", s.welcome)
	api("PUT /api/welcome", s.saveWelcome)
	api("GET /api/basics", s.basics)
	api("POST /api/basics", s.doBasics)
	api("GET /api/network", s.network)
	api("POST /api/network/{op}", s.networkOp)
	mux.HandleFunc("GET /api/network/keep/{token}", s.keepAddress)
	api("GET /api/tailscale", s.tailscale)
	api("POST /api/tailscale/{op}", s.tailscaleOp)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusNotFound, map[string]string{"error": "no such API"})
	})
	mux.Handle("/", s.static())
	return headers(mux)
}
