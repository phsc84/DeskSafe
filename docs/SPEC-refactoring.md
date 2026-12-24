# DeskSafe — Specification: refactoring rounds

Status: living document; the current round is [PLAN-refactoring.md](PLAN-refactoring.md).
Applies to: structure, dead and old code, performance, security, tests, tools, build and docs.
Not for: new tools and changes to what DeskSafe does for the user. They go into the specification of the tool and into [PLAN.md](PLAN.md).

Adapted from the `SPEC-refactoring.md` of RestoreSafe and TidySafe. The method is the same; constraints, checklist and baseline are DeskSafe's: a program for one person at a time that reads files from anywhere, writes new ones beside them, and changes originals in three places only.

## 1. Purpose and cadence

A round pays down technical debt on purpose instead of in passing: measure, review against a fixed checklist, write down what is worth changing, change it in a safe order, measure again. This file holds what stays the same from round to round, the plan holds the findings and their state.

The goal of the rounds is level 3 of [SPEC-quality.md](SPEC-quality.md) for 1.0. Its report ([quality/REPORT.md](quality/REPORT.md)) shows what is open; the rounds stop when the level is reached.

Start a round

- before 1.0, and then after each minor or major release;
- earlier if a signal says so: `build.ps1` got noticeably slower, a file passed the limit of 4.1, a click takes longer than PERF-3 allows, or a new tool took much longer because of the code around it.

At most one round is open. A new round replaces the content of `PLAN-refactoring.md`; git keeps the earlier ones. Item IDs (`RF-n`) count on across rounds and are never reused.

## 2. Standing constraints

No item may break one of these. A plan may add constraints, never remove one.

1. **Originals stay as they are.** Only Rename, the audio tools and *Delete originals* of folder runs change them, each only for the files on its list (SPEC-gui SEC-6). Everything else writes a new file.
2. **A file is complete or it isn't there.** Outputs are written under a temporary name and get their own name at the end; nothing that exists is replaced without the user's word. There is no moment at which the only copy could be deleted.
3. **Behavior and texts stay.** What the user can see changes in the specification first, in the same pull request.
4. **No network, no port, no other program** (SEC-1). No new module without a decision in SPEC-thirdparty; own code or a large, maintained upstream.
5. **Untrusted input stays contained:** Ghostscript, libde265, libFLAC and mpg123 only as WebAssembly, with limits on memory and access to their work folder only (SPEC-thirdparty TP-8, TP-9).
6. **The secrets of a Proton Pass export never reach** a file, a log, an error text or the settings (SPEC-passwords).
7. **The window's thread never waits** for a file, a dialog or a job (AR-3), and only it touches the state of a page.
8. **The layers get stricter, never looser** (`TestLayers`).
9. **`settings.json` of every earlier version loads.** Unknown or implausible values mean the default.
10. **Green after every commit:** `build.ps1`, `go vet` for Linux too, `staticcheck`; the race detector runs in CI.
11. **Delete, don't keep.** Replaced code goes in the same commit.
12. **Measure before claiming.** A performance item records numbers before and after, with made-up files, never with the user's.

## 3. A round, step by step

1. **Baseline** (section 5) on a clean checkout.
2. **Review** with the checklist (section 4). A finding needs evidence: a file and function, a tool's output or a number. "Could be nicer" without a cost is no finding. What section 6 decided against is not raised again unless the change named there has happened.
3. **Plan** in `PLAN-refactoring.md`: items (section 7), questions for the user, what is left out.
4. **Decide:** the user answers the questions, if there are any.
5. **Work** on a branch, one commit per item or small group. The commit that finishes an item marks it in the plan.
6. **Close** (section 9).

**Order:** tools and tests that later items need · defects and security · performance · structure, with moves of many lines last, when no other branch is open.

## 4. Checklist

### 4.1 Structure

- Production files over 500 lines. A split is a commit of moves only: the sorted lines of all files are the same before and after, apart from `package` and imports.
- Functions over about 80 lines with more than one job; more than 6 parameters.
- The same steps in two tools: the batch tools, the audio tools and folder runs should share them.
- State of a page: who sets it back after an error, a cancel, a panic, another file, leaving the page?
- Copies shared with TidySafe and RestoreSafe (`internal/gui/win32`, `internal/gui/widget`, `internal/dialog`): compare them; a fix in one is made in the others.

### 4.2 Dead and old code

- `deadcode` with and without `-test`, for Windows: only a function that both report is dead. A function that only tests of its own package use belongs in a test file.
- Exported fields that are written and never read.
- Comments and tags about parts that are gone (web pages, server, Chrome, upload).

### 4.3 Safety of the user's files

- Follow every `error` of `fsutil`, `rename`, `audio`, `folderrun`, `recycle` and `core` to its end. What is deleted when it occurs, and is that certainly not the only copy?
- Between checking and doing: the file was changed, renamed, opened by another program, or its drive is gone.
- After a rename: every page and every Undo that knows the old name, with swapped and shifted names too.
- What does the user read when Windows refuses? No paths of temporary files, no names of functions.
- An error that is dropped (`_`, a shorter result): what does the code take the missing data for?
- Cancel, closing the window and a panic at each step of a job: no temporary file stays, finished files stay and are reported.
- *Delete originals*: only after the output has been read back and checked.

### 4.4 Security

