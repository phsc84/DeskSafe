# DeskSafe — Plan: refactoring round 1

| | |
|---|---|
| Status | Done, 2026-12-24 |
| Follows | [SPEC-refactoring.md](SPEC-refactoring.md) |
| Baseline | the native window (PLAN phase 6), before the tests with real files |
| Scope | the whole repository except the WebAssembly modules, which have repositories of their own |

## 1. Summary

The first round. It read all new code of the native window again, then went through the checklist. It found eleven defects, most of them in what one page knows after another one has changed a file, and one that could have lost a song in a very rare case. What the program does is otherwise unchanged.

## 2. Baseline and result

| Measure | Start | Result |
|---|---|---|
| Tracked files | 286 | 317 |
| Go lines, production / tests | 30,860 / 10,124 | 31,190 / 10,913 |
| Files over 500 lines | 12, the longest 911 | 1 (`widget/tiles.go`, 505, a copy) |
| `gofmt`, `go vet` (Windows, Linux) | clean | clean |
| `staticcheck` without ST1005 | 6 findings | none, now in CI |
| Dead code (`deadcode` with and without `-test`) | none | none |
| `govulncheck` | none | none |
| Coverage `fsutil` / `wasmrt` | 46 / 33 % | 85 / 58 % |
| Coverage of the other packages | — | about the same |
| Rename 20,000 files, then all pages follow | 975 ms | 109 ms |
| Start until the window answers | 0.25–0.33 s, the first 0.6 s | the same |
| Exe | 37.6 MB | 37.6 MB |

## 3. Items

**RF-1 (P1) Wrong names after swaps and shifted numbers.** Evidence: `core.Moved` applied renames one after the other, so after a ↔ b, or 1→2, 2→3, other pages and both Undos pointed at the wrong file. Change: `core.Moves` maps every old path to its new name at once. Acceptance: `core_test.go`, `between_test.go`. **Done**

**RF-2 (P2) A PDF that was read slowly replaced a later one,** or changes made meanwhile (Edit pages). Change: only the last request counts; changes are asked about. Spec: SPEC-gui PG-1. Acceptance: `TestLatePDF`. **Done**

**RF-3 (P2) A panic in a page or the window ended the program silently.** Change: message box, temporary folder removed (AR-6). Acceptance: `TestPanicEndsTheLoop`, tried with the real program. **Done**

**RF-4 (P2) Closing didn't wait for previews,** which could leave the temporary folder behind. Change: `Maker.Close`. **Done**

**RF-5 (P2) After a cancel, results of a batch stood beside the wrong files.** Change: one result per file, with `Done`. **Done**

**RF-6 (P2) A panic in Compress left a temporary file.** Change: guarded, and tidied up in every case. Acceptance: `TestNothingStaysBeside`. **Done**

**RF-7 (P2) The question before deleting originals stayed open when the page was left,** and of two dropped folders one was ignored silently. Spec: SPEC-folders FR-1, FR-12. Acceptance: `TestLeaveFolderQuestion`. **Done**

**RF-8 (P3) Error texts that begin with an umlaut** were damaged when their first letter was made a capital. Acceptance: `TestMessage`. **Done**

**RF-9 (P2) Rename: *Only changed* dropped the selection and the reasons** why items weren't renamed. Now it only filters the view. Acceptance: `TestOnlyChangedKeepsReasons`. **Done**

**RF-10 (P2) Rename failed for files that another program, or a page of DeskSafe itself, was reading for a moment.** Change: it tries again for up to 1 s per run. Spec: RN-9. Acceptance: `inuse_windows_test.go`. **Done**

**RF-11 (P1) The only copy of a song could be deleted.** Evidence: when `ReplaceFileW` fails with error 1177, Windows has already removed the original; if the second way failed too, `audio.Apply` and Undo deleted the new file as after any other failure. Not seen in practice. Change: `fsutil.ReplaceFile` tries again, keeps the new file and says where it is. Spec: SPEC-audio AU-6. Acceptance: `TestReplaceNeverLosesTheFile`. **Done**

**RF-12 (P2) Two configurations of pdfcpu, deprecated calls.** Evidence: `staticcheck` SA1019; Archive's configuration lacked *offline*. Change: `pdf.Config` for both, without files in the user profile; limits when streams are unpacked. Acceptance: `TestOffline`. **Done**

**RF-13 (P3) Leftovers of the web interface:** 67 JSON tags on types that are never written as JSON, comments about the server, a field nobody read. **Done**

**RF-14 (P2) Nothing checked the layers.** Change: `TestLayers`, `TestModules`. **Done**

**RF-15 (P2) Hardly any direct tests for what writes files and for the sandbox** (`fsutil` 46 %, `wasmrt` 33 %). Change: tests for atomic writing, replacing, times, and for a module's view of its folder: the user's file is read-only there and a cancel ends the module. **Done**

**RF-16 (P2) CI never started the built program** (promised in SPEC-gui section 9). Change: `scripts/check-start.ps1`; `staticcheck` in CI. **Done**

**RF-17 (P3) Twelve files over 500 lines.** Change: eleven split along their subjects, declarations moved only. Acceptance: the sorted lines are the same before and after. **Done**

**RF-18 (P2) Tests that failed by chance or on other PCs:** a data race in wazero when two modules start at once (guarded in `wasmrt`), windows larger than CI's screen, previews that outlived their test, the runaway test of Ghostscript. **Done**

## 4. Looked at without an item

- Deleting originals in folder runs, atomic writing, the store of Undo: every step followed to its end, sound.
- 20,000 files in a list: typing in Rename 34 ms, audio pages under 7 ms.
- Ghostscript can hold up the window for up to 0.5 s, rarely, because Go can't interrupt it. Measured; see SPEC-refactoring section 6.
- `deadcode` without `-test` lists some functions of the copied toolkit: section 6.

## 5. Done when

- Every item is done, `build.ps1` and CI are green, and the specifications say what the program does. **Yes.**

## 6. Carried over

- `clipboard` (50 %) and `recycle` can only be tested fully by hand: TEST-CHECKLIST.
- `widget/tiles.go` (505 lines): split it together with TidySafe's copy.

Next free ID: RF-19.
