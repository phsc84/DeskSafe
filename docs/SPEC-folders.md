# Specification: DeskSafe folder runs

| | |
|---|---|
| Status | Draft 4 (2026-12-14): implemented behind `-experimental`; *Delete originals* additionally behind `-experimental-delete` (FR-8a). Changes found while implementing: FR-2, FR-7, FR-10, FC-5, FP-5, section 8 (decisions 12–15). Open: the manual check in section 11. Draft 3 (2026-12-10): FP-3 naming changed, Delete originals gated (FR-8a), PDF/A duration note (FP-6), package table (section 12), decisions 9–11. Draft 2: open points decided (decisions 6–8). Draft 1 (2026-12-10). |
| Builds on | [SPEC-webui.md](SPEC-webui.md): shell, security, dialogs, API. [SPEC-pdfa.md](SPEC-pdfa.md): Archive (PDF/A). [SPEC-images.md](SPEC-images.md): Convert, batch engine. Section 9 lists what changes in those documents. |

## 0. How to use this document

Same rules as SPEC-webui section 0: requirement IDs (`FR-1`, `FP-1`, `FC-1`, …) are testable, text wins over wireframes, security (SPEC-webui section 4) is not weakened by anything here. Where this document and SPEC-pdfa or SPEC-images disagree, this document wins for folder runs (section 9).

## 1. Purpose and scope

**Goal:** convert a whole folder tree in one run — an iPhone photo archive from HEIC to JPEG, or a document archive to PDF/A — optionally removing the originals afterwards, with a clear view of progress and a summary of what happened to every file.

**In scope:** a **folder mode** for two tools:

| Tool | Page | Files picked up |
|---|---|---|
| Archive (PDF/A) | `#pdfa` | `*.pdf` |
| Convert (Images) | `#convert` | HEIC/HEIF by default, optionally all supported pictures (FC-1) |

Shared by both: choosing a folder, scanning it (with subfolders), output options, **Delete originals**, a **progress window** and a **summary** with a report. Like the two tools, folder mode is visible only with `-experimental` until the tools are released.

