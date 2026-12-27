<img src="web/public/icon.svg" width="64" height="64" alt="">

# Stevedore95

A web desktop for a home server, styled like Windows 95. It runs directly on Linux as one program and manages Docker apps, files and disks.

- **Desktop:** every container is a shortcut. Double-click to open its web page in a new tab; right-click for start, stop, log, terminal, compose file and updates.
- **Internet Explorer:** an app store with 35 ready-made apps. You can also paste your own compose file.
- **File Explorer:** browse, upload, download, edit, copy and move files anywhere on the server. Notepad colours most programming and markup languages, and Preview shows pictures, videos and PDFs and plays audio.
- **My Computer:** format and mount disks, and join them into [mergerfs](https://github.com/trapexit/mergerfs) pools.
- **Terminal**, **System Monitor** and **Settings**, with live stats in the taskbar.
- **Windows:** move them as an outline or with their contents, tile them automatically, and control them from the keyboard. Shortcuts use Alt+Shift by default (Alt+Shift+C centres, Alt+Shift+Enter maximises); change them in Settings > Keyboard.
- **Wallpapers and screen savers:** pictures, animated GIFs and MP4 or WebM videos, uploaded or picked from the server, with optional effects such as bouncing bubbles, a DVD logo and flying toasters on top. Each user has their own.
- **Start search:** open the Start menu and type, or press Alt+Shift+Space, to find programs, apps, settings and actions, or to work out a sum. Right-click a program to pin it to the taskbar.
- **System sounds:** bring your own files. Add them in Settings > Sounds, or run `sudo stevedore95 -sounds FOLDER`. Files with the classic Windows names, such as `DING.WAV`, are matched to events automatically.
- **Minesweeper**, with best times shared between users.

Each app is a normal folder with a `compose.yaml` and `.env`, in `/opt/stacks` by default. That is also where Dockge keeps them, so existing Dockge stacks appear by themselves and both programs can be used side by side. Names, icons and ports in compose files from CasaOS are understood too.

> **Status: early.** Disks are view-only unless you turn changes on (see [Disks](#disks)). Formatting, mounting and pools have only been tested against a simulated server, so try them on a machine or VM without important data first.

## Install

Needs Linux with systemd (made for Ubuntu 22.04 or newer) and Docker with the compose plugin.

Build on any machine with Go and Node.js:

    make release

Copy `release/stevedore95.tar.gz` to the server, then:

    tar -xzf stevedore95.tar.gz
    cd stevedore95
    sudo ./install.sh

Type the server's address into a browser, such as `http://192.168.0.10`, its Tailscale address or its Tailscale name, and enter the setup code to create the first account. No port is needed. Port 9595 works too, and is the way in if another program already has port 80. Change this with `-listen` in the service's `ExecStart`. Run the same steps with a newer build to update. `uninstall.sh` removes the program and leaves your apps, disks and settings alone.

Forgot a password? This prints a new one, and works while the service is running:

    sudo stevedore95 -list-users
    sudo stevedore95 -reset-password NAME

## Accounts

The first account is the **owner**. Everyone else starts as a limited user, unless the owner makes them an admin.

| | Limited user | Admin | Owner |
|---|---|---|---|
| Open apps, see the server's load, own desktop settings and password | yes | yes | yes |
| Start, stop and restart apps | if allowed | yes | yes |
| Files | only folders they were given, read-only or read and write | all | all |
| Install, change and remove apps; logs; terminal; disks; processes; power; server settings | no | yes | yes |
| Add, change and delete limited users | no | yes | yes |
| Make or remove admins, hand over the owner role | no | no | yes |

There is always exactly one owner. The role can only be handed to an admin. Admins have a terminal on the server, so only make people admins if you trust them with the whole machine.

## Security

Every admin controls the whole server: the program runs as root. Keep it on your home network or a VPN, and don't forward its port to the internet. Traffic is plain HTTP unless you add `-tls-cert` and `-tls-key` to `ExecStart` or put it behind an HTTPS proxy.

## Disks

You can browse every mounted disk. Formatting, mounting, unmounting and pools are refused until you add `-disk-changes` to `ExecStart` (`sudo systemctl edit --full stevedore95`) and restart the service. When they are on:

- Mounts are written to `/etc/fstab`, marked `# Managed by Stevedore95`. Other lines are not changed. The original file is kept as `/etc/fstab.before-stevedore95`, and the last version as `/etc/fstab.bak`.
- If a mount fails, `fstab` is put back.
- A missing disk doesn't stop the server from starting. Docker waits for the disks at startup.
- Empty mount folders are write-protected (`chattr +i`), so apps can't fill the system disk while a data disk is missing.
- Disks that are mounted, in `fstab`, or part of ZFS, RAID, LVM or LUKS can't be formatted.
- A mergerfs pool is not a backup.

## Development

    make demo    # the desktop with simulated disks and Docker; log in as admin / password
    make test

`make demo` works on a Mac. Its Terminal is a real shell on your own machine.

| Folder | Contents |
|---|---|
| `cmd/stevedore95` | the program |
| `internal` | server code, one package per feature |
| `internal/fakehost` | the simulated server used by tests and the demo |
| `web` | the desktop (Svelte) |
| `catalog` | store apps, one compose file each |

To add a store app, copy a file in `catalog`, edit its `x-stevedore95` block, and run `make test check-catalog`.
