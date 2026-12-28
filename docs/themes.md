# Themes for Stevedore95

A theme changes how the desktop looks: colours, windows, buttons, fonts, icons, the logo and the kind of Start menu. Stevedore95 comes with Windows 95 (the default), Windows XP and Windows 7 Aero, and anyone can make another one and share it as a folder on GitHub.

Admins install a theme with **Settings > Theme > Install theme...** or `sudo stevedore95 themes install ADDRESS`. Every user then picks their own in Settings > Theme. Themes use the same [addresses](programs.md#addresses) as programs.

A theme has only styles and pictures. It can't run anything, on the server or in the browser, and it can't load anything from other addresses.

## Start one

    stevedore95 themes new my-theme                 # an example with nothing but colours
    stevedore95 themes new my-theme windows-xp      # or a copy of a whole theme: windows-xp or windows-7
    stevedore95 themes check my-theme               # finds mistakes without installing
    sudo stevedore95 themes install my-theme

Install it again after a change; desktops that use it get the new look after reloading the page. The [example](../examples/themes/hotdog) and the [built-in themes](../themes) show everything explained here.

## stevedore95.json

```json
{
  "id": "midnight",
  "name": "Midnight",
  "version": "1.0",
  "author": "You",
  "description": "Dark blue, for the evening.",
  "theme": {
    "css": "theme.css",
    "icons": "icons",
    "preview": "preview.png",
    "background": "#101830"
  }
}
```

`id`, `name`, `version`, `author`, `description`, `website`, `icon` and `translations` work as they do [for programs](programs.md#stevedore95json). These are the keys of `theme`; it needs `css`, `icons` or `base`, and everything else is optional:

| Key | |
|---|---|
| `css` | the style sheet |
| `icons` | a folder with pictures that replace icons |
| `title` | a picture with the lettering of the logo, about 8 times as wide as high |
| `preview` | a picture for Settings, 600 x 378 pixels |
| `background` | the colour of the desktop, such as `#101830`. Users who picked a colour of their own keep it |
| `startMenu` | `"95"` for one list, `"xp"` or `"7"` for two columns |
| `windows` | how windows move: `"95"` (an outline while dragging, title bars that fly to the taskbar), `"xp"` (the same, but windows are dragged whole) or `"7"` (windows fade and zoom, and snap to the edges of the screen). With `"7"` the desktop also goes on under the taskbar, so that it can be see-through |
| `base` | `"windows-xp"` or `"windows-7"`: start with that theme, and change only what is different |

## Styles

Your style sheet is added to that of Windows 95, and always wins: a simple `.taskbar { }` is stronger than any rule of the desktop. So only write what should change, and start with the variables. Most of the desktop follows them.

```css
:root { --face: #203050; --text: #e0e8ff; --field: #101830; --field-text: #fff; }
```

**Sizes** are written in plain pixels, for a desktop at 100%. They grow with the size of the desktop by themselves. Lines of 1px and 2px stay that thin.

**Fonts and pictures** are files next to your style sheet: `url(fonts/mine.woff2)`. Allowed are CSS, SVG, PNG, WebP, JPEG, GIF, WOFF, WOFF2, TTF and OTF. `@import` and other addresses are left out.

### Variables

| Variable | |
|---|---|
| `--face` | windows, buttons and menus |
| `--light`, `--hi`, `--shadow`, `--dark` | the four colours of edges, light to dark. `--shadow` is also the text of what can't be used |
| `--text`, `--muted`, `--link` | text on `--face`, less important text, links |
| `--field`, `--field-text` | text fields and lists |
| `--title`, `--title-text` | title bars |
| `--select`, `--select-text` | what is selected |
| `--tip`, `--tip-text`, `--tip-line` | the small yellow hints |
| `--desk-text` | names of icons on the desktop |
| `--art` | the picture beside the steps of a wizard |
| `--button`, `--button-hover`, `--button-down` | the surface of buttons |
| `--button-edge`, `--button-edge-hover`, `--button-edge-down`, `--button-edge-default` | the edges of buttons, as a `box-shadow` |
| `--raised`, `--pressed`, `--sunken`, `--thin`, `--window` | other edges, as a `box-shadow` |
| `--edge` | how thick `--sunken` is, so that nothing covers it |
| `--round` | rounded corners of buttons |
| `--progress`, `--progress-full` | the filling of bars, and of those that are nearly full |
| `--taskbar` | the height of the taskbar |
| `--font`, `--font-mono` | fonts, used before those of the desktop |
| `--font-size`, `--line`, `--mono-font-size`, `--mono-line` | size of the letters and height of a line |
| `--smooth` | `auto` for smooth letters, `none` for pixel fonts |

Surfaces can be a colour or a gradient. `--face`, `--field`, `--light`, `--hi`, `--shadow`, `--dark` and those for text have to be colours. The desktop's own fonts are pixel fonts. If yours are smooth, also name some for Japanese, Korean and Chinese in `--font`, as the built-in themes do. Someone who picked a font in Settings > Display still gets theirs for what `--font` doesn't have.

### Parts of the desktop

| Part | |
|---|---|
| `.window` | also `.active`, `.max` and `.fixed`, and `.opening`, `.closing`, `.minimising` and `.restoring` while it does that; in it `> .title` and `> .content` |
| `.window > .title button` | `.min`, `.big`, `.restore` and `.x` |
| `.box` | message boxes and the page to log on, with a `.title` and `.main`; `.find` is the box to search in a text |
| `.taskbar` | with `.startbtn`, `.tasks`, `.task` (`.on` for the active window) and `.notify`, the corner with the clock |
| `.start` | the Start menu. In one list: `.side` and `.entries`. In two columns: `.columns`, `.head`, `.face` (`img.own` in it is the user's own picture), `.left`, `.right`, `.more`, `.foot`. `.programs` is the menu next to it |
| `.menu` | other menus |
| `.droplist` | the open list of a drop-down field, with `.option` (`.sel`, `.off`) |
| `.snap` | where a window will go when it is let go at an edge |
| `.desktop`, `.icon` | with `.pic` and `.label`; `.sel` if selected |
| `.tabs`, `.sheet` | tabs and the page below them |
| `button.default`, `button.tool` | the main button, and flat ones |
| `.toolbar`, `.status`, `.tree`, `table.list` | in windows |
| `.sunken`, `.bar > i`, `.tip`, `.note` | white boxes, progress bars, hints |
| `.sb-track`, `.sb-thumb`, `.sb-arrow` | scroll bars; inside `.wide` if horizontal, `.down` while pressed |
| `.login`, `.boot`, `.leaving` | logging on, starting and shutting down |

On a narrow screen the desktop has the classes `w760`, `w620`, `w560`, `w480` and `w420`, and on a low one `h700` and `h450`: `.w760 .taskbar .task { }`. A narrow one has all that are at least as wide as itself.

Windows fit their content again when the frame of a theme is thicker or thinner, so a title bar can have any height. Your browser's tools for developers show the names of everything else. Those may change in later versions; the variables and the parts above stay.

**Animations** of windows are CSS animations on those four classes. The desktop waits until they end, for half a second at most. `--task-x` and `--task-y` are the way from the window to its button on the taskbar:

```css
@keyframes away { to { transform: translate(var(--task-x), var(--task-y)) scale(.2); opacity: 0; } }
.window.minimising { animation: away .2s ease-in both; }
```

Programs in windows get the theme too, with the same variables and controls.

## Icons

Name a picture like the icon it replaces: `icons/computer.svg`. SVG looks best because icons are shown at 16 to 128 pixels; a PNG should have at least 64 x 64. If the drawing is too fine for menus, add a simpler one in the folder `16`: `icons/16/computer.svg`. Icons you leave out stay as they are.

`backup`, `calendar`, `computer`, `crate`, `desktop`, `disk`, `error`, `file`, `film`, `folder`, `ie`, `info`, `installer`, `link`, `logo`, `logoff`, `mines`, `network`, `newApps`, `newSecurity`, `newSelf`, `newSystem`, `notepad`, `pdf`, `picture`, `pool`, `programs`, `question`, `search`, `settings`, `share`, `shield`, `shutdown`, `sound`, `tasks`, `terminal`, `up`, `update`, `updated`, `user`, `viewer`, `warning`, `wizard`.

Icons of apps come from the apps.

## Before you share it

Try it at 100% and 150%, on a phone, and in a language with long words such as German. Look at the page to log on, the Start menu, a message box, My Computer, Settings and the Terminal.

Only use fonts, icons and pictures you may give to others. Don't copy them from Windows: they belong to Microsoft. The built-in themes were drawn for Stevedore95 and use free fonts where Tahoma and Segoe UI aren't installed.
