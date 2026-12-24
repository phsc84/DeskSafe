# DeskSafe — Plan: refactoring round 2

| | |
|---|---|
| Status | Done, 2026-12-24 |
| Follows | [SPEC-refactoring.md](SPEC-refactoring.md) |
| Baseline | after round 1, before the tests with real files |
| Scope | the whole repository except the WebAssembly modules, which have repositories of their own |

## 1. Summary

The second round. Round 1 followed files from page to page; this one asked at each place what happens when Windows says no: a file is open elsewhere, a drive is gone, a structure is damaged. It found eleven items, among them a window that stood still for 12 seconds when 4,000 songs were selected, and a location that could stay in a picture without a word.

## 2. Baseline and result

| Measure | Start | Result |
|---|---|---|
| Tracked files | 318 | 320 |
| Go lines, production / tests | 31,190 / 10,913 | 31,287 / 11,270 |
| Files over 500 lines | 1 (`widget/tiles.go`, 505, a copy) | the same |
| `gofmt`, `go vet` (Windows, Linux), `staticcheck`, `deadcode -test`, `govulncheck` | clean | clean |
| Modules | up to date | up to date |
| Coverage `fsutil` / `audiotag` / `img` / `rename` | 85 / 84 / 80 / 93 % | 89 / 85 / 82 / 94 % |
| Coverage of the other packages | — | the same or up to 1 % more |
| Edit tags, 4,000 files selected at once | 12.1 s | 17 ms |
| 1 of 20,000 pictures removed from the list | 132 ms | 3 ms |

## 3. Items

**RF-19 (P2) *Edit tags* stood still with many files selected.** Evidence: `openPanel` worked out the fields of all selected files once per file: 0.8 s for 1,000 files, 12.1 s for 4,000, growing with the square. `TestLargeLists` didn't see it, as its files had no tags and only the fastest of three runs counted. Change: once per selection; the test opens the panel in every run. Removing files from the lists of Compress and the picture tools had the same flaw. Acceptance: `TestLargeLists`. **Done**

**RF-20 (P2) *Remove location* could fail silently.** Evidence: when the GPS part of a damaged EXIF block couldn't be followed, `Exif.Patch` left it as it was, and the location stayed in the new picture. `drone-dji:GpsLatitude` and the like stayed in XMP. Change: a block in which the location can't be cleared for certain is left out, and the row says so; XMP properties with a location in any namespace go. Spec: SPEC-images IM-7d. Acceptance: `TestLocationGone`, `TestPatchXMP`. **Done**

**RF-21 (P2) Errors in Windows' and Go's words, with the names of temporary files.** Evidence: saving over a PDF that is open elsewhere said "Rename C:\…\.desksafe-2906449434.tmp C:\…\out.pdf: Access is denied."; four packages each explained errors in their own way. Change: `fsutil.Reason` explains them for all. Spec: SPEC-gui UI-5c, SPEC-audio AU-10. Acceptance: `TestReason`, `TestReasonWindows`, `TestFileErrors`. **Done**

**RF-22 (P2) Names during a swap didn't tell which file is which.** Evidence: Rename used `.desksafe-rename-<random>`, without the extension, so after a power cut nobody knew what was what; and an item that couldn't get its old name back was still listed under it. Change: `photo (renaming).jpg`; `Execute` returns what every item is called now, and all pages follow it there. Spec: SPEC-gui RN-9. Acceptance: `TestSetAside`, `TestStranded` (rename and core). **Done**

**RF-23 (P2) A failed read counted as "no tag there".** Evidence: `audiotag.reader.peek` dropped errors. After a moment without network a tag at the end of an MP3 would have been taken for audio, and `lyrics3EndingAt` ended in a panic (caught as a failed row). Change: the reader keeps the first error, and `Read` returns it. Spec: SPEC-audio AT-5. Acceptance: `TestReadError` lets each read fail once. **Done**

**RF-24 (P3) An older reading of tags could replace a newer one** on Edit tags, when files were added and saved while a slow drive was still being read. Change: only the last reading of a file counts. Acceptance: `TestLateTags`. **Done**

**RF-25 (P3) Leftovers were looked for while others already wrote into the folder,** so a new temporary file that had got the old times of its original could be taken for one. Change: the others wait. Acceptance: `TestSweepOnce`. **Done**

**RF-26 (P3) Compress shrank pictures whose soft mask names a `/Matte` colour.** Picture and mask must have the same size then. Change: both stay as they are. Spec: SPEC-pdf, Compress step 2. Acceptance: `TestMatte`. **Done**

**RF-27 (P3) Archive said "Ghostscript wrote no output" when the result couldn't be stored,** e.g. on a full drive. Change: told apart. `pdf` and `pdfa` also share one error for a missing password. Spec: SPEC-pdfa PA-10. Acceptance: `TestDeliver`. **Done**

**RF-28 (P3) The same switch over the picture formats** in `img.Load` and `img.Thumbnail`. Change: `decode`. **Done**

**RF-29 (P3) Leftovers:** JSON tags on the types of the Proton Pass export, which are never written as JSON; headings that lost their content when files were split in round 1; three empty `var ()` blocks in the copied toolkit, one of them a file of its own. **Done**

## 4. Looked at without an item

- Deleting originals in folder runs and the check before it, the Recycle Bin, Undo of the audio tools, jobs and closing, the clipboard, loudness, the decoders, HEIC, the settings: sound.
- The copies shared with TidySafe were compared: they differ only in what each program needs, no fix is missing.

## 5. Done when

- Every item is done, the defects of RF-19 to RF-21 and RF-23 to RF-26 were seen on the old code; those of RF-22 and RF-27 follow from reading it, `build.ps1` and CI are green, and the specifications say what the program does. **Yes.**

## 6. Carried over

- `clipboard` (50 %) and `recycle` can only be tested fully by hand: TEST-CHECKLIST.
- `widget/tiles.go` (505 lines): split it together with TidySafe's copy.

Next free ID: RF-30.
