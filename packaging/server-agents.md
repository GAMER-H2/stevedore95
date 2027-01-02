<!-- Made for AI agents, not for people: read this to understand Stevedore95 before you work on this server. Written again whenever the service starts, so edits are lost. -->

# Stevedore95 {{version}} on this server

Web desktop (Windows 95 look) that manages this Linux server: Docker apps, files, disks, file sharing, backups, updates, network, users. One Go binary, systemd service `stevedore95`, runs as root. No database. Docker does not depend on it: apps, shares and mounts keep working while it is stopped.

Source, issues, releases: https://github.com/GAMER-H2/stevedore95 (code of this version: tag `{{version}}`).

## Rules

- Prefer `stevedore95` commands or its API to editing its files. Both apply the same checks as the desktop, and the user sees the result there.
- Never edit `/var/lib/stevedore95/config.json` while the service runs. It holds password hashes, logins and backup passwords: don't print or copy it.
- Disks: data loss is possible. Formatting and RAID changes are locked ("erasing"); only the owner may unlock them, on the desktop. Don't unlock, format, repartition, change arrays, or run `snapraid` or `mergerfs` tools by hand unless the user asked for exactly that.
- Don't delete Docker volumes or app data folders, and don't run `docker system prune` or `docker volume prune`. `docker image prune` without `-a` is what the desktop itself uses.
- Don't open its ports, SMB (445) or SFTP (2295) to the internet. Remote access is meant to go through Tailscale or another VPN. Changing network settings, Tailscale or the firewall can cut you off.
- Tell the user before you restart apps, reboot, or update the system.

## Command line

`/usr/local/bin/stevedore95`. `stevedore95 help [COMMAND]` explains each one. Add `--json` for machine-readable output. Needs root, except `status`, `apps`, `containers`, `alerts`, `jobs`, `programs`, `themes`, `viewer`, which the desktop's terminal account may also read.

| Command | |
|---|---|
| `status` | load, apps, updates, alerts |
| `doctor` | looks for common problems; start here when something is wrong |
| `logs [-f] [-n N]` | log of the service (`journalctl -u stevedore95`) |
| `start`, `stop`, `restart` | the service; apps keep running |
| `apps [start\|stop\|restart\|update\|logs NAME]`, `apps check`, `apps update --all` | Docker apps |
| `containers` | every container and its app |
| `update [check]` | installs a new version of Stevedore95; goes back by itself if that doesn't run. It doesn't ask the people who have the desktop open, and ends their terminals: look at `api GET /api/affected` first |
| `alerts [check]` | failing disks, failed backups and so on |
| `backups [run NAME]` | |
| `jobs [ID]` | long tasks and their output |
| `programs`, `themes` | `install ADDRESS`, `update NAME`, `remove NAME`, `new FOLDER`, `check FOLDER`; `--yes` skips the question |
| `run COMMAND`, `viewer` | graphical Linux programs, shown on the desktop |
| `users`, `password NAME` | without a terminal, `password` sets a random one and prints it |
| `sounds FOLDER` | adds system sounds |
| `api METHOD PATH [JSON]` | any request to the API |

## API

JSON over HTTP. As root, `stevedore95 api` acts as the owner through `/run/stevedore95.sock`, with no login: `sudo stevedore95 api GET /api/disks`. The same API is on the web ports with a bearer token from `POST /api/login`. An error is `{"error": "..."}`. An answer with `id` and `status` is a job: follow it with `stevedore95 jobs ID`.

| Path | |
|---|---|
| `GET /api/system`, `/api/stats`, `/api/processes`, `/api/usage` | server, load, processes, use per container |
| `GET /api/apps` | `stacks` and `containers`, with state, folder, ports and web address |
| `POST /api/stacks` `{"name","compose","env"}` | adds an app from a compose file and starts it |
| `GET`, `PUT /api/stacks/NAME` `{"compose","env","deploy":true}` | reads or changes it |
| `POST /api/stacks/NAME/up`, `stop`, `restart`, `down`, `update` | |
| `DELETE /api/stacks/NAME` | removes its containers; `?files=1` also deletes its folder |
| `GET`, `PUT /api/apps/CONTAINER/setup` | image, ports, folders, variables and limits of one container's compose service; send back `setup` changed, with the same `stamp` |
| `PUT /api/apps/CONTAINER/autostart` `{"on","stamp"}` | whether the app starts with the server |
| `GET /api/hub/search?q=`, `/api/hub/setup?name=&tag=`, `POST /api/hub/install` | Docker Hub: find an image, a suggested setup, install it |
| `GET /api/catalog`, `POST /api/catalog/ID` `{"name","values":{}}` | ready-made apps; `inputs` lists the values |
| `GET /api/disks`, `/api/disks/health?device=sdX`, `/api/parity` | disks, merged drives, RAID, SnapRAID |
| `GET /api/shares`, `/api/backups`, `/api/computers` | file sharing, backups, computers that back up to here |
| `POST /api/shares/mount` `{"path", "system"}` | Instant Mount for the user who asks only: over SMB for `mac`, over SFTP for `linux` |
| `GET /api/updater` | what has updates: Stevedore95, apps, system packages, programs and themes ; `managers` and `command` tell how this Linux is upgraded |
| `GET`, `PUT /api/settings` | send back the whole object you got, changed |
| `GET /api/recycle`, `POST /api/recycle` `{"paths"}`, `POST /api/recycle/restore`, `/delete` `{"ids"}` | the Recycle Bin. Prefer it to `rm` for files of the user; `left` in the answer lists what it couldn't take |
| `GET /api/agents`, `POST /api/agents/threads` `{"agent","access","folder","text"}`, `GET /api/agents/threads/ID` | conversations with AI agents; `POST .../ID/send` `{"text"}` goes on with one |
| `GET /api/messages`, `GET`, `POST /api/messages/channels/general` `{"text"}` | Messages, the chat of everyone on the server. Post only if the user asks for it: it appears under their name |
| `GET /api/sessions`, `DELETE /api/sessions/ID` | who is logged in where, and what runs in their terminals. Deleting one closes its windows and terminals |
| `PUT /api/agents/threads/ID/shared` `{"people":[{"user","part"}]}` | who else sees a conversation; `part` lets them write in it |
| `GET /api/users`, `/api/alerts`, `/api/network`, `/api/tailscale` | |

