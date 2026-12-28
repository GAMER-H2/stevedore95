# <picture><source media="(prefers-color-scheme: dark)" srcset="docs/logo/title-dark.svg"><img src="docs/logo/title.svg" width="420" alt="Stevedore95"></picture>

A web desktop for a home server, styled like Windows 95. It runs directly on Linux as one program and manages Docker apps, files and disks.

- **Setup Wizard:** opens on a new server and helps with what usually comes after installing Linux: getting online with a cable or Wi-Fi, a fixed address, Docker, Tailscale, disks, updates, the time zone, a name on your network, SSH and automatic security updates. It checks the server first and only shows what isn't done yet. You find it later under Start > Programs.
- **Desktop:** every container is a shortcut. Double-click to open its web page in a new tab; right-click for start, stop, log, terminal, compose file and updates. It is also a folder for your own files, `~/Desktop` of the terminal account. If that folder already existed, it is `~/Desktop_stevedore95` instead.
- **Internet Explorer:** an app store with 35 ready-made apps. You can also paste your own compose file.
- **File Explorer:** folders in tabs or in windows of their own; browse, upload (also whole folders, by dragging them in), download, edit, copy and move files anywhere on the server. Drag files between windows, folders and the desktop: they move on the same disk and are copied to another one, Ctrl always copies and Shift always moves. Notepad colours most programming and markup languages, and Preview shows pictures, videos and PDFs and plays audio.
- **My Computer:** disks and their health, [merged drives](#disks), RAID, formatting and mounting. A setup wizard suggests a layout for your disks and says what would be erased.
- **File Sharing:** open folders of the server on Windows, Mac and Linux computers, on your network or over a VPN.
- **Backups:** copy folders to another disk, a USB drive or another computer on a schedule, and give your other computers a place to back up to.
- **Remote access:** install [Tailscale](https://tailscale.com), sign in and manage the connection in Settings, to reach the server from anywhere. An existing setup is picked up as it is.
- **Disk Protection:** [SnapRAID](https://www.snapraid.it), so that a failed disk doesn't mean lost files.
- **Alerts:** failing or missing disks, failed backups and more, on the desktop and, if you like, on your phone or by email.
- **Updater:** new versions of Stevedore95, of your Docker apps and of the server's packages, in one place.
- **Terminal** and **Settings**, with live stats in the taskbar and a clock that can show seconds, the day and the date (Settings > Display).
- **Windows:** move them as an outline or with their contents, tile them automatically, and control them from the keyboard. Shortcuts use Alt+Shift by default (Alt+Shift+C centres, Alt+Shift+Enter maximises); change them in Settings > Keyboard.
- **Any screen:** zoom in with the browser, or pick a size in Settings > Display. Text, icons and lines are redrawn on whole pixels, so they stay sharp.
- **Languages:** English (UK and US), German, Spanish, French, Japanese, Korean and Simplified Chinese, with pixel fonts to match. Each user picks their own in Settings > Display; by default it follows the browser. There is also Wingdings.
- **Wallpapers and screen savers:** pictures, animated GIFs and MP4 or WebM videos, uploaded or picked from the server, with optional effects such as bouncing bubbles, a DVD logo and flying toasters on top. Each user has their own.
- **Start search:** open the Start menu and type, or press Alt+Shift+Space, to find programs, apps, settings and actions, or to work out a sum. Right-click a program to pin it to the taskbar.
- **System sounds:** bring your own files. Add them in Settings > Sounds, or run `sudo stevedore95 -sounds FOLDER`. Files with the classic Windows names, such as `DING.WAV`, are matched to events automatically.
- **Calendar:** click the clock for the month or the whole year, with the time in another time zone next to the server's.
- **Programs from others:** give Program Installer the address of a program and it is added to the Start menu. [Making one](docs/programs.md) takes a folder with a page or a command, and a small file that describes it.
- **Themes:** Windows 95, Windows XP and Windows 7 Aero, each with its own windows, Start menu, icons, fonts and way of moving windows. Every user picks one in Settings > Theme, and a picture for the Start menu in Settings > Accounts. Admins can install more by their address, and [making one](docs/themes.md) takes a style sheet and, if you like, some icons.
- **Minesweeper**, with best times shared between users.

Each app is a normal folder with a `compose.yaml` and `.env`, in `/opt/stacks` by default. That is also where Dockge keeps them, so existing Dockge stacks appear by themselves and both programs can be used side by side. Names, icons and ports in compose files from CasaOS are understood too.

> **Warning: the disk features have only been tested on virtual disks.** That covers merged drives, RAID, SnapRAID, formatting, backups, restoring and file sharing. They were tested in virtual machines, including pulled disks and power cuts, but not on real drives. There is no guarantee that they work right or that you won't lose data. Keep a separate copy of anything you can't lose.
>
> Backups from a real Mac (Time Machine) and a real Windows computer haven't been tried either. The space they use was only tested from Linux.

## Install

Run this on the server:

    curl -fsSL https://raw.githubusercontent.com/GAMER-H2/stevedore95/main/get.sh | sh

It installs the newest release, and Docker if that is missing. It needs Linux with systemd (made for Ubuntu 22.04 or newer) on a 64-bit Intel, AMD or ARM processor.

Type the server's address into a browser, such as `http://192.168.0.10`, its Tailscale address or its Tailscale name, and enter the setup code to create the first account. No port is needed. Port 9595 works too, and is the way in if another program already has port 80. `uninstall.sh` removes the program and leaves your apps, files, disks and settings alone.

### Without internet: from a USB stick

This installs Stevedore95 and Docker on a server that isn't online.

1. On any computer, download the installer for the server's processor: [Intel or AMD](https://github.com/GAMER-H2/stevedore95/releases/latest/download/stevedore95-offline-amd64.tar.gz), or [ARM](https://github.com/GAMER-H2/stevedore95/releases/latest/download/stevedore95-offline-arm64.tar.gz) such as a Raspberry Pi. It is about 100 MB.
2. Copy the file to a USB stick as it is. The stick doesn't have to be empty, and nothing needs to be unpacked or burned.
3. Put the stick into the server, and find its name with `lsblk`. It is the partition with the size of your stick, such as `sdb1`.
4. Run these on the server, with that name instead of `sdb1`:

       sudo mount -o ro /dev/sdb1 /mnt
       tar -xzf /mnt/stevedore95-offline-*.tar.gz -C ~
       sudo umount /mnt
       sudo ~/stevedore95/install.sh

The app store still needs internet, because apps are downloaded when you add them. Docker from the stick doesn't get updates. Once the server is online, tick *Let Docker get updates* in the Setup Wizard, or run the one-line installer above: it replaces that Docker with the normal packages and keeps your apps.

Ubuntu Server and Debian have everything else that is needed. Only minimal systems may lack the package `iptables`; the installer says so before it changes anything.

A newer version of the offline installer updates Stevedore95 in the same way.

### After installing

To use other ports, run `sudo systemctl edit stevedore95` and add these lines. Changes made this way are kept when Stevedore95 is updated.

    [Service]
    ExecStart=
    ExecStart=/usr/local/bin/stevedore95 -listen :9595

Forgot a password? This sets a new one, also while the service is running:

    sudo stevedore95 users
    sudo stevedore95 password NAME

## Updates

Open **Updater** in the Start menu. It looks for updates after the server starts and every 4 hours, or as often as you like, and installs nothing by itself. Symbols next to the clock show what has updates: Stevedore95, an app, the system, or a shield if there are security updates.

- **Stevedore95** comes from the [releases on GitHub](https://github.com/GAMER-H2/stevedore95/releases). The desktop is gone for a few seconds; your apps keep running. If the new version doesn't keep running, the old one is put back. Running `install.sh` of a newer release works too.
- **Apps** get their newest Docker images.
- **System** upgrades run in a terminal window with the package manager you pick: apt, [Nala](https://github.com/volitank/nala) or aptitude. If you close the window or lose the connection, the upgrade goes on, and you can open it again.

## Graphical programs

A server has no screen, but you can still use a graphical Linux program on it: type its name in the Terminal, and its window opens on the desktop. **Viewer** (Start > Programs) lists what is running and can start programs too. Over SSH, `stevedore95 run COMMAND` does the same.

The first time, the desktop offers to install the packages `xvfb`, a screen that only exists in memory, and `pulseaudio`, the same for sound. Both only run while a program uses them. Typing, the mouse, menus, several windows, sound and copying text work. 3D is slow because there is no graphics card behind it, and programs that need Wayland won't start. Programs run as the terminal account and keep running when you close the browser. Only admins see them.

Sound plays in the browser, about a twentieth of a second late on a home network, for programs that use PulseAudio, ALSA or SDL. Its volume is the slider in Settings > Sounds; muting the system sounds there doesn't silence programs. If the desktop is open in several places, only the one you used last plays. Programs started with `sudo` are silent, unless you use `sudo --preserve-env=PULSE_SERVER`.

Copying from a program to your computer needs a key press or a click right after it, because browsers want that.

## Command line

`stevedore95` also controls the desktop's service from a terminal or over SSH. `stevedore95 help` lists everything; the main ones are:

    stevedore95 status                 # load, apps, updates and alerts
    stevedore95 apps                   # also: apps start|stop|restart|update|logs NAME
    stevedore95 containers             # every Docker container and the app it belongs to
    sudo stevedore95 update            # installs a new version; "update check" only looks
    sudo stevedore95 restart           # also start and stop; apps keep running
    stevedore95 run gimp               # shows a graphical program on the desktop
    stevedore95 viewer                 # the graphical programs that are open
    stevedore95 programs               # also: programs install|update|remove, and new to make one
    stevedore95 themes                 # the same for themes
    stevedore95 logs -f
    sudo stevedore95 doctor            # looks for common problems

Root can do everything. The account the desktop's terminal uses can look around without `sudo`; other accounts can't do anything. `--json` gives output for scripts.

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

Every admin controls the whole server: the program runs as root. Keep it on your home network or a VPN such as Tailscale (Settings > Tailscale), and don't forward its port to the internet. Traffic is plain HTTP unless you add `-tls-cert` and `-tls-key` to `ExecStart` (see [Install](#install)) or put it behind an HTTPS proxy.

## Disks

Everything here is in **My Computer**. The programs it needs (mergerfs, mdadm, SnapRAID, Samba, rsync) are installed from Ubuntu when you first use them.

**Erasing is locked.** Formatting a disk and creating, repairing or removing a RAID array are refused until the server's owner allows them at the bottom of My Computer. After that, the name of each disk still has to be typed. Merging, mounting, sharing and backups never erase a disk, so they work straight away.

Which layout suits you:

| | Space | When a disk fails | Existing files | Good for |
|---|---|---|---|---|
| **Merged drive** ([mergerfs](https://github.com/trapexit/mergerfs)) | all of it | the files on that disk are lost, the rest stays | stay | using several disks as one folder |
| **Merged drive with SnapRAID** | minus one or more disks | files are rebuilt, as they were at the last nightly update | stay, except on the protection disk | films, music, photos |
| **RAID 1, 5, 6, 10** | minus one or more disks, smallest disk counts | everything keeps working | erased | documents, apps, databases |

- New files on a merged drive go to the disk with the most free space. You can change that, and you can merge a folder of each disk instead of whole disks. If the same file is on several disks, you are told before merging.
- SnapRAID's limits: files added since the last update aren't protected. It can only bring back as many failed disks as there are protection disks. If you delete files on several disks, some can't be brought back. An update stops if many files disappeared, so that a mistake isn't made permanent.
- **None of these is a backup.** A deleted file is gone from RAID at once.
- ZFS pools are shown, but not managed.

How mounts are handled:

- They are written to `/etc/fstab`, marked `# Managed by Stevedore95`. Other lines are not changed. The original file is kept as `/etc/fstab.before-stevedore95`, and the last version as `/etc/fstab.bak`. If a mount fails, `fstab` is put back.
- A missing disk doesn't stop the server from starting. Docker waits for the disks at startup.
- Empty mount folders are write-protected (`chattr +i`), so apps can't fill the system disk while a data disk is missing.
- Disks that are mounted, in `fstab`, or part of ZFS, RAID, LVM or LUKS can't be formatted.

## File sharing

Shared folders use SMB, which Windows, macOS, Linux, phones and TVs understand. Users log in with their Stevedore95 name and password, and limited users get the folders and rights they have on the desktop. A folder can also be opened to everyone without a password. Sharing the whole server is possible for admins, and read-only unless you change that.

Stevedore95 runs Samba with its own settings and doesn't touch `/etc/samba`. If another Samba server is already running, it asks before taking over. SMB belongs on your home network or a VPN: never forward port 445 to the internet.

## Backups

**Of this server:** pick folders, a destination and a schedule. A backup is either one plain copy or dated versions, where unchanged files take no extra space. Both are normal files that you can open without Stevedore95. A backup waits if its disk or computer isn't there, and refuses to run if the original disk is missing, so an empty folder never replaces a good copy.

**Of your other computers:** each one gets a private space with its own login, an optional size limit and an alert if it hasn't backed up for a while. The computer starts its own backups, whenever it can reach the server. Stevedore95 shows the steps for Time Machine on a Mac, for File History, Kopia and Veeam Agent on Windows, and for Kopia on Linux. "Protected copies" keeps dated copies of such a space that the computer itself can't change.

## Development

    make release # builds release/stevedore95.tar.gz; needs Go and Node.js
    make demo    # the desktop with simulated disks and Docker; log in as admin / password
    make test
    make publish VERSION=v1.2.3 NOTES="What is new"    # puts a release on GitHub, where the Updater finds it

`make demo` works on a Mac. Its Terminal is a real shell on your own machine.

| Folder | Contents |
|---|---|
| `cmd/stevedore95` | the program |
| `internal` | server code, one package per feature |
| `internal/fakehost` | the simulated server used by tests and the demo |
| `web` | the desktop (Svelte) |
| `catalog` | store apps, one compose file each |
| `docs/programs.md`, `examples/programs` | how others can add programs to the desktop |
| `docs/themes.md`, `examples/themes` | how others can make themes |
| `themes` | the built-in themes; their icons and fonts are made by `scripts/themes` |

The pixel fonts in `web/src/ui/fonts` are made by `scripts/fonts/make.py` and `more.py`; the top of those files says how to run them.

[CONTRIBUTING.md](CONTRIBUTING.md) explains how texts are translated; every change comes with its translations.

To add a store app, copy a file in `catalog`, edit its `x-stevedore95` block, and run `make test check-catalog`.
