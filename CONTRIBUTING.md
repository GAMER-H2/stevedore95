# Changing Stevedore95

You need Go, Node.js and `make`.

```
make demo       # the desktop with simulated disks and Docker; log in as admin / password
make test       # all checks; run it before each commit
make release    # builds release/stevedore95.tar.gz and the offline installers
make publish VERSION=v1.2.3 NOTES="What is new"    # puts a release on GitHub, where the Updater finds it
```

`make demo` also works on a Mac, and `go run ./dev/fakehost -data FOLDER` keeps what you did for the next start. Its Terminal is a real shell on your own machine.

## Layout

| Folder | Contents |
| --- | --- |
| `cmd/stevedore95` | the program: `main.go` picks the command line or the service, `service.go` puts the service together |
| `internal/server` | the API, one file for each part; `routes.go` lists every address |
| `internal/cli` | the `stevedore95` command, which asks the service through a socket |
| `internal/packages` | the package managers of each Linux, and the names of packages there |
| `internal/*` | what the server can do, one package for each part. They don't know about the API |
| `internal/docker` | containers and compose files; `setup.go` reads and changes one service of a file and leaves the rest as it was written |
| `internal/agents` | AI agents: `claude.go` and `codex.go` speak to their programs, `sandbox.go`, `egress.go` and `root.go` limit or allow what they reach, `chat.go` lets them answer in Messages |
| `internal/messages` | channels, threads and pictures of Messages. An emoji is a GIF in `web/src/apps/messages/emojis`, and its file name is its name |
| `internal/desks` | the session of each browser: its windows, terminals and who is there |
| `internal/docs`, `internal/watch` | texts that several people write in; folders that tell when something in them changes |
| `internal/fakehost`, `dev/fakehost` | the simulated server for tests and the demo |
| `web/src/desktop` | the desktop itself: icons, taskbar, Start menu, window frames, logging on |
| `web/src/apps` | what is inside the windows, one folder for each part |
| `web/src/ui` | controls that windows share, icons, and the style of Windows 95 |
| `web/src/lib` | everything without a look of its own; `windows`, `look`, `viewer` and `i18n` have folders |
| `web/src/lang` | translations |
| `themes` | the built-in themes; `scripts/themes` makes their icons and fonts |
| `catalog` | store apps, one compose file each |
| `examples` | what `stevedore95 programs new` and `themes new` start from |
| `packaging` | installers, the service, and the guide for AI agents on a server |
| `scripts/fonts` | makes the pixel fonts in `web/src/ui/fonts` |

## Adding things

- **A window:** a component in `web/src/apps`, one line in `web/src/apps/index.ts`, and one with its title, icon and size in `web/src/lib/windows/apps.ts`. Then `openOnce('name')` opens it. To have it in the Start menu, add it to `web/src/lib/programs.ts`. It comes back after the browser was closed if it sets `win.keep` to a function that returns its props, or has `lasting: true` in `apps.ts` if they never change.
- **A setting:** a field in `Settings` or `Prefs` (one for each user) in `internal/store`, in `web/src/lib/types.ts`, and in the fitting tab in `web/src/apps/settings`. The form is saved as a whole.
- **An address of the API:** a line in `internal/server/routes.go`. `api` is for admins, `anyone` for every user; check a limited user's folders with `allow`.
- **Something slow:** start it with `s.Jobs.Start`, and follow it in the desktop with `follow`.
- **Another Linux, or a tool from its packages:** `internal/packages`. Nothing else may know about apt, dnf and so on.
- **Commands on the server** go through `run.Runner`, so that `internal/fakehost` can play the server in tests.
- **A store app:** copy a file in `catalog`, change its `x-stevedore95` block, and run `make test check-catalog`.
- **A theme** that comes with Stevedore95: a folder in `themes`, made as [docs/themes.md](docs/themes.md) says.

## Licence

Stevedore95 is under the [GPL, version 3](LICENSE), and so is what you add to it. Only `examples` is in the public domain ([CC0](examples/LICENSE)), so that others can build on it freely. A new library or font needs a licence that fits, and its text in `licenses` (`libraries.txt` for what is compiled in).

## Texts and translations

Everything the desktop shows exists in every language, so a change that adds or alters a text also updates `web/src/lang`. Tests fail until it does.

1. Write the text in British English where it is used:
   - desktop: `` t`Copy` `` or `` t`Copy ${name}` ``. If a word means different things in different places, put a mark in front: `` t`#taskbar Start` ``.
   - server: a normal Go text or error. The desktop translates it when it shows it (`tr`).
   - catalogue: in the app's compose file.
2. Run `npm run lang` in `web` (it also needs Go). It takes out texts that are gone and writes the new ones to `web/lang-todo.json`.
3. Fill that file in and run `npm run lang` again. It checks the values such as `{0}` and moves everything to `web/src/lang`.

`npm run lang -- --check` only looks. The `en-US` file lists just the texts that differ from British English.

The server's texts are found by reading its source (`go run ./dev/texts`). When that finds something nobody sees, or misses a text put together while running, correct it in `dev/texts/texts.txt`.

The command line, logs, and messages by email or to a phone are only in English.

| Language | Style |
| --- | --- |
| German | Sie; Arbeitsplatz, Kennwort |
| Spanish | usted; Mi PC |
| French | vous; Poste de travail |
| Japanese | です/ます; マイ コンピュータ |
| Korean | 합니다; 내 컴퓨터 |
| Chinese | 您; 我的电脑 |

For another language, add a file to `web/src/lang` and its name in `web/src/lib/i18n/languages.ts` and `internal/store/users.go`.
