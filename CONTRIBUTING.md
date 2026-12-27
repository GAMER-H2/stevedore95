# Changing Stevedore95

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
|---|---|
| German | Sie; Arbeitsplatz, Kennwort |
| Spanish | usted; Mi PC |
| French | vous; Poste de travail |
| Japanese | です/ます; マイ コンピュータ |
| Korean | 합니다; 내 컴퓨터 |
| Chinese | 您; 我的电脑 |

For another language, add a file to `web/src/lang` and its name in `web/src/lib/i18n.ts` and `internal/store/users.go`.

## Before a commit

`make test` runs all checks. `make demo` shows the desktop with a simulated server.
