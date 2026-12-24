# Plan: 1.0

| | |
|---|---|
| Status | All tools are built; round 4 (level 3) in progress (2026-12-24) |
| Goal | Release 1.0 at level 3 of [SPEC-quality.md](SPEC-quality.md) |
| Earlier plans | The phases 0 to 6: `git show e945568:docs/PLAN.md`; refactoring rounds 1 to 3: `docs/PLAN-refactoring.md` at `8be5873`, `def3556` and `e945568` |

## Open

| ID | What | Who | State |
|---|---|---|---|
| RF-36 | Tests that notice 80 % of the deliberate bugs | Developer | open |
| RF-37 | A test for each failure of an operation that changes files | Developer | open |
| RF-38 | Full review of all critical packages | Developer | open |
| — | The test with real files, once, after round 4: [GUIDE-test.md](GUIDE-test.md). It answers SP-1 to SP-3 (PDFs), HS-2 and HS-3 (photos), RG-5 and RG-12 (loudness), PS-1 (Proton Pass) | User | waits for round 4 |
| PX-4 | The tools that passed lose their `experimental` mark; *Delete originals* last | Developer | after the test |
| — | Release 1.0, with a CHANGELOG | Developer, with the user's OK | after the test |

Next free IDs: SF-1, RF-39.

## Refactoring: round 4, level 3

| | |
|---|---|
| Follows | [SPEC-refactoring.md](SPEC-refactoring.md) |
| Baseline | `e945568` |
| Scope | What the quality report shows as open for level 3 |

| Measure | Start | Result |
|---|---|---|
| Deliberate bugs noticed | just under 80.0 % (`recycle` 44 %, `fsutil` 68 %) | |
| Failures without a test | 7 of 16 | |
| Serious defects in the last full review | 2 (round 2, fixed) | |

**RF-36 (P2) The tests notice 80 % of the deliberate bugs.** Evidence: the report; `recycle` deletes and `fsutil` replaces files, and they are the lowest.
Change: tests for what the surviving mutants show, first in these two.
Acceptance: the report.

**RF-37 (P2) Each failure has a test.** Evidence: the report names seven: a missing drive while a file is written, renamed or tagged; a crash and a cancel while files are renamed; a crash and a full disk in a folder run with *Delete originals*.
Change: a test for each, against the real operation.
Acceptance: no open cell in the table "Failure tests" of the report.

**RF-38 (P1) Full review of the critical packages.** Evidence: the last one found two serious defects.
Change: all ten packages read with the checklist of SPEC-refactoring section 4; each finding becomes an item with a test that fails on the old code.
Acceptance: the review is entered in `quality/evidence.json` with its count.

## Decisions

| Date | Decision |
|---|---|
| 2026-12-10 | *Delete originals* stays unavailable until SP-1 to SP-3 and HS-2, HS-3 have passed, since deleting relies on the converters being right. |
| 2026-12-10 | FP-3 naming: the PDF/A output is written as `<name>-pdfa.pdf`, verified, the original deleted, then renamed to `<name>.pdf`. A crash in between leaves `<name>-pdfa.pdf`, which FR-7 recognises as converted. |
| 2026-12-14 | The test with real files comes last, as one thorough test. No upstream pull request for the libde265 patch. |
| 2026-12-24 | Level 3 is a condition for 1.0. |
| 2026-12-24 | AC-5: the Windows code shared with TidySafe and RestoreSafe stays copied. How to find differences is still being discussed. |
| 2026-12-24 | AC-8: the repository is the source of the specifications. |

## Done

| Date | What |
|---|---|
| 2026-12-14 | Phases 0, 2, 3: blockers in the code, folder runs, previews |
| 2026-12-20 | Phase 4: audio tools (PRs #23 to #29) |
| 2026-12-22 | Phase 5: review, 22 patches (PR #31) |
| 2026-12-24 | Phase 6: native window (PR #35); refactoring rounds 1 to 3 (PRs #36, #37, #42, #43): level 2 |

Comments and tests still name the IDs of phase 5. Their rules are now here:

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
| WN-3 | Every job keeps the PC awake | SPEC-gui |
| WN-4 | Leftovers of a crash | DLG-2a |
| WN-5 | Checks on Windows | GUIDE-test 7, 7a |
| AC-1 to AC-4 | One batch engine, jobs with a reporter, handles by kind, files released | SPEC-gui section 7 |
| AC-6 | `govulncheck`, fuzzing, tests of the window in CI | CONTRIBUTING section 3 |
| AC-7 | Licence texts of the Go modules in a release | THIRD_PARTY_LICENSES |
