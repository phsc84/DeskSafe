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

**In scope (v1):** the application shell, the dashboard (6.0a), the security model, native file dialogs, and the three PDF pages: Merge (6.1), Sort and delete pages (6.2), Compress (6.3).

**Out of scope, permanently:** network access beyond `127.0.0.1`, telemetry, analytics, external resources (fonts, CDNs), an installer, background processes after the window is closed. Local data is limited to `%LOCALAPPDATA%\DeskSafe` (AR-7).

**Not offered (yet):** page thumbnails, more tool families, Explorer context menu, cancelling a running job, macOS/Linux builds (the design allows them; native dialogs are Windows-only in v1).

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
  1. Google Chrome (`chrome.exe`), found via `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths` (HKLM, then HKCU);
  2. else Microsoft Edge (`msedge.exe`), found the same way;
  3. else the default browser (`ShellExecute`).

  The browser gets its own profile (`--user-data-dir=%LOCALAPPDATA%\DeskSafe\Chrome` or `…\Edge`, `--no-first-run --no-default-browser-check`). The own profile is required: a running browser would take the window over and ignore size and position. It also keeps the user's extensions out of the page. TidySafe's PC scripts use the same browser rule and own profiles.
- **AR-3** The token reaches the page only in the URL **fragment** (`/#t=<token>`), which browsers never send to servers or put in `Referer`. The page moves it to `sessionStorage` and removes it from the address bar (`history.replaceState`).
- **AR-4** Several instances may run at the same time, each with its own port and token. No single-instance logic in v1.
- **AR-5** Lifecycle: the exe ends when
  - the page reports closing (`pagehide` → `fetch('/api/bye', {keepalive: true})`; not `sendBeacon`, which can't send the token header) and doesn't come back within 10 s (a reload comes back), or
  - no request has arrived for 3 minutes (the page sends `/api/ping` every 20 s; the margin covers background-tab timer throttling),
  
  and in both cases no job is running. Before exiting, it deletes its temp folder (DND-3). There is no Quit command: closing the window is quitting.
- **AR-6** A console window never appears (`-H windowsgui`). Start errors (e.g. no browser found) show in a native message box.
- **AR-7** The app window opens where it was last closed:
  - The page reports its place (`screenX`, `screenY`, `outerWidth`, `outerHeight` in DIPs, and whether it is maximized: outer size ≥ `screen.avail*`) to `POST /api/window`, checked once a second because browsers have no move event, sent only on change, and once more on `pagehide` (`keepalive`) so a move in the last second isn't lost. While maximized it reports the last normal bounds with `maximized: true`.
  - The exe writes each report to `%LOCALAPPDATA%\DeskSafe\settings.json` at once (atomic write; not with `-no-browser`), not on exit: the exe outlives the window by up to 10 s (AR-5), and a start in that time would otherwise read the old place. Bounds within 2 DIP of the saved ones keep the saved ones (rounding at fractional scaling would otherwise grow the window each start).
  - On start: maximized → `--start-maximized` alone (Chrome and Edge ignore it next to size or position; un-maximizing then gives the browser's default bounds). Otherwise `--window-size`, plus `--window-position` only if a point on the title bar lies in a monitor's work area (converted to DIPs by the monitor's scale); otherwise the browser places the window.
  - A missing, unreadable or implausible file (size below 320 × 240 or above 16384, coordinates beyond ±100000) means the defaults; it never stops the start.
- **AR-8** Transparency about local data: the sidebar foot offers **Settings file**, with the version below it. It shows `settings.json` selected in Explorer (`POST /api/settings/reveal`; the page never learns the path, SEC-6), or the `DeskSafe` folder while nothing has been saved yet. Its tooltip says what is stored: only the window's size and position, with the app window's browser profile in the same folder. Failures show in the current page's result line.

## 3. API

All endpoints are under `/api/`, use JSON, and require the session token (SEC-2). Files are never referenced by path from the page; the page only knows **handles** (SEC-6).

| Method and path | Purpose |
|---|---|
| `POST /api/dialog/open` | Native Open dialog. Body: `{title, multiple}`. Returns `{files: [FileInfo]}` or `{cancelled: true}`. |
| `POST /api/dialog/save` | Native Save dialog. Body: `{title, suggest: {handle, suffix} or {name, folderOf}}`. Returns `{output: OutputInfo}` or `{cancelled: true}`. |
| `POST /api/upload` | Streams one dropped file (body = bytes, header `X-File-Name`). Returns `FileInfo`. |
| `POST /api/jobs` | Starts a job. Body: `{tool, inputs: [handle], output: handle, options}` with `options` `{optimize}` for `merge` (MG-7), `{pages}` for `rearrange`, `{level}` for `compress`. Returns `{job}`. |
| `GET  /api/jobs/{id}` | Job state: `running`, `done` (with result), `failed` (with message). |
| `POST /api/reveal` | Shows an output in Explorer (`explorer /select,`). Body: `{handle}`. |
| `POST /api/ping`, `POST /api/bye` | Lifecycle (AR-5). |
| `POST /api/window` | The window's place (AR-7). Body: `{x, y, width, height, maximized}`. `204`, or `400` for implausible values. |
| `POST /api/settings/reveal` | Shows `settings.json` (or its folder, while nothing is saved) in Explorer (AR-8). `204`, or `404` when there is neither. |

`FileInfo = {handle, name, folder, size, pages}`, where `folder` is shown to the user and `pages` is the PDF page count (0 if not a readable PDF, with `error`). `OutputInfo = {handle, name, folder}`.

- **API-1** One job at a time per instance; `POST /api/jobs` returns `409` while one runs. The page shows the busy state everywhere (UI-6).
- **API-2** Jobs run `internal/pdf` with a context and write through `fsutil.WriteAtomic`. Overwriting was confirmed in the Save dialog.
- **API-3** An output handle can't be an input handle of the same job, and an output path equal to an input path is refused (SPEC-pdf: originals are never modified).

## 4. Security

The threat: other web pages in the user's browser, and other local processes, trying to use the server to read or write files.

- **SEC-1** Bind to `127.0.0.1` only, never `0.0.0.0` or `localhost` (which may resolve to IPv6 or be redefined).
- **SEC-2** Every `/api/` request needs header `X-DeskSafe-Token` equal to the session token (constant-time comparison). Requests without it get `403`. A custom header also forces a CORS preflight, which the server never answers positively.
- **SEC-3** DNS-rebinding guard: the `Host` header must be exactly `127.0.0.1:<port>`; otherwise `421`. Applies to every request, static files included.
- **SEC-4** `Origin`, when present, must be `http://127.0.0.1:<port>`; otherwise `403`. No CORS headers are ever sent.
- **SEC-5** Static responses carry `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`, plus `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`. No inline scripts. TidySafe uses the same policy with `form-action 'self'`, because it submits forms.
- **SEC-6** The page never sends file paths. The server issues random, unguessable handles for files chosen in native dialogs or uploaded by drop, and resolves them itself. There's no endpoint that reads or writes an arbitrary path.
- **SEC-7** Upload limit 2 GB per file. Uploaded files go to a temp folder only this instance can find (`%TEMP%\desksafe-<random>`), which is deleted on exit.
- **SEC-8** Tests cover SEC-1 to SEC-6 (wrong host, missing or wrong token, foreign origin, unknown handle).

## 5. Native dialogs and files

- **DLG-1** Open and Save use `IFileOpenDialog` / `IFileSaveDialog` (COM) on a dedicated OS thread (STA, `LockOSThread`), one dialog at a time.
- **DLG-2** The dialog's owner is the current foreground window (the browser window that triggered it), so it appears on top and is modal to it. If that fails, the dialog is shown as top-most.
- **DLG-3** File types: "PDF files (*.pdf)" and "All files (*.*)"; Open offers multiple selection where the page asks for it; Save proposes a name and folder (per tool, section 6) and asks before overwriting.
- **DND-1** Files dropped on the page are uploaded to the server (`/api/upload`) and get a handle; only `.pdf` files are accepted, other files produce an error line.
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

- **UI-1** Same visual language as RestoreSafe: its light palette and spacing (values taken from `widget.Light`), Segoe UI Variable, Segoe Fluent Icons via the system font (no web fonts). High contrast follows `forced-colors: active`. TidySafe copies this palette and shell (`internal/ui/static/app.css` there). When the token block in `web/css/app.css` changes, update TidySafe's copy too.
- **UI-2** Navigation: the sidebar shows **All tools** (the dashboard) and below it every tool, grouped under its category heading. The URL hash selects the page (`#home`, `#merge`, `#pages`, `#compress`) so reloads keep it; the start page is the dashboard. Tool pages show a breadcrumb `All tools › <Category>` above the title; both parts lead to the dashboard (the category part scrolls to its section).
- **UI-2a** One registry (`web/js/tools.js`) lists every tool: id, category, name, one-line description, glyph, search keywords and its page. Dashboard, sidebar, breadcrumbs and shortcuts are generated from it; adding a tool means one registry entry plus its page.
- **UI-3** Keyboard: `Alt+0` dashboard, `Alt+1`–`Alt+9` the tools in sidebar order (Ctrl+digit belongs to the browser), `/` or `Ctrl+K` search (on the dashboard; from a tool page it opens the dashboard first), `Ctrl+O` open/add, `Ctrl+S` primary action, in tables `Del`, `Alt+↑`/`Alt+↓`, `Ctrl+A`. Full keyboard operation; visible focus.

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
- **DB-4** Files dropped on the dashboard aren't processed: the page asks to open a tool first ("Open a tool first, then drop the files on it.").

### 6.1 Merge

- **MG-1** Add files… opens the Open dialog with multiple selection; files are appended in the dialog's order. The same file may be added more than once. Dropped PDFs are appended too.
- **MG-2** Unreadable files are skipped; the result line says how many, the tooltip lists them with their errors.
- **MG-3** Rows `# · File · Pages · Size · Folder` (dropped files: "Dropped file"). Move up / Move down move the selection by one, blocks together; Remove removes the selection; Clear empties the list.
- **MG-4** Enabled: Move up/down and Remove with a selection; Clear with rows; **Merge…** with at least two rows.
- **MG-5** Merge… opens the Save dialog with `merged.pdf` in the first file's folder (Documents for a dropped first file).
- **MG-6** Info line: `N files · M pages`.
- **MG-7** Checkbox **Optimize losslessly** (Alt+O) left of Merge…, off by default and not remembered: off, Merge only merges; on, the result is also optimized as Compress does at Lossless (identical fonts and images stored once, unused objects dropped, object streams). Off by default because the optimizing, though lossless, is extra processing that could go wrong on unusual files. Disabled while busy (UI-6).

### 6.2 Sort and delete pages

- **PG-1** Open PDF… (or a drop) loads one file and lists its pages in order. A file that can't be read leaves the current one in place; the result line says why.
- **PG-2** Rows `Position · Page · Change`. Change reads `moved` when the row's page differs from the page at the same position in the remaining pages sorted ascending, so deleting alone marks nothing as moved.
- **PG-3** Move up/down/top/bottom act on the selection (blocks move together); Reverse all reverses the list; Delete removes the selection; Reset restores the original list. Nothing is written until Save as….
- **PG-4** Deleting every page is refused ("At least one page must stay.").
- **PG-5** Enabled: moves and Delete with a selection; Reverse all with two or more pages; Reset when the list differs from the original; **Save as…** when a file is open.
- **PG-6** Save as… proposes `<name>-edited.pdf` next to the original and writes exactly the listed pages in list order (`pdf.Rearrange`).
- **PG-7** Info line: `X of N pages`, then ` · k deleted` and/or ` · order changed`, or ` · unchanged`.

### 6.3 Compress

- **CP-1** Open PDF… (or a drop) shows the file line: name, page count and size, and below it the path, shortened at the start so the name stays visible (full path as tooltip). Without a file: "No file open."
- **CP-2** Levels Lossless / Medium (recommended, preselected) / High as radio buttons, each with a one-line explanation; the choice stays when another file is opened.
- **CP-3** Compress… proposes `<name>-compressed.pdf` next to the original.
- **CP-4** Result: `before → after (change %) · k of n images re-encoded · duration`; when the file didn't get smaller, the line adds " · already well optimized" (the file is still written).

## 7. Packages

| Package | Role |
|---|---|
| `cmd/desksafe` | Entry point: server, browser launch, lifecycle; `-no-browser` prints the URL instead (development) |
| `internal/pdf`, `internal/fsutil` | Unchanged |
| `internal/server` | HTTP server, security middleware (section 4), handles, jobs, API |
| `internal/dialog` | Native Open/Save dialogs and Explorer reveal (Windows); a stub on other platforms |
| `internal/launch` | Finding Chrome or Edge, opening the app window or default browser; window arguments and monitor check (AR-7) |
| `internal/settings` | `%LOCALAPPDATA%\DeskSafe`: `settings.json` (load, validate, atomic save); the browser profiles live beside it |
| `web/` | The interface (HTML, CSS, JS modules), embedded |

Removed: `internal/gui`, `internal/ui/widget`, `internal/ui/win32` (the RestoreSafe copy). The COM dialog code needed by `internal/dialog` is taken over from it (origin noted in the file header).

## 8. Size and performance

- **PERF-1** Exe size about 12 MB (measured 11.2 MB for server + pdfcpu; the interface adds < 0.5 MB).
- **PERF-2** From start to usable window about 2 s on a current PC; the browser start dominates. Measured 2026-12-07 (version 158, browser already running): the window appears after 1.5–2.0 s with Chrome and 1.9–2.0 s with Edge in their own profile (AR-2), against 0.75–1.0 s when a running Edge takes it over. The own profile is the price of AR-7.
- **PERF-3** Uploads stream to disk; no file is held in memory as a whole by the server, except where pdfcpu needs it.

## 9. Test plan

- Go unit tests (`internal/server`): security middleware (SEC-8), handles, uploads, all three tools through the API, one job at a time, lifecycle, temp-folder cleanup, window reports (AR-7), with fake dialogs; run with `-race`.
- Go unit tests of `internal/settings` (save/load, bad files, rounding) and `internal/launch` (window arguments, monitor check).
- Existing tests of `internal/pdf` stay.
- JS unit tests for list editing and formats (UI-8).
- End-to-end: the real server with fake dialogs, driven by Playwright in headless Chrome (dashboard, search, breadcrumb, all three tools, keyboard, drop, reload). Done during development; not part of the repository because it needs a browser.
- Manual checklist on Windows 11: start, close window → process ends, second instance, window place restored (moved and resized, maximized, after unplugging a monitor) with Chrome and with Edge only, dialogs appear on top of the app window, drop, each tool, high contrast, 150 % scaling, keyboard-only operation.

## 10. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | Local web interface served by the exe instead of a native Win32 window: faster to extend, all browser capabilities, no hosted server. | 2026-12-05 |
| 2 | Native Open/Save dialogs from the exe, so jobs work with real paths; drag and drop as an alternative via upload. | 2026-12-05 |
| 3 | Browser app window: Chrome, else Edge, else the default browser (same rule as TidySafe); no embedded engine (no WebView2, no Electron). | 2026-12-05, Chrome first since 2026-12-07 |
| 4 | No frontend framework, no build step. | 2026-12-05 |
| 5 | One job at a time per instance; several instances allowed. | 2026-12-05 |
| 6 | Not for RestoreSafe: secrets, long jobs and folder paths argue for native there. | 2026-12-05 |
| 7 | Final name open; "DeskSafe" is the working name. | open |
| 8 | A dashboard as start page, generated from one tool registry, like Deskbench's overview; the sidebar keeps every tool one click away. Revisit the sidebar (collapsible categories) beyond about 20 tools. | 2026-12-05 |
| 9 | Remember the window's size and position (AR-7) in a settings file, `%LOCALAPPDATA%\DeskSafe\settings.json` (local, not roaming: positions depend on the PC's monitors), not the registry, so more settings can follow. Needs an own browser profile (AR-2), about 1 s slower start (PERF-2). Replaces "no settings files" in section 1. | 2026-12-07 |
| 10 | Aligned with TidySafe (the Mac document agent): same look and shell, browser rule with own profile, request guard and headers, `127.0.0.1`, license, Go version. Lifecycle, authentication, the JS requirement and the window restore (AR-7) stay different. | 2026-12-07 |
