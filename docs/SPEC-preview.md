# Specification: DeskSafe thumbnail previews

| | |
|---|---|
| Status | Draft 2 (2026-12-14): spike done, go (PS-6); implemented. Picture previews come with the image tools, PDF previews are experimental with Ghostscript (PD-6). Changes found while implementing: PV-2, PI-2, PD-1 to PD-5, VU-1, VU-5 (decisions 8–11). Draft 1 (2026-12-10). |
| Builds on | [SPEC-gui.md](SPEC-gui.md): shell, security, Edit pages (6.2), Merge (6.1). [SPEC-images.md](SPEC-images.md): decoding, HEIC. [SPEC-pdfa.md](SPEC-pdfa.md) and [SPEC-thirdparty.md](SPEC-thirdparty.md): the Ghostscript module and its fork. |

## 0. How to use this document

Same rules as SPEC-gui section 0: requirement IDs (`PV-1`, `PS-1`, `PD-1`, `PI-1`, `VU-1`, …) are testable, text wins over wireframes, security (SPEC-gui section 4) is not weakened by anything here. Numbers marked *(spike)* are proposals that the spike confirms or replaces.

## 1. Purpose and scope

**Goal:** show what is being processed: pictures of the pages and files, not just names and numbers. Above all on **Edit pages**, where a list of page numbers doesn't tell which page is which.

**In scope (v1):** a view switch **List / Thumbnails** on three kinds of pages:

| Page | Thumbnail of | Value |
|---|---|---|
| Edit pages (`#pages`) | every page | high: the main reason for this feature |
| Convert, Resize, Compress (images) | every picture | medium |
| Merge (`#merge`) | the first page of every file | low to medium |

**Not offered (yet):** previews on Compress, Archive (PDF/A) and Rename; a before/after comparison of results; previews of outputs; rotating pages; a page view for reading.

**Principle:** no new dependency. PDF pages are rendered by the Ghostscript module DeskSafe already embeds (SPEC-pdfa), extended by one output device through a build option (TP-2). Pictures are decoded by the code that already reads them (`internal/img`, `internal/heif` with libde265). pdfcpu stays for everything structural (decision 2).

## 2. Spike (gate before implementing PDF previews)

- **PS-1** In the fork `phsc84/wazero-ghostscript`, add the device `ppmraw` (`--with-drivers=pdfwrite,ppmraw`), build, and release it as `v0.2.0`. No upstream patch.
- **PS-2** Measure in wazero on the reference PC (Ryzen 5 PRO 3400GE), with thumbnails at PD-2 size, on part of the SP-1 set (SPEC-pdfa) plus a 100-page Office export and a 100-page scan:
  - time from start to the first rendered page (instance start included);
  - average time per further page, by kind of content (text, vector graphics, scan);
  - peak memory of the instance;
  - growth of the module.
- **PS-3** Go if *(spike)*:
  - first thumbnail within 1 s after opening a typical 20-page Office PDF;
  - at most 300 ms per page on average for Office exports, at most 1 s for scans;
  - a 100-page Office PDF fully rendered within 30 s (PD-5 with 4 workers);
  - module growth at most 2 MB.
- **PS-4** No go: PDF previews are postponed to a later major version. Image previews (section 5) don't depend on the spike and may go ahead.
- **PS-5** Before postponing, `Windows.Data.Pdf` is measured against the same targets: it is part of Windows (the candidate named in SPEC-pdf), so it adds no dependency, but it runs unsandboxed in DeskSafe's process and needs WinRT calls from Go. Its result goes into this document either way.
- **PS-6** Results (2026-12-14, Ryzen 5 PRO 3400GE, A4 pages at 400 px). **Go**, with the module run uninterruptible (PD-5); PS-5 wasn't needed.

  | | Target | With cancel checks | Uninterruptible |
  |---|---|---|---|
  | First page of a 20-page text document, instance start included | 1 s | 1.9 s | 0.44 s |
  | Each further page: text, tables, some pictures | 300 ms | 410–440 ms | 180–190 ms |
  | Each further page: 300 dpi colour scan | 1 s | 2.5 s | 0.56 s |
  | 100 text pages, 4 runs at a time | 30 s | 18.6 s | 9.4 s |
  | 100 scanned pages, 4 runs at a time | – | 81 s | 23 s |
  | Module growth | 2 MB | 22 KB | |

  The text documents were printed to PDF by Chrome, because Word couldn't be automated on this PC; the scan was synthetic. Compiling the module takes about 4 s, once, in the background. In the interface: first page 0.6 s after opening, 20 pages in 3.3 s, 100 pages in about 14 s. The peak memory wasn't measured; it stayed within the 512 MB limit used for the test.