- Every parser of Go code (HEIC, audio tags, Proton Pass, regular expressions, names) has bounds and a fuzz target; decompressing has a limit.
- What promises to remove something (location, tags, pages) says so when it can't be sure.
- What stays on disk: temporary folder, previews, clipboard. Is it gone after the end, also after a crash?
- The sandbox: a module sees its work folder and single files read-only, nothing else.
- Texts from files are shown as plain text (SEC-7).
- Supply chain: `govulncheck`, checksums of the WebAssembly modules, up-to-date modules and tools.

### 4.5 Performance

- Every list with 20,000 files: adding, sorting, typing, renaming, selecting all, leaving and coming back (PERF-3), with files that have content. Growth faster than the number of files is a finding.
- Start (PERF-2), size of the exe (PERF-1), handles of windows, fonts and bitmaps (PERF-4).
- What blocks the window's thread, including work that Go can't interrupt.

### 4.6 Tests and tools

- Coverage per package; first of all those that write, replace, rename and delete.
- Slow tests, flaky tests, tests that depend on the screen, its scale, the language of Windows or the speed of the PC.
- TEST-CHECKLIST has no item that a test could cover.

### 4.7 Documentation

- Packages and layers (SPEC-gui sections 2 and 7) against the code; numbers in the specifications against what was measured.
- A requirement cited in a comment still says what the comment claims.

## 5. Baseline

| Measure | How | Record |
|---|---|---|
| Quality | `go run ./tools/quality check`; mutants as in SPEC-quality section 7 | the level, and what the report shows as open |
| Size | tracked files; Go lines of production and tests | also the files over 500 lines |
| Static analysis | `gofmt -l`, `go vet` (Windows, Linux), `staticcheck` | findings |
| Dead code | `deadcode ./...` and `deadcode -test ./...` | functions |
| Vulnerabilities, modules | `govulncheck`; `go list -m -u all` | findings; outdated modules |
| Tests | `go test -cover ./...` | coverage per package, slowest packages |
| Races, fuzzing | CI | findings |
| Speed | start of the built exe; `TestLargeLists` | ms |
| Size of the exe | `build.ps1` | MB |

The window tests may not run in parallel in one process, but well in two: build them with `go test -c` and run them with `-test.run` and `-test.skip` side by side.

## 6. Decided against

Reopened only if the change named in the last column has happened.

| Item | Why not | Reopened if |
|---|---|---|
| Deleting the functions of `gui/win32` and `gui/widget` that only tests use | They are copies; the closer they stay to TidySafe's, the easier a fix is taken over | the toolkit is no longer shared |
| A shared module for the code copied between RestoreSafe, TidySafe and DeskSafe | Decided for all three: copies with an origin note | — |
| Splitting long functions that are one list or one sequence (`decodeFrame`, `file.image`, `TileView.message`, `paintTile`, `rename.Plan`) | It moves lines without making a step easier to find or test | one gets a second job |
| Ghostscript in a process of its own | An endless loop in it could then no longer hold up the window during a garbage collection (SPEC-thirdparty TP-8). But ordinary pages do so for 0.5 s at most, and rarely; a second process needs a protocol, its own start, end and error handling | a real document makes the window stop for more than a second |
| Ghostscript with wazero's cancel checks | They would end that as well, but make it three to five times slower (SPEC-thirdparty decision 13) | wazero makes them cheaper |
| Drawing very long lists faster than now | PERF-3 holds with 20,000 files | the limit is raised |
| A test that clears the clipboard | It would delete what the person at the PC has copied | — |
| Staticcheck's ST1005 (error texts in lower case, without a full stop) | Error texts are shown to the user as sentences | — |

## 7. Items

```markdown
**RF-n (P1|P2|P3) Short title.** Evidence: what is wrong, with file and function, output or number.
Change: what to do. Spec: the section that changes first, if any.
Acceptance: how to see that it is done.
```

- **P1**: a defect that can harm the user's files or secrets, or something the other work needs.
- **P2**: a defect without lasting harm, or real cost: duplication, measurable slowness, missing tests on code that writes files.
- **P3**: cleanup worth doing while the code is open anyway.

A dropped item keeps its ID with "Dropped: reason".

## 8. What the rounds taught

- **Follow one file through several tools.** Each tool was right by itself; the defects were in what one page knows after another one has renamed, changed or removed a file.
- **Ask what an error path deletes.** Removing the temporary file is right after every failure but the one in which it is the last copy.
- **Run a new test against the old code.** Only a test that fails there shows that there was a defect.
- **A small screen is a different PC.** CI has 1024 × 768; a test window must be allowed to be larger than the screen.
- **A flaky test is a finding until it is explained.** The runaway test of Ghostscript failed because Go can't interrupt WebAssembly, which concerns the program too, not only the test.
- **Compare with the original, but know its quirks.** The fuzz test of Rename's expressions compares with Go's, which differ from JavaScript's in a few places; those are left out there and tested by hand.
- **A speed test measures only what it makes happen.** The one for large lists took the fastest of three runs, and only the first did the work; its files had no tags.
- **Removing must fail closed.** Whoever ticks *Remove location* wants to know when it didn't work.

## 9. Closing a round

A round is done when every P1 and P2 item is done or dropped with a reason and the plan's "Done when" holds. Then: the baseline once more as the result; open P3 items under "Carried over"; new checklist points and decisions here; the status "Done" in the plan.
