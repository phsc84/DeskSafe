# Specification: DeskSafe's window

| | |
|---|---|
| Status | Version 2 (2026-12-24): a native Win32 window replaces the local web interface in Chrome (decision 14). This document was SPEC-webui until then; requirement IDs keep their numbers, IDs that ended are listed in section 11. |
| Builds on | [SPEC-pdf.md](SPEC-pdf.md): what the PDF operations do (unchanged) |
| Name | "DeskSafe" is the working name; the final name is open (section 10). |

## 0. How to use this document

- **Requirement IDs** (`AR-1`, `SEC-6`, `DLG-3`, `UI-4`, `MG-1`, …) identify testable requirements. Reference them in commits, tests and questions.
- **Text wins over wireframes.** Wireframes show layout, content and states, not pixels.
- **Behavior of the tools does not change.** The PDF operations are specified in SPEC-pdf.md; the interface calls them, it never reimplements them.
- **Security requirements (section 4) are not optional.** No feature may weaken them.
- **Ask when something is unclear.** Decisions are in section 10.

## 1. Purpose and scope

**Goal:** many small everyday tools (PDF, pictures, files, audio, passwords) in one lean, offline Windows program, without a browser, without a server, without telemetry and without downloading code at run time.

**In scope:** the application shell, the dashboard (6.0a), native file dialogs, Merge (6.1), Edit pages (6.2), Compress (6.3), Rename (6.4), Audio ([SPEC-audio.md](SPEC-audio.md)), Archive (PDF/A) ([SPEC-pdfa.md](SPEC-pdfa.md)), Images ([SPEC-images.md](SPEC-images.md)), whole folders ([SPEC-folders.md](SPEC-folders.md)), previews of PDF pages ([SPEC-preview.md](SPEC-preview.md)) and the Proton Pass export ([SPEC-passwords.md](SPEC-passwords.md)).

**Out of scope, permanently:** network access of any kind, telemetry, analytics, an installer, background processes after the window is closed. Local data is limited to `%LOCALAPPDATA%\DeskSafe\settings.json` (AR-7, AR-9).

**Not offered (yet):** Explorer context menu, macOS/Linux builds (everything except `internal/gui` and the dialogs is platform-free and tested on Linux), a dark theme.

## 2. How it works

```
 DeskSafe.exe
 ┌────────────────────────────────────────────────────────────────────┐
 │ internal/gui   window, controls, layout     (Windows only)         │
 │      ▲ view.Screen: what to show    │ calls: clicked, typed, dropped│
 │ internal/app   pages, their state and texts, jobs  (platform-free) │
 │      │                                                             │
 │ internal/core  files, batches, undo   → internal/pdf, img, audio … │
 └────────────────────────────────────────────────────────────────────┘
```

- **AR-1** One executable, no runtime dependencies. The controls are those of Windows (common controls 6), called through `golang.org/x/sys/windows`; no cgo, no DLL beside the exe, no browser engine.
- **AR-2** `internal/app` decides what a page shows and what happens on a click. It returns plain values (`internal/gui/view`): text, buttons, fields, tables, tiles. `internal/gui` draws them and calls back. Neither knows the other's inside: the pages are tested without a window, the window with made-up pages.
- **AR-3** One thread owns the window and all state of the pages. Work runs in goroutines and hands its result back to that thread (`Post`). The window never waits for a file, a dialog or a job.
- **AR-3a** A page that shows the same controls as before is updated in place, so focus, caret, selection and scroll position stay. Only a page with other controls is built anew.
- **AR-4** Several instances may run at the same time. No single-instance logic.
- **AR-5** Closing the window ends the program. While a folder run is going, or a job that changes files in place, the window asks first; it then cancels the job, waits for the file in work to be finished or discarded, and ends. On exit the temp folder (AR-6a) is deleted and a copied secret is cleared from the clipboard (SPEC-passwords PUI-4). Signing out of Windows closes the window the same way, without a question.
- **AR-6** A console window never appears (`-H windowsgui`). Errors before the window exists show in a native message box. A panic in a page or the window shows a message box with the first line and ends the program; one in a job fails the job (API-4).
- **AR-6a** Each instance has a temp folder `%TEMP%\desksafe-<random>` for Ghostscript's work files and Undo of the audio tools. Folders of instances that ended without cleaning up are deleted on start when they are older than 24 h; a running instance touches its folder every hour and keeps a file in it open, so that its folder stays even after the PC slept for days (SF-29).
- **AR-7** The window opens where it was last closed: place, size and whether it was maximized are written to `%LOCALAPPDATA%\DeskSafe\settings.json` (`window`, in pixels of the desktop) after every move and on closing. If the title bar would not be on any monitor, the window opens centered with 1000 × 760 DIP, less on a small screen. The smallest size is 820 × 600 DIP. A missing, unreadable or implausible file means the defaults; it never stops the start.
- **AR-8** The sidebar foot offers **Settings file** with the version below it. It shows `settings.json` selected in Explorer, or the folder while nothing has been saved yet. Its tooltip says what is stored.
- **AR-9** The options last used are remembered per tool in `settings.json` (`tools`) and restored on start: Merge's Optimize, the levels of both Compress tools, Convert's format and quality, Resize's percentage. Not remembered: folders, what becomes of the originals of a folder run (SPEC-folders FR-8), and options that delete or remove something (Delete originals, Remove location), which have to be chosen each time. Only known values are restored.
- **AR-10** `%LOCALAPPDATA%\DeskSafe\Chrome` is the browser profile of versions before 2. DeskSafe doesn't use it any more and doesn't delete it by itself; README and checklist say that the folder can go.

