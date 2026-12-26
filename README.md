<img src="web/public/icon.svg" width="64" height="64" alt="">

# Stevedore95

A web desktop for a home server, styled like Windows 95. It runs directly on Linux as one program and manages Docker apps, files and disks.

- **Desktop:** every container is a shortcut. Double-click to open its web page in a new tab; right-click for start, stop, log, terminal, compose file and updates.
- **Internet Explorer:** an app store with 35 ready-made apps. You can also paste your own compose file.
- **File Explorer:** browse, upload, download, edit, copy and move files anywhere on the server.
- **My Computer:** format and mount disks, and join them into [mergerfs](https://github.com/trapexit/mergerfs) pools.
- **Terminal**, **System Monitor** and **Settings**, with live stats in the taskbar.

Each app is a normal folder with a `compose.yaml` and `.env`, in `/opt/stacks` by default. That is also where Dockge keeps them, so existing Dockge stacks appear by themselves and both programs can be used side by side. Names, icons and ports in compose files from CasaOS are understood too.

> **Status: first draft.** The disk, boot and installer features have only been tested against a simulated server, not on real Linux. Try them on a machine or VM without important data first.

## Install

Needs Linux with systemd (made for Ubuntu 22.04 or newer) and Docker with the compose plugin.

Build on any machine with Go and Node.js:

    make release

Copy `release/stevedore95.tar.gz` to the server, then:

    tar -xzf stevedore95.tar.gz
    cd stevedore95
    sudo ./install.sh

Open the address it prints and enter the setup code. Run the same steps with a newer build to update. `uninstall.sh` removes the program and leaves your apps, disks and settings alone.

Forgot the password?

    sudo systemctl stop stevedore95
    sudo stevedore95 -reset-password
    sudo systemctl start stevedore95

## Security

Whoever logs in controls the whole server: the program runs as root. Keep it on your home network or a VPN, and don't forward its port to the internet. Traffic is plain HTTP unless you add `-tls-cert` and `-tls-key` to `ExecStart` or put it behind an HTTPS proxy.

## Disks

- Mounts are written to `/etc/fstab`, marked `# Managed by Stevedore95`. Other lines are not changed. The original file is kept as `/etc/fstab.before-stevedore95`, and the last version as `/etc/fstab.bak`.
- If a mount fails, `fstab` is put back.
- A missing disk doesn't stop the server from starting. Docker waits for the disks at startup.
- Empty mount folders are write-protected (`chattr +i`), so apps can't fill the system disk while a data disk is missing.
- Disks that are mounted, in `fstab`, or part of ZFS, RAID, LVM or LUKS can't be formatted.
- A mergerfs pool is not a backup.

## Development

    make demo    # the desktop with simulated disks and Docker; password: password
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