## 3. Shared rules

- **PV-1** Previews are made in the background (`internal/preview`) and handed to the window as decoded pixels. PDF pages are only ever drawn inside Ghostscript's sandbox (SEC-8).
- **PV-2** The longer side of a thumbnail is **400 px** (enough for tiles up to 200 DIP at 200 % scaling); the large view (VU-6) uses **1600 px**. Orientation is applied (IM-5); colours are converted to sRGB only as far as the decoders already do (no ICC conversion; IM-6 for outputs is unaffected).
- **PV-3** Previews are not jobs: they don't count for API-1, don't block a job, and a running job doesn't block them. While a job runs, at most one preview worker runs (PD-5), so the job keeps the CPU.
- **PV-4** Cache: thumbnails are kept in memory per instance (LRU, at most 128 MB), as JPEG (quality 80), keyed by file, page and size. Nothing is written to `%LOCALAPPDATA%` (AR-7); temporary render files live in the instance's temp folder (AR-6a) and are removed right after use.
- **PV-5** A thumbnail that can't be made never stops a tool: its tile shows a neutral placeholder with "No preview", the reason as tooltip, and the page works as in List view.
- **PV-6** Order: thumbnails of tiles in view are made first (VU-8), then the rest in document or list order. Tiles that leave the page (file removed, other file opened) cancel their pending thumbnails.

## 4. PDF pages (Ghostscript)

- **PD-1** Engine: the embedded Ghostscript module with device `ppmraw` (PS-1), run through `internal/ghostscript` like the PDF/A conversion: compiled once per process and shared with `internal/pdfa`, a fresh instance per run, `-dSAFER`, exception handling on, a private work folder mounted as `/work` for the output pages, removed afterwards. The input is shown there read-only, without a copy (TP-9).
- **PD-2** Arguments: `-dSAFER -dBATCH -dNOPAUSE -dQUIET -sDEVICE=ppmraw -dUseCropBox -dFirstPage=a -dLastPage=b -r<res> -dTextAlphaBits=4 -dGraphicsAlphaBits=4 -sOutputFile=/work/p%04d.ppm`. The resolution is chosen per run so that the longer side of the largest page in the range is PV-2's size; page sizes come from pdfcpu (`CropBox`, else `MediaBox`, with `/Rotate`). Go reads each PPM, scales it down if needed, and encodes JPEG.
- **PD-3** One run renders a range of up to 8 consecutive pages *(spike)*, so the start cost of an instance (fonts, init files) is shared. A range starts at the first page still missing in PV-6 order and ends before a page that is done, in another run, or of a very different size (more than 1.5 times), since a run has one resolution. Each page is delivered as soon as its file is closed, not at the end of the run. If a run ends early, the page it ended at gets "No preview", and the ones after it are tried again.
- **PD-4** Limits: memory 1 GB per instance, as for PDF/A, since the compiled module is shared; a run longer than 60 s is stopped, and that file gets no more previews ("The page took too long to draw."); PDFs over PA-7's 200 MB get no previews; PDFs with a user password get none ("Password required").
- **PD-5** Up to `min(NumCPU, 4)` runs at the same time, across all files; one while a job runs (PV-3). The module is `Uninterruptible` (TP-8), which makes it three to four times faster; a run that no tile waits for any more ends at its next file access, within about 40 ms.
- **PD-6** As long as Ghostscript is behind `-experimental` (TP-8a, SPEC-pdfa SP-7), PDF previews are too: without the flag, Edit pages and Merge show List view only and no view switch.

## 5. Pictures

- **PI-1** JPEG, PNG, GIF, WebP, BMP and TIFF are decoded by `internal/img` (IM-1, IM-9 apply) and scaled with Catmull-Rom (RS-3), after averaging blocks of pixels down to at least twice the size: Catmull-Rom alone took 0.7 s for 12 MP.
- **PI-2** JPEG fast path: if the EXIF thumbnail (IFD1) is at least PV-2's size, it is used instead of decoding the whole picture. In practice it is mostly 160 px, so this rarely applies; it is not used for the large view. **Not implemented:** decoding and scaling a 12 MP JPEG takes 0.2 s (VPERF-3), so it isn't worth the code.
- **PI-3** HEIC: `internal/heif` looks for an item that refers to the primary item with a `thmb` reference (`iref`), coded as a single `hvc1` item within IM-4a, and decodes it with libde265 (one tile, about 10–20 ms). Its transforms (`irot`, `imir`) apply as for the primary image (IM-4d). If there is none, or it is smaller than 256 px on the longer side, the primary image is decoded instead. The large view always decodes the primary image.
- **PI-4** Decoded pictures are dropped right after scaling; only the JPEG thumbnail stays in the cache (PV-4).

