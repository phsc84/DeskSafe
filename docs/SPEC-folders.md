# Specification: DeskSafe folder runs

| | |
|---|---|
| Status | Draft 4 (2026-12-14): implemented. Changes found while implementing: FR-2, FR-7, FR-10, FC-5, FP-5, section 8 (decisions 12–15). Open: the manual check in section 11. Draft 3 (2026-12-10): FP-3 naming changed, Delete originals gated (FR-8a), PDF/A duration note (FP-6), package table (section 12), decisions 9–11. Draft 2: open points decided (decisions 6–8). Draft 1 (2026-12-10). |
| Builds on | [SPEC-gui.md](SPEC-gui.md): shell, security, dialogs. [SPEC-pdfa.md](SPEC-pdfa.md): Archive (PDF/A). [SPEC-images.md](SPEC-images.md): Convert, batch engine. |

## 0. How to use this document

Same rules as SPEC-gui section 0: requirement IDs (`FR-1`, `FP-1`, `FC-1`, …) are testable, text wins over wireframes, security (SPEC-gui section 4) is not weakened by anything here. Where this document and SPEC-pdfa or SPEC-images disagree, this document wins for folder runs (section 7).

## 1. Purpose and scope

**Goal:** work through a whole folder tree in one run — an iPhone photo archive from HEIC to JPEG, or a document archive to PDF/A — optionally removing the originals afterwards, with a clear view of progress and a summary of what happened to every file.

**In scope:** a **folder mode** for all tools that make one new file of each:

| Tool | Page | Files picked up |
|---|---|---|
| Archive (PDF/A) | page Archive | `*.pdf` |
| Convert (Images) | page Convert | HEIC/HEIF by default, optionally all supported pictures (FC-1) |
| Resize, Compress (Images) | pages Resize and Compress | all supported pictures (FS-1); originals are never deleted (FS-3) |
| Compress (PDF) | page Compress | `*.pdf` (FS-5); originals are never deleted (FS-3) |

Shared by all: choosing a folder, scanning it (with subfolders), output options, what becomes of the **originals** (section 4), a **progress** view and a **summary** with a report.

**Not offered (yet):** *Delete originals* for Resize and Compress (FS-3); watching a folder; scheduled runs; resuming an interrupted run as such (a new run skips finished files, FR-7).

## 2. Choosing and scanning

- **FR-1** The pages have a source switch **Files** / **Folder**. In Folder mode, **Choose…** (Ctrl+O) in the row *Folder to …:* opens the native folder picker for one folder. A folder dropped on the page switches to Folder mode and is taken. Only one folder can be dropped; for more the page says "Drop one folder only." The page shows the folder's path, shortened (full path as tooltip).
- **FR-2** **Include subfolders**, on by default. All levels are searched. Links, junctions and mount points are neither listed nor followed (as RN-1). Hidden and system files and folders are skipped, and so are names that start with a dot: on shares of a Mac or a NAS they are hidden files (`._IMG_1.HEIC` is not a picture). A folder that can't be read is counted on the page and becomes a failed row of the run. DeskSafe's own temporary files are ignored. The output folder (FR-6), if it lies inside the chosen folder, is excluded from the scan.
- **FR-3** Files are picked up by extension (case-insensitive); the content is checked when the file is processed (IM-1, section 4 of SPEC-pdfa), and a mismatch ends as a failed file.
- **FR-4** Scanning starts as soon as a folder is chosen and again when an option that changes the file set changes (subfolders, FC-1 filter, FR-7, output folder). It runs beside the window (API-5): a change of the options replaces it. It shows "Scanning… n files found". Result on the page: `N files in M folders · total size`, plus `k already converted` (FR-7). The scan reads no file contents. It also notes which drives involved have no Recycle Bin (FR-10).
- **FR-5** At most 20,000 matching files per run (as RN-1). Above that the scan stops with "More than 20,000 files. Choose a smaller folder." and the start button stays disabled.
- **FR-5a** The run scans again when it starts, so files added or removed in the meantime are handled correctly; the progress page shows the new total.

## 3. Output

