# DeskSafe

Small, fast everyday tools for Windows, in the spirit of PowerToys: one
executable, no installer, no account, no telemetry. The interface is a local
web page served by the executable itself and shown in a browser app window
(Chrome or Edge);
nothing is loaded from the internet and your files never leave the PC.

*DeskSafe is the working name.*

## Features

The start page lists every tool by category, with search (`/` or
`Ctrl+K`); click a tool to open it. The sidebar keeps every tool one click
away, and each tool page has a breadcrumb back. All of it is generated from
one registry, `web/js/tools.js`: a new tool is one entry there plus its page.

### PDF

| Page | What it does |
|---|---|
| **Merge** | Combine PDFs: add files (or drop them on the window), set the order, merge. |
| **Sort and delete pages** | Open a PDF, move pages (up, down, top, bottom), reverse, delete, then *Save as…*. Nothing is written until you save. |
| **Compress** | Make a PDF smaller: lossless optimization, or JPEG re-encoding (medium/high). |

### Files

| Page | What it does |
|---|---|
| **Rename** | Bulk rename of files and folders with a live preview, as flexible as PowerToys PowerRename: plain or regular-expression search, name and/or extension, capitalization, counters, random values, file dates. Checked again before anything changes; never replaces an existing file; **Undo** for the last rename. |

- Native Open and Save dialogs; the PDF tools never modify originals, results are
  written atomically, *Show in Explorer* after each job. Rename changes names in
  place, after the preview.
- Drag and drop: PDFs dropped on the window go to the shown PDF page (Rename needs the dialogs: browsers don't reveal where dropped files are).
- Keyboard: `Alt+0` all tools, `Alt+1`–`Alt+9` tools, `/` search, `Ctrl+O` open/add, `Ctrl+S` primary
  action, in tables `Del`, `Alt+↑`/`Alt+↓`, `Ctrl+A`, Shift/Ctrl+click;
  `Alt` + underlined letter for every button.

**Compression levels**

| Level | Effect |
|---|---|
| Lossless | Dedupe fonts/images, drop unused objects, recompress streams, object streams. Visually identical. |
| Medium (default) | + JPEG images re-encoded at q75, max 2400 px longest side |
| High | + JPEG images re-encoded at q55, max 1600 px longest side |

## How it works

`DeskSafe.exe` listens on `127.0.0.1` (random port), creates a session
token, and opens an app window (`--app=…`) in Chrome, else Edge, else the
default browser; TidySafe uses the same rule. The token
travels in the URL fragment and is required on every API call; the server
also checks `Host` and `Origin` (DNS rebinding), sends a strict CSP, and
only ever hands the page random handles for files, never paths. The
process ends when the window closes. Details: [docs/SPEC-webui.md](docs/SPEC-webui.md).

The window opens where you last closed it: size, position and maximized
state are kept in `%LOCALAPPDATA%\DeskSafe\settings.json`. The browser runs
the window with its own profile in `%LOCALAPPDATA%\DeskSafe\Chrome` or
`…\Edge`. Deleting the folder resets all of it; nothing else is stored.
**Settings file** at the bottom of the sidebar shows the file in Explorer.

## Build

Requires Go 1.27. On Windows:

```
go mod tidy
.\build.ps1        # vet, test, build dist\DeskSafe.exe
```

Development on any platform (native dialogs are Windows-only):

```
go test -race ./...
node --test web/test/*.test.mjs      # optional, needs Node
go run ./cmd/desksafe -no-browser    # prints the URL to open
```

The interface is plain HTML/CSS/JS in `web/`, embedded with `go:embed`; no
npm, no build step.

`cmd/desksafe/rsrc_windows_*.syso` (manifest, icon, version info) are
generated from `winres/` and committed. To regenerate:

```
go run github.com/tc-hib/go-winres@latest make --in winres/winres.json --out cmd/desksafe/rsrc --arch amd64,arm64
```

## Layout

```
cmd/desksafe/        entry point: server, browser, lifecycle
internal/server/     HTTP server, security, handles, jobs (tested)
internal/dialog/     native Open/Save dialogs, Explorer (Windows)
internal/launch/     browser app window (Chrome, Edge, default), window placement
internal/settings/   settings.json in %LOCALAPPDATA%\DeskSafe
internal/pdf/        PDF operations (pdfcpu + own JPEG recompression)
internal/rename/     bulk rename: name checks, safe execution, folder listing
internal/fsutil/     atomic writes, output naming, rename without replacing
web/                 the interface (HTML, CSS, JS modules) and its tests
winres/              manifest, icon, version info
docs/                SPEC-webui.md, SPEC-pdf.md
```

## License

DeskSafe is licensed under the GNU General Public License v3.0; see
[LICENSE](LICENSE). `internal/dialog` follows code from
[RestoreSafe](https://github.com/phsc84/RestoreSafe), also GPL-3.0.

PDF parsing and writing: [pdfcpu](https://github.com/pdfcpu/pdfcpu) (Apache-2.0).
