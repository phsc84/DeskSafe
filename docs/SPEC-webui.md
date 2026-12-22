# Specification: DeskSafe local web interface

| | |
|---|---|
| Status | Version 1 (2026-12-05), implemented. Replaces the earlier native Win32 window (SPEC-gui, removed). |
| Builds on | [SPEC-pdf.md](SPEC-pdf.md): what the PDF operations do (unchanged) |
| Name | "DeskSafe" is the working name; the final name is open (section 10). |

## 0. How to use this document

- **Requirement IDs** (`AR-1`, `SEC-2`, `DLG-3`, `UI-4`, `MG-1`, …) identify testable requirements. Reference them in commits, tests and questions.
- **Text wins over wireframes.** Wireframes show layout, content and states, not pixels.
- **Behavior of the tools does not change.** The PDF operations are specified in SPEC-pdf.md; the interface calls them, it never reimplements them.
- **Security requirements (section 4) are not optional.** A local web server is reachable by every process on the machine and, without the safeguards, by websites. No feature may weaken section 4.
- **Ask when something is unclear.** Decisions are in section 10.

## 1. Purpose and scope

**Goal:** many small everyday tools (PDF first, later images, text, data) in one lean, offline Windows program. It should be as quick to extend as a web app, but without a hosted server, without telemetry and without downloading code at run time.

**In scope (v1):** the application shell, the dashboard (6.0a), the security model, native file dialogs, the three PDF pages: Merge (6.1), Edit pages (6.2), Compress (6.3), and Rename (6.4) for files and folders. Behind `-experimental`: the category Audio with Clean up tags, ReplayGain and Edit tags ([SPEC-audio.md](SPEC-audio.md)), Archive (PDF/A) ([SPEC-pdfa.md](SPEC-pdfa.md)) and the category Images with Convert, Resize and Compress ([SPEC-images.md](SPEC-images.md)), both Archive and Convert also for whole folders ([SPEC-folders.md](SPEC-folders.md)).

**Out of scope, permanently:** network access beyond `127.0.0.1`, telemetry, analytics, external resources (fonts, CDNs), an installer, background processes after the window is closed. Local data is limited to `%LOCALAPPDATA%\DeskSafe` (AR-7).

Previews of pages and pictures: [SPEC-preview.md](SPEC-preview.md).

**Not offered (yet):** more tool families, Explorer context menu, cancelling a running job, macOS/Linux builds (the design allows them; native dialogs are Windows-only in v1).

## 2. How it works

```
 DeskSafe.exe                                        Browser (app window)
 ┌─────────────────────────────────────────┐        ┌──────────────────────────┐
 │ HTTP server 127.0.0.1:<random port>     │◀──────▶│ Web interface (embedded) │
 │  · static web interface (go:embed)      │  HTTP  │  HTML/CSS/JS, no build   │
 │  · JSON API, token-protected            │        │  step, no framework      │
 │ Jobs → internal/pdf (pdfcpu)            │        └──────────────────────────┘
 │ Native dialogs (IFileOpen/SaveDialog)   │
 │ Temp folder for dropped files           │
 └─────────────────────────────────────────┘
```