- **FR-6** Output options as OUT-1: **Next to each original** (default) or **In this folder:** `<folder>` with **Choose…**. With a chosen folder, the relative subfolder structure is recreated there (folders are created as needed).
- **FR-7** **Skip files that are already converted**, on by default: a file is skipped when its expected output name (FP-3, FC-3, without IM-11 suffix) already exists. This makes a second run after a cancel continue where the first stopped, and skips iPhone exports that already have a JPEG next to the HEIC. A file named like an output (`<name>-pdfa.pdf`) whose source `<name>.pdf` is next to it is skipped as "made by an earlier run", also when the option is off. Off: IM-11 applies (` (1)`, ` (2)`, …).
- **FR-7a** Each output gets the original's creation and modification time, so sorting by date in Explorer stays the same after a conversion (and after the original is deleted).

## 4. Originals

- **FR-8** Choice **Originals**: **Leave where they are** (default) / **Delete** (Archive and Convert only, FS-3) / **Move to this folder:** `<folder>` (FM-1). Like all other settings of a page, it stays as chosen until DeskSafe is closed, also after a run (SF-126), except for *Delete*: that is back at the default every time the page opens and after each run.
- **FM-1** *Move* puts each original into a folder next to the chosen one, `<folder>-originals`, below the same subfolders, so that all of them can be deleted in one go once the result is fine, or copied back. The page always shows its path. **Choose…** in the same row, always there, takes any other folder instead and selects *Move* (SF-127); the originals then go straight into that one. A chosen folder that is gone when the run starts stops the run before anything is converted. An original is moved under the conditions 1 to 4 of FR-9, right after its own output has been verified; otherwise it stays, and the summary names the reason. It is a rename on the same drive: nothing is copied, no existing file is replaced (IM-11), and if it fails, the original is where it was ("couldn't be moved: …"). To another drive or share, and when a cloud service keeps one of the two folders in step (iCloud Drive, OneDrive), it is a copy instead: iCloud undoes some renames into another folder, seconds later and without a word, always when it did so with that file before (measured 2026-12-28, SF-122, SF-125). The original is deleted only after its copy, with the same times, is on the drive, has its name, and was read again and found the same; if anything fails, the original stays and the copy goes. The copy doesn't have the mark of a download from the internet. If iCloud finished uploading an original only moments before the run, it can still put a second copy of it in the old place; nothing is lost. There is no question before the run, as nothing is lost; the start button reads **… and move originals**. As with *Delete*, a PDF/A takes the name of its original (FP-3). Other files and empty folders stay (FR-13).
- **FM-2** The originals of a whole drive or network share have no place next to it: a folder on another drive has to be chosen for them. The folder for the originals can't be in the chosen one, as the next run would find them again, nor contain it; and the output folder can't be the folder for the originals or be in it, as that one is meant to be deleted. The page says so, and the start button is disabled.
- **FR-9** An original is deleted only when all of these hold:
  1. the output was written completely and renamed into place (IM-11, `fsutil`), and both its content and its new name are on the drive (flushed), so that a power cut can't take either back (SF-1);
  2. the output was opened again and verified (FP-4, FC-4);
  3. there is no tool-specific reason to keep it (FP-5, FC-5);
  4. the original is still the file that was converted (same size and modification time). From before it is read until just before it goes, Windows lets no other program change it; one that a program has open for writing is converted, but stays (SF-18);
  5. it can go to the Recycle Bin, or its drive has none and permanent deletion was confirmed for this run (FR-10, FR-12a).

  Otherwise the original stays, and the summary names the reason.
