# Guide: CI of DeskSafe

| | |
|---|---|
| Status | Living |
| Covers | The CI jobs of DeskSafe: what each checks, and what is DeskSafe's own. The branch and pull request rules around it are in [CONTRIBUTING.md](CONTRIBUTING.md) |
| General part | [GUIDE-ci.md of safekit](https://github.com/phsc84/safekit/blob/main/docs/GUIDE-ci.md), with the same sections: how to read a result, run a job on the PC, and fix a failure. RestoreSafe, TidySafe and DeskSafe share it, because they share the CI runner |

## 1. Overview

GitHub runs these jobs on every push to a branch ([.github/workflows/ci.yml](../.github/workflows/ci.yml)). A pull request into `main` can be merged only when all of them are green ([.github/rulesets/release-branch.json](../.github/rulesets/release-branch.json)).

| Job | Checks | On the PC | Section |
|---|---|---|---|
| `static` | formatting, `go vet`, the build, staticcheck, known vulnerabilities, dead code, size of functions and files | `go tool ci static` | 3 |
| `test` | `go test` | `go tool ci test` | 4 |
| `race` | `go test -race` on Windows | `go tool ci race` | 5 |
| `linux` | the same on Linux, for the code that is not only for Windows | – | 5 |
| `fuzz` | every fuzz target for 60 seconds | `go tool ci fuzz` | 6 |
| `gui` | builds `DeskSafe.exe`, starts it and closes it | `go tool ci gui` | 7 |

Before a push: `go tool ci fast` (`static` and `test`). Logs are in `sandbox\ci\<job>\`. On GitHub, the artifacts are `coverage`, `fuzz-failures`, and `DeskSafe`, the built program with its licence files.

A second workflow, [mutation.yml](../.github/workflows/mutation.yml), is not a check: it tries deliberate bugs for the quality measurement ([SPEC-quality.md](SPEC-quality.md) section 5) and starts only by hand or with a branch `mutation/...`.

## 2. Fixing a failure: the routine

Find the failing step, reproduce it on the PC, fix the cause and not the check: the [general guide](https://github.com/phsc84/safekit/blob/main/docs/GUIDE-ci.md), section 2.

## 3. static: format, vet, build, analysis

- **The tools** have their versions in `docs/quality/project.json` and are installed on first use.
- **staticcheck:** the checks that are turned off, and why, are in [staticcheck.conf](../staticcheck.conf).
- `third_party/` is left out: it is the code of others.
- **size:** the limits are in [SPEC-quality.md](SPEC-quality.md) section 3, the exceptions with their reasons in `docs/quality/project.json`.

## 4. test: tests and coverage

DeskSafe has no coverage floors. Tests make their own files; none may need a real document or picture. The tests of the window need Windows; what isn't only for Windows runs on Linux too (section 5).

## 5. race: race detector

The job `linux` runs `go tool ci race` on Linux. When only that one fails, a file that isn't marked for Windows uses something that only Windows has: a path with a backslash, a drive letter, a file lock. Without a gcc, `race` is skipped on the PC and runs on GitHub.

## 6. fuzz: fuzzing

What fuzzing does, and the steps when a target fails: the [general guide](https://github.com/phsc84/safekit/blob/main/docs/GUIDE-ci.md), section 6.

The targets are the parsers of the files a user opens: music tags (`internal/audiotag`), HEIC (`internal/heif`), the Proton Pass export (`internal/protonpass`), and the search patterns of Rename (`internal/rename/regex`). One target alone:

```powershell
go test -run '^$' -fuzz '^FuzzIsHEIF$' -fuzztime 5m ./internal/heif
```

## 7. gui: start check

The job builds `sandbox\DeskSafe.exe` with its licence files (`build-dev.ps1 -Licenses`) and runs [scripts/check-start.ps1](../scripts/check-start.ps1): the program shows its window, answers, ends when the window is closed, saves its place, and leaves no temp folder. It uses settings and a temp folder of its own.

**Finding the cause.** The message names what failed.

- **"DeskSafe ended by itself":** start `sandbox\DeskSafe.exe` and read the error message.
- **"no window after 30 s":** the program hangs at the start, or shows no window. Try it with `go run ./cmd/desksafe`.
- **A temp folder is left:** something that uses one doesn't remove it when the window closes.

## 8. Maintenance

**DeskSafe's own settings** are in `scripts/ci/ci.json`. Everything else, also a new job, a new name or a new version of the runner: the [general guide](https://github.com/phsc84/safekit/blob/main/docs/GUIDE-ci.md), section 8.
