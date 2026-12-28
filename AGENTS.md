# Working on Stevedore95

- Read [CONTRIBUTING.md](CONTRIBUTING.md) first: it has the layout of the code and how to add things.
- Run `make test` before each commit. `make demo` shows the desktop with simulated disks and Docker.
- A change that adds or alters a text includes the translations in all languages: `cd web && npm run lang`, fill in `lang-todo.json`, run it again.
- This repository is public: no private data, host names or addresses, and no files from Microsoft (sounds, fonts, icons).
- Never try disk, network or installer changes on a real server. Tests use `internal/fakehost`; anything beyond that belongs in a virtual machine with virtual disks.
- The desktop looks and behaves like Windows 95, and the other themes like their own Windows. Sizes in CSS and code are design pixels, see `web/src/lib/look/scale.ts`.

## Wording and behaviour of the desktop

- Menu items are in Title Case, buttons and labels in sentence case. An item or button that asks something before it acts ends in `...`.
- One place for each job. All updates are installed in Updater, all settings are in Settings; other windows only open them (`openSettings(tab, section)`).
- On touch screens, holding a finger is the right mouse button and one tap opens (`web/src/lib/touch.ts`). Larger sizes for fingers are in the `.touch` rules of `web/src/ui/win95.css`; nothing may change for a mouse.
- Settings has few tabs. Add a section to the tab it belongs to rather than a new tab.
- Short, plain British English. No jargon where a common word works.

## Documents

| File | For | Contents |
| --- | --- | --- |
| `README.md` | people deciding and installing | see below |
| `docs/guide.md` | people using it | short instructions for each part |
| `docs/programs.md`, `docs/themes.md` | people making something | only how to make it |
| `CONTRIBUTING.md`, `AGENTS.md` | people and agents changing the code | |
| `packaging/server-agents.md` | AI agents on a server that runs Stevedore95 | becomes `/opt/stevedore95/AGENTS.md`; update it when commands, addresses or paths change |

The README keeps the design it shares with [pint](https://github.com/GAMER-H2/pint) and [PintPour](https://github.com/GAMER-H2/PintPour):

- In this order: logo and name, two lines on what it is, the `[!WARNING]` that it is AI coded, Install, What it does, Use, Good to know, Licence.
- Short sentences and tables. *What it does* has one line for each part of the desktop: extend a line before adding one.
- It says what something does and how to use it. No design decisions, no reasons, no history or changes, nothing about development.
- Longer explanations go to `docs/guide.md`.
- The warning stays, with what hasn't been tested on real hardware.