All of them: `internal/server/routes.go` in the source.

## Apps

An app is a folder in the apps folder (`/opt/stacks` unless changed: `stacksDir` in `/api/settings`) with `compose.yaml` and often `.env`; the project name is the folder's name. Dockge and plain `docker compose` can use the same folders. Compose projects elsewhere and single containers are shown too.

Optional block in a compose file, for how it looks on the desktop. `icon` is a name from Dashboard Icons or an https address; `port` is the port inside the container. `x-casaos` is understood too:

```yaml
x-stevedore95:
  title: My App
  icon: jellyfin
  web: { service: web, port: 8080, path: / }
```

After editing files by hand: `stevedore95 api POST /api/stacks/NAME/up`.

## Files

| Path | |
|---|---|
| `/usr/local/bin/stevedore95`, `/etc/systemd/system/stevedore95.service` | replaced by updates; change options with `systemctl edit stevedore95` |
| `/var/lib/stevedore95/` | root only: `config.json` (settings, users, shares, backups), wallpapers, sounds, and the settings of SnapRAID and Samba |
| `/opt/stevedore95/AGENTS.md` | this file |
| `/opt/stevedore95/bin/stevedore95` | on NixOS only: the program, instead of `/usr/local/bin`. The service is `stevedore95.nix` in the configuration; disks and packages belong there too |
| `/opt/stevedore95/programs/` | added programs, with the data they saved |
| `/opt/stevedore95/agents/` | `bin`: Claude Code and Codex; `work`: folders and copies of projects of conversations; `homes`: home folders of the sandbox. Don't edit or delete these by hand |
| `/var/lib/stevedore95/agents/` | the conversations |
| `/var/lib/stevedore95/messages/` | the channels and pictures of Messages |
| `.stevedore95-bin` at the top of each disk | the Recycle Bin, root only. Its items count as used space. Don't edit it by hand |
| `/etc/fstab` | lines after `# Managed by Stevedore95` are its own; `.before-stevedore95` and `.bak` next to it are copies |
| `/etc/systemd/system/stevedore95-smb.service` | its own Samba, apart from `/etc/samba`. On Fedora and its relatives also `stevedore95-wsdd.service` |
| `/etc/netplan/9?-stevedore95-*.yaml` | network settings made on the desktop |

Listens on ports 80 and 9595; if another program has one of them, only on the other. It also opens ports from 9600 to 9999 for the pages of Docker apps that are open in a window. Plain HTTP unless `-tls-cert` and `-tls-key` are set.

Users: one owner, admins (full control, terminal), limited users (only folders they were given). A web login is not a Linux account. The terminal and store apps use the Linux account `terminalUser` in `/api/settings`.

## If you run in Agents, a program of the desktop

With access to the server, you are the Linux account `terminalUser`, and `sudo` works without a password while you work. It is a stand-in that asks the service: there is no terminal, and every use is in the log. Your program ends after each answer: start long tasks as a service or container, not in the background. Work done with `sudo stevedore95` acts as the owner, so ask before you do anything that the user didn't ask for. Don't restart or update Stevedore95 itself: that ends your own work.

## Making things for it

- A program for the desktop is a folder with `stevedore95.json`: `stevedore95 programs new FOLDER`, then https://github.com/GAMER-H2/stevedore95/blob/main/docs/programs.md
- A theme is the same with a style sheet: `stevedore95 themes new FOLDER`, then https://github.com/GAMER-H2/stevedore95/blob/main/docs/themes.md
