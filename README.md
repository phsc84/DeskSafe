# DeskSafe

Small, fast everyday tools for Windows, in the spirit of PowerToys: one
executable, no installer, no account, no telemetry. The interface is a local
web page served by the executable itself and shown in an Edge app window;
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

- Native Open and Save dialogs; originals are never modified, results are
  written atomically, *Show in Explorer* after each job.
- Drag and drop: PDFs dropped on the window go to the shown page.
- Keyboard: `Alt+0` all tools, `Alt+1`–`Alt+9` tools, `/` search, `Ctrl+O` open/add, `Ctrl+S` primary
  action, in tables `Del`, `Alt+↑`/`Alt+↓`, `Ctrl+A`, Shift/Ctrl+click;
  `Alt` + underlined letter for every button.

**Compression levels**

| Level | Effect |
|---|---|
| Lossless | Dedupe fonts/images, drop unused objects, recompress streams, object streams. Visually identical. |
| Medium (default) | + JPEG images re-encoded at q75, max 2400 px longest side |
| High | + JPEG images re-encoded at q55, max 1600 px longest side |

### Command line

`DeskSafe-cli.exe` offers the PDF operations for scripting:

```
desksafe-cli pdf merge    -o out.pdf a.pdf b.pdf c.pdf
desksafe-cli pdf sort     --order "3,1,2,4-" in.pdf      (or --reverse)
desksafe-cli pdf delete   --pages "2,5-7,last" in.pdf
desksafe-cli pdf compress --level lossless|medium|high in.pdf
desksafe-cli pdf info     *.pdf
```

## How it works

`DeskSafe.exe` listens on `127.0.0.1` (random port), creates a session
token, and opens `msedge --app=…` (or the default browser). The token
travels in the URL fragment and is required on every API call; the server
also checks `Host` and `Origin` (DNS rebinding), sends a strict CSP, and
only ever hands the page random handles for files, never paths. The
process ends when the window closes. Details: [docs/SPEC-webui.md](docs/SPEC-webui.md).

## Build

Requires Go 1.27. On Windows:

```
go mod tidy
.\build.ps1        # vet, test, build dist\DeskSafe.exe and dist\DeskSafe-cli.exe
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
cmd/desksafe-cli/    command line
internal/server/     HTTP server, security, handles, jobs (tested)
internal/dialog/     native Open/Save dialogs, Explorer (Windows)
internal/launch/     Edge app window / default browser
internal/pdf/        PDF operations (pdfcpu + own JPEG recompression)
internal/fsutil/     atomic writes, output naming
web/                 the interface (HTML, CSS, JS modules) and its tests
winres/              manifest, icon, version info
docs/                SPEC-webui.md, SPEC-pdf.md
```

## License

DeskSafe is licensed under the GNU General Public License v3.0; see
[LICENSE](LICENSE). `internal/dialog` follows code from
[RestoreSafe](https://github.com/phsc84/RestoreSafe), also GPL-3.0.

PDF parsing and writing: [pdfcpu](https://github.com/pdfcpu/pdfcpu) (Apache-2.0).
