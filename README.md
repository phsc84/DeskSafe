# DeskSafe

Small, fast everyday tools for Windows, in the spirit of PowerToys: one
executable, no installer, no account, no telemetry. The interface is a local
web page served by the executable itself and shown in a Chrome app window
(Google Chrome is required);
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
| **Edit pages** | Open a PDF, move, rotate, reverse or delete pages, then *Save as…*, or save only the selected pages. Bookmarks, attachments and forms stay; nothing of a deleted page remains in the file. Nothing is written until you save. |
| **Compress** | Make one or several PDFs smaller: lossless optimization, or JPEG re-encoding (medium/high). |
| **Archive (PDF/A)** *(experimental)* | Convert a PDF, or a whole folder of them, to PDF/A-2b for long-term storage, with Ghostscript compiled to WebAssembly. Shows what the conversion will change before it runs, checks the result, can be cancelled. Hidden until its tests are done: start with `-experimental` or set `DESKSAFE_EXPERIMENTAL=1`. Details: [docs/SPEC-pdfa.md](docs/SPEC-pdfa.md). |

### Images *(experimental)*

Hidden until tested with real iPhone photos: start with `-experimental` or
set `DESKSAFE_EXPERIMENTAL=1`. Details: [docs/SPEC-images.md](docs/SPEC-images.md).

| Page | What it does |
|---|---|
| **Convert** | Turn iPhone HEIC, WebP and other pictures (JPEG, PNG, GIF, BMP, TIFF) into JPEG or PNG, also whole folders. |
| **Resize** | Shrink pictures in proportion by a percentage of the longer side. |
| **Compress** | Make pictures smaller by saving them again as JPEG (quality 85, 75 or 60). |

All three take many pictures at once, write next to each original or into a
chosen folder (never overwriting: `name (1).jpg`), turn pictures upright,
keep the colour profile and all EXIF/XMP metadata (GPS can be removed), and
can be cancelled. HEIC is read by DeskSafe's own HEIF reader in Go, with the
HEVC tiles decoded by libde265 as WebAssembly.

### Previews

The image pages can show their files as thumbnails instead of a list, and
with `-experimental` so can **Edit pages** and **Merge**: drag
pages into order, press `Enter` for a large view. PDF pages are drawn by the
embedded Ghostscript inside its sandbox. Nothing is stored on disk. Details:
[docs/SPEC-preview.md](docs/SPEC-preview.md).

### Whole folders *(experimental)*

Archive (PDF/A) and Convert have a switch **Files / Folder**. A folder run
goes through all subfolders, writes next to each original or mirrors the
folders elsewhere, keeps the file dates, skips what is already converted (so
a second run continues a cancelled one), and ends with a summary and a CSV
report.

**Delete originals** is off until it has been tested with real files; start
with `-experimental-delete` to try it, on copies. An original is deleted only
after its own output was written and checked, and stays whenever the
conversion lost something. It goes to the Recycle Bin; on drives without one
(network shares) it is deleted permanently, but only after a second
confirmation. Details: [docs/SPEC-folders.md](docs/SPEC-folders.md).

### Files

| Page | What it does |
|---|---|
| **Rename** | Bulk rename of files and folders with a live preview, as flexible as PowerToys PowerRename: plain or regular-expression search, name and/or extension, capitalization, counters, random values, file dates. Checked again before anything changes; never replaces an existing file; **Undo** for the last rename. |

- Native Open and Save dialogs; the PDF tools never modify originals, results are
  written atomically, *Show in Explorer* after each job. Rename changes names in
  place, after the preview.
