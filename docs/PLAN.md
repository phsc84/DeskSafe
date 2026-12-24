# Implementation plan

| | |
|---|---|
| Status | 2026-12-24: phases 0, 2, 3, 5 and 6 done. Next: phase 1, the tests with real files, in one go: [TEST-CHECKLIST.md](TEST-CHECKLIST.md). |
| Covers | [SPEC-audio](SPEC-audio.md) (phase 4, specified 2026-12-20), [SPEC-pdfa](SPEC-pdfa.md), [SPEC-images](SPEC-images.md), [SPEC-thirdparty](SPEC-thirdparty.md), [SPEC-folders](SPEC-folders.md), [SPEC-preview](SPEC-preview.md). SPEC-gui and SPEC-pdf are implemented. |

## State of the specs (2026-12-10)

| Spec | State | Open |
|---|---|---|
| SPEC-pdfa Draft 4 | Implemented behind `-experimental` | SP-1 to SP-3 (real PDFs), SP-7 |
| SPEC-images Draft 6 | Implemented behind `-experimental` | HS-2, HS-3 (real iPhone photos), Windows check, test for a trap in the module |
| SPEC-thirdparty Draft 6 | Mostly implemented | TP-8b (fork CI), compiler engine only (TP-8a), TP-1a header of the libde265 patch |
| SPEC-folders Draft 2 | Not implemented (done since: Draft 4, 2026-12-14) | everything |
| SPEC-preview Draft 1 | Not implemented (done since: Draft 2, 2026-12-14) | everything; PDF part gated by the spike |

## Phase 0: code-only blockers

1. `internal/wasmrt`: modules with `ExceptionHandling` run on wazero's compiler engine only; an error where it isn't supported; Go test that they never reach the interpreter (TP-8a, SP-7).
2. Fork `wazero-ghostscript`: CI check of the `exnref` pattern with a pinned `wasm-tools` (TP-8b, SP-7).
3. Fork `wazero-libde265`: the `<signal.h>` patch's header in the TP-1a form. No upstream pull request: the patch stays DeskSafe's own (2026-12-14).
4. Test: a trap in the libde265 module ends as a failed row (SPEC-images section 9, TP-8).
5. ✅ `internal/launch`: Chrome only (AR-2, decision 3, 2026-12-19): no Edge or default browser; without Chrome the start error of AR-2 (AR-6); the lookup replaceable in tests (Chrome found, Chrome missing). Same change as TidySafe's copy in `pcapp/win` (decision 13, TidySafe C85).
6. ✅ `internal/launch`: sharp taskbar icon: the window gets DeskSafe's app ID and relaunch icon when it appears (AR-2, 2026-12-19; same as TidySafe C90).

## Phase 1: tests with real files (user, once, after phases 2 and 3)

- SP-1 to SP-3: about 20 real PDFs, veraPDF, timing on the reference PC.
- HS-2, HS-3: real iPhone photos and reference PNGs.
- Manual checks on Windows 11 (SPEC-pdfa section 12, SPEC-images section 9, SPEC-folders section 11).
- Order: first the converters (SP, HS), then *Delete originals* on copies, with `-experimental-delete`.
- Then release the tools by removing the `experimental` marks (PX-4).

## Phase 2: folder runs (SPEC-folders) – done 2026-12-14

1. Windows spike: Recycle Bin without UI (`IFileOperation`, `FOFX_RECYCLEONDELETE`), detecting drives without a bin (incl. the NAS share), `SetThreadExecutionState` (FR-18), copying creation and modification time (FR-7a).
2. Scan: input folder handles (`purpose`), scan job (FR-2 to FR-5a), `POST /api/scan`.
3. Run engine: convert → verify → delete → rename per file (FR-9, FR-11), on the image batch engine; PDF/A one file at a time; counters, ETA, cancel (FR-14 to FR-19).
4. Tool specifics: Convert FC-1 to FC-5; PDF/A FP-1 to FP-5.
5. Results and report: `GET /api/jobs/{id}/results`, `POST /api/jobs/{id}/report`, CSV (FR-22 to FR-24).
6. Web: source switch, folder options, both confirmations, progress window, summary, tab title.
7. Security tests (FR-25, SEC-8), Playwright, changes to other specs (section 9).

## Phase 3: previews (SPEC-preview) – done 2026-12-14

1. Picture previews (no spike needed): `internal/preview`, `thmb` item in `internal/heif` (PI-3), `GET /api/preview/{handle}`, shared `web/js/grid.js` on the image pages.
2. PDF spike: `ppmraw` in the Ghostscript fork (v0.2.0), measurements on the reference PC (PS-2, PS-3); if no go, `Windows.Data.Pdf` (PS-5).
3. If go: `internal/ghostscript` split out of `internal/pdfa`, PDF page ranges, grid on Sort and delete pages and Merge.

## Phase 4: audio tools (SPEC-audio) – specified 2026-12-20

Order agreed with the user (SPEC-audio decision 1); details in SPEC-audio section 11.