**Not offered (yet):** folder mode for Resize, image Compress and PDF Compress (deleting originals after a lossy step can't be undone; the shared mechanism allows adding them later); dropping a folder (browsers give no path); watching a folder; scheduled runs; resuming an interrupted run as such (a new run skips finished files, FR-7).

## 2. Choosing and scanning

- **FR-1** Both pages get a source switch **Files** (today's behaviour) / **Folder**. In Folder mode, **Choose folder…** (Ctrl+O) opens the native folder picker for one folder; the server returns an input handle (SEC-6). The page shows the folder's path, shortened at the start (full path as tooltip). Dropping a folder shows "Folders can't be dropped. Use Choose folder…".
- **FR-2** **Include subfolders**, on by default. All levels are searched. Links, junctions and mount points are neither listed nor followed (as RN-1). Hidden and system files and folders are skipped, and so are names that start with a dot: on shares of a Mac or a NAS they are hidden files (`._IMG_1.HEIC` is not a picture). A folder that can't be read is counted on the page and becomes a failed row of the run. DeskSafe's own temporary files are ignored. The output folder (FR-6), if it lies inside the chosen folder, is excluded from the scan.
- **FR-3** Files are picked up by extension (case-insensitive); the content is checked when the file is processed (IM-1, section 4 of SPEC-pdfa), and a mismatch ends as a failed file.
- **FR-4** Scanning starts as soon as a folder is chosen and again when an option that changes the file set changes (subfolders, FC-1 filter, FR-7, output folder). It runs as a job (API-1), can be cancelled, and shows "Scanning… n files found". Result on the page: `N files in M folders · total size`, plus `k already converted` (FR-7). The scan reads no file contents. It also notes which drives involved have no Recycle Bin (FR-10).
- **FR-5** At most 20,000 matching files per run (as RN-1). Above that the scan stops with "More than 20,000 files. Choose a smaller folder." and the start button stays disabled.
- **FR-5a** The server scans again when the run starts, so files added or removed in the meantime are handled correctly; the progress window shows the new total.

## 3. Output

- **FR-6** Output options as OUT-1: **Next to each original** (default) or **In this folder:** `<folder>` with **Choose…**. With a chosen folder, the relative subfolder structure is recreated there (folders are created as needed).
- **FR-7** **Skip files that are already converted**, on by default: a file is skipped when its expected output name (FP-3, FC-3, without IM-11 suffix) already exists. This makes a second run after a cancel continue where the first stopped, and skips iPhone exports that already have a JPEG next to the HEIC. A file named like an output (`<name>-pdfa.pdf`) whose source `<name>.pdf` is next to it is skipped as "made by an earlier run". Off: IM-11 applies (` (1)`, ` (2)`, …).
- **FR-7a** Each output gets the original's creation and modification time, so sorting by date in Explorer stays the same after a conversion (and after the original is deleted).

## 4. Deleting originals

- **FR-8** Checkbox **Delete originals after successful conversion**, off by default and not remembered (it is off every time the page opens and after each run).
- **FR-8a** While Convert or Archive (PDF/A) is still experimental, **Delete originals** is offered only after their real-file tests have passed (SPEC-pdfa SP-1 to SP-3, SPEC-images HS-2 and HS-3); until then the checkbox is absent and the server refuses `deleteOriginals: true`. For those tests, `-experimental-delete` (or `DESKSAFE_EXPERIMENTAL_DELETE=1`) offers it; it includes `-experimental`.
- **FR-9** An original is deleted only when all of these hold:
  1. the output was written completely and renamed into place (IM-11, `fsutil`);
  2. the output was opened again and verified (FP-4, FC-4);
  3. there is no tool-specific reason to keep it (FP-5, FC-5);
  4. the original is still the file that was converted (same size and modification time);
  5. it can go to the Recycle Bin, or its drive has none and permanent deletion was confirmed for this run (FR-10, FR-12a).

  Otherwise the original stays, and the summary names the reason.
- **FR-10** Deleting means moving to the **Recycle Bin** (`IFileOperation`, no UI) wherever the drive has one. On drives without a Recycle Bin (network shares such as the NAS, some removable drives), originals are **deleted permanently**, but only after the second confirmation (FR-12a). A file on a drive *with* a Recycle Bin that still can't be recycled (e.g. larger than the bin allows) is never deleted permanently: it stays, "original kept (couldn't be moved to the Recycle Bin)". Windows' own flags don't ensure this: without a dialog, `IFileOperation` deletes permanently where there is no bin, even with `FOFX_RECYCLEONDELETE` (measured 2026-12-14). `internal/recycle` therefore passes a progress sink whose `PreDeleteItem` refuses every deletion that isn't a move to the bin. Drives without a bin are network shares, removable and optical drives (by drive type; links, mapped and substituted drives are resolved first). If the type can't be determined, the drive counts as one with a bin.
- **FR-11** Each original is deleted right after its own output has been verified, not at the end of the run. A cancel, crash or power loss therefore never leaves a deleted original without a verified output.
- **FR-12** With the option on, the start button reads **Convert and delete originals…** and opens the progress window first with a confirmation: "N originals will be moved to the Recycle Bin, each after its conversion has been checked." plus the tool notes (FP-5, FC-5), and **Continue** / **Back**.
- **FR-12a** Second confirmation, shown after FR-12 only when the scan found matching files on drives without a Recycle Bin: "k originals are on drives without a Recycle Bin (`\\NAS\Photos`, …). They will be **deleted permanently** and can't be restored." The default button is **Keep these originals**; the other is **Delete permanently**, which takes effect only after its checkbox "I understand that these files can't be restored" is ticked. *Keep these originals* starts the run with those originals kept ("original kept (no Recycle Bin, not confirmed)"); `Esc` means Back. The confirmation applies to this run only.
- **FR-13** Only originals that this run converted are deleted. Other files (e.g. a Live Photo's `.MOV`, `.AAE` edit files, sidecar files) and folders, including folders that become empty, are never touched.

## 5. Progress window

```
┌ Converting pictures ─────────────────────────────────────────┐
│ ████████████████░░░░░░░░░░░░  163 of 412 · 40 %                 │
│ 2023\Summer\IMG_4711.HEIC                                         │
│                                                                   │
│ Converted 158 · Skipped 3 · Failed 2 · Originals deleted 155     │
│ 701 MB → 512 MB · 1 min 12 s elapsed · about 1 min 50 s left     │
│                                                       [ Cancel ]  │
└───────────────────────────────────────────────────────────────────┘
```

- **FR-14** A modal window inside the page (HTML `<dialog>`, not a browser popup), opened when the run starts. The page behind it is disabled (UI-6). It can't be closed while the run is going, only cancelled; `Esc` means Cancel.
- **FR-15** Contents: progress bar with `done of total · percent`; the current file as a path relative to the chosen folder (shortened at the start; with several files at once, the most recently started one); counters Converted · Skipped · Failed · Originals deleted (the last only with FR-8); size before → after so far; elapsed time and estimated time left (shown after at least 5 files or 10 s, from the average of the files so far).
- **FR-16** The browser tab title shows the progress (`40 % · DeskSafe`), so it is visible while the window is minimised.
- **FR-17** **Cancel** asks no question. Files being processed are discarded (IM-14, PA-8); finished outputs stay; originals already deleted stay deleted (in the Recycle Bin, or permanently under FR-12a). The window then shows the summary marked "Cancelled".
- **FR-18** While a run is going, Windows is kept from sleeping (`SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED)`); the display may still turn off.
- **FR-19** The page polls the job at most every 500 ms; the poll returns counters only, not per-file results (section 8).

## 6. Summary

```
┌ Done with problems ──────────────────────────────────────────┐
│ 405 converted · 3 skipped · 4 failed · 4 min 21 s             │
│ 1.71 GB → 1.18 GB                                              │
│ Originals: 281 moved to the Recycle Bin · 120 deleted          │
│            permanently · 4 kept                                │
│                                                                │
│ ▾ Failed (4)                                                   │
│   2021\IMG_0003.HEIC   HEIC variant not supported (iPhone …)   │
│ ▾ Original kept (4)                                            │
│   2022\IMG_1200.HEIC   EXIF too large, not kept                │
│ ▸ Skipped (3)                                                  │
│                                                                │
│ [ Show in Explorer ]  [ Save report… ]              [[ Close ]] │
└────────────────────────────────────────────────────────────────┘
```

- **FR-20** When the run ends, the progress window turns into the summary. Heading: **Done**, **Done with problems** (any failed file or kept original), **Cancelled**, or **Failed** (the run itself couldn't continue, e.g. the folder disappeared).
- **FR-21** Totals: converted, skipped, failed, duration, size before → after; with FR-8 also originals moved to the Recycle Bin, originals deleted permanently (only if any), and originals kept.
- **FR-22** Problem lists, grouped by outcome (Failed, Original kept, Skipped) and within each by reason, with the relative path and the reason per file. Failed and Original kept are expanded, Skipped collapsed. At most 500 rows are shown per group; the report has all.
- **FR-23** Buttons: **Show in Explorer** (the output folder, or the chosen folder for *Next to each original*); **Save report…** opens the Save dialog with `DeskSafe-<tool>-<yyyy-mm-dd-hhmm>.csv` in Documents and writes one row per file: relative path, output, outcome, reason, size before, size after, original (`recycled` / `deleted permanently` / `kept` / –), warnings. UTF-8 with BOM, separator `;`, so Excel opens it directly; a text that starts with `=`, `+`, `-` or `@` gets a leading `'`, so Excel doesn't run a file name as a formula. **Close** returns to the page, whose result line keeps the totals (FR-21) until the next run.
- **FR-24** The report can be saved as long as the page is open and no new run has started.

## 7. Tool specifics

### 7.1 Archive (PDF/A)

- **FP-1** Files `*.pdf`. One file at a time (PA-5 memory, API-1); the per-file limits PA-7 (size), PA-9 (timeout) and PA-10 (errors) apply to each file, and a failure only fails that file (IM-12).
- **FP-2** Each file is analysed first (SPEC-pdfa section 4). Blocking findings (AN-2) → skipped with the message. Files already marked PDF/A → skipped ("already PDF/A-2b"), unless **Also convert files already marked PDF/A** (off by default) is on. Warnings (AN-3) don't stop a file; they go into the report.
- **FP-3** Names: `<name>-pdfa.pdf` (as PU-3). With **Delete originals**, the output takes the original's name `<name>.pdf` instead, so the folder looks the same afterwards: the output is written as `<name>-pdfa.pdf` (IM-11), verified, the original is deleted (FR-10), and then the output is renamed to `<name>.pdf`. If the original stays (any FR-9 reason), the output keeps `<name>-pdfa.pdf`. A crash between deleting and renaming leaves `<name>-pdfa.pdf`, which FR-7 recognises as already converted. For FR-7, a file counts as already converted when `<name>-pdfa.pdf` exists, or, with *Delete originals*, when `<name>.pdf` itself is marked PDF/A-2b (FP-2).
- **FP-4** Verification: every CK-1 check passed. A failed check → the output is written, the original stays ("basic check failed: …").
- **FP-5** The original also stays when the conversion loses content, i.e. with these AN-3 findings: attachments, form fields, fonts not embedded, or a file structure that had to be repaired (AN-2 warning). Digital signatures count too: the converted file is a new, unsigned document. Removing scripts or an owner-only encryption and converting colours to RGB don't keep it. The confirmation (FR-12) says so.
- **FP-6** The scan result and the confirmation (FR-12) say that PDF/A converts one file at a time and that large folders can take hours (up to half a second per page, PPERF-3).

### 7.2 Convert (Images)

- **FC-1** Source filter: **HEIC only** (`*.heic`, `*.heif`; default) or **All supported pictures** (the extensions of IU-1). Options CV-1 (JPEG/PNG), CV-2 (quality) and IM-7d (remove location) apply as on the page.
- **FC-2** In folder mode, files already in the target format are skipped ("already JPEG"), unlike CV-3: otherwise *Delete originals* would replace a picture with a re-encoded copy of itself. Up to `min(NumCPU, 4)` files at a time (IM-13).
- **FC-3** Names as OUT-3 (`IMG_0412.HEIC` → `IMG_0412.jpg`), then FR-7 or IM-11.
- **FC-4** Verification: the output is decoded again; its pixel size must match, and EXIF and ICC must be present when the source had them.
- **FC-5** The original stays when metadata was dropped (IM-7c: EXIF or XMP too large; a colour profile that isn't in the output), when transparency was flattened (IM-8), when only the first frame of an animation was converted (GIF, PNG), and for every TIFF (its metadata and further pages aren't carried over, IM-7). Information that JPEG/PNG can't hold (IM-4: HDR gain map, depth map of portrait photos, Live Photo frames) does **not** keep the original; the confirmation (FR-12) says "HDR and depth information from iPhone photos is not kept."

## 8. API

Changes to SPEC-webui section 3:

| Method and path | Change |
|---|---|
| `POST /api/dialog/folder` | Body adds `purpose: "input" \| "output"`. An `input` handle is valid only as a scan's or job's `inputFolder`. |
| `POST /api/scan` | New. Body `{tool, inputFolder, subfolders, filter, output, skipExisting, alsoPdfa, options}`, as for the job; `output` is a folder handle or `"beside"`, `filter` `"heic"` (default) or `"all"`. Starts a scan job (API-1, cancellable). Result `{files, folders, bytes, skipped: {reason: count}, unreadable, noRecycleBin: [{drive, files}], tooMany}`; while it runs, `progress.done` is the number of files found. |
| `POST /api/jobs` | Accepts `inputFolder` instead of `inputs` for `pdfa` and `convert`, plus `subfolders`, `filter`, `skipExisting`, `alsoPdfa`, `deleteOriginals`, `deletePermanently` (FR-12a; default `false`). The server scans again (FR-5a). |
| `GET /api/jobs/{id}` | Folder jobs add `progress: {done, total, current, converted, skipped, failed, recycled, deletedPermanently, kept, before, after, etaMs}`; no per-file results. |
| `GET /api/jobs/{id}/results` | New. `?offset=&limit=&group=` (limit ≤ 1000; `group` `failed`, `kept` or `skipped` for one list of FR-22): `{rows: [{path, output, outcome, reason, before, after, original, warnings}], total}` after the job has ended (`409` while it runs, `404` once a new run has started, FR-24). |
| `POST /api/jobs/{id}/report` | New. Opens the Save dialog (FR-23) and writes the CSV. Returns `{output: OutputInfo}` or `{cancelled: true}`. |

- **FR-25 (security)** Folder runs are the only part of DeskSafe that deletes files. The server deletes only originals that it listed in this run's scan, converted and verified (FR-9); to the Recycle Bin, or permanently only on drives without one and only when the job was started with `deletePermanently: true`; never folders, and never anything named by the page. The page never sends paths; relative paths in results are for display only. SEC-8 tests are extended: an input handle used as output, an output handle used as input, a deletion outside the scanned set, a permanent deletion without `deletePermanently`.

## 9. Changes to other documents

Applied on 2026-12-14.

| Document | Where | Change |
|---|---|---|
| SPEC-webui | Section 1 | Folder mode for Archive (PDF/A) and Convert (experimental). |
| SPEC-webui | Section 3 | Section 8 of this document. |
| SPEC-webui | SEC-6 | Exception: folder runs may delete originals under FR-25. |
| SPEC-webui | AR-5 | Unchanged: the exe doesn't end while a run is going; if the window is closed during a run, the run finishes and the report is lost. |
| SPEC-pdfa | Section 1 | "Not offered: batches of files" is replaced by folder mode (this document); the Files mode stays one file at a time. |
| SPEC-pdfa | PA-11 | Originals are never modified; they are deleted only in folder mode under FR-9 (and replaced by the output's name under FP-3). |
| SPEC-pdfa | Section 7 | Source switch (FR-1), folder options, progress window and summary as sections 5 and 6 here. |
| SPEC-images | Section 1, 5.1 | Convert gets folder mode; Resize and Compress don't (yet). |
| SPEC-images | IM-10 | As PA-11. |
| SPEC-images | CV-3 | Not in folder mode (FC-2). |
| SPEC-images | IU-1 | "Dropping a folder isn't supported" stays; Choose folder… replaces it (FR-1). |

## 10. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | One shared folder mechanism for both tools, specified once here, built on the image batch engine. | 2026-12-10 |
| 2 | Originals are deleted per file, only after verification, and to the Recycle Bin where the drive has one (FR-10; permanent deletion see decision 8). | 2026-12-10 |
| 3 | Folder mode only for converting tools (PDF/A, Convert); not for lossy size reduction. | 2026-12-10 |
| 4 | Skip existing outputs by default, so a repeated run continues an interrupted one without a separate resume feature. | 2026-12-10 |
| 5 | Progress as a modal window inside the page, turning into the summary; CSV report for runs with many files. | 2026-12-10 |
| 6 | With *Delete originals*, the PDF/A output takes the original's name (FP-3), so the folder looks the same afterwards. | 2026-12-10 |
| 7 | HEIC originals are deleted even though JPEG loses HDR gain maps and depth maps (FC-5); the confirmation says so. Keeping them would exclude almost every recent iPhone photo. | 2026-12-10 |
| 8 | On drives without a Recycle Bin (NAS shares), originals are deleted permanently, only after a second confirmation per run (FR-12a) whose default keeps them. A file that a drive *with* a bin can't recycle is never deleted permanently. | 2026-12-10 |

| 9 | FP-3: the output is first written as `<name>-pdfa.pdf`, not under a temporary name, so a crash between deleting and renaming leaves a file the next run recognises. | 2026-12-10 |
| 10 | *Delete originals* waits for the converters' real-file tests (FR-8a), because deleting relies on the converters being right. Folder mode itself can be tried earlier. | 2026-12-10 |
| 11 | Packages as in section 12: `internal/folderrun` and `internal/recycle`. | 2026-12-10 |
| 12 | Recycling goes through a progress sink that refuses permanent deletion (FR-10), because the flags alone don't prevent it. | 2026-12-14 |
| 13 | An original also stays when transparency, an animation, TIFF metadata, XMP or a signature is lost (FC-5, FP-5), or when it was changed during the conversion (FR-9). | 2026-12-14 |
| 14 | `-experimental-delete` for the tests, so that the converters and *Delete originals* can be tested in one go (FR-8a). | 2026-12-14 |
| 15 | A run ends as Failed when the folder can't be reached any more or the output drive is full, instead of failing every remaining file. | 2026-12-14 |

## 11. Test plan

State on 2026-12-14: the Go tests, the security tests and the end-to-end run below are done. The end-to-end run used Chrome, the real server with Ghostscript and libde265, the real Recycle Bin, and this PC's administrative share (`\\localhost\C$`) as the drive without one; only the native dialogs were scripted. Recycling takes about 60 ms per file on the reference PC. **Open:** the manual check with real files.

- Go tests (`internal/server`, `internal/img`, `internal/pdfa`): scan with subfolders, junctions, hidden files, the 20,000 limit and an output folder inside the source; skip rules (FR-7, FP-2, FC-2); mirrored output tree; timestamps (FR-7a); deletion only after verification, kept originals for every FP-5/FC-5 reason; FP-3 naming in both outcomes; cancel mid-run (finished outputs and deleted originals consistent, nothing half-written); counters and results; CSV report (BOM, separator, quoting).
- Recycle Bin (Windows only): file goes to the bin and can be restored; a file the bin refuses stays; on a network share without `deletePermanently` the original stays, with it the original is gone.
- Security (SEC-8): handle misuse, deletion outside the scanned set, permanent deletion without the flag (FR-25).
- End-to-end (Playwright): switch, choose folder, scan, both confirmations (default button, checkbox gate, Back), progress window, cancel, summary, report.
- Manual check on Windows 11: an iPhone photo folder of several thousand HEIC files with *Delete originals*, locally and on the NAS share; a document folder to PDF/A; sleep prevention during a long run.

## 12. Packages

| Package | Role |
|---|---|
| `internal/folderrun` | Scan (section 2), run engine per file (convert → verify → delete → rename, FR-9 to FR-11), counters and ETA (FR-15), results and CSV report (FR-22, FR-23); the tool specifics call `internal/img` and `internal/pdfa` |
| `internal/recycle` | Recycle Bin through `IFileOperation` without UI, detection of drives without a bin, permanent deletion (FR-10), sleep prevention (FR-18). Windows; a stub on other platforms for tests |
| `internal/dialog` | Folder picker with `purpose` (section 8), Save dialog for the report |
| `internal/server` | `POST /api/scan`, folder jobs, `results` and `report` endpoints, handle rules (FR-25) |
| `web/` | Source switch and folder options on `#pdfa` and `#convert`, progress and summary `<dialog>` (sections 5, 6) |