- **FR-10** *Delete*  means moving to the **Recycle Bin** (`IFileOperation`, no UI) wherever the drive has one. On drives without a Recycle Bin (network shares such as the NAS, some removable drives), originals are **deleted permanently**, but only after the second confirmation (FR-12a). A file on a drive *with* a Recycle Bin that still can't be recycled (e.g. larger than the bin allows) is never deleted permanently: it stays, "original kept (couldn't be moved to the Recycle Bin)". Windows' own flags don't ensure this: without a dialog, `IFileOperation` deletes permanently where there is no bin, even with `FOFX_RECYCLEONDELETE` (measured 2026-12-14). `internal/recycle` therefore passes a progress sink whose `PreDeleteItem` refuses every deletion that isn't a move to the bin. Drives without a bin are network shares, removable and optical drives (by drive type; links, mapped and substituted drives are resolved first). If the type can't be determined, the drive counts as one with a bin.
- **FR-11** Each original is deleted right after its own output has been verified, not at the end of the run. A cancel, crash or power loss therefore never leaves a deleted original without a verified output.
- **FR-12** With *Delete*, the start button reads **Convert and delete originals…** and first shows a confirmation: "N originals will be moved to the Recycle Bin, each after its conversion has been checked." plus the tool notes (FP-5, FC-5), and **Continue** / **Back**. Leaving the page is the same as **Back**.
- **FR-12a** Second confirmation, shown after FR-12 only when the scan found matching files on drives without a Recycle Bin: "k originals are on drives without a Recycle Bin (`\\NAS\Photos`, …). They will be **deleted permanently** and can't be restored." The default button is **Keep these originals**; the other is **Delete permanently**, which takes effect only after its checkbox "I understand that these files can't be restored" is ticked. *Keep these originals* starts the run with those originals kept ("original kept (no Recycle Bin, not confirmed)"); `Esc` means Back. The confirmation applies to this run only.
- **FR-13** Only originals that this run converted are deleted. Other files (e.g. a Live Photo's `.MOV`, `.AAE` edit files, sidecar files) and folders, including folders that become empty, are never touched.

## 5. Progress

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

- **FR-14** While a run is going, the page shows its progress instead of the options. The other pages can be looked at, their buttons are disabled (UI-6). `Esc` means Cancel.
- **FR-15** Contents: progress bar with `done of total · percent`; the current file as a path relative to the chosen folder (shortened at the start; with several files at once, the most recently started one); counters Converted · Skipped · Failed · Originals deleted (the last only with FR-8); size before → after so far; elapsed time and estimated time left (shown after at least 5 files or 10 s, from the average of the files so far).
- **FR-16** The title of the window shows the progress (`40 % – DeskSafe`), so it can be read on the taskbar while the window is minimised.
- **FR-17** **Cancel** asks no question. Files being processed are discarded (IM-14, PA-8); finished outputs stay; originals already deleted stay deleted (in the Recycle Bin, or permanently under FR-12a). The page then shows the summary marked "Cancelled".
- **FR-18** While a run is going, Windows is kept from sleeping (`SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED)`); the display may still turn off.
- **FR-19** The counters are shown at most ten times a second, however fast the files go by.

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
│ ▾ Converted, original kept (4)                                 │
│   2022\IMG_1200.HEIC   EXIF too large, not kept                │
│ ▸ Skipped (3)                                                  │
│                                                                │
│ [ Show in Explorer ]  [ Save report… ]              [[ Close ]] │
└────────────────────────────────────────────────────────────────┘
```

- **FR-20** When the run ends, the summary takes the place of the progress. Heading: **Done**, **Done with problems** (any failed file), **Done – please check N files** (none failed, but N originals were kept: their new files are there, but may lack something, SF-129), **Cancelled**, or **Failed** (the run itself couldn't continue, e.g. the folder disappeared).
- **FR-21** Totals: converted, skipped, failed, duration, size before → after; with FR-8 also originals moved to the Recycle Bin, originals deleted permanently (only if any), and originals kept.
- **FR-22** One list of all files of the run: first everything that needs a look, sorted by outcome (Failed, Converted/Resized/Compressed, original kept, Skipped), then by reason and path; then the finished files by path (SF-123). It has the outcome, the path relative to the folder and the details: the reason, which says what is different or missing in the new file, or for a finished file its size before → after and the warnings. The selected row is shown in full below the table (SF-131).
- **FR-23** Buttons: **Show in Explorer** (the output folder, or the chosen folder for *Next to each original*); **Save report…** opens the Save dialog with `DeskSafe-<tool>-<yyyy-mm-dd-hhmm>.csv` in Documents and writes one row per file: relative path, output, outcome, reason, size before, size after, original (`recycled` / `deleted permanently` / `kept` / –), warnings. UTF-8 with BOM, separator `;`, so Excel opens it directly; a text that starts with `=`, `+`, `-` or `@` gets a leading `'`, so Excel doesn't run a file name as a formula. **Close** returns to the page, whose result line keeps the totals (FR-21) until the next run.
- **FR-24** The report can be saved until **Close**.

## 6a. Check kept originals

Archive (PDF/A) only. A run keeps each original whose PDF/A may lack something (FP-5); only a person can tell whether that matters. **Check kept originals…** (Alt+K), below the options of a folder run and in the summary, leads to a page for that, right after a run or weeks later. It is there whatever is chosen for the originals of the next run, and the text beside it says that it is about earlier runs (SF-136).

- **KO-1** The page lists every original in the folder (with subfolders as chosen, FR-2) whose `<name>-pdfa.pdf` is at its place (next to it, or in the output folder). The names alone tell the pairs, so nothing is remembered between runs; an original that a run was to leave is listed, too. The button on the page is off as long as the scan found none.
- **KO-2** Both files of each pair are read again. The page says what is different in the PDF/A (the checks of CK-1 that failed, then the AN-3 findings of the original; "no difference known" if none), or why it can't take the place of its original: one of them can't be read, it isn't marked as PDF/A-2b, the number of pages differs, the original needs a password or is too large (AN-2), or it was changed after the conversion (its time is more than 2 s later than that of the PDF/A). The checks are made again, as nothing is remembered: the original is converted once more into the temporary folder, one file at a time, because only Ghostscript tells what it couldn't read (FP-4, SF-133). So the page takes about as long to open as the conversion of these files took, and can be cancelled.
- **KO-3** **Open both** (Enter, double click) opens the original and its PDF/A in the default program. **Mark as fine** marks the selected files or takes the mark away, **Mark all as fine** does so for all; a file with a reason against it can't be marked. Nothing is marked at first.
- **KO-4** **Replace N originals** lets the marked originals go: **Delete** (Recycle Bin; default, unless the run was to move them) or **Move to this folder:** (FM-1), and each PDF/A takes the name of its original (FP-3). The conditions 1, 4 and 5 of FR-9 apply as in a run, and neither file may have changed since the page read it. There is no further question, as the user has marked each file and it can be restored, except on a drive without a Recycle Bin: that of FR-12a.
- **KO-5** Replaced originals leave the list. One that stayed is still there with the reason, such as a file that is open in another program, and can be tried again.

## 7. Tool specifics

### 7.1 Archive (PDF/A)

- **FP-1** Files `*.pdf`. One file at a time (PA-5 memory, API-1); the per-file limits PA-7 (size), PA-9 (timeout) and PA-10 (errors) apply to each file, and a failure only fails that file (IM-12).
- **FP-2** Each file is analysed first (SPEC-pdfa section 4). Blocking findings (AN-2) → skipped with the message. Files already marked PDF/A → skipped ("already PDF/A-2b"), unless **Also convert files already marked PDF/A** (off by default) is on. Warnings (AN-3) don't stop a file; they go into the report.
- **FP-3** Names: `<name>-pdfa.pdf` (as PU-3). With **Delete originals**, the output takes the original's name `<name>.pdf` instead, so the folder looks the same afterwards: the output is written as `<name>-pdfa.pdf` (IM-11), verified, the original is deleted (FR-10), and then the output is renamed to `<name>.pdf`. If another program holds it, as a cloud service does while it uploads a new file, that is tried again after the last file, until 30 s have passed without any success (SF-130); after that it keeps `<name>-pdfa.pdf`, and the summary says so. If the original stays (any FR-9 reason), the output keeps `<name>-pdfa.pdf`. A crash between deleting and renaming leaves `<name>-pdfa.pdf`, which FR-7 recognises as already converted. For FR-7, a file counts as already converted when `<name>-pdfa.pdf` exists, or, with *Delete originals*, when `<name>.pdf` itself is marked PDF/A-2b (FP-2).
- **FP-4** Verification: every CK-1 check passed. A failed check → the output is written, the original stays ("the new file may not be valid PDF/A, a check failed: …"). This includes a PDF that Ghostscript couldn't read completely (CK-1, SF-55).
- **FP-5** The original also stays when the conversion loses content, i.e. with these AN-3 findings: attachments, form fields, fonts not embedded, a damaged file (SF-69), layers that are only printed (SF-73), or a file structure that had to be repaired (AN-2 warning). Digital signatures count too: the converted file is a new, unsigned document. So do notes, links and media that Ghostscript leaves out (AN-3, SF-47), and document properties that it doesn't keep, such as a copyright (AN-3, SF-60). The tags for screen readers don't count, as most Office files have them; the warning names them. Removing scripts or an owner-only encryption and converting colours to RGB don't keep it. The confirmation (FR-12) says so.
- **FP-6** The scan result and the confirmation (FR-12) say that PDF/A converts one file at a time and that large folders can take hours (up to half a second per page, PPERF-3).

### 7.2 Convert (Images)

- **FC-1** Source filter: **HEIC only** (`*.heic`, `*.heif`; default) or **All supported pictures** (the extensions of IU-1). Options CV-1 (JPEG/PNG), CV-2 (quality) and IM-7d (remove location) apply as on the page.
- **FC-2** In folder mode, files already in the target format are skipped ("already JPEG"), unlike CV-3: otherwise *Delete originals* would replace a picture with a re-encoded copy of itself. Up to `min(NumCPU, 4)` files at a time (IM-13).
- **FC-3** Names as OUT-3 (`IMG_0412.HEIC` → `IMG_0412.jpg`), then FR-7 or IM-11.
- **FC-4** Verification: the output is decoded again; its pixel size must match, and EXIF and ICC must be present when the source had them.
- **FC-5** The original stays when a JPEG has print colours (CMYK, SF-72) or metadata was dropped (IM-7c: EXIF or XMP too large; a colour profile that isn't in the output, or colours that a PNG or HEIC file describes only with numbers, unless they are the usual ones (sRGB); the video in a motion photo of an Android phone; of a JPEG a comment, IPTC data or extended XMP; of a PNG any text except the name of the program that wrote it, or chunks of other programs, such as the layers of Fireworks; of a GIF a comment or XMP; SF-6, SF-38; of a JPEG the temperatures of a thermal camera, the proof of its origin (JUMBF, C2PA), a path of Photoshop, or more than 64 KB in other unknown segments; more than 4 KB of unknown parts of a WebP or of data behind the end of a picture, not counting a smaller version of it that the file lists; the small marks of phones and cameras don't matter; SF-46; of a HEIC file EXIF or XMP that can't be read, more than 4 KB in unknown boxes, such as C2PA, or more than 64 KB in items of an unknown kind; SF-58), when the picture itself is damaged (IM-4c, SF-56), when the file has more pictures than the one that is converted (the other eye of a spatial or 3D photo, another angle, a map for HDR in a JPEG; not a smaller version of the same; SF-38), when transparency was flattened (IM-8), when only the first frame of an animation was converted (GIF, PNG), and for every TIFF (its metadata and further pages aren't carried over, IM-7). Information that JPEG/PNG can't hold (IM-4: HDR gain map, depth map of portrait photos, Live Photo frames) does **not** keep the original; the confirmation (FR-12) says "HDR and depth information from iPhone photos is not kept."


### 7.3 Resize and Compress (Images)

- **FS-1** All supported pictures (IU-1) are picked up, with the options of the page. Names as OUT-3 (`-resized`, `-compressed`), also in a chosen folder. Whether the output is a JPEG or a PNG can depend on the content (RS-4, IC-2), so FR-7 looks for each name that is possible for the file's extension. The page, the progress and the summary say "resized" and "compressed"; the outcome in the report is `converted` for every tool.
- **FS-2** An output never loses quality twice: a file called `<name>-resized.<ext>` (Resize) or `<name>-compressed.<ext>` (Compress), also with ` (1)`, is skipped as "already resized" or "already compressed", whether or not finished files are skipped (FR-7). Its original may have been moved or deleted meanwhile, so the name alone counts. In *Files* mode, such a file can be processed again.
- **FS-3** Originals are never deleted: *Delete* isn't offered, and a run that asks for it is refused. These tools lower the quality for good, and no check can tell whether the better picture will be missed. They can be moved (FM-1). An original stays for the reasons of FC-5, except that a picture with transparency that stays one loses nothing.
- **FS-4** Known limits of FR-7: other options (e.g. another percentage) don't make an existing output outdated; and of two pictures that differ only in the extension (`IMG_1.HEIC`, `IMG_1.jpg`), the second is skipped in a later run once one of them has its output. In the first run, both are processed. A JPEG that is named `.png` is resized again by each run, as its output is a `.jpg`. Without the option, every file is processed.

### 7.4 Compress (PDF)

- **FS-5** As 7.3, for `*.pdf`, one file at a time (CP-5), with the quality of the page. Name `<name>-compressed.pdf`. Before an original is moved, the output is opened again and must have the same number of pages. The original stays when the new file lacks something: a damaged part, a digital signature or the mark as PDF/A (PG-6a).

## 8. Security

- **FR-25** Folder runs are the only part of DeskSafe that deletes or moves files. They delete only originals that this run found itself, converted and verified (FR-9), or that the user marked under *Check kept originals* (KO-4); to the Recycle Bin, or permanently only on drives without one and only after the second confirmation of this run (FR-12a); never folders. In a cloud folder, a moved original is a checked copy, and the original is deleted (FM-1). Tests: a deletion outside the scanned files, a permanent deletion without the confirmation, a deletion for Resize or Compress, a move that replaces a file or goes into the output folder.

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
| 10 | *Delete originals* waits for the converters' real-file tests (FR-8a), because deleting relies on the converters being right. Folder mode itself can be tried earlier. Replaced by decision 17. | 2026-12-10 |
| 11 | Packages as in section 12: `internal/folderrun` and `internal/recycle`. | 2026-12-10 |
| 12 | Recycling goes through a progress sink that refuses permanent deletion (FR-10), because the flags alone don't prevent it. | 2026-12-14 |
| 13 | An original also stays when transparency, an animation, TIFF metadata, XMP or a signature is lost (FC-5, FP-5), or when it was changed during the conversion (FR-9). | 2026-12-14 |
| 14 | `-experimental-delete` for the tests, so that the converters and *Delete originals* can be tested in one go (FR-8a). Replaced by decision 17. | 2026-12-14 |
| 16 | Progress and summary are shown on the page instead of a modal window (decision 5), since every other page stays usable for looking; one list of problems instead of three folding ones with at most 500 rows. | 2026-12-24 |
| 15 | A run ends as Failed when the folder can't be reached any more or the output drive is full, instead of failing every remaining file. | 2026-12-14 |
| 20 | Kept originals are compared and replaced on a page of their own (section 6a), which finds the pairs by their names instead of remembering runs. PDF/A only for now. | 2026-12-29 |
| 19 | Originals can be moved to a folder of their own, in all folder runs: they are often in many subfolders together with other files, where nobody wants to pick them out by hand. On a NAS, *Delete* is for good, moving isn't. Compress for PDFs has folder mode, too. | 2026-12-28 |
| 18 | Resize and Compress for pictures have folder mode, too, but never delete originals (FS-3). Replaces decision 3. | 2026-12-27 |
| 17 | *Delete originals* is always offered, off by default (FR-8). FR-8a and `-experimental-delete` are gone (SPEC-gui decision 17). | 2026-12-27 |

## 11. Test plan

State on 2026-12-14: the Go tests, the security tests and the end-to-end run below are done. The end-to-end run, then in Chrome, used Ghostscript and libde265, the real Recycle Bin, and this PC's administrative share (`\\localhost\C$`) as the drive without one; only the native dialogs were scripted. Recycling takes about 60 ms per file on the reference PC. **Open:** the manual check with real files.

- Go tests (`internal/folderrun`, `internal/core`, `internal/img`, `internal/pdfa`): scan with subfolders, junctions, hidden files, the 20,000 limit and an output folder inside the source; skip rules (FR-7, FP-2, FC-2); mirrored output tree; timestamps (FR-7a); deletion only after verification, kept originals for every FP-5/FC-5 reason; FP-3 naming in both outcomes; cancel mid-run (finished outputs and deleted originals consistent, nothing half-written); counters and results; CSV report (BOM, separator, quoting).
- Recycle Bin (Windows only): file goes to the bin and can be restored; a file the bin refuses stays; on a network share without `deletePermanently` the original stays, with it the original is gone.
- Security (FR-25): deletion outside the scanned files, permanent deletion without the confirmation.
- The page (`internal/app`): switch, choose folder, scan, both confirmations (default button, checkbox gate, Back), progress, cancel, summary, report.
- Manual check on Windows 11: an iPhone photo folder of several thousand HEIC files with *Delete originals*, locally and on the NAS share; a document folder to PDF/A; sleep prevention during a long run.

## 12. Packages

| Package | Role |
|---|---|
| `internal/folderrun` | Scan (section 2), run engine per file (convert → verify → delete → rename, FR-9 to FR-11), counters and ETA (FR-15), results and CSV report (FR-22, FR-23); the tool specifics call `internal/img` and `internal/pdfa` |
| `internal/recycle` | Recycle Bin through `IFileOperation` without UI, detection of drives without a bin, permanent deletion (FR-10), sleep prevention (FR-18). Windows; a stub on other platforms for tests |
| `internal/dialog` | Folder picker, Save dialog for the report |
| `internal/core` (`folder.go`) | Scan and run for the page, the Recycle Bin, the report |
| `internal/app` (`folder.go`) | Folder options, confirmations, progress and summary (sections 5, 6) |