## 7. Interface

### 7.0 Common

```
 Edit pages
 Reorder or remove pages
 View  [ List | ▦ Thumbnails ]   Size [ S | M | L ]
 ┌ card ──────────────────────────────────────────────────────┐  [ Open PDF…    ]
 │ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐       │  [ Move first   ]
 │ │      │ │▒▒▒▒▒▒│ │      │ │      │ │ ···  │ │      │       │  [ Move last    ]
 │ │      │ │▒▒▒▒▒▒│ │      │ │      │ │      │ │      │       │  [ Reverse all  ]
 │ └──────┘ └──────┘ └──────┘ └──────┘ └──────┘ └──────┘       │  [ Delete       ]
 │  1        2 · p.5  3        4        5        6             │  [ Reset        ]
 │           moved                                            │
 └────────────────────────────────────────────────────────────┘
 11 of 12 pages · 1 deleted · order changed                         [[ Save as… ]]
```

- **VU-1** **View** switch *List / Thumbnails* (access key W: V is taken on three of the pages) above the card. The choice is kept per page while DeskSafe runs, not saved. Default: Thumbnails on Edit pages, List on Merge and the image pages. Both views show the same list: selection, order and enabled buttons carry over when switching.
- **VU-2** **Size** *S / M / L* (tiles 120 / 160 / 220 DIP wide) in Thumbnails view, kept like VU-1.
- **VU-3** Tiles in a grid that fills the card's width, in list order. A tile shows the thumbnail (aspect kept, centred, with a thin border), and below it the caption of VU-9 to VU-11. While a thumbnail is being made, the tile shows a neutral background of the page's proportions (known from pdfcpu), so the grid doesn't jump.
- **VU-4** Selection as in the tables: click selects, `Ctrl`+click toggles, `Shift`+click extends, `Ctrl+A` all. Selected tiles get the selection colour as border and background (the system's in high contrast).
- **VU-5** Keyboard: arrow keys move the focus in the grid (up/down by one row), `Shift`+arrows extend the selection, `Ctrl`+arrows move the focus without selecting and `Ctrl+Space` toggles, `Home`/`End` first and last tile. `Alt+←`/`Alt+↑` move the selection one place earlier, `Alt+→`/`Alt+↓` one place later (blocks together, as MG-3 and PG-3). `Del` removes or deletes as in List view. Focus is always visible.
- **VU-6** Large view: `Enter`, `Space` or a double-click opens the focused tile on a page of its own (PV-2 large size, fitted to the window), with the caption, `←`/`→` for the previous and next tile, and `Esc` to close. Nothing can be changed there.
- **VU-7** Drag and drop: the selection can be dragged within the grid; a vertical insertion line shows where it lands; on drop it moves there as a block, in its order. Dragging tiles out of the window does nothing. Files dropped from Explorer are still added or opened as in DND-1; the insertion line isn't shown for them.
- **VU-8** The grid asks for the thumbnails of the tiles in view first, then for those near them (PV-6). A tile that scrolls out of view gives up its request if nobody has started on it.
- **VU-9** Accessibility: each tile has an accessible name from its caption (e.g. "Page 5, at position 2, moved"); the grid is a list with multiple selection; the thumbnails themselves are decorative.

### 7.1 Edit pages

- **VU-10** Caption: the position, and when it differs, `· p.N` with the original page number; the badge "moved" as PG-2. Deleted pages disappear from the grid as from the list; Reset brings them back.
- **VU-11** All PG rules stay as they are; the Thumbnails view is another way to show and edit the same list. The button column adds nothing new.

### 7.2 Merge

- **VU-12** Tiles show the first page of each file; caption: position, name (shortened in the middle, full name as tooltip), page count. The same file added twice shows twice. Unreadable files (MG-2) show the "No preview" placeholder with their error.

### 7.3 Image pages

- **VU-13** Caption: name (shortened in the middle), format and pixel size. After a run, the tile gets a small mark for the result of IU-3 (ok or error, with the text as tooltip); the Result column of the List view stays the full report. Rows that can't be read (IU-2) show the placeholder with their error.

## 8. Size and performance

- **VPERF-1** Exe growth: the `ppmraw` device only (PS-2, at most 2 MB); no new module, no new Go dependency.
- **VPERF-2** Memory: the cache (PV-4, 128 MB) plus the running Ghostscript instances (PD-4, at most 4 × 512 MB, in practice far less) and decoded pictures (IPERF-2).
- **VPERF-3** Pictures: a 12 MP JPEG thumbnail in under 300 ms (measured 0.21 s), a HEIC thumbnail with `thmb` item in under 100 ms (0.07 s), on the reference PC. A 12 MP HEIC without one takes 1.2 s, mostly decoding.
- **VPERF-4** PDF pages: PS-3.

## 10. Packages

| Package | Role |
|---|---|
| `internal/preview` | Cache (PV-4), queue and workers (PV-6, PD-5), JPEG encoding; PDF ranges with Ghostscript (section 4); pictures through `internal/img` (section 5) |
| `internal/ghostscript` | The compiled Ghostscript module, shared by `internal/pdfa` and `internal/preview` (moved out of `internal/pdfa`) |
| `internal/heif` | Finds the `thmb` item (PI-3) |
| `internal/core` | Previews for the pages |
| `third_party/ghostscript/` | Module v0.3.0 with `ppmraw` |
| `internal/app` (`views.go`), `internal/gui` (`tiles_windows.go`) | List, thumbnails and large view of the pages; the grid of tiles |

## 11. Test plan

State on 2026-12-14: done, except the manual check.

- Fork CI (`wazero-ghostscript`): renders a test page with `ppmraw` in wazero and compares it with a reference PPM (small tolerance); reproducible build as before.
- Go tests (`internal/preview`): PDF thumbnail size and orientation (portrait, landscape, `/Rotate` 90), ranges, cancel when nothing waits, timeout with a shortened limit, password-protected and broken PDFs give PV-5 errors, cache limit and eviction, one worker while a job runs.
- Go tests (`internal/heif`): `thmb` item found and decoded, with `irot`; missing or small thumbnail falls back to the primary image; a `thmb` reference to an unsupported item falls back too.
- Go tests (`internal/app`, `internal/gui`): grid keyboard moves and selection (VU-4, VU-5), drag and drop of blocks, switching views keeps selection and order, captions (VU-10).
- Manual check on Windows 11: 150 % scaling, high contrast, keyboard only, a 100-page PDF (PS-3), a folder of iPhone photos.

## 12. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | No new dependency for previews: pdf.js and PDFium were rejected, because either would be one more library to maintain, and neither can replace Ghostscript (they don't convert to PDF/A). | 2026-12-10 |
| 2 | Keep pdfcpu and Ghostscript, each for what it does well: pdfcpu copies objects (Merge, Sort and delete, lossless Compress, page counts and sizes); Ghostscript renders and rebuilds (PDF/A, previews). Replacing pdfcpu with Ghostscript would rebuild every file (bookmarks, forms, tags and signatures at risk) and make the basic tools slower and experimental. | 2026-12-10 |
| 3 | Ghostscript gets one raster device (`ppmraw`) through a build option instead of a fuller build: smallest growth, no patch (TP-2). Go encodes the JPEG. | 2026-12-10 |
| 4 | The page gets thumbnails, never file contents (PV-1): a malicious file is only ever parsed inside the WASM sandbox or by memory-safe Go. | 2026-12-10 |
| 5 | The spike decides (PS-3); if Ghostscript is too slow and `Windows.Data.Pdf` doesn't help either (PS-5), PDF previews move to a later major version. | 2026-12-10 |
| 6 | List view stays, as the default on Merge and the image pages, where names and numbers matter more than pictures. | 2026-12-10 |
| 7 | Cache in memory only (PV-4), no thumbnail files in `%LOCALAPPDATA%`. | 2026-12-10 |
| 8 | Go for PDF previews with Ghostscript (PS-6). | 2026-12-14 |
| 9 | Ghostscript runs uninterruptible, for previews and for PDF/A conversion (SPEC-thirdparty decision 13): without it, previews miss every time target. | 2026-12-14 |
| 10 | The input is read in place, read-only, instead of being copied for every run (PD-1). | 2026-12-14 |
| 11 | No JPEG fast path with the EXIF thumbnail (PI-2): decoding is fast enough. | 2026-12-14 |