## 3. Jobs

- **API-1** One job at a time per instance. While it runs, the controls of every page are disabled except Cancel; going from page to page still works.
- **API-2** A job keeps the PC awake while it runs. Jobs run with a context and write through `fsutil.WriteAtomic`. Overwriting was confirmed in the Save dialog.
- **API-3** An output that is the same file as an input (compared by path and by file identity, so also through a mapped drive) is refused (SPEC-pdf: originals are never modified).
- **API-4** A panic in a job fails the job, one in a batch the file (`internal/guard`).
- **API-5** A small task that only looks at something (reading a file's pages, the preview of Clean up tags, scanning a folder) is not a job: it runs beside the window, a newer one replaces it, and it never blocks other tools.

## 4. Security

DeskSafe has no server and no port, so other programs and web pages can't reach it. What remains is that files from elsewhere are read, and that some tools change files.

- **SEC-1** DeskSafe never opens a network connection or a port. A test checks that none of its packages uses Go's network packages. Two dependencies contain network code that isn't used: pdfcpu, which is set to offline, and wazero, whose modules get no sockets.
- **SEC-6** Only files the user chose in a dialog or dropped on the window are read. Existing files are changed only by Rename (names, RN-9), by folder runs that move or delete originals (SPEC-folders FR-25) and by the audio tools (tags, SPEC-audio section 4), each only for the files on its list.
- **SEC-7** What comes from files (names, tags, titles) is shown as plain text: never as a link, as markup or as an access key (`&`).
- **SEC-8** PDFs, HEIC pictures and audio are parsed by Go code or inside WebAssembly (SPEC-thirdparty). The window gets decoded pixels only.

## 5. Native dialogs and files

- **DLG-1** Open and Save use `IFileOpenDialog` / `IFileSaveDialog` (COM) on a dedicated OS thread (STA), one dialog at a time.
- **DLG-2** The dialog belongs to DeskSafe's window, appears on top of it and blocks it.
- **DLG-2a** Leftovers of a crash or power cut (`.desksafe-<digits>.tmp`, `.<file>.desksafe-tmp`) that are older than a day are deleted when DeskSafe first writes to the same folder again; the second kind only if its file is there.
- **DLG-3** File types: "PDF files (*.pdf)" and "All files (*.*)"; Open offers multiple selection where the page asks for it; Save proposes a name and folder (per tool, section 6) and asks before overwriting. Rename uses Open with "All files (*.*)" only and the folder picker, both with multiple selection. The image tools use their own picture filter (SPEC-images IU-1) and the folder picker for one folder. The audio pages use "Audio (*.mp3;*.flac)" (SPEC-audio AU-2); Edit tags picks a cover with "Pictures (*.jpg;*.jpeg;*.png)" and saves pictures with a JPEG or PNG Save dialog (ED-6).
- **DND-1** Files and folders dropped on the window go to the page that is shown, with their real paths, as if they had been chosen in its dialog: nothing is copied. Each page says which it takes: PDFs, pictures, one export, or anything (Rename). Folders are taken by Rename, by the audio tools and by the folder mode of Compress, Archive and the image tools. Others produce an error line. While a job runs or a dialog is open, a drop is refused.
- **DND-1a** A page can show where to drop files with an area that has a dotted border (Proton Pass viewer, SPEC-passwords PIN-1). The rest of the window takes them all the same.

## 6. Interface

### 6.0 Shell

```
┌────────────────┬─────────────────────────────────────────────────────┐
│ DeskSafe       │ Home › PDF › Merge                    (breadcrumb)  │
│                │ Merge PDFs                                          │
│ ⌂ Home         │ One-line description                                │
│ PDF            │ ┌ list ─────────────────────────────┐  [ buttons ]  │
│ ▸ Merge        │ │                                   │               │
│   Edit pages   │ │                                   │               │
│   Compress     │ └───────────────────────────────────┘               │
│ FILES          │ Info line                             [[ Primary ]] │
│   Rename       ├─────────────────────────────────────────────────────┤
│ Settings file  │ ✔ Result line    ‹Open› ‹Use in…› ‹Show in Explorer›│
│ 0.6.0          │                                                     │
└────────────────┴─────────────────────────────────────────────────────┘
```

- **UI-1** The look of RestoreSafe and TidySafe: their light palette, spacing and Segoe UI Variable. In high contrast the system colors are used and every state also has a sign or a word. The window follows the scale of its monitor (per-monitor DPI v2) and changes of both while it is open.
- **UI-2** Navigation: the sidebar shows **Home** (the dashboard) and every tool under its category. It is not called "All tools", as the sidebar has them all too (SF-116). It is wide enough for the longest name (SF-95). Tool pages have a breadcrumb `Home › <Category>`; both lead to the dashboard. Every page keeps its state while DeskSafe runs.
- **UI-2b** A page with several steps, such as the questions, the summary and *Check kept originals* of a folder run, names its tool in the breadcrumbs (Home › PDF › Archive (PDF/A) › Check kept originals). That link, and the tool in the sidebar, its shortcut included, lead back to the options; not while a job runs.
- **UI-2a** One registry (`internal/app/tools.go`) lists every tool: id, category, name, one-line description, glyph, search keywords and what files it takes. Dashboard, sidebar, breadcrumbs, shortcuts and *Use in…* are made from it.
- **UI-3** Keyboard: `Alt+0` dashboard, `Alt+1`–`Alt+9` a tool; the digit belongs to its tool: Merge 1, Edit pages 2, Compress 3, Archive (PDF/A) 4, Convert 5, Resize 6, Compress pictures 7, Rename 8, Proton Pass viewer 9; the audio tools have none. `/` or `Ctrl+K` search, `Alt+←` or the mouse's back button to the page before, `Ctrl+O` open/add, `Ctrl+S` primary action, in lists `Del`, `Alt+↑`/`Alt+↓`, `Ctrl+A`. Every button and field of a page has an access key (`Alt`+letter), unique on the page, shown when Windows shows them; except buttons and fields that repeat or belong to a part that opens (Reveal, Copy, the fields of Edit tags with their ✕, Tag options, Number tracks), Undo and Redo on Merge and Edit pages (`Ctrl+Z`, `Ctrl+Y`), the *?* of Rename, which is a single sign, and those of the sidebar and the result line. Every control can be reached with Tab and has a name for screen readers.
- **UI-5** Result line, below the page: running (with a progress bar, `k of n · name` where known), done (✔), or an error (✖) in one sentence with the details in its tooltip. It belongs to its page. Long lines wrap. Without a result the line is empty but stays, as high as with buttons, so that nothing on the page moves when a job starts or ends (SF-111).
- **UI-5a** After a job with one output (`.pdf`, `.jpg`, `.png`), the result line also offers **Open** (default program) and **Use in…**, a menu of the tools that take the output, which opens the tool with the file. **Show in Explorer** selects the output.
- **UI-5b** **Cancel** stands in the result line while a job runs that can be interrupted, from 0.5 s on. "Cancelled. Nothing was written."; batches keep finished files. `Esc` presses it.
- **UI-5c** What went wrong with a file is said in words, the same for every tool: in use (just that, without a guess by what, SF-110), access denied (protected or in use), the disk is full, the file no longer exists, the folder can't be found, the drive or network folder can't be reached, write-protected, the name or path is too long. Never the name of a temporary file or of a Windows function; other errors in Windows' own words, without the path.
- **UI-6** While a job runs: API-1.
- **UI-7** All texts are English and use the user's words, not technical ones.
- **UI-8** Lists keep up to 20,000 rows usable: the table asks for the text of a row only when it is drawn.
- **UI-10a** **Undo** and **Redo** (`Ctrl+Z`, `Ctrl+Y` or `Ctrl+Shift+Z`; not in text fields) on Merge and Edit pages: every change of the list, with its selection, up to 100 steps, in memory. Opening another PDF on Edit pages starts anew.
- **UI-10b** No work is lost by accident. Opening or dropping another PDF on Edit pages while the list differs from the opened or last saved one asks "Discard the changes to <name>?" with **Discard** and **Keep editing** (default; Esc). Closing the window asks one question for everything that would be lost: these changes, two or more files in Merge that weren't merged, and unsaved changes in Edit tags (SPEC-audio ED-7). Going to another page asks nothing, as every page keeps its state.
- **UI-10c** A text field takes 30,000 characters. Input that doesn't fit is cut off there, and the line below the field says so ("Only 30,000 characters fit here. The rest was left out.", with the name of the field if the line has several) until there is room again. Screen readers read it with the field.
- **UI-11** Nothing overlaps or is cut off at 100, 150 and 200 % and at the smallest window size: rows of controls wrap, texts wrap or end in "…" with the whole text as tooltip, and a page higher than the window scrolls. Tests check this for every page.
- **UI-15** A page changes at once: while its controls are made anew or move, a picture of the window as it was covers it, and goes when the new page is painted completely. Texts that change in place, such as the progress of a job, need none.

### 6.0a Dashboard

- **DB-1** One section per category, in registry order: heading, then a grid of tool cards (as many columns as fit). Every card is 248 DIP wide, however wide the window is; the rest of the row stays empty (SF-137). Descriptions fit into two lines.
- **DB-2** A card shows the tool's glyph, name and one-line description. The whole card is one button: click, Enter or Space opens the tool page. Cards are reachable with Tab.
- **DB-3** Search filters the cards as you type, matching name, description, category and keywords (case- and accent-insensitive, every word must match). Categories without matches are hidden; with no match at all, the page says "No tool matches "…"." `Enter` in the search box opens the first match, `Esc` clears it.
- **DB-4** Files dropped on the dashboard: a dialog asks what to do with them and lists the tools that take them, e.g. for one PDF Edit pages, Compress and Archive, for several Merge, Compress and Archive, for pictures the image tools. The choice opens the tool with the files in it. For folders: every tool that takes them; for other files: Rename; for MP3 and FLAC also the audio tools.

### 6.1 Merge

- **MG-1** Add files… opens the Open dialog with multiple selection; files are appended in the dialog's order. The same file may be added more than once. Dropped PDFs are appended too, in the order Windows gives them.
- **MG-2** Unreadable files, and files protected against changes (owner password; pdfcpu can't merge them), are skipped; the result line says how many, the tooltip lists them with their errors.
- **MG-3** (Or as thumbnails, SPEC-preview.) Rows `# · File · Pages · Size · Folder`. Move up / Move down move the selection by one, blocks together; Remove removes the selection; Clear empties the list.
- **MG-4** Enabled: Move up/down and Remove with a selection; Clear with rows; **Merge…** with at least two rows.
- **MG-5** Merge… opens the Save dialog with `merged.pdf` in the first file's folder.
- **MG-6** Info line: `N files · M pages`, then how many are damaged (SPEC-pdf PE-7), and how many of them have something that the merged file won't: a digital signature, the mark as PDF/A (SF-50), tags for screen readers (SF-53), additional properties such as a copyright (SF-63), calculations in a form that isn't the first (SF-52). Also a form that only Adobe Reader shows (SF-71).
- **MG-7** Checkbox **Optimize losslessly** (Alt+O) left of Merge…, off by default; the choice is remembered (AR-9): off, Merge only merges; on, the result is also optimized as Compress does at Lossless (identical fonts and images stored once, unused objects dropped, object streams). Off by default because the optimizing, though lossless, is extra processing that could go wrong on unusual files. Disabled while busy (UI-6).

### 6.2 Edit pages

- **PG-1** Open PDF… (or a drop) loads one file and lists its pages in order. A file that can't be read leaves the current one in place; the result line says why. If the list was changed while the new file was being read, DeskSafe asks as in UI-10b before replacing it.
- **PG-2** (Or as thumbnails, the default, SPEC-preview.) Rows `Position · Page · Change`. Change reads `moved` when the row's page differs from the page at the same position in the remaining pages sorted ascending, so deleting alone marks nothing as moved.
- **PG-1a** **Close PDF** empties the page; with unsaved changes it asks first (UI-10b).
- **PG-3** Move up/down/top/bottom act on the selection (blocks move together); Reverse all reverses the list; Delete removes the selection; Reset restores the original list. Nothing is written until Save as….
- **PG-4** Deleting every page is refused ("At least one page must stay.").
- **PG-5** Enabled: moves and Delete with a selection; Reverse all with two or more pages; Reset when the list differs from the original; **Save as…** when a file is open.
- **PG-6** Save as… proposes `<name>-edited.pdf` next to the original and writes exactly the listed pages in list order (`pdf.Rearrange`).
- **PG-6a** The rest of the document stays (SPEC-pdf PE-1). Below the file's name, the page says what the new file won't have: the part of a damaged file that can't be read (SPEC-pdf PE-7), a valid digital signature, the mark as PDF/A (SF-50) and, when pages are deleted or only some are saved, the tags for screen readers and what the metadata say beyond the properties, such as a copyright (SF-63). If the document could only be copied page by page, the result line names what is missing (PE-4). The notes on signatures and PDF/A are also on Compress; Merge has its own (MG-6). A form that only Adobe Reader shows (XFA, SPEC-pdf PE-8) is named, too.
- **PG-7** Info line: `X of N pages`, then ` · k deleted`, ` · order changed` and/or ` · k rotated`, or ` · unchanged`.
- **PG-8** **Rotate left** and **Rotate right** turn the selected pages by 90°, added to the page's own rotation. Change and the tile's badge say `rotated`; tiles turn at once, without a new preview.
- **PG-9** **Save selection as…** writes only the selected pages (`<name>-pages.pdf`) and leaves the list as it is.

### 6.3 Compress

- **CP-1** **Add PDFs…** (or a drop) lists PDFs; Remove and Clear as on the image pages (SPEC-images section 5), with the same list, thumbnails, output choice and result column. Unreadable files are listed with the reason and skipped.
- **CP-2** **Quality of pictures**: Unchanged / High (85) / Medium (75, recommended, preselected) / Low (60) as radio buttons, with one line about the chosen one; the last choice is remembered (AR-9). It is the quality of the result, as on the image pages (SF-121). The settings and the code call them `lossless`, `light`, `medium` and `strong`.
- **CP-2a** A source switch **Files / Folder** as on the image pages; folder mode as SPEC-folders 7.4.
- **CP-3** With one readable file, the output choice is hidden and Compress opens the Save dialog with `<name>-compressed.pdf` next to the original.
- **CP-4** Its result: `before → after (change %) · k of n images re-encoded · duration`; when the file didn't get smaller, the line adds " · already well optimized" (the file is still written).
- **CP-5** With several, each output is `<name>-compressed.pdf`, or the first free `… (n)`, next to its original or in the chosen folder. One file after the other, as the pictures of one use all CPUs. The result column shows the size after or the error, the result line the sums. After a cancel, finished files stay.
- **CP-6** While one file is compressed, the line shows `k of n pictures`.

### 6.4 Rename (category Files)

Bulk renaming with a live preview, as flexible as PowerToys PowerRename (photo metadata variables excepted, later). Unlike the PDF tools, it changes the user's files in place: the preview is the confirmation, and **Undo** takes the last rename back.

```
 Rename files
 Rename many files and folders at once. The preview shows every new name before anything changes.
 Search for   [______________________]  ☐ Use regular expressions (?)  ☑ Match all occurrences  ☐ Case sensitive
 Replace with [______________________]  ☐ Enumerate items  ☐ Random values   ‹Variables›
 Apply to [Name only ▾]  Capitalization [Unchanged ▾]  Date/time from [Created ▾]   Include ☑ Files ☑ Folders ☑ Items inside folders
 ┌ Name ────────────┬ New name ────────┬ Folder ─────────────┐  [ Add files…  ]
 │ IMG_0001.jpg      │ Holiday 001.jpg  │ C:\Users\…\Photos   │  [ Add folder… ]
 │ IMG_0002.jpg      │ Holiday 002.jpg  │ C:\Users\…\Photos   │  [ Remove ]  [ Clear ]
 └───────────────────┴──────────────────┴─────────────────────┘  [ Undo ]
 12 items · 5 to rename                          ☐ Only changed  [[ Rename ]]
```

- **RN-1 Adding.** **Add files…** opens the Open dialog for any file type with multiple selection; **Add folder…** opens a folder picker with multiple selection. An added folder is listed together with everything inside it (all levels; links and junctions are listed neither nor followed); at most 20,000 items per add. The same item is listed once (adding it again is ignored). Files and folders dropped on the window are added the same way. Remove takes the selection off the list, Clear empties it; nothing on disk changes.
- **RN-2 Which items are renamed.** An item is *eligible* if its kind is included (**Files**, **Folders**) and, for items found inside an added folder, **Items inside folders** is on. Only eligible items get a new name.
- **RN-3 Apply to.** *Name only* (default): the part before the last dot; folders and names like `.gitignore` have no extension, so their whole name is the name. *Extension only*: the part after the last dot (folders unchanged). *Name and extension*: the whole name.
- **RN-4 Search.** Plain text by default; with **Use regular expressions** a regular expression in JavaScript's syntax (PowerRename's default flavor), lookahead, lookbehind and backreferences included. Go's own package lacks these three, so `internal/rename/regex` is a small matcher of its own; an expression that would take too long on a name (e.g. `(a+)+$`) is reported instead of blocking the window. **Match all occurrences** replaces every match, otherwise the first. **Case sensitive** off by default. An invalid expression shows its error in the info line and renames nothing. An empty search matches nothing; capitalization then applies to every eligible item. A small **?** at the top right of *Use regular expressions* has basic examples: in a small panel below it while the mouse rests on it, and on the page after a click, where they can be copied; another click hides them (SF-108, SF-112). The examples and the variables (RN-5) stand in as many columns as the window has room for (SF-113).
- **RN-5 Replace with.** Text with these variables, all English and in local time:
  - `$$` a literal `$`. With regular expressions: `$&` the match, `$1`…`$99` groups, `$<name>` named groups.
  - Dates of the item (created or modified, **Date/time from**): `$YYYY` `$YY` year, `$MMMM` `$MMM` `$MM` `$M` month (name, short name, 2 digits, number), `$DDDD` `$DDD` `$DD` `$D` day (weekday, short weekday, 2 digits, number), `$hh` `$h` hour (24 h), `$mm` `$m` minute, `$ss` `$s` second, `$fff` milliseconds.
  - With **Enumerate items**: `${}` a counter, with optional `start=`, `increment=`, `padding=` (e.g. `${start=1,padding=3}` → 001, 002, …). Default start 0, increment 1, no padding, as PowerRename. The counter counts the eligible items that match, in the order of the list (RN-7a).
  - With **Random values**: `${rstringalnum=N}`, `${rstringalpha=N}`, `${rstringdigit=N}` random letters and/or digits, `${uuid}` a random UUID. Each item keeps its random values while it is listed, so preview and result agree.
  - `${…}` that isn't enabled or not known stays as written. ‹Variables› shows this list on the page.
- **RN-6 Capitalization**, applied after replacing, to the part chosen in Apply to: *Unchanged*, *lowercase*, *UPPERCASE*, *Title case* (words capitalized except short ones such as a, and, of, the – the first word always), *Capitalize Each Word*.
- **RN-7 Preview.** Rows `Name · New name · Folder`; folders carry a folder glyph. *New name* is empty when the item stays as it is, or names the problem: an empty name, characters `\ / : * ? " < > |` or control characters, a trailing dot or space, a reserved name (`CON`, `PRN`, `AUX`, `NUL`, `COM1`–`COM9`, `LPT1`–`LPT9`, also with an extension), more than 255 characters, or the same name as another listed item in the same folder (case-insensitive). **Only changed** hides unchanged rows. The preview updates as you type.
- **RN-7a Sorting.** A click on a column header sorts by that column, another one reverses; case and accents don't count, and 2 comes before 10. The items are in the order they were added until then, and again after Clear. Added and renamed items are sorted in. Sorting by *Name* or *Folder* also sets the order that counters follow (RN-5). Sorting by *New name* moves only the rows, as the new names can depend on the order; items that stay as they are come last (SF-115).
- **RN-8 Info line:** `N items · k to rename`, then ` · p problems` or the regular expression's error.
- **RN-9 Rename** (Ctrl+S) is enabled when something would change and there are no problems. Rename checks everything again before touching anything, including names already taken on disk by items not being renamed; if anything is wrong, nothing is renamed and the rows show why. Then it renames items inside folders before the folders themselves, uses temporary names for swaps (a ↔ b) that tell which item is which (`photo (renaming).jpg`, should the PC stop then), never replaces an existing file, refuses an item whose path Windows would change (a name that ends with a dot or a space leads to its neighbour, SF-64), and goes on after a failure (e.g. a file in use). Result: `Renamed k items · duration`, or `Renamed k of n items; m failed` with the reasons in the tooltip; when the drive or share has gone, the reason is "The folder can't be reached.", not that the items no longer exist (SF-5). The list shows the new names afterwards; an item that got neither its new name nor its old one back is listed under the one it has. A file that another program has open for a moment is tried again, for up to 1 s per run in all. Every other page that lists a renamed file, and the Undo of the audio tools, follows it to its new name, also through swaps and shifted numbers.
- **RN-10 Undo** gives the items of the last rename their previous names, with the same checks. It's available until the next rename, until Clear, and while DeskSafe runs; items renamed or removed meanwhile by others fail with a reason, the rest are restored. What failed can be undone again.
- **RN-11 Access keys:** Search for (S), Replace with (W), regular e**x**pressions, matc**h** all, case sens**i**tive, **E**numerate, random **v**alues, varia**b**les, apply **t**o, capitali**z**ation, **d**ate/time from, **F**iles, fo**l**ders, items i**n**side folders, Add files (A), Add f**o**lder, Re**m**ove, **C**lear, **U**ndo, only chan**g**ed, **R**ename. Ctrl+O is Add files…. Options keep their values while DeskSafe runs; they aren't saved.

## 7. Packages

| Package | Role |
|---|---|
| `cmd/desksafe` | Entry point; compiles Ghostscript in the background (SPEC-pdfa PX-3) |
| `internal/app` | The pages: state, texts, what a click does; the tool registry; jobs. Platform-free |
| `internal/core` | What the pages need from the engines: inspecting files, Compress for several files, Rename with Undo, audio runs with Undo, checking saved options, the temp folder. Platform-free |
| `internal/gui/view` | What a page consists of: plain values |
| `internal/gui` | The window: draws a `view.Screen`, brings back what the user does |
| `widget`, `win32`, `guitest` of [safekit](https://github.com/phsc84/safekit) | Controls in the common look; thin wrappers of Windows functions; help for tests with real windows. RestoreSafe, TidySafe and DeskSafe share them (`docs/SPEC-toolkit.md` there) |
| `internal/pdf`, `internal/fsutil` | PDF operations; atomic writes, output naming, rename without replacing |
| `internal/dialog` | Open and Save dialogs, Explorer, default programs |
| `internal/settings` | `settings.json`: load, validate, atomic save |
| `internal/rename`, `internal/rename/regex` | Rename (6.4): new names (variables, capitalization, checks), execution (deepest first, temporary names for swaps, never replacing), folder listing; the regular expressions |
| `internal/heif`, `internal/img` | Image tools ([SPEC-images.md](SPEC-images.md)) |
| `internal/pdfa`, `internal/wasmrt` | Archive (PDF/A) with Ghostscript as WebAssembly; the shared wazero runtime ([SPEC-pdfa.md](SPEC-pdfa.md), [SPEC-thirdparty.md](SPEC-thirdparty.md)) |
| `third_party/…` | Embedded WebAssembly modules from DeskSafe's own forks, with version, checksum and licence (SPEC-thirdparty TP-5) |
| `internal/preview`, `internal/ghostscript` | Previews; the shared Ghostscript module ([SPEC-preview.md](SPEC-preview.md)) |
| `internal/protonpass`, `internal/clipboard` | Proton Pass viewer: engine, clearing the clipboard ([SPEC-passwords.md](SPEC-passwords.md)) |
| `internal/batch`, `internal/guard` | Many files at the same time; panics that cost one file only |
| `internal/folderrun`, `internal/recycle` | Folder runs; the Recycle Bin and sleep prevention ([SPEC-folders.md](SPEC-folders.md)) |
| `internal/audiotag`, `internal/audio`, `internal/audiodec`, `internal/loudness` | Audio tools ([SPEC-audio.md](SPEC-audio.md)) |

Removed with version 2: `internal/server`, `internal/launch`, `web/`, `cmd/passview`, and with them Node.js, npm and Playwright in CI.

## 8. Size and performance

- **PERF-1** Exe size at most 40 MB; most of it is Ghostscript (17.6 MB).
- **PERF-2** From start to a usable window under 0.5 s on the reference PC (about 0.3 s, the first start 0.6 s; the Chrome window took 2 s).
- **PERF-3** A click, a key or scrolling answers within 100 ms, also with 20,000 files in a list. Typing in Rename with 20,000 items may take up to 300 ms per change.
- **PERF-4** Going through all pages again and again doesn't use up windows, fonts or bitmaps (tested).

## 9. Test plan

- `internal/app`, `internal/core`, `internal/rename`: Go tests with `-race` on Linux and Windows, with made-up dialogs and real engines: every page's buttons, texts and states; jobs, cancel, undo; what must ask first.
- `internal/gui` on Windows, with real windows: UI-11 for every page at three scales and two sizes; Tab order and names; focus, caret and selection while a page changes; tables and tiles by mouse and keyboard; drag and drop; PERF-4; access keys unique per page.
- `internal/gui` and `internal/dialog`, what a person would do by hand: files dropped from Explorer, a monitor with another scaling, high contrast (CI only), the mouse's back button, every native dialog with its owner and its answer.
- `internal/filecheck`: made-up PDFs of every kind go through *Archive*, *Compress*, *Edit pages*, *Merge* and the preview, and the PDF reader of Windows, `pdftotext` and veraPDF compare the results with the originals. `scripts/check-files.ps1` runs it in CI, and for a folder of real PDFs on the PC.
- The built exe starts, shows its window, answers, ends when it is closed and leaves no temp folder; two at once; closed while minimized, it comes back at its old place: `scripts/check-start.ps1` (CI, Windows).
- `cmd/desksafe`: the layers of section 7 (`TestLayers`: pages know no window, the window knows no page, what works on files knows neither, no package starts programs) and the direct dependencies (`TestModules`).
- `staticcheck` (CI); [SPEC-refactoring.md](SPEC-refactoring.md) says what else is measured in a refactoring round.
- What needs real files or a person: [GUIDE-test.md](GUIDE-test.md).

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
| 12 | Tools that wait for tests are integrated behind `-experimental` / `DESKSAFE_EXPERIMENTAL=1` and hidden otherwise; first: Archive (PDF/A). Replaced by decision 17. CI runs vet, the Go and JS tests on Linux and `build.ps1` on Windows. | 2026-12-09 |
| 13 | Aligned with TidySafe's PC app `tidysafe-pc` (TidySafe SPEC §20.8, which lists the details and the differences), the second Windows program of the family: the same browser launcher (`internal/launch`, copied there), `%LOCALAPPDATA%\<Name>` with atomically written JSON files and the browser profiles, the GUI subsystem with start errors in a message box (AR-6), resources from `winres/winres.json` through `go-winres` with the same manifest values, Win32 only through `golang.org/x/sys/windows`, the same build flags, Windows amd64 only. Code is copied with an origin note, not shared as a module; a change to one copy is made to the other. Different by design: TidySafe runs one resident instance with a fixed port (8484, outside the dynamic range DeskSafe's random port comes from) and doesn't remember the window place. | 2026-12-15 |
| 14 | **A native window instead of the local web interface in Chrome**, as TidySafe since its M6. Replaces decisions 1, 2 (upload), 3, 4 and 10. Why: no browser needed on the PC, no port and token, starts at once, dropped files keep their paths (Rename and the audio tools can take them, nothing is copied), and one toolkit for RestoreSafe, TidySafe and DeskSafe. WebView2 was considered and rejected: it keeps the web interface and its server or bridge, and adds a browser engine that Windows updates by itself. | 2026-12-24 |
| 15 | The regular expressions of Rename keep JavaScript's syntax with an own small matcher (RN-4), so nothing that worked before stops working. | 2026-12-24 |
| 16 | Folder runs show progress and summary on the page instead of a modal window (SPEC-folders FR-14); questions are native task dialogs. | 2026-12-24 |
| 17 | No experimental mode: every tool of the registry is shown. Nothing is released yet, so hiding tools protected nobody. | 2026-12-27 |

## 11. Requirements that ended with version 2

AR-2 to AR-5 and AR-7 have new meanings (section 2). Ended: the API table; SEC-2 to SEC-5 (token, Host, Origin, Content-Security-Policy); UP-4 and DND-2, DND-3 (uploads); PSEC-1, PSEC-3, PSEC-5 and PSEC-6 of SPEC-passwords (server, headers, extensions). The old text is in the Git history of `docs/SPEC-webui.md`.
