# Contributing to DeskSafe

DeskSafe is a Windows program for one person: tools for PDFs, pictures, music and file names in one native window, without network and without another program. Read this file before changing anything.

## 1. Where things are written

- The specifications say what the program does; [README.md](README.md) lists them. If the code should do something they don't say, the specification changes first or in the same pull request.
- The work is in [PLAN.md](PLAN.md): changes (`SF-n`) and refactoring (`RF-n`), as [SPEC-docs.md](SPEC-docs.md) describes.
- A refactoring round follows [SPEC-refactoring.md](SPEC-refactoring.md). Quality is measured as in [SPEC-quality.md](SPEC-quality.md) (level 3 is the goal for 1.0); the state is in [quality/REPORT.md](quality/REPORT.md).

## 2. Branches and pull requests

Until 1.0, `main` holds the work. Each item or small group gets a branch and a pull request, which is merged with a merge commit once CI is green. RestoreSafe works the same way, with `dev` instead of `main` as the target, because its `main` holds the latest release. TidySafe and DeskSafe change to that once both have reached 1.0.

GitHub enforces for `main` what [.github/rulesets/release-branch.json](../.github/rulesets/release-branch.json) says, for the owner too: no direct push, no force push, and a merge only when every CI job of the newest commit is green. To change a rule, edit the file, commit it and run `scripts\apply-rulesets.ps1`; the names of the checks there are the names of the jobs in `ci.yml`. The three programs have the same dot folders, `.github` and `.vscode`, and a change to a shared file is made in all three.

A commit has one purpose, builds and passes the tests. Its message says what and why, and names the item. Commits written with an AI assistant end with its `Co-Authored-By:` line.

## 3. Checks

CI runs on every push to a branch with the runner that RestoreSafe, TidySafe and DeskSafe share ([safekit](https://github.com/phsc84/safekit), `docs/SPEC-ci.md` there; settings in `scripts/ci/ci.json`). On the PC it runs the same way:

```powershell
go tool ci fast                      # static checks, size limits, tests
go tool ci gui                       # builds sandbox\DeskSafe.exe, starts it and closes it
.\scripts\build-dev.ps1              # sandbox\DeskSafe.exe
.\scripts\check-start.ps1            # the built program starts, shows its window and ends
```

Deliberate bugs (mutants) are only tried on GitHub, never on a PC: they change code that deletes and replaces files (SPEC-quality section 7).

## 4. Rules of the code

The standing constraints are in [SPEC-refactoring.md](SPEC-refactoring.md) section 2; they hold for every change, not only in a round. The ones that matter most:

- **Originals stay as they are**, except for Rename, the audio tools and *Delete originals* (SPEC-gui SEC-6). A file is complete or it isn't there.
- **No network, no port, no other program** (SEC-1). A new module needs a decision in SPEC-thirdparty.
- **Code from others in C runs only as WebAssembly** in a sandbox (SPEC-thirdparty TP-8, TP-9).
- **Nothing of a Proton Pass export** gets into a file, a log, an error text or the settings.
- **No private files** in the repository, also not in tests: they make their own.
- Imports point downward only (`TestLayers`). Comments cite the requirement they implement.
- The window toolkit (`win32`, `widget`) is in [safekit](https://github.com/phsc84/safekit), shared with RestoreSafe and TidySafe. A change there is a pull request and a new version of safekit, which all three programs then use.
- All three are built with the same scripts: `build-common.ps1`, `build-dev.ps1` and `build-release.ps1` in `scripts/`. A change is made in all of them; what differs is in `build-app.ps1`.
