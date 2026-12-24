# DeskSafe — Plan: refactoring round 3

| | |
|---|---|
| Status | Done, 2026-12-24 |
| Follows | [SPEC-refactoring.md](SPEC-refactoring.md) |
| Goal | Level 2 (Maintainable) of [SPEC-quality.md](SPEC-quality.md), before the tests with real files |
| Scope | what the quality report showed as open for level 2: functions and files above the size limits, and the critical packages with less than 90 % coverage. Not a full review |

## 1. Summary

First the missing tests, written against the unchanged code; then the functions, with these tests as a net. The tests found two defects: turning one page could turn another one, too, and the metadata of some JPEG files wasn't read. The net caught one mistake during the refactoring (a genre written to the wrong frame) before it was committed.

## 2. Baseline and result

| Measure | Start | Result |
|---|---|---|
| Level | 1 | 2 |
| Functions with a complexity over 20, without a reason | 22 | 0 |
| Functions over 100 lines, without a reason | 5 | 0 |
| Files over 500 lines | 1 | 0 |
| Critical packages with 90 % coverage | 3 of 10 | 10 of 10 |
| Coverage of the program | 76.9 % | 80.9 % |
| Deliberate bugs noticed (level 3 needs 80 %) | 63.3 % | just under 80.0 % |
| Tracked files | 339 | 352 |
| Go lines, production / tests | 33,410 / 11,744 | 33,700 / 14,111 |

Coverage of each critical package and the mutants that no test noticed: [quality/REPORT.md](quality/REPORT.md).

## 3. Items

**RF-30 (P2) Turning one page turned another one, too.** Evidence: a PDF can list the same page object twice. `rearrange` compared a page only with those before it, so with the later one first in the new order it didn't notice, and both pages were turned without a word. Change: such a document is recognised before anything is changed, and its pages are copied, as SPEC-pdf PE-4 says. Acceptance: `TestSamePageTwice`. **Done**

**RF-31 (P3) JPEG metadata behind a marker without a segment wasn't read,** as `jpegMeta` went on one byte too early. Rare: cameras don't write such markers before the metadata. Change: it goes on behind the marker. Acceptance: `TestJPEGMeta`. **Done**

**RF-32 (P3) Functions that did several things at once.** Evidence: 22 functions with a complexity over 20, up to 43 (`encodeID3v2`). Change: the steps have names. State that closures shared is now in a small type for the time of one operation: `id3Writer`, `targetList`, `cleaner`, `finder`, `decoder`, `signer`. In `folderrun`, the reasons to keep an original stand together in `whyKeep`. No behaviour or text changed. Acceptance: `quality guard`, the tests of each package before and after. **Done**

**RF-33 (P3) Two files above 500 lines:** `widget/tiles.go` (505) and, after RF-32, `audiotag/id3v2.go` (501). Change: painting is in `tiles_paint.go`, the content of the frames in `id3v2_frames.go`; moves only. TidySafe has no tiles, so there is no copy to keep in step. **Done**

**RF-34 (P3) `folderrun.sameDir` did what `fsutil.SameFile` does already.** Change: removed. **Done**

**RF-35 (P3) `Panel.message` handled `WM_NOTIFY` inline.** RestoreSafe and TidySafe moved it to a method of its own, so the copies of `widget/panel.go` no longer matched. Change: `Panel.notify`, as there but without links, which DeskSafe's panel doesn't have. No behaviour changed. Acceptance: `quality guard`, the tests of `gui` and `app`; `TestPanelTips` now covers the method and passes on the old code, too. **Done**

## 4. Looked at without an item

- `audio.Undo.drop` leaves the path in the order of the list. Harmless: every run makes a new `Undo`.

## 5. Done when

- The quality report says level 2, the defects of RF-30 and RF-31 were seen on the old code, `build.ps1` and CI are green. **Yes.**

## 6. Carried over

- For level 3 (the goal for 1.0): the last few deliberate bugs up to 80 % (`recycle` 44 % and `fsutil` 68 % are the lowest), the 7 failures without a test, and a full review that finds nothing serious. The report lists the first two one by one.
- `clipboard` and `recycle` can only be tested fully by hand: TEST-CHECKLIST.

Next free ID: RF-36.
