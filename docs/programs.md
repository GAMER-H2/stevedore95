# Programs for Stevedore95

Anyone can make a program and share it as a folder on GitHub. Others add it with **Program Installer** (Start > Programs), or with `sudo stevedore95 programs install ADDRESS`.

A program is a folder with a file called `stevedore95.json` that says what it is. It can be

- a **window** on the desktop: a web page, on its own or with a service behind it;
- a command in a **terminal** window;
- a **graphical** Linux program, whose windows appear through the Viewer.

A folder can also be a [theme](themes.md), which changes the look of the desktop.

## Start one

    stevedore95 programs new my-program       # a working example to change
    stevedore95 programs check my-program     # finds mistakes without installing
    sudo stevedore95 programs install my-program

Installing it again replaces the old version and keeps what it saved. The [examples](../examples/programs) are a page that saves notes, a page with a service and an install script, a terminal program and a graphical one.

## stevedore95.json

```json
{
  "id": "folder-sizes",
  "name": "Folder Sizes",
  "version": "1.0",
  "description": "Shows what takes up the space in a folder.",
  "icon": "icon.png",
  "window": { "page": "page/index.html", "width": 400, "height": 320 },
  "packages": ["python3"],
  "install": "install.sh",
  "service": "python3 service.py"
}
```

| Key | |
|---|---|
| `id` | needed: 2 to 30 lower-case letters, digits and dashes. It must stay the same between versions |
| `name`, `version` | needed |
| `author`, `description`, `website` | shown before installing |
| `icon` | a PNG or SVG in the folder; 32 x 32 pixels looks right |
| `words` | more words for the Start search |
| `translations` | `{ "de": { "name": "...", "description": "..." } }` for `de`, `es`, `fr`, `ja`, `ko`, `zh`, `en-US` |
| `window` | `page`, and optionally `width`, `height` (of the page, in pixels) and `"fixed": true` if it can't be resized |
| `terminal` | or: a command that runs in a terminal window |
| `graphical` | or: a command that opens windows of its own |
| `packages` | packages of Ubuntu or Debian that are installed first |
| `install`, `uninstall` | scripts in the folder |
| `service` | a command that is kept running for the page |
| `users` | `"all"` lets limited users open it too; otherwise only admins can. For programs with a `window` |
| `root` | `true` runs everything as root. Only ask for this if there is no other way |

Exactly one of `window`, `terminal` and `graphical` is needed, or `theme` for a [theme](themes.md). A program needs no files besides `stevedore95.json` if a package has everything:

```json
{ "id": "gimp", "name": "GIMP", "version": "1", "packages": ["gimp"], "graphical": "gimp" }
```

## Scripts, commands and services

They run in the program's folder, as the account the Terminal of Stevedore95 uses, unless `root` is set. `install` is the place to build things: compile, `npm ci`, `python3 -m venv .venv` and so on. If it fails, nothing is installed, and the old version comes back. It can't ask questions, and it can't use `sudo`; use `packages` for packages.

| Variable | |
|---|---|
| `PROGRAM_DIR` | the program's folder. It is replaced by updates |
| `DATA_DIR` | for everything that should stay. It is only deleted if the user says so |
| `PROGRAM_ID`, `PROGRAM_VERSION`, `STEVEDORE95_VERSION` | |
| `OLD_VERSION` | only in `install`: the version that is replaced, or empty |
| `SOCKET` | only in the service: the Unix socket to listen on |

The service answers HTTP on the socket in `$SOCKET`. If it can't use one, write `"service": { "command": "...", "port": true }` and listen on `127.0.0.1` and the port in `$PORT`; other programs on the server can reach that too. The service starts with Stevedore95 and is started again if it ends. `stevedore95 programs logs NAME` shows what it printed.

Requests from the page carry the headers `X-Stevedore95-User` (percent-encoded), `X-Stevedore95-User-Id` and `X-Stevedore95-Admin` (`yes` or `no`). They can be trusted when they come through the socket.

## The page

Add this first, and the page looks like the desktop, with the same buttons, lists and fonts, at any size and in every theme. Use its variables for colours of your own, such as `var(--field)` and `var(--field-text)`:

```html
<script src="/stevedore95.js"></script>
```

Use normal HTML and plain pixels. These classes help: `row` and `col`, `grow`, `sunken` for a white box, `tabs`, `status`, `bar` for progress, `form` for labels next to fields, `<table class="list">`, `<fieldset>`, and `<button class="default">`.

The script also makes `stevedore95`:

| | |
|---|---|
| `await stevedore95.ready` | `{ id, name, version, language, locale, user, admin }` |
| `.title(text)`, `.resize(width, height)`, `.close()` | the window |
| `await .alert(text, title)`, `await .confirm(text, title)`, `await .prompt(text, value, title)` | message boxes. `prompt` gives `null` for Cancel |
| `await .load(key)`, `await .save(key, value)` | keeps up to 1 MB of JSON values for each user |
| `.fetch(path, options)`, `.socket(path)` | `fetch` and `WebSocket` for the program's service |
| `.open(address)` | a web page in a new tab, or a folder of the server such as `/srv` in the File Explorer (admins) |
| `.beforeClose = async () => true` | return `false` to keep the window open, for example for unsaved work |

The page runs in a frame of its own. It can't see the desktop, the user's login or other programs, so `localStorage` and cookies don't work there: use `load` and `save`. Every file in the folder of `page` can be read by those who can open the program, so keep secrets out of it.

## Addresses

- `https://github.com/you/your-program`, or a folder in it: `https://github.com/you/programs/tree/main/clock`
- a `.tar.gz` or `.zip` file on any website
- any other Git repository, if Git is installed on the server
- a folder on the server, such as `/home/you/clock`

If an archive or repository has several programs, add the folder: `https://example.com/programs.zip#clock`.

A user sees the scripts, packages and commands before anything runs, and is told which account they run as. New versions aren't installed by themselves: "Look for a New Version" in Settings > Apps gets the program from its address again.
