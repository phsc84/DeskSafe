# SPEC – PDF tools (v0.3)

## Goals
- Single Windows executable with a local web interface (SPEC-webui.md), no
  installer, no telemetry, no files written outside
  the requested output (pdfcpu config dir disabled).
- Fast: typical operations on office documents finish in milliseconds; work runs
  off the UI thread.
- Safe: inputs are never modified; outputs are atomic; overwriting needs explicit
  confirmation (Save dialog) or `-f` (CLI).
- Core logic in `internal/pdf` is UI-agnostic; GUI and CLI are thin front ends.
- Target: Windows 11 (as RestoreSafe), x64 and ARM64. UI language English.

## GUI

Specified in [SPEC-webui.md](SPEC-webui.md).

## Core operations (`internal/pdf`)

All functions take a `context.Context`.

- `Merge(inputs, out)` – ≥ 2 inputs, order preserved.
- `Rearrange(in, out, pages)` – exactly the given pages in the given order;
  each at most once, at least one.
- `Reorder(in, out, spec)` – SPEC must be a permutation of all pages.
- `DeletePages(in, out, spec)` – duplicates tolerated, deleting all pages is an error.
- `Compress(in, out, level)`:
  1. Read + validate (relaxed mode).
  2. Medium/High: image XObjects whose filter chain ends in `DCTDecode` (preceding
     lossless filters allowed), 8 bpc, Gray or RGB, no `/Decode`, no `/ImageMask`,
     no color-key `/Mask` are decoded, box-filter downscaled to the level's max
     dimension, re-encoded (parallel, one worker per CPU) and replaced only if
     smaller. Filter chain becomes plain `DCTDecode`.
  3. pdfcpu optimise (dedupe resources, drop unused objects, object/xref streams).
- `PageCount(in)`.

## CLI (`desksafe-cli`)
`merge`, `sort` (`--order SPEC` | `--reverse`), `delete --pages SPEC`,
`compress [--level]`, `info`. `-o` output, `-f` overwrite. Exit code 0/1.

Page spec grammar:
```
spec  = item { "," item }
item  = page | page "-" page | page "-" | "-" page | "-"
page  = integer (1-based) | "last" | "end"
```

## Out of scope (v0.3)
Page thumbnails (candidate: Windows.Data.Pdf via WinRT), encrypted PDFs,
rotation, split, recompression of non-JPEG images, DPI-based downsampling,
Explorer context-menu integration, cancelling a running operation.
