# SPEC – PDF tools (v0.3)

## Goals
- Single Windows executable with a local web interface (SPEC-webui.md), no
  installer, no telemetry. The PDF operations write no files besides the
  requested output (pdfcpu config dir disabled); the app itself keeps only
  `%LOCALAPPDATA%\DeskSafe` (SPEC-webui AR-7).
- Fast: typical operations on office documents finish in milliseconds; work runs
  off the UI thread.
- Safe: inputs are never modified; outputs are atomic; overwriting needs explicit
  confirmation (Save dialog).
- Core logic in `internal/pdf` is UI-agnostic; the GUI is a thin front end.
- Target: Windows 11 (as RestoreSafe), x64 and ARM64. UI language English.

## GUI

Specified in [SPEC-webui.md](SPEC-webui.md).

## Core operations (`internal/pdf`)

All functions take a `context.Context`.

Each operation does only what its name says. Merge and Rearrange run pdfcpu
without optimizing (no deduplication, no dropping of unused objects, no
resource-dict cleanup) and write a classic xref table without object or xref
streams; making files smaller is Compress's job, or Merge's when the user
asks for it (`optimize`).

- `Merge(inputs, out, optimize)` – ≥ 2 inputs, order preserved; with
  `optimize` also the lossless optimizing of Compress step 3 (SPEC-webui MG-7).
- `Rearrange(in, out, pages)` – exactly the given pages in the given order;
  each at most once, at least one (covers sorting and deleting).
- `Compress(in, out, level)`:
  1. Read + validate (relaxed mode).
  2. Medium/High: image XObjects whose filter chain ends in `DCTDecode` (preceding
     lossless filters allowed), 8 bpc, Gray or RGB, no `/Decode`, no `/ImageMask`,
     no color-key `/Mask` are decoded, box-filter downscaled to the level's max
     dimension, re-encoded (parallel, one worker per CPU) and replaced only if
     smaller. Filter chain becomes plain `DCTDecode`.
  3. pdfcpu optimise (dedupe resources, drop unused objects, object/xref streams).
- `PageCount(in)`.

## Out of scope (v0.3)
Page thumbnails (candidate: Windows.Data.Pdf via WinRT), encrypted PDFs,
rotation, split, recompression of non-JPEG images, DPI-based downsampling,
Explorer context-menu integration (if added: `DeskSafe.exe` accepts file paths
and opens the matching tool page; no separate CLI), cancelling a running
operation. A command line was dropped (2026-12-07): the audience uses the GUI,
and scripting users have pdfcpu/qpdf.
