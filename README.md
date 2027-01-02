# <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logo/title-dark.svg"><img src="docs/logo/title.svg" width="420" alt="Stevedore95"></picture>

A web desktop for your home server that looks and works like Windows 95. It runs on
Linux as a single program and manages Docker apps, files and disks.

> [!WARNING]
> **This project is completely AI coded.** Every line, including the tests and this
> README, was written by an AI (Claude). Stevedore95 runs as root and can format disks,
> so be cautious: look through the code before you trust it. Disks, RAID, backups and
> file sharing have **only been tested on virtual disks**, so keep a separate copy of
> anything you can't lose. Only Ubuntu has been tested on a real server, the other
> systems in virtual machines, and ARM not at all. Phones and tablets were only simulated,
> and agents were tested without real Claude and OpenAI accounts.

## Install

You need a 64-bit Intel, AMD or ARM processor and Linux with systemd: Debian, Ubuntu,
Fedora, AlmaLinux, Rocky Linux, openSUSE, Arch Linux or [NixOS](docs/guide.md#nixos).

**On the server:**

```
curl -fsSL https://raw.githubusercontent.com/GAMER-H2/stevedore95/main/get.sh | sh
```

This also installs Docker if it is missing. Then type the server's address into a browser
and enter the setup code that was shown.

**Without internet**, from a USB stick: see
[Installing without internet](docs/guide.md#installing-without-internet).

**From source**, with Go 1.27 or newer and Node.js:

```
git clone https://github.com/GAMER-H2/stevedore95.git
cd stevedore95
make release
sudo release/stevedore95/install.sh
```

To uninstall, run `uninstall.sh` from the [release](https://github.com/GAMER-H2/stevedore95/releases/latest)
with `sudo`. Your apps, files, disks and settings stay.

## What it does

| Feature | Description |
| --- | --- |
| **Apps** | A shortcut for every Docker container, a store with 35 apps and all of Docker Hub, settings for each app, and your own compose files |
| **Files** | Browse, upload, edit, copy, preview, compress and extract files, with tabs, shortcuts, drag and drop, and a Recycle Bin. Several people can write in the same text at once |
| **Disks** | Health, formatting, merged drives (mergerfs), RAID and SnapRAID, with a wizard |
| **File Sharing** | Folders of the server on Windows, Mac and Linux computers, with *Instant Mount* to open one on a Mac or Linux computer at once |
| **Backups** | To another disk or computer on a schedule, and from your other computers to the server |
| **Alerts** | Failing disks, failed backups and more, on the desktop, your phone or by email |
| **Updater** | Stevedore95, apps, system packages, programs and themes in one place |
| **Remote access** | Set up and manage [Tailscale](https://tailscale.com) |
| **Setup Wizard** | Network, Docker, disks, updates and security for a new server |
| **Terminal, Task Manager** | A shell, live graphs, and every process and container |
| **Viewer** | Graphical Linux programs in windows on the desktop, with sound, and the pages of Docker apps too |
| **Agents** | Claude Code, Codex and local models work on your projects or the server, in a sandbox or with full access |
| **Messages** | Channels for everyone on the server, with threads, emojis and pictures. Write @ and the name of an agent to ask it something |
| **Accounts** | Limited users see only the folders you give them. Windows and terminals stay open when you close the browser |
| **Themes** | Windows 95, XP and 7 Aero, wallpapers (also videos), screen savers and sounds |
| **Programs** | Add [programs](docs/programs.md) and [themes](docs/themes.md) others made, or make your own |

There is also a calendar, Minesweeper, automatic window tiling and a search in the Start
menu. The desktop speaks English, German, Spanish, French, Japanese, Korean, Chinese and
Wingdings.

## Use

Double-click an icon to open an app, and right-click it for everything else. On a phone
or tablet, tap it, or hold your finger on it. Most things are in the Start menu: open it
and type to search.

There is also a command for SSH and scripts:

| Command | What it does |
| --- | --- |
| `stevedore95 status` | Show load, apps, updates and alerts |
| `stevedore95 apps` | List apps (`apps start`, `stop`, `restart`, `update` or `logs NAME` to control one) |
| `stevedore95 update` | Install a new version (`update check` only looks) |
| `stevedore95 run NAME` | Open a graphical program on the desktop |
| `stevedore95 password NAME` | Set a new password for a user |
| `stevedore95 doctor` | Look for common problems |

`stevedore95 help` lists the rest. Most commands need `sudo`.

For disks, sharing, backups, accounts and other ports, see the [guide](docs/guide.md).

## Good to know

- **Keep it off the internet.** Admins control the whole server, and traffic is plain
  HTTP. Use it at home or over a VPN such as Tailscale.
- It uses port 80, and 9595 in case another program has that one.
- Formatting and RAID are locked until the owner allows them in My Computer.
- Nothing updates by itself. Symbols next to the clock show when something can.
- Each app is a folder with a `compose.yaml` in `/opt/stacks`, so
  [Dockge](https://github.com/louislam/dockge) can manage the same apps.
- An agent with full access can do anything on your server, also by mistake. The sandbox is
  the safer choice.
- AI agents that work on your server find instructions in `/opt/stevedore95/AGENTS.md`.
- Programs that others made run on your server. Only add those you trust.

To change Stevedore95 itself, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Licence

Copyright (C) 2026 GAMER-H2. Stevedore95 is free software under the
[GNU General Public License, version 3](LICENSE): use, change and share it, and publish
the source of any changed version you pass on under the same licence. It comes with no
warranty. The [examples](examples) for programs and themes are in the public domain
([CC0](examples/LICENSE)). The fonts, libraries and emojis in it have
[their own licences](licenses). Not affiliated with Microsoft.