- **AR-1** One executable, no runtime dependencies besides a browser. The web interface is embedded with `go:embed`; nothing is loaded from the internet.
- **AR-2** On start the exe binds `127.0.0.1` on a random free port, creates a random 256-bit session token, and opens the interface in an app window (`--app=<url>`), window size 1000 × 720 DIP or the saved window (AR-7):
  **Google Chrome only** (`chrome.exe`), found via `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths` (HKLM, then HKCU). Without Chrome the start ends with a message box (AR-6): "DeskSafe needs Google Chrome: install it from google.com/chrome". No fallback to Edge or the default browser (decision 3): one browser means no fallback code, less testing and no behavior differences between browsers, and a new Edge profile signs in to the Windows Microsoft account by itself and turns on sync, while the default browser is often the user's own synced Edge.

  Chrome gets its own profile (`--user-data-dir=%LOCALAPPDATA%\DeskSafe\Chrome`, `--no-first-run --no-default-browser-check --disable-extensions`). When the window appears, DeskSafe (which skips windows of other instances: they have the app ID already) gives it an app ID of its own (`DeskSafe`) with the relaunch command, name and icon (the exe's icon), through the window's property store: Chrome builds an app window's icon from a small favicon and enlarges it, which looks blurry on the taskbar (tested with SVG, ICO and PNG page icons, 2026-12-19); with the app ID the taskbar shows DeskSafe's own icon (TidySafe C90). The own profile is required: a running browser would take the window over and ignore size and position. It also keeps the user's extensions out of the page. TidySafe's PC app (`tidysafe-pc`, TidySafe SPEC §20.7.1) uses the same browser rule (Chrome only) and own profile, with a copy of `internal/launch` without the window place (AR-7); a change here is made to that copy too (decision 13).
- **AR-3** The token reaches the page only in the URL **fragment** (`/#t=<token>`), which browsers never send to servers or put in `Referer`. The page moves it to `sessionStorage` and removes it from the address bar (`history.replaceState`).
- **AR-4** Several instances may run at the same time, each with its own port and token. No single-instance logic in v1.
- **AR-5** Lifecycle: the exe ends when
  - the page reports closing (`pagehide` → `fetch('/api/bye', {keepalive: true})`; not `sendBeacon`, which can't send the token header) and doesn't come back within 10 s (a reload comes back), or
  - no request has arrived for 3 minutes (the page sends `/api/ping` every 20 s; the margin covers background-tab timer throttling). Only running time counts: Go's clock on Windows goes on while the PC sleeps, when the page can't ping. The window report (AR-7) doesn't count as a sign of the page, since it may arrive after the goodbye,
  
  and in both cases no job is running. Before exiting, it deletes its temp folder (DND-3). There is no Quit command: closing the window is quitting.
- **AR-6** A console window never appears (`-H windowsgui`). Start errors (e.g. Chrome not found) show in a native message box. TidySafe's PC app does the same for errors before its tray icon exists.
- **AR-7** The app window opens where it was last closed:
  - The page reports its place (`screenX`, `screenY`, `outerWidth`, `outerHeight` in DIPs, and whether it is maximized: outer size ≥ `screen.avail*`) to `POST /api/window`, checked once a second because browsers have no move event, sent only on change, and once more on `pagehide` (`keepalive`) so a move in the last second isn't lost. While maximized it reports the last normal bounds with `maximized: true`.
  - The exe writes each report to `%LOCALAPPDATA%\DeskSafe\settings.json` at once (atomic write; not with `-no-browser`), not on exit: the exe outlives the window by up to 10 s (AR-5), and a start in that time would otherwise read the old place. Bounds within 2 DIP of the saved ones keep the saved ones (rounding at fractional scaling would otherwise grow the window each start).
  - On start: maximized → `--start-maximized` alone (Chrome ignores it next to size or position; un-maximizing then gives the browser's default bounds). Otherwise `--window-size`, plus `--window-position` only if a point on the title bar lies in a monitor's work area (converted to DIPs by the monitor's scale); otherwise the browser places the window.
  - A missing, unreadable or implausible file (size below 320 × 240 or above 16384, coordinates beyond ±100000) means the defaults; it never stops the start.
- **AR-8** Transparency about local data: the sidebar foot offers **Settings file**, with the version below it. It shows `settings.json` selected in Explorer (`POST /api/settings/reveal`; the page never learns the path, SEC-6), or the `DeskSafe` folder while nothing has been saved yet. Its tooltip says what is stored: the window's size and position and the options last used (AR-9), with the app window's browser profile in the same folder. Failures show in the current page's result line.

- **AR-9** The options last used are remembered per tool in `settings.json` (`tools`) and restored on start: Merge's Optimize, the levels of both Compress tools, Convert's format and quality, Resize's percentage. Not remembered: output folders, and options that delete or remove something (Delete originals, Remove location), which have to be chosen each time. The server accepts and restores only known values. The page gets them with `/js/features.js`, so there is no flicker.

## 3. API

All endpoints are under `/api/`, use JSON, and require the session token (SEC-2). Files are never referenced by path from the page; the page only knows **handles** (SEC-6).

| Method and path | Purpose |
|---|---|
| `POST /api/dialog/open` | Native Open dialog. Body: `{title, multiple, kind}`; `kind: "image"` shows the picture filter with multiple selection (SPEC-images IU-1), `kind: "export"` the one for Proton Pass exports (SPEC-passwords PIN-1). Returns `{files: [FileInfo]}` or `{cancelled: true}`. |
| `POST /api/dialog/folder` | Folder picker for an output folder (SPEC-images OUT-1) or, with `purpose: "input"`, for the folder of a folder run (SPEC-folders FR-1). Body: `{title, purpose}`. Returns `{folder: {handle, name, folder}}` or `{cancelled: true}`. The handle is only valid as a job's `output`, or as its `inputFolder`. |
| `POST /api/scan`, `GET /api/jobs/{id}/results`, `POST /api/jobs/{id}/report` | Folder runs: scan, results per file, CSV report; `POST /api/jobs` takes `inputFolder` instead of `inputs` (SPEC-folders section 8). |
| `POST /api/dialog/save` | Native Save dialog. Body: `{title, suggest: {handle, suffix} or {name, folderOf}}`. Returns `{output: OutputInfo}` or `{cancelled: true}`. |
| `POST /api/upload` | Streams one dropped file (body = bytes, header `X-File-Name`; `X-File-Kind: image` on the image pages). Returns `FileInfo`. |
| `POST /api/files/reuse` | An output as the input of another tool (UI-5a). Body: `{handle}` of an output. Returns `FileInfo` with a new handle; `404` when the file is gone. |
| `POST /api/files/open` | Opens an output in its default program. Body: `{handle}`; only outputs, only `.pdf`, `.jpg` and `.png`. |
| `POST /api/options` | Remembers a tool's options (AR-9). Body: `{tool, options}`; `400` for anything unknown. |
| `POST /api/files/release` | Files the page doesn't need any more (UP-4). Body: `{handles}`. `204`; `409` while a job runs. |
| `POST /api/jobs` | Starts a job. Body: `{tool, inputs: [handle], output: handle, options}` with `options` `{optimize}` for `merge` (MG-7), `{pages: [{page, rotate}]}` for `rearrange`, `{level}` for `compress` (several inputs, or a folder handle or `"beside"` as `output`: CP-5); tool `pdfa` (one input, only with `-experimental`, SPEC-pdfa 2a). Image tools `convert`, `resize`, `imgcompress` (only with `-experimental`): `output` is a folder handle or `"beside"` (refused when an input was dropped), `options` `{format, quality}`, `{percent}` or `{level}`, plus `stripGPS` (SPEC-images section 5). Returns `{job}`. |
| `GET  /api/jobs/{id}` | Job state: `running`, `done` (with result), `failed` (with message). Image batches add `progress: {done, total, current}` and per-file `results: [{name, output, before, after, width, height, note, error}]`, kept after a cancel; `output` is then the first written file (IU-5). |
| `POST /api/jobs/{id}/cancel` | Asks a running job to stop (PDF/A PA-8); it ends as `failed` with "Cancelled.". `204`, or `404` for an unknown job. Jobs that can't be interrupted finish normally. |
| `POST /api/pdf/analyze` | Archive (PDF/A) analysis (SPEC-pdfa section 4). Body: `{handle}`. Returns `{version, pages, size, pdfa, blocking, warnings}`; `422` when the file can't be analysed at all. |
| `GET /api/preview/{handle}` | A small picture of an input file or page, as JPEG: `?page=N&size=thumb\|large` (SPEC-preview section 6). |
| `POST /api/passwords/read`, `POST /api/clipboard` | Proton Pass export (only with `-experimental`): returns the encrypted message of `{handle}`, never decrypted content; clears a copied secret from the clipboard (SPEC-passwords PIN-2, PUI-4, PSEC-1). |
| `POST /api/reveal` | Shows an output in Explorer (`explorer /select,`). Body: `{handle}`. |
| `POST /api/ping`, `POST /api/bye` | Lifecycle (AR-5). |
| `POST /api/window` | The window's place (AR-7). Body: `{x, y, width, height, maximized}`. `204`, or `400` for implausible values. |
| `POST /api/settings/reveal` | Shows `settings.json` (or its folder, while nothing is saved) in Explorer (AR-8). `204`, or `404` when there is neither. |
| `POST /api/rename/add` | Open dialog or folder picker for Rename (RN-1). Body: `{folders, title}`. Returns `{items: [RenameItem]}` or `{cancelled: true}`; `422` above 20,000 items. |
| `POST /api/rename` | Renames (RN-9). Body: `{items: [{handle, name}]}`. Returns `RenameResult`; `409` with `{error, problems: [{handle, error}]}` when a check fails (nothing renamed) or a job runs. |
| `POST /api/rename/undo` | Undoes the last rename (RN-10). Returns `RenameResult`; `409` when there is nothing to undo. |
| `GET`/`POST /api/audio/options` | Tag options of the audio tools (SPEC-audio AU-8), saved in `settings.json`; also the defaults of Clean up tags and ReplayGain and how many files each tool can undo. |
| `POST /api/audio/add` | Open dialog (`Audio (*.mp3;*.flac)`) or folder picker; lists MP3 and FLAC files, folders with all subfolders (AU-2). Body: `{folders, title, listed}`. Returns `{items: [FileInfo]}` with `kind: "audio"`, `format`, `tags` (tag types), `warnings` and the track `gain` and `peak` the file has (RG-10), or `{cancelled: true}`; `422` above 20,000 files. |
| `POST /api/audio/items` | The current state of listed audio files, after a run. Body: `{handles}`. |
| `POST /api/audio/clean/preview`, `POST /api/audio/clean` | Clean up tags as a job: what would change (CL-6), or the run itself (AU-4 to AU-7). Body: `{handles, options, keepModTime}`. The job has `progress` and per-file rows `audio: [{handle, changed, changes, before, after, error}]`. |
| `POST /api/audio/undo` | Restores the files of a tool's last run (AU-9) as a job. Body: `{tool}`; `409` when there is nothing to undo. |
| `POST /api/audio/replaygain`, `POST /api/audio/replaygain/remove` | ReplayGain as a job (SPEC-audio 5.2): Scan and write, or Remove ReplayGain. Body: `{handles, options: {skipExisting}, keepModTime}`. Rows as above, plus `gain`, `peak` (as written) and `note` ("skipped: has ReplayGain", "no MD5 to check", "no ReplayGain"). Undo with `{tool: "replaygain"}`. |
| `POST /api/audio/tags` | Fields and pictures of listed audio files for Edit tags (SPEC-audio ED-2, ED-6). Body: `{handles}`. Returns `{items: [{handle, fields: [{name, values}], pictures: [{index, type, mime, size, width, height, description, hash}], id3v2, id3v1, error}]}`. |
| `GET /api/audio/picture/{handle}?i=N` | Picture `N` of a listed audio file, or (without `i`) a cover chosen with `/api/audio/cover`; served only as `image/jpeg`, `png`, `gif`, `webp` or `bmp`, with `nosniff`. |
| `POST /api/audio/cover` | Open dialog for one JPEG or PNG (ED-6); returns `{cover: {handle, name, picture}}`, `422` for other content or over 16 MB. The handle can only be read and used as a cover. |
| `POST /api/audio/picture/save` | Save dialog for a picture of a listed file, then writes it (ED-6). Body: `{handle, index, title}`. |
| `POST /api/audio/save` | Edit tags' Save as a job (ED-7). Body: `{edits: [{handle, fields: [{name, values}], removePictures, removeTypes, cover}], keepModTime}`; `400` for an invalid field name (ED-3) or a file listed twice. Undo with `{tool: "tags"}`. |

`FileInfo = {handle, name, folder, size, kind, pages, format, width, height}`, where `folder` is shown to the user, `kind` is `pdf` or `image`, `pages` is the PDF page count (0 if not a readable PDF, with `error`) and `sizes` the pages' sizes in points, and pictures have `format`, `width` and `height` as displayed (with `error` when unreadable). `OutputInfo = {handle, name, folder}`. `RenameItem = {handle, name, folder, dir, inner, created, modified}` (times in ms since 1970; `inner`: found inside an added folder). `RenameResult = {renamed, failed: [{handle, error}], items: [RenameItem], undo, ms}`, where `items` are all listed items whose name or folder changed and `undo` says whether Undo is available.

- **API-5** Handles have a kind: PDF, picture, audio file, item to rename, cover, export, input folder, output folder, output. An endpoint finds only handles of the kind it works with (`lookup[T]`, `internal/server/handles.go`).
- **UP-4** When the page removes files from a list or opens another one, it releases them: dropped files are deleted from the temp folder, cached previews go. Merge keeps files that Undo can bring back. The last 5 jobs are kept, for their results.
- **API-1** One job at a time per instance; `POST /api/jobs` returns `409` while one runs. The page shows the busy state everywhere (UI-6).
- **API-2** A job keeps the PC awake while it runs. Jobs run `internal/pdf` with a context and write through `fsutil.WriteAtomic`. Overwriting was confirmed in the Save dialog.
- **API-4** A panic while answering a request is a `500` with `{error}`; one in a job fails the job, one in a batch the file (`internal/guard`). The page only says that DeskSafe has ended when `/api/ping` fails too (UI-10).
- **API-3** An output handle can't be an input handle of the same job, and an output that is the same file as an input (compared by path and by file identity, so also through a mapped drive) is refused (SPEC-pdf: originals are never modified).

## 4. Security

The threat: other web pages in the user's browser, and other local processes, trying to use the server to read or write files.

- **SEC-1** Bind to `127.0.0.1` only, never `0.0.0.0` or `localhost` (which may resolve to IPv6 or be redefined).
- **SEC-2** Every `/api/` request needs header `X-DeskSafe-Token` equal to the session token (constant-time comparison). Requests without it get `403`. A custom header also forces a CORS preflight, which the server never answers positively.
- **SEC-3** DNS-rebinding guard: the `Host` header must be exactly `127.0.0.1:<port>`; otherwise `421`. Applies to every request, static files included.
- **SEC-4** `Origin`, when present, must be `http://127.0.0.1:<port>`; otherwise `403`. No CORS headers are ever sent.
- **SEC-5** Static responses carry `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`, plus `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`. No inline scripts. TidySafe uses the same policy with `form-action 'self'`, because it submits forms. A tool that needs another policy is a separate document with its own, never a change to this one; so far only the Proton Pass export (`/passwords.html`, SPEC-passwords PSEC-3, adds `'wasm-unsafe-eval'`).
- **SEC-6** The page never sends file paths. The server issues random, unguessable handles for files chosen in native dialogs or uploaded by drop, and resolves them itself. There's no endpoint that reads or writes an arbitrary path. Rename (6.4) is the only endpoint that changes an existing item: it accepts handles of items added on the Rename page and plain names (no separators, RN-7), so an item can only get a new name in its own folder. Folder runs may delete originals that they found, converted and checked themselves (SPEC-folders FR-25). The audio pages ([SPEC-audio.md](SPEC-audio.md) section 4) are the other place that changes existing files: only files listed there, only their tags, written as a checked new file that replaces the original (AU-3).- **SEC-7** Upload limit 2 GB per file. Uploaded files go to a temp folder only this instance can find (`%TEMP%\desksafe-<random>`), which is deleted on exit.
- **SEC-8** Tests cover SEC-1 to SEC-6 (wrong host, missing or wrong token, foreign origin, unknown handle).

## 5. Native dialogs and files

- **DLG-1** Open and Save use `IFileOpenDialog` / `IFileSaveDialog` (COM) on a dedicated OS thread (STA, `LockOSThread`), one dialog at a time.
- **DLG-2** The dialog belongs to DeskSafe's window: the one branded at the start (AR-2), or else the window in front if it has DeskSafe's app ID. So it appears on top of it and blocks it, never another program the user has switched to. If neither is found, the dialog is shown top-most.
- **DLG-2a** Leftovers of a crash or power cut (`.desksafe-<digits>.tmp`, `.<file>.desksafe-tmp`) that are older than a day are deleted when DeskSafe first writes to the same folder again; the second kind only if its file is there.
- **DLG-3** File types: "PDF files (*.pdf)" and "All files (*.*)"; Open offers multiple selection where the page asks for it; Save proposes a name and folder (per tool, section 6) and asks before overwriting. Rename uses Open with "All files (*.*)" only and the folder picker (`FOS_PICKFOLDERS`), both with multiple selection. The image tools use their own picture filter (SPEC-images IU-1) and the folder picker for one folder. The audio pages use "Audio (*.mp3;*.flac)" (SPEC-audio AU-2); Edit tags picks a cover with "Pictures (*.jpg;*.jpeg;*.png)" and saves pictures with a JPEG or PNG Save dialog (ED-6).
- **DND-1** Files dropped on the page are uploaded to the server (`/api/upload`) and get a handle; each page says which files it accepts (`.pdf` for the PDF tools, pictures for the image tools, SPEC-images IU-1); other files produce an error line. Exception: the Proton Pass export reads a dropped file in the page and doesn't upload it (SPEC-passwords PIN-1).
- **DND-2** For a dropped file the "folder" is unknown (browsers don't reveal paths). The Save dialog then starts in the Documents folder, and *Show in Explorer* works for outputs as usual.
- **DND-3** The temp folder of dropped files is removed on exit (AR-5) and on the next start of any instance (stale folders older than 24 h).

## 6. Interface

### 6.0 Shell

```
┌────────────────┬─────────────────────────────────────────────────────┐
│ DeskSafe       │ All tools › PDF                       (breadcrumb)  │
│                │ Page title                                          │
│ ⌂ All tools    │ One-line description                                │
│                │ ┌ card ─────────────────────────────┐  [ buttons ]  │
│ PDF            │ │ table / fields                    │               │
│ ▸ Merge        │ └───────────────────────────────────┘               │
│   Sort and     │ Info line                             [[ Primary ]] │
│   delete pages │ (ok) Result line                ‹Show in Explorer›  │
│   Compress     │                                                     │
│ Settings file  │                                                     │
│ 0.4.0          │                                                     │
└────────────────┴─────────────────────────────────────────────────────┘
```

- **UI-1** Same visual language as RestoreSafe: its light palette and spacing (values taken from `widget.Light`), Segoe UI Variable, Segoe Fluent Icons via the system font (no web fonts). High contrast follows `forced-colors: active`. TidySafe copies this palette and shell (`internal/ui/static/app.css` there). When the token block in `web/css/app.css` changes, update TidySafe's copy too. The page is marked `<html lang="en" translate="no">` with `<meta name="google" content="notranslate">`, so Chrome on a non-English Windows does not offer to translate it; TidySafe's layout does the same.
- **UI-2** Navigation: the sidebar shows **All tools** (the dashboard) and below it every tool, grouped under its category heading. The URL hash selects the page (`#home`, `#merge`, `#pages`, `#compress`) so reloads keep it; the start page is the dashboard. Tool pages show a breadcrumb `All tools › <Category>` above the title; both parts lead to the dashboard (the category part scrolls to its section).
- **UI-2a** One registry (`web/js/tools.js`) lists every tool: id, category, name, one-line description, glyph, search keywords and its page. Dashboard, sidebar, breadcrumbs and shortcuts are generated from it; adding a tool means one registry entry plus its page. A tool with `href` is a document of its own (SPEC-passwords PW-2); opening it asks first when other tools have files in their lists.
- **UI-10a** **Undo** and **Redo** (`Ctrl+Z`, `Ctrl+Y` or `Ctrl+Shift+Z`; not in text fields) on Merge and Edit pages: every change of the list, with its selection, up to 100 steps, in the page's memory. Opening another PDF on Edit pages starts anew.
- **UI-10b** No work is lost by accident. Opening or dropping another PDF on Edit pages while the list differs from the opened or last saved one asks "Discard the changes to <name>?" with **Discard** and **Keep editing** (focused; Esc). Closing the window then asks through the browser's own question; so does Merge with two or more files that weren't merged, and Edit tags (SPEC-audio ED-7).
- **UI-5a** After a job with one output (`.pdf`, `.jpg`, `.png`), the result line also offers **Open** (default program) and **Use in…**, a list of the tools that take the output (e.g. Merge → Compress → Archive), which opens the tool with the file.
- **UI-5b** **Cancel** appears next to the primary button when a job of Merge, Edit pages, Compress, Archive or an image page takes longer than 1 s. "Cancelled. Nothing was written."; batches keep finished files.
- **UI-3** Keyboard: `Alt+0` dashboard, `Alt+1`–`Alt+9` a tool (Ctrl+digit belongs to the browser). A digit belongs to its tool (`key` in the registry), so it stays the same when tools are added or released: Merge 1, Edit pages 2, Compress 3, Archive (PDF/A) 4, Convert 5, Resize 6, Compress pictures 7, Rename 8, Proton Pass export 9; the audio tools have none. Further keys: `/` or `Ctrl+K` search (on the dashboard; from a tool page it opens the dashboard first), `Ctrl+O` open/add, `Ctrl+S` primary action, in tables `Del`, `Alt+↑`/`Alt+↓`, `Ctrl+A`. Full keyboard operation; visible focus.

### 6.0a Dashboard

```
 All tools
 Everything runs on this PC. Files never leave it.
 ┌ 🔍 Search tools                                 / ┐
 └────────────────────────────────────────────────────┘

 PDF                                             3 tools
 ┌──────────────────┐ ┌──────────────────┐ ┌──────────────────┐
 │ ⧉  Merge          │ │ ⇅  Sort and       │ │ ▤  Compress       │
 │ Combine PDFs in   │ │    delete pages   │ │ Make a PDF        │
 │ the order you set │ │ Reorder or remove │ │ smaller           │
 └──────────────────┘ └──────────────────┘ └──────────────────┘
```

- **DB-1** One section per category, in registry order: heading with the category name and tool count, then a grid of tool cards (as many columns as fit, cards at least 220 DIP wide).
- **DB-2** A card shows the tool's glyph, name and one-line description. The whole card is one link: click, Enter or Space opens the tool page. Cards are reachable with Tab; arrow keys move between cards.
- **DB-3** Search filters the cards as you type, matching name, description, category and keywords (case- and accent-insensitive, every word must match). Categories without matches are hidden; with no match at all, the page says "No tool matches "…"." `Enter` in the search box opens the first match, `Esc` clears it.
- **DB-4** Files dropped on the dashboard: a dialog asks what to do with them and lists the tools that take them, e.g. for one PDF Edit pages, Compress and Archive, for several Merge and Compress, for pictures the image tools. The choice opens the tool with the files in it; nothing is uploaded before. Mixed or other files: "No tool takes these files together."

### 6.1 Merge

- **MG-1** Add files… opens the Open dialog with multiple selection; files are appended in the dialog's order. The same file may be added more than once. Dropped PDFs are appended too.
- **MG-2** Unreadable files, and files protected against changes (owner password; pdfcpu can't merge them), are skipped; the result line says how many, the tooltip lists them with their errors.
- **MG-3** (Or as thumbnails, SPEC-preview.) Rows `# · File · Pages · Size · Folder` (dropped files: "Dropped file"). Move up / Move down move the selection by one, blocks together; Remove removes the selection; Clear empties the list.
- **MG-4** Enabled: Move up/down and Remove with a selection; Clear with rows; **Merge…** with at least two rows.
- **MG-5** Merge… opens the Save dialog with `merged.pdf` in the first file's folder (Documents for a dropped first file).
- **MG-6** Info line: `N files · M pages`.
- **MG-7** Checkbox **Optimize losslessly** (Alt+O) left of Merge…, off by default; the choice is remembered (AR-9): off, Merge only merges; on, the result is also optimized as Compress does at Lossless (identical fonts and images stored once, unused objects dropped, object streams). Off by default because the optimizing, though lossless, is extra processing that could go wrong on unusual files. Disabled while busy (UI-6).

### 6.2 Edit pages

- **PG-1** Open PDF… (or a drop) loads one file and lists its pages in order. A file that can't be read leaves the current one in place; the result line says why.
- **PG-2** (Or as thumbnails, the default with `-experimental`, SPEC-preview.) Rows `Position · Page · Change`. Change reads `moved` when the row's page differs from the page at the same position in the remaining pages sorted ascending, so deleting alone marks nothing as moved.
- **PG-3** Move up/down/top/bottom act on the selection (blocks move together); Reverse all reverses the list; Delete removes the selection; Reset restores the original list. Nothing is written until Save as….
- **PG-4** Deleting every page is refused ("At least one page must stay.").
- **PG-5** Enabled: moves and Delete with a selection; Reverse all with two or more pages; Reset when the list differs from the original; **Save as…** when a file is open.
- **PG-6** Save as… proposes `<name>-edited.pdf` next to the original and writes exactly the listed pages in list order (`pdf.Rearrange`).
- **PG-6a** The rest of the document stays (SPEC-pdf PE-1). Below the path, the page says what the new file won't have: a valid digital signature and, once pages are deleted, the tags for screen readers. If the document could only be copied page by page, the result line names what is missing (PE-4). The signature note is also on Compress, and Merge counts signed files in its info line.
- **PG-7** Info line: `X of N pages`, then ` · k deleted`, ` · order changed` and/or ` · k rotated`, or ` · unchanged`.
- **PG-8** **Rotate left** and **Rotate right** turn the selected pages by 90°, added to the page's own rotation. Change and the tile's badge say `rotated`; tiles turn at once, without a new preview.
- **PG-9** **Save selection as…** writes only the selected pages (`<name>-pages.pdf`) and leaves the list as it is.

### 6.3 Compress

- **CP-1** **Add PDFs…** (or a drop) lists PDFs; Remove and Clear as on the image pages (SPEC-images section 5), with the same list, thumbnails, output choice and result column. Unreadable files are listed with the reason and skipped.
- **CP-2** Levels Lossless / Medium (recommended, preselected) / High as radio buttons, with one line about the chosen one; the last choice is remembered (AR-9).
- **CP-3** With one readable file, the output choice is hidden and Compress opens the Save dialog with `<name>-compressed.pdf` next to the original.
- **CP-4** Its result: `before → after (change %) · k of n images re-encoded · duration`; when the file didn't get smaller, the line adds " · already well optimized" (the file is still written).
- **CP-5** With several, each output is `<name>-compressed.pdf`, or the first free `… (n)`, next to its original or in the chosen folder (dropped files need one). One file after the other, as the pictures of one use all CPUs. The result column shows the size after or the error, the result line the sums. After a cancel, finished files stay.
- **CP-6** While one file is compressed, the line shows `k of n pictures`.

### 6.4 Rename (category Files)

Bulk renaming with a live preview, as flexible as PowerToys PowerRename (photo metadata variables excepted, later). Unlike the PDF tools, it changes the user's files in place: the preview is the confirmation, and **Undo** takes the last rename back.

```
 Rename files
 Rename many files and folders at once. The preview shows every new name before anything changes.
 Search for   [______________________]  ☐ Use regular expressions  ☑ Match all occurrences  ☐ Case sensitive
 Replace with [______________________]  ☐ Enumerate items  ☐ Random values   ‹Variables›
 Apply to [Name only ▾]  Capitalization [Unchanged ▾]  Date/time from [Created ▾]   Include ☑ Files ☑ Folders ☑ Items inside folders
 ┌ Name ────────────┬ New name ────────┬ Folder ─────────────┐  [ Add files…  ]
 │ IMG_0001.jpg      │ Holiday 001.jpg  │ C:\Users\…\Photos   │  [ Add folder… ]
 │ IMG_0002.jpg      │ Holiday 002.jpg  │ C:\Users\…\Photos   │  [ Remove ]  [ Clear ]
 └───────────────────┴──────────────────┴─────────────────────┘  [ Undo ]
 12 items · 5 to rename                          ☐ Only changed  [[ Rename ]]
```

- **RN-1 Adding.** **Add files…** opens the Open dialog for any file type with multiple selection; **Add folder…** opens a folder picker with multiple selection. An added folder is listed together with everything inside it (all levels; links and junctions are listed neither nor followed); at most 20,000 items per add. The same item is listed once (adding it again is ignored). Files dropped on the window can't be renamed (the browser hands over contents, not paths); the result line says to use Add files…. Remove takes the selection off the list, Clear empties it; nothing on disk changes.
- **RN-2 Which items are renamed.** An item is *eligible* if its kind is included (**Files**, **Folders**) and, for items found inside an added folder, **Items inside folders** is on. Only eligible items get a new name.
- **RN-3 Apply to.** *Name only* (default): the part before the last dot; folders and names like `.gitignore` have no extension, so their whole name is the name. *Extension only*: the part after the last dot (folders unchanged). *Name and extension*: the whole name.
- **RN-4 Search.** Plain text by default; with **Use regular expressions** a JavaScript regular expression (as PowerRename's default ECMAScript flavor, lookbehind included). **Match all occurrences** replaces every match, otherwise the first. **Case sensitive** off by default. An invalid expression shows its error in the info line and renames nothing. An empty search matches nothing; capitalization then applies to every eligible item.
- **RN-5 Replace with.** Text with these variables, all English and in local time:
  - `$$` a literal `$`. With regular expressions: `$&` the match, `$1`…`$99` groups, `$<name>` named groups.
  - Dates of the item (created or modified, **Date/time from**): `$YYYY` `$YY` year, `$MMMM` `$MMM` `$MM` `$M` month (name, short name, 2 digits, number), `$DDDD` `$DDD` `$DD` `$D` day (weekday, short weekday, 2 digits, number), `$hh` `$h` hour (24 h), `$mm` `$m` minute, `$ss` `$s` second, `$fff` milliseconds.
  - With **Enumerate items**: `${}` a counter, with optional `start=`, `increment=`, `padding=` (e.g. `${start=1,padding=3}` → 001, 002, …). Default start 0, increment 1, no padding, as PowerRename. The counter counts the eligible items that match, in list order.
  - With **Random values**: `${rstringalnum=N}`, `${rstringalpha=N}`, `${rstringdigit=N}` random letters and/or digits, `${uuid}` a random UUID. Each item keeps its random values while the page is open, so preview and result agree.
  - `${…}` that isn't enabled or not known stays as written. ‹Variables› shows this list on the page.
- **RN-6 Capitalization**, applied after replacing, to the part chosen in Apply to: *Unchanged*, *lowercase*, *UPPERCASE*, *Title case* (words capitalized except short ones such as a, and, of, the – the first word always), *Capitalize Each Word*.
- **RN-7 Preview.** Rows `Name · New name · Folder`; folders carry a folder glyph. *New name* is empty when the item stays as it is, or names the problem: an empty name, characters `\ / : * ? " < > |` or control characters, a trailing dot or space, a reserved name (`CON`, `PRN`, `AUX`, `NUL`, `COM1`–`COM9`, `LPT1`–`LPT9`, also with an extension), more than 255 characters, or the same name as another listed item in the same folder (case-insensitive). **Only changed** hides unchanged rows. The preview updates as you type.
- **RN-8 Info line:** `N items · k to rename`, then ` · p problems` or the regular expression's error.
- **RN-9 Rename** (Ctrl+S) is enabled when something would change and there are no problems. The server checks everything again before touching anything, including names already taken on disk by items not being renamed; if anything is wrong, nothing is renamed and the rows show why. Then it renames items inside folders before the folders themselves, uses temporary names for swaps (a ↔ b), never replaces an existing file, and goes on after a failure (e.g. a file in use). Result: `Renamed k items · duration`, or `Renamed k of n items; m failed` with the reasons in the tooltip. The list shows the new names afterwards.
- **RN-10 Undo** gives the items of the last rename their previous names, with the same checks. It's available until the next rename, until Clear, and while DeskSafe runs; items renamed or removed meanwhile by others fail with a reason, the rest are restored. What failed can be undone again.
- **RN-11 Access keys:** Search for (S), Replace with (W), regular e**x**pressions, match a**l**l, case sens**i**tive, **E**numerate, random **v**alues, apply **t**o, capitali**z**ation, **d**ate/time from, Add files (A), Add f**o**lder, Re**m**ove, **C**lear, **U**ndo, **R**ename. Ctrl+O is Add files…. Options keep their values while DeskSafe runs; they aren't saved.

## 7. Packages

| Package | Role |
|---|---|
| `cmd/desksafe` | Entry point: server, browser launch, lifecycle; `-no-browser` prints the URL instead (development); `-experimental` shows tools that aren't released yet (SPEC-pdfa 2a), `-experimental-delete` also *Delete originals* (SPEC-folders FR-8a) |
| `internal/pdf`, `internal/fsutil` | PDF operations; atomic writes, output naming, rename without replacing |
| `internal/server` | HTTP server, security middleware (section 4), handles, jobs, API |
| `internal/dialog` | Native Open/Save dialogs and Explorer reveal (Windows); a stub on other platforms |
| `internal/launch` | Finding Chrome, opening the app window; window arguments and monitor check (AR-7). Copied by TidySafe's PC app (decision 13) |
| `internal/settings` | `%LOCALAPPDATA%\DeskSafe`: `settings.json` (load, validate, atomic save); the browser profiles live beside it |
| `internal/rename` | Rename (6.4): name rules, checks, execution (deepest first, temporary names for swaps, never replacing), folder listing |
| `internal/heif`, `internal/img` | Image tools: HEIC reader with libde265 as WebAssembly, decoding, metadata, batch engine ([SPEC-images.md](SPEC-images.md)) |
| `internal/pdfa`, `internal/wasmrt` | Archive (PDF/A) with Ghostscript as WebAssembly; the shared wazero runtime ([SPEC-pdfa.md](SPEC-pdfa.md), [SPEC-thirdparty.md](SPEC-thirdparty.md)) |
| `third_party/ghostscript`, `third_party/libde265` | Embedded WebAssembly modules from DeskSafe's own forks, with version, checksum and licence (SPEC-thirdparty TP-5) |
| `internal/preview`, `internal/ghostscript` | Previews; the shared Ghostscript module ([SPEC-preview.md](SPEC-preview.md)) |
| `internal/protonpass`, `cmd/passview`, `internal/clipboard` | Proton Pass export: engine, its WebAssembly entry for the page, clearing the clipboard ([SPEC-passwords.md](SPEC-passwords.md)) |
| `internal/batch` | Many files at the same time: workers, cancelling, progress, one place where a panic costs one file only; used by pictures, folder runs, audio and Compress |
| `internal/folderrun`, `internal/recycle` | Folder runs: scan, run, report; the Recycle Bin and sleep prevention ([SPEC-folders.md](SPEC-folders.md)) |
| `internal/audiotag`, `internal/audio` | Audio tools: tag engine for MP3 and FLAC, safe in-place writing with Undo, Clean up tags, ReplayGain ([SPEC-audio.md](SPEC-audio.md)) |
| `internal/audiodec`, `internal/loudness` | Decoding MP3 and FLAC through the mpg123 and libFLAC modules; BS.1770 / EBU R128 loudness and sample peak (SPEC-audio RG-3 to RG-9) |
| `web/` | The interface (HTML, CSS, JS modules), embedded; `/js/features.js` is answered by the server (SPEC-pdfa PX-2) |

Removed: `internal/gui`, `internal/ui/widget`, `internal/ui/win32` (the RestoreSafe copy). The COM dialog code needed by `internal/dialog` is taken over from it (origin noted in the file header).

## 8. Size and performance

- **PERF-1** Exe size about 32 MB: 11.2 MB for server + pdfcpu, the interface < 0.5 MB, and since 2026-12-09 the embedded Ghostscript (17.6 MB, SPEC-pdfa PPERF-1) and libde265 (0.3 MB) modules plus wazero. Measured 32.4 MB (CI, Windows amd64); with the image tools (`golang.org/x/image`, `internal/heif`, `internal/img`) 34.6 MB (local build, 2026-12-09).
- **PERF-2** From start to usable window about 2 s on a current PC; the browser start dominates. Measured 2026-12-07 (version 158, browser already running): the window appears after 1.5–2.0 s with Chrome and 1.9–2.0 s with Edge in their own profile (AR-2), against 0.75–1.0 s when a running Edge takes it over. The own profile is the price of AR-7.
- **PERF-3** Uploads stream to disk; no file is held in memory as a whole by the server, except where pdfcpu needs it, and decoded pictures (SPEC-images IPERF-2).

## 9. Test plan

- Go unit tests (`internal/server`): security middleware (SEC-8), handles, uploads, all three tools through the API, one job at a time, lifecycle, temp-folder cleanup, window reports (AR-7), with fake dialogs; run with `-race`.
- Go unit tests of `internal/settings` (save/load, bad files, rounding) and `internal/launch` (window arguments, monitor check).
- Existing tests of `internal/pdf` stay.
- JS unit tests for list editing and formats (UI-8), and for the rename logic (RN-2 to RN-7: options, variables, capitalization, problems).
- Go unit tests of `internal/rename` (name rules, checks, swaps and chains, folders with contents, never replacing, listing with a junction) and of the rename API (adding, renaming, all-or-nothing checks, handles of other pages refused, undo).
- End-to-end (`web/e2e`): the real server with fake dialogs, driven by Playwright in Chrome, for what only shows there: errors that must not look like the end of the server, 12,000 renames, the way from the start page through Merge and Compress, undo, remembered options, the password viewer. CI runs it; `web/e2e/package.json` is the only use of npm, and nothing of it gets into DeskSafe.
- Manual checklist on Windows 11: start, close window → process ends, second instance, window place restored (moved and resized, maximized, after unplugging a monitor), without Chrome the message of AR-2, dialogs appear on top of the app window, drop, each tool, high contrast, 150 % scaling, keyboard-only operation.

## 10. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | Local web interface served by the exe instead of a native Win32 window: faster to extend, all browser capabilities, no hosted server. | 2026-12-05 |
| 2 | Native Open/Save dialogs from the exe, so jobs work with real paths; drag and drop as an alternative via upload. | 2026-12-05 |
| 3 | Browser app window: **Chrome only** (same rule as TidySafe); no embedded engine (no WebView2, no Electron). Edge and the default browser were fallbacks until 2026-12-19: one browser is simpler to build, test and maintain, and Edge signs its own profile in to the Microsoft account and syncs. | 2026-12-05, Chrome first since 2026-12-07, Chrome only since 2026-12-19 |
| 4 | No frontend framework, no build step. | 2026-12-05 |
| 5 | One job at a time per instance; several instances allowed. | 2026-12-05 |
| 6 | Not for RestoreSafe: secrets, long jobs and folder paths argue for native there. | 2026-12-05 |
| 7 | Final name open; "DeskSafe" is the working name. | open |
| 8 | A dashboard as start page, generated from one tool registry, like Deskbench's overview; the sidebar keeps every tool one click away. Revisit the sidebar (collapsible categories) beyond about 20 tools. | 2026-12-05 |
| 9 | Remember the window's size and position (AR-7) in a settings file, `%LOCALAPPDATA%\DeskSafe\settings.json` (local, not roaming: positions depend on the PC's monitors), not the registry, so more settings can follow. Needs an own browser profile (AR-2), about 1 s slower start (PERF-2). Replaces "no settings files" in section 1. | 2026-12-07 |
| 10 | Aligned with TidySafe (the Mac document agent): same look and shell, browser rule with own profile, request guard and headers, `127.0.0.1`, license, Go version. Lifecycle, authentication, the JS requirement and the window restore (AR-7) stay different. | 2026-12-07 |
| 11 | Rename (6.4) as flexible as PowerToys PowerRename, photo metadata variables later. The page computes names (JavaScript regular expressions, PowerRename's default flavor) for an instant preview; the server checks again and renames all or nothing as far as the checks go. Folders with their contents and options; Undo for the last rename, which PowerRename lacks. Dropped files can't be renamed (no paths). | 2026-12-07 |
| 12 | Tools that wait for tests are integrated behind `-experimental` / `DESKSAFE_EXPERIMENTAL=1` and hidden otherwise; first: Archive (PDF/A) (SPEC-pdfa section 2a). CI runs vet, the Go and JS tests on Linux and `build.ps1` on Windows. | 2026-12-09 |
| 13 | Aligned with TidySafe's PC app `tidysafe-pc` (TidySafe SPEC §20.8, which lists the details and the differences), the second Windows program of the family: the same browser launcher (`internal/launch`, copied there), `%LOCALAPPDATA%\<Name>` with atomically written JSON files and the browser profiles, the GUI subsystem with start errors in a message box (AR-6), resources from `winres/winres.json` through `go-winres` with the same manifest values, Win32 only through `golang.org/x/sys/windows`, the same build flags, Windows amd64 only. Code is copied with an origin note, not shared as a module; a change to one copy is made to the other. Different by design: TidySafe runs one resident instance with a fixed port (8484, outside the dynamic range DeskSafe's random port comes from) and doesn't remember the window place. | 2026-12-15 |