- Drag and drop: files dropped on the start page ask for the tool; PDFs dropped on the window go to the shown PDF page (Rename needs the dialogs: browsers don't reveal where dropped files are).
- Keyboard: `Alt+0` all tools, `Alt+1`–`Alt+9` tools, `/` search, `Ctrl+O` open/add, `Ctrl+S` primary
  action, `Ctrl+Z`/`Ctrl+Y` undo and redo in Merge and Edit pages, in tables `Del`, `Alt+↑`/`Alt+↓`, `Ctrl+A`, Shift/Ctrl+click;
  `Alt` + underlined letter for every button.

### Passwords *(experimental)*

Hidden until tested with a real export: start with `-experimental`.
Details: [docs/SPEC-passwords.md](docs/SPEC-passwords.md).

| Page | What it does |
|---|---|
| **Proton Pass export** | Read an encrypted Proton Pass export offline, for when Proton can't be reached: search, details, reveal and copy single secrets, current 2FA codes. Read-only. |

Make the export in Proton Pass's settings, encrypted with a passphrase;
unencrypted exports are refused. The file is decrypted in the window; `DeskSafe.exe`
never gets the passphrase or anything decrypted, and nothing decrypted is
written to disk. A copied secret is cleared from the clipboard after 30 s, and
the page locks itself after 5 minutes without input. What this can't protect
against: malware on this PC, people or programs looking at the screen, and
Windows clipboard history (Win+V), which keeps a copy if it is switched on.
Memory can't be wiped reliably, so parts may reach the page file. Keep the
passphrase somewhere that doesn't need Proton Pass.

### Audio *(experimental)*

Hidden until tested with real music files: start with `-experimental`.
Details: [docs/SPEC-audio.md](docs/SPEC-audio.md).

| Page | What it does |
|---|---|
| **Clean up tags** | Tidy the tags of MP3 and FLAC files, as foobar2000 does: trim spaces, remove empty and repeated values, standard field names, split track numbers, remove chosen fields, pictures or binary frames; choose the tag types (ID3v2.3 or 2.4, APEv2, ID3v1; ID3 and APE inside FLAC are removed); smallest file without padding. A preview shows every change first. |
| **ReplayGain** | Measure each file's loudness (EBU R 128) and write track gain and peak; or remove them. |
| **Edit tags** | Change fields and cover of one or many files at once, number tracks. |

The audio tools change the files themselves, but never the audio: each file is
written anew next to the original, read back and checked (same audio bytes,
the intended tags) before it replaces it, keeping its creation date and
attributes. **Undo** puts the files of the last run back byte for byte.


**Compression levels**

| Level | Effect |
|---|---|
| Lossless | Dedupe fonts/images, drop unused objects, recompress streams, object streams. Visually identical. |
| Medium (default) | + JPEG images re-encoded at q75, max 2400 px longest side |
| High | + JPEG images re-encoded at q55, max 1600 px longest side |

## How it works

`DeskSafe.exe` listens on `127.0.0.1` (random port), creates a session
token, and opens an app window (`--app=…`) in Google Chrome, which is required (without
it DeskSafe says so and ends); TidySafe uses the same rule. The token
travels in the URL fragment and is required on every API call; the server
also checks `Host` and `Origin` (DNS rebinding), sends a strict CSP, and
only ever hands the page random handles for files, never paths. The
process ends when the window closes. Details: [docs/SPEC-webui.md](docs/SPEC-webui.md).

The window opens where you last closed it: size, position and maximized
state are kept in `%LOCALAPPDATA%\DeskSafe\settings.json`. The browser runs
the window with its own profile in `%LOCALAPPDATA%\DeskSafe\Chrome`.
Deleting the folder resets all of it; nothing else is stored.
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
cd web/e2e; npm ci; npm test         # optional, needs Node and Chrome
go run ./cmd/passview/build           # once: the password viewer, embedded by the next build
go run ./cmd/desksafe -no-browser    # prints the URL to open
go run ./cmd/desksafe -experimental  # also shows tools that aren't released yet
go run ./cmd/desksafe -experimental-delete  # and Delete originals in folder runs
```

CI (`.github/workflows/ci.yml`) runs vet and the Go and JS tests on Linux,
and `build.ps1` on Windows; the Windows job keeps `DeskSafe.exe` with its
licence files as an artifact.

### Third-party WebAssembly modules

Ghostscript and libde265 are compiled to WebAssembly in DeskSafe's own
forks ([wazero-ghostscript](https://github.com/phsc84/wazero-ghostscript),
[wazero-libde265](https://github.com/phsc84/wazero-libde265)) and embedded
from `third_party/`; [wazero](https://wazero.io) runs them, without CGo,
DLLs or files unpacked to disk. To update one:

```
third_party/update.sh ghostscript v0.2.0   # downloads, checks SHA-256
go test ./...
```

Rules for the forks, updates and security: [docs/SPEC-thirdparty.md](docs/SPEC-thirdparty.md).

The interface is plain HTML/CSS/JS in `web/`, embedded with `go:embed`; no
npm, no build step.

`cmd/desksafe/rsrc_windows_*.syso` (manifest, icon, version info) are
generated from `winres/` and committed. To regenerate:

```
go run github.com/tc-hib/go-winres@latest make --in winres/winres.json --out cmd/desksafe/rsrc --arch amd64
```

## Layout

```
cmd/desksafe/        entry point: server, browser, lifecycle
internal/server/     HTTP server, security, handles, jobs (tested)
internal/dialog/     native Open/Save dialogs, Explorer (Windows)
internal/launch/     Chrome app window, window placement
internal/settings/   settings.json in %LOCALAPPDATA%\DeskSafe
internal/pdf/        PDF operations (pdfcpu + own JPEG recompression)
internal/rename/     bulk rename: name checks, safe execution, folder listing
internal/fsutil/     atomic writes, output naming, rename without replacing
internal/pdfa/       Archive (PDF/A): analysis, Ghostscript conversion, checks
internal/heif/       HEIC reader (iPhone): container in Go, tiles via libde265
internal/img/        image tools: decoding, orientation, metadata, batch engine
internal/preview/    previews of pictures and PDF pages: cache, queue
internal/ghostscript/ the shared Ghostscript module and its sandbox
internal/folderrun/  folder runs: scan, run, deleting originals, report
internal/recycle/    Recycle Bin, drives without one, sleep prevention (Windows)
internal/wasmrt/     wazero runtime shared by the WebAssembly modules
third_party/         embedded WebAssembly modules (Ghostscript, libde265)
web/                 the interface (HTML, CSS, JS modules) and its tests
winres/              manifest, icon, version info
docs/                SPEC-webui.md, SPEC-pdf.md, SPEC-pdfa.md, SPEC-images.md, SPEC-folders.md,
                     SPEC-preview.md, SPEC-thirdparty.md, PLAN.md
```

## License

DeskSafe is licensed under the GNU General Public License v3.0; see
[LICENSE](LICENSE). `internal/dialog` follows code from
[RestoreSafe](https://github.com/phsc84/RestoreSafe), also GPL-3.0.

PDF parsing and writing: [pdfcpu](https://github.com/pdfcpu/pdfcpu) (Apache-2.0).
WebAssembly runtime: [wazero](https://github.com/tetratelabs/wazero) (Apache-2.0).

### Third-party code and patents

All third-party code and its licences are listed in
[THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES); a build puts it and the
licence texts into `dist\licenses`.

To convert PDFs to PDF/A, DeskSafe includes Ghostscript (AGPL-3.0), compiled
to WebAssembly from [phsc84/wazero-ghostscript](https://github.com/phsc84/wazero-ghostscript).
The release notes name the exact version and link its source code. DeskSafe
checks converted files for the most important PDF/A requirements, but it is
not a certified validator. If you need proof of conformance, check the file
with [veraPDF](https://verapdf.org).

For reading HEIC pictures from the iPhone, DeskSafe includes
libde265 (LGPL-3.0), compiled to WebAssembly from
[phsc84/wazero-libde265](https://github.com/phsc84/wazero-libde265). HEIC
pictures use the HEVC (H.265) codec, which may be covered by patents in some
countries. DeskSafe is free, non-commercial software and does not grant any
patent licence. Whether you need one depends on where you live and how you
use the software; that is your responsibility.

For measuring loudness, DeskSafe includes the decoders libFLAC (BSD) and
mpg123 (LGPL-2.1), compiled to WebAssembly from
[phsc84/wazero-libflac](https://github.com/phsc84/wazero-libflac) and
[phsc84/wazero-mpg123](https://github.com/phsc84/wazero-mpg123).

Security fixes in the included libraries are shipped in a new DeskSafe
release as soon as they are available. Please use the latest release.