1. ✅ **A** (done 2026-12-20, PRs #23 to #25): tag engine `internal/audiotag` (MP3 and FLAC tags, round trip, fuzzing), safe in-place writing with check and Undo (SPEC-audio section 4), page **Clean up tags** with preview and Tag options.
2. ✅ **B0** (done 2026-12-20, go): spike: forks `wazero-libflac` and `wazero-mpg123` (SPEC-thirdparty decision 14), go/no-go AS-3.
3. ✅ **B** (done 2026-12-20, PRs #27 and #28): `internal/loudness` (BS.1770-4 / EBU R128), `internal/audiodec` (libFLAC, mpg123), page **ReplayGain**.
4. ✅ **C** (done 2026-12-20, PR #29): page **Edit tags** with cover art, Number tracks, unsaved-changes prompt.
5. Real-file tests by the user once at the end, added to [TEST-CHECKLIST.md](TEST-CHECKLIST.md) then.

## Decisions taken with this plan (2026-12-10)

| # | Decision |
|---|---|
| 1 | Order: phase 0, then 2, then 3. Phase 1 comes last, as one thorough test (changed 2026-12-14; before: alongside). |
| 2 | Folder mode is built behind `-experimental`; **Delete originals** stays unavailable until SP-1 to SP-3 and HS-2/HS-3 have passed, since deleting relies on the converters being right. |
| 3 | FP-3 naming: the PDF/A output is written as `<name>-pdfa.pdf`, verified, the original deleted, then renamed to `<name>.pdf`. A crash in between leaves `<name>-pdfa.pdf`, which FR-7 recognises as already converted (a temporary name would be ignored by the scan, FR-2). |
| 4 | SPEC-folders gets a package table: `internal/folderrun` (scan, run engine, report), `internal/recycle` (Recycle Bin, Windows; stub elsewhere). |
| 5 | The FR-12 confirmation for PDF/A folders states that PDF/A converts one file at a time and can take hours for large folders. |

## Phase 5: review of December 2026

A review of the whole code led to fixes and to a work list, whose rules are now
in the specs below. Comments and tests still name its IDs.

| IDs | What | Now in |
|---|---|---|
| PE-1 to PE-8 | Edit pages keeps the document and leaves nothing of deleted pages; rotate, save selection | SPEC-pdf "Page editing", SPEC-gui 6.2 |
| UX-1, UX-2 | Undo and redo; no changes lost | SPEC-gui UI-10a, UI-10b |
| UX-3 | Drop on the start page | DB-4 |
| UX-4 | Open, Use in… | UI-5a |
| UX-5 | Options remembered | AR-9 |
| UX-6 | Cancel, progress of Compress | UI-5b, CP-6 |
| UX-7 | Several PDFs in Compress | CP-1 to CP-5 |
| UX-8 | Alt+digit belongs to the tool | UI-3 |
| WN-1, WN-2 | Dialogs and icon with several windows | DLG-2, AR-2 |
| WN-3 | Every job keeps the PC awake | API-2 |
| WN-4 | Leftovers of a crash | DLG-2a |
| WN-5 | Checks on Windows | TEST-CHECKLIST 7, 7a |
| AC-1 to AC-4 | One batch engine, jobs with a reporter, handles by kind, files released | API-2, API-5, UP-4, section 7 |
| AC-6 | `govulncheck`, fuzzing, browser tests in CI | section 9 |
| AC-7 | Licence texts of the Go modules in a release | THIRD_PARTY_LICENSES |

(API, UP and section 9 of SPEC-gui ended with phase 6.)

Decided: remove the structure tree when pages are deleted instead of pruning it
(SPEC-pdf PE-2); no faster drawing of very long lists, as 1.6 s for 20,000 rows
is enough.

Open:

- **AC-5** The Windows code shared with TidySafe and RestoreSafe (`internal/gui/win32`,
  `internal/gui/widget`, the COM dialogs, the palette) is copied. A drift check that
  compares the copies belongs in the repository repo-tools.
- **AC-8** The repository is the source of the specs; the Claude project gets copies.

## Phase 6: native window (SPEC-gui) – done 2026-12-24

A Win32 window replaces the web interface in Chrome (SPEC-gui decision 14), before
the tests with real files, so that they are done once. Phases 0 to 5 above describe
what was built then; where they name `internal/launch`, `internal/server`, `web/`,
an API or Playwright, those parts are gone.

1. ✅ `internal/gui`: window, layout, controls, tiles, pictures; from TidySafe's `internal/pcgui`.
2. ✅ `internal/core`: the tools' logic without HTTP. `internal/rename/regex`: Rename's expressions in Go.
3. ✅ `internal/app`: all pages as a model, tested without a window; layout tests of the real pages.
4. ✅ Server, launcher, web pages, WebAssembly viewer and npm removed.

After it, before the tests with real files: refactoring rounds 1 to 3, the third for level 2 of [SPEC-quality.md](SPEC-quality.md)
([PLAN-refactoring.md](PLAN-refactoring.md), method in [SPEC-refactoring.md](SPEC-refactoring.md)).
