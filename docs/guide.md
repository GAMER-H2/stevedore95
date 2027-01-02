# Guide

- [Installing without internet](#installing-without-internet)
- [Ports and HTTPS](#ports-and-https)
- [Accounts](#accounts)
- [Sessions](#sessions)
- [Files](#files)
- [Disks](#disks)
- [File sharing](#file-sharing)
- [Backups](#backups)
- [Updates](#updates)
- [Docker apps](#docker-apps)
- [Docker apps in a window](#docker-apps-in-a-window)
- [Graphical programs](#graphical-programs)
- [Agents](#agents)
- [Messages](#messages)
- [Sounds](#sounds)
- [Phones and tablets](#phones-and-tablets)
- [NixOS](#nixos)

## Installing without internet

1. On any computer, download the installer for the server's processor:
   [Intel or AMD](https://github.com/GAMER-H2/stevedore95/releases/latest/download/stevedore95-offline-amd64.tar.gz), or
   [ARM](https://github.com/GAMER-H2/stevedore95/releases/latest/download/stevedore95-offline-arm64.tar.gz) such as a Raspberry Pi. It is about 100 MB and contains Docker.
2. Copy the file to a USB stick as it is. Nothing needs to be unpacked.
3. Put the stick into the server and find its name with `lsblk`. It is the partition with the size of your stick, such as `sdb1`.
4. Run these, with that name instead of `sdb1`:

   ```
   sudo mount -o ro /dev/sdb1 /mnt
   tar -xzf /mnt/stevedore95-offline-*.tar.gz -C ~
   sudo umount /mnt
   sudo ~/stevedore95/install.sh
   ```

A newer offline installer updates Stevedore95 in the same way. The app store needs internet, because apps are downloaded when you add them. Docker from the stick gets no updates: once the server is online, tick *Let Docker get updates* in the Setup Wizard.

If the installer says that `iptables` is missing, install that package from the USB stick or DVD of your Linux.

## Ports and HTTPS

Run `sudo systemctl edit stevedore95`, add these lines, and restart with `sudo stevedore95 restart`:

```
[Service]
ExecStart=
ExecStart=/usr/local/bin/stevedore95 -listen :9595
```

For HTTPS, add `-tls-cert FILE -tls-key FILE` to the last line, or put Stevedore95 behind an HTTPS proxy. Updates keep these changes.

Docker apps that you open in a window use ports from 9600 to 9999. Let those through if the server has a firewall.

## Accounts

The first account is the owner. Add others in Settings > Accounts.

| | Limited user | Admin | Owner |
| --- | --- | --- | --- |
| Open apps, own desktop and password | yes | yes | yes |
| Start, stop and restart apps | if allowed | yes | yes |
| Agents | in the sandbox, if allowed | yes | yes |
| Files | only folders they were given | all | all |
| Everything else on the server | no | yes | yes |
| Make or remove admins, unlock erasing disks | no | no | yes |

Admins have a terminal on the server, so only make people admins if you trust them with the whole machine.

Forgot a password? `sudo stevedore95 users` lists the names, and `sudo stevedore95 password NAME` sets a new one.

## Sessions

Close the browser whenever you like: your windows, terminals and unsaved texts are there again when you come back. Each browser has its own session, so your phone and your computer don't share windows.

- **Log Off** ends the session and closes everything in it. It asks first if something would be lost.
- If you open the desktop in a second tab, it moves there. *Use this tab* brings it back.
- Uploads need the browser to stay open, so it warns you before you close it during one. Dialogs and half-finished wizards don't come back.
- Programs and apps in windows open again, but only remember what they save themselves.
- Settings > Accounts > *Sessions* lists where you are logged in, and ends a session there. Admins see everyone's, and can turn this off or change after how many days a session that nobody came back to ends (30 at first).

## Files

**File Explorer** and the desktop work as in Windows: drag files between windows, right-click for everything else. Files on the desktop are in a folder of the server.

- <kbd>Delete</kbd> puts files into the **Recycle Bin**, or drag them onto it. Open it on the desktop or on the left of File Explorer to restore them or to delete them for good.
- **Shortcuts:** *Create Shortcut* under *More* in the right-click menu, or copy something and use *Paste Shortcut*. Dragging with <kbd>Ctrl</kbd>+<kbd>Shift</kbd> makes one too. *New > Shortcut...* also takes a web address. Opening one takes you to the original. Deleting one never deletes the original. For other computers, see [File sharing](#file-sharing).
- **Archives:** double-click a zip, 7z, rar, tar, iso, cab, deb or rpm to extract it, or right-click for *Extract*. *Compress...* makes zip, 7z, tar.gz, tar.xz and tar.zst. Some kinds need a small program on the server, which an admin is asked to install once. Archives with a password can't be opened.
- **Live folders:** an open folder shows changes at once, also those made by other users and programs. In network folders, use *Refresh* or open the folder again.
- *Copy Location* copies the path of a file or folder. *Open in > Terminal* starts a terminal in the folder.
- *Open With...* chooses the program for a file, and can remember it for all files of that kind. Notepad opens anything: files that aren't text are shown as raw data, and very large ones in parts, both only to read.
- **Preview** shows pictures, videos, music and PDFs. The arrows at the sides and the arrow keys go to the next one in the folder.
- <kbd>Shift</kbd>+<kbd>Delete</kbd> deletes them for good straight away.
- Items in the bin are deleted for good after 30 days. Change that in Settings > Server.
- Files in the bin still take space on their disk.
- Admins see everything in the bin, limited users only what they deleted.
- Network folders of other computers have no bin: the desktop asks before it deletes something for good. What other computers delete over File Sharing doesn't go to the bin either.
- On a phone or tablet, a tap opens. To choose several files, use *Select* at the bottom, then hold one of them for the menu. *Folders* shows the list of places.
- *Hide from Desktop* in the right-click menu of **My Computer**, **Internet Explorer** or **Recycle Bin** takes its icon off the desktop. Settings > Desktop brings it back.
- The progress window closes by itself when all went well. Settings > Desktop keeps it open.

**Notepad together.** If several people open the same file, they write in the same text. Everyone's cursor has the colour of their name in Messages, and the names are at the top right.

- Unsaved text shows for everyone. Anyone who may change the file can save it, for everyone. Others can only read.
- Undo takes back only what you typed yourself.
- A grey name is someone who closed the browser with the file still open. Their unsaved text is there for whoever opens the file.
- If another program changes the file, Notepad loads that. If there is unsaved text, it asks which one to keep. If the file was deleted, saving makes it again.

## Disks

Everything is in **My Computer**. What it needs (mergerfs, mdadm, SnapRAID) is installed when you first use it.

| | Space | When a disk fails | Existing files | Good for |
| --- | --- | --- | --- | --- |
| **Merged drive** ([mergerfs](https://github.com/trapexit/mergerfs)) | all of it | the files on that disk are lost | stay | using several disks as one folder |
| **Merged drive with [SnapRAID](https://www.snapraid.it)** | minus one or more disks | files come back as they were at the last nightly update | stay, except on the protection disk | films, music, photos |
| **RAID 1, 5, 6, 10** | minus one or more disks; the smallest counts | everything keeps working | erased | documents, apps, databases |

- **None of these is a backup.** A deleted file is gone from RAID at once.
- **Erasing is locked.** The owner unlocks it at the bottom of My Computer, and the name of the disk still has to be typed. Merging, mounting, sharing and backups never erase a disk.
- With SnapRAID, files added since the last update aren't protected. An update stops if many files disappeared, so that a mistake isn't made permanent.
- Mounts are lines in `/etc/fstab` marked `# Managed by Stevedore95`. The original is kept as `/etc/fstab.before-stevedore95`.
- The server starts even if a disk is missing.
- ZFS pools are shown, but not managed.

## File sharing

Open **File Sharing** in the Start menu and pick a folder. It shows how to open it on Windows, Mac and Linux. People log in with their Stevedore95 name and password, and get the folders they have on the desktop. A folder can also be open to everyone.

**Instant Mount** opens a folder in the file manager of the computer you are at: right-click a folder on the desktop or in File Explorer and choose *Instant Mount*. It works on a Mac (Finder) and on Linux (GNOME Files, Dolphin and others), and nothing has to be installed there.

1. On a Mac, it asks for your Stevedore95 password the first time, to turn on your login for file sharing.
2. The browser asks whether it may open the link. Allow it.
3. On Linux, the file manager asks whether to trust the server the first time. Allow that too, and let it remember.
4. The file manager asks for your Stevedore95 password. Let it remember it.

On Linux, one command may be needed before the first time. It is shown in the window that opens. With Chrome on KDE in Debian 13, the folder also has to be opened by hand once.

- The folder stays connected until you disconnect it or restart. To have it back at each login, add it to *Login Items* on a Mac, or to the bookmarks of the file manager on Linux.
- Only you can open it, with the rights you have on the desktop. On a Mac, the whole server is read only this way.
- Linux connects over SFTP on port 2295, which opens the first time somebody uses it. Turn it off in File Sharing. A Mac uses the same connection as shared folders. For an admin, that covers the whole disk or top folder that the folder is in, and it is listed in File Sharing, where you can stop it.
- It uses the address in the browser, so the server has to be reachable there directly, on your network or over a VPN. An address that goes through a web proxy doesn't work.

It has been tested on Debian and Arch Linux with Firefox and Chromium, but not yet on a real Mac.

**Shortcuts on other computers.** A shortcut is a small file, so deleting it never deletes the original.

| | |
| --- | --- |
| **Linux with Instant Mount** | shown as links, and open |
| **Mac** | shown as aliases. If one doesn't open, use Instant Mount on what it leads to once, so that the disk is there |
| **Linux with a shared folder, Windows** | a file ending in `.desktop`, which doesn't open |

Links made in a terminal or by other programs look like normal files and folders in a shared folder. Deleting a linked folder there deletes the files in it.

Stevedore95 runs its own Samba and leaves `/etc/samba` alone. If another Samba server is running, it asks before it takes over. Never forward ports 445 or 2295 to the internet.

## Backups

**Of this server:** pick folders, a destination and a schedule. A backup is one plain copy, or dated versions where unchanged files take no extra space. Both are normal files. A backup waits if its disk or computer isn't there.

**Of your other computers:** each gets a private space with its own login, and an alert if it hasn't backed up for a while. The steps are shown for Time Machine on a Mac, File History, Kopia and Veeam Agent on Windows, and Kopia on Linux. *Protected copies* keeps dated copies that the computer can't change. Real Macs and Windows computers haven't been tested yet.

## Updates

**Updater** looks for updates every 4 hours, or as often as you like, and installs nothing by itself.

- **Stevedore95:** your apps keep running. If the new version doesn't start, the old one comes back. Open desktops load the new version by themselves, with their windows and unsaved text. Terminals start again.
  - If others have the desktop open, you see who would be cut off, and which terminals still run something. Other admins have to agree within two minutes; the owner can go on without them. Restarting or shutting down the server asks the same.
- **Apps:** gets their newest Docker images, for up to four apps at once. One window shows how far each of them is.
- **System:** runs the package manager in a window. It goes on if you close the window. Pick another one if you have several:

  | Linux | Package managers |
  | --- | --- |
  | Debian, Ubuntu | apt, [Nala](https://github.com/volitank/nala), aptitude |
  | Fedora, AlmaLinux, Rocky Linux | dnf |
  | openSUSE | zypper |
  | Arch Linux | pacman, [paru](https://github.com/Morganamilo/paru), [yay](https://github.com/Jguer/yay) |
  | NixOS | nixos-rebuild |

- **Programs and themes:** gets them from their addresses again. Claude Code and Codex are updated here too.

## Docker apps

**Internet Explorer** is the store. Its search looks through Docker Hub as well, and needs no account there. Pick an image, check the order form and press *Install now*:

- The form is filled in from the maker's example and from the image. Read the description for anything it still needs.
- Passwords in examples are replaced with new ones.
- Anyone can put images on Docker Hub. Official ones are marked; install others only if you trust who made them.
- If an app needs several containers, such as a database, choose *Use the example* or add your own compose file.

**To change an app,** right-click it and choose *Properties*:

| Tab | |
| --- | --- |
| General | name, icon, where it opens, and *Start with the server* |
| Web pages | the pages of the app, and which one opens by default |
| Network | ports, and the network it is on |
| Folders | which folders of the server the app sees |
| Variables | its environment variables |
| Advanced | image, command, limits for memory and processor, devices, rights |

- *OK* changes the app's compose file and restarts the app if needed. If it doesn't start, the old settings come back.
- *Start with the server* counts for all containers of an app. When it is off, the app also stays off after a crash.
- Containers that weren't made from a compose file only have *General* and *Web pages*.

**Apps with several web pages:** the icon opens the default page, and its right-click menu has the others.

- Pages on other ports of the app are found by themselves while it runs.
- *Web pages* in *Properties* changes the default page, names and addresses, and adds or removes pages. Pages on the network of the server (host) have to be added there.

## Docker apps in a window

Double-clicking an app opens it in a new browser tab. To have it in a window on the desktop:

- **once:** right-click it and choose *Open in Viewer*.
- **always:** tick *Open in windows on the desktop* in Settings > Apps. It counts for everyone who uses the desktop.
- **for one app:** right-click it, choose *Properties*, and pick where it opens. This goes before the choice in Settings.

**Back** and **Forward** in the window work as in a browser, for apps on this server. They need a recent browser and the [ports](#ports-and-https) for windows.

An app may ask you to sign in once more the first time, as the browser keeps its windows and tabs apart.

If Stevedore95 is behind an HTTPS proxy, the app needs HTTPS too.

## Graphical programs

Type the name of a program in the Terminal, and its window opens on the desktop. **Viewer** lists what is running and can start programs too. Over SSH, use `stevedore95 run NAME`. The first time, the desktop offers to install what this needs.

- Programs keep running when you close the browser. Only admins see them.
- AlmaLinux and Rocky Linux 10 have no package for this, so it needs another Linux.
- 3D is slow, and programs that need Wayland won't start.
- If the desktop is open in several places, sound plays in the one you used last.
- Programs started with `sudo` are silent, unless you use `sudo --preserve-env=PULSE_SERVER`.

## Agents

**Agents** in the Start menu gives work to an AI agent and shows what it does. Each conversation has its own agent, folder and access, and goes on if you close the window.

| Agent | What you need |
| --- | --- |
| [Claude Code](https://code.claude.com/docs) | a Claude subscription or an Anthropic API key |
| [Codex](https://github.com/openai/codex) | a ChatGPT subscription or an OpenAI API key |
| Local model | [Ollama](https://ollama.com) on this server, or a server for models on another computer: enter its address in Settings > Apps |

The first time, the window offers to install the agent, set up the sandbox and sign in. Signing in opens a Terminal with an address for your browser. The sandbox and the server are signed in separately.

| Access | The agent |
| --- | --- |
| **Sandbox** | works by itself in a container. It sees only its folder and the internet, not the server, your network or Docker |
| **Ask first** | works on the server, and waits for your yes before each change and command |
| **Full access** | works on the server and asks nothing. It can use `sudo` without a password, and `stevedore95 logs` shows what it ran with it |

Only admins can give access to the server. A conversation can't move in or out of the sandbox.

**Where it works:**

- *A new folder of its own*, for questions and small things. It is deleted with the conversation.
- *A folder or project*. With Git, an agent in the sandbox always gets a copy on its own branch; others do if you tick it.
- *This server*, for Docker apps, programs for the desktop and finding problems.

**Changes** shows what the agent changed in a Git project. Commit it, then merge it into your project, push it, or open a pull request. *Save branch* only puts the branch into your project.

**Open with** goes on with the same folder elsewhere: a Terminal, the agent's own program, VS Code, Cursor or Zed on your computer over SSH, or [T3 Code](https://t3.codes) if it is installed on the server. Work from the sandbox can only be opened in the last ones after merging it, or as a branch in T3 Code.

**Local models** come from the server in Settings > Apps. An admin can use another one for a single conversation: choose it below *Agent* when you start, or click *Server* below the messages later.

- You can write the next message while the agent works. It gets it afterwards.
- Conversations are your own. To show one to others, right-click it in the list and choose *Share...*. For each person, pick *View*, or *Take part* to let them write too. Limited users can only take part in sandboxed conversations, in folders they may change.
- Archive conversations you want to keep out of the way: right-click one in the list.
- Limited users can use the sandbox if you allow it in Settings > Accounts. They sign in with their own subscription.
- NixOS can't run these programs by themselves, so only the sandbox works there.

## Messages

Everyone with an account on the server writes to each other in **Messages**. All channels are open to everyone. *#general* is always there, and anyone can add more.

| Write | For |
| --- | --- |
| `:cool:` | an emoji. The smiley below the text shows all of them |
| `@Olive` | the attention of a user |
| `@opus` followed by a request | an answer from an agent |
| `!` | a link to a file or folder: choose it in the window that opens. In French, only at the start of a line |
| `[Films](/DATA/Films)` | the same link, written by hand. Only those who can open the folder on the desktop can open the link |
| `**bold**`, `*italic*`, `` `code` ``, lists | Markdown |

- Right-click a message to reply in a thread, pin or delete it. Pinned messages and threads are listed above the channel.
- Paste a picture or add one with the button. Pictures become small, at most 128 pixels wide or high. GIFs still move.
- Enter sends the message, Shift+Enter starts a new line. On a phone, use *Send*.

**Agents** answer those who can use them in the Agents program. Their names are orange for Claude, green for Codex and purple for local models. Write `@claude` or `@codex` for the usual model, or the exact name of a model.

- An agent gets the text after its name, and what it was asked and answered in that channel or thread in the last 3 days. It sees no other messages. *Settings* changes the number of days.
- If it works on the server, it only gets what admins asked it, not what limited users did.
- It asks before it does anything. Click *Allow*, or answer *yes* or *no*. Only the one who wrote to it can answer.
- Ask for something longer in a thread of your own, and it opens a conversation in Agents.
- For admins, agents work on the server if they are signed in there. For everyone else they work in the sandbox.

**Settings** in the window has a compact view, the icon in the taskbar, what it tells you about, notifications of the browser, and the colour of your name. Browsers only allow notifications on [HTTPS](#ports-and-https) pages.

## Sounds

Stevedore95 comes without sounds. Add your own in Settings > Sounds, or a whole folder with `sudo stevedore95 sounds FOLDER`. Files with the classic Windows names, such as `DING.WAV`, are matched to events by themselves.

## Phones and tablets

- Tap once to open something. Hold your finger on it for its menu, which the right mouse button opens on a computer.
- In the Terminal, move the text with your finger. Hold a word to copy it, and tap a link to open it.
- The keys that a phone doesn't have are below the Terminal, and below graphical programs that fill the screen. Ctrl, Alt, Shift and Super stay down for the next key, also one of the phone's own keyboard. **Fn** shows the function keys.
- In graphical programs, holding your finger is a right click.

## NixOS

NixOS sets up services from its configuration, so there is a module instead of the installer:

1. Get it: `sudo curl -fLo /etc/nixos/stevedore95.nix https://raw.githubusercontent.com/GAMER-H2/stevedore95/main/packaging/nixos.nix`
2. Add `./stevedore95.nix` to `imports` in `/etc/nixos/configuration.nix`.
3. Run `sudo nixos-rebuild switch`.
4. Run `sudo stevedore95 logs` for the setup code, and type the server's address into a browser.

It turns on Docker, opens the firewall for the desktop and file sharing, and installs all tools. Stevedore95 updates itself in the Updater as on any other Linux.

Disks and merged drives have to be in `fileSystems` in your configuration. My Computer shows them, but can't change them.
