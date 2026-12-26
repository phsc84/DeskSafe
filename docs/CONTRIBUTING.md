# Contributing to DeskSafe

DeskSafe is a Windows program for one person: tools for PDFs, pictures, music and file names in one native window, without network and without another program. Read this file before changing anything. How to set up a machine and build is in [GUIDE-development.md](GUIDE-development.md).

## Where things are written

- The specifications say what the program does; [README.md](README.md) lists them. If the code should do something they don't say, the specification changes first or in the same pull request.
- The work is in [PLAN.md](PLAN.md): changes (`SF-n`) and refactoring (`RF-n`), as [SPEC-docs.md](SPEC-docs.md) describes.
- A refactoring round follows [SPEC-refactoring.md](SPEC-refactoring.md). Quality is measured as in [SPEC-quality.md](SPEC-quality.md) (level 3 is the goal for 1.0); the state is in [quality/REPORT.md](quality/REPORT.md).

## 1. Branches

Until 1.0, `main` holds the work. Each item of the plan, or a small group of them, gets a branch from `main`, comes back with a pull request, and is then deleted. RestoreSafe works the same way, with `dev` instead of `main` as the target, because its `main` holds the latest release. TidySafe and DeskSafe change to that once both have reached 1.0; until then their `dev` is not used.

GitHub enforces for `main` what [.github/rulesets/release-branch.json](../.github/rulesets/release-branch.json) says, for the owner too: no direct push, no force push, and a merge only when every CI job of the newest commit is green. To change a rule, edit the file, commit it and run `scripts\apply-rulesets.ps1`; the names of the checks there are the names of the jobs in `ci.yml`. The three programs have the same dot folders, `.github` and `.vscode`, and a change to a shared file is made in all three.

## 2. Commits

- **One purpose per commit.** A commit that renames something does not also fix a bug.
- **Every commit builds and passes the tests** (`go build ./...`, `go test ./...`).
- **The message says what and why.** The first line is a short summary, at most about 72 characters, and names the item. After a blank line, the body explains why the change was needed and what a reviewer would not see in the diff.
- **Replaced code goes in the same commit.** No commented-out code, no "old" copies.
- **Commits written with an AI assistant** end with its `Co-Authored-By:` line.

## 3. Pull requests

1. Create the branch from the newest `main` (`git fetch`, `git switch -c <branch> origin/main --no-track`) and push it: `git push -u origin <branch>`.
2. Open the pull request: `gh pr create --base main`. While the work goes on, open it as a **draft** (`--draft`), so that it can't be merged by mistake.
3. The description says what it changes and which items it covers. The plan marks the items as done in the same pull request.
4. Merge it once every check is green: `gh pr merge --merge --delete-branch`. Only merge commits are allowed: squashing would fold the small commits into one, and rebasing would rewrite them.

A dependency update from Dependabot is merged the same way. How to update everything at once is in section 7.

## 4. CI (GitHub Actions)

GitHub runs six jobs on every push to a branch, with the runner that RestoreSafe, TidySafe and DeskSafe share ([safekit](https://github.com/phsc84/safekit); settings in `scripts/ci/ci.json`): `static`, `test`, `race`, `linux`, `fuzz` and `gui`. Before pushing, run the same on the PC:

```powershell
go tool ci fast                      # static checks, size limits, tests
go tool ci gui                       # builds sandbox\DeskSafe.exe, starts it and closes it
```

What each job checks, and how to fix a failure, is in [GUIDE-ci.md](GUIDE-ci.md).

Deliberate bugs (mutants) are only tried on GitHub, never on a PC: they change code that deletes and replaces files (SPEC-quality section 7).

## 5. CHANGELOG.md

`CHANGELOG.md` comes with the first release (1.0). It is written for users: from then on, a change they notice adds an entry under the unreleased version in the same commit, short and in their words. A dependency that is built into the program also gets one, under **Dependencies**, and so does a new Go version. Internal changes (refactoring, tests, CI) get none. At a release, the unreleased section gets its version number and date.

## 6. Rules of the code

The standing constraints are in [SPEC-refactoring.md](SPEC-refactoring.md) section 2; they hold for every change, not only in a round. The ones that matter most:

- **Originals stay as they are**, except for Rename, the audio tools and *Delete originals* (SPEC-gui SEC-6). A file is complete or it isn't there.
- **No network, no port, no other program** (SEC-1). A new module needs a decision in SPEC-thirdparty.
- **Code from others in C runs only as WebAssembly** in a sandbox (SPEC-thirdparty TP-8, TP-9).
- **Nothing of a Proton Pass export** gets into a file, a log, an error text or the settings.
- **No private files** in the repository, also not in tests: they make their own.
- Imports point downward only (`TestLayers`). Comments cite the requirement they implement.
- The window toolkit (`win32`, `widget`) is in [safekit](https://github.com/phsc84/safekit), shared with RestoreSafe and TidySafe. A change there is a pull request and a new version of safekit, which all three programs then use.
- All three are built with the same scripts: `build-common.ps1`, `build-dev.ps1` and `build-release.ps1` in `scripts/`. A change is made in all of them; what differs is in `build-app.ps1`.

## 7. Releases

A release ships with every dependency up to date: the Go version, the modules, the tools, and the GitHub actions. Look for updates (`go list -m -u all`) at the start of the work on a release and again right before it; one that is left out needs a reason in the plan. An update is a branch and a pull request like any other change:

```powershell
go mod edit -go=1.27.6    # the exact version; CI reads it from go.mod
go get -u ./...           # the modules of the program
go get -u tool            # the tools in go.mod and what they use
go mod tidy
```

DeskSafe's exceptions: wazero is updated only after the check of [SPEC-thirdparty.md](SPEC-thirdparty.md) TP-8a, and the versions of staticcheck, govulncheck and deadcode are in `docs/quality/project.json`.

The steps of a release, with version 1.0.0 as the example:

1. With a pull request into `main`: give the unreleased section of CHANGELOG.md its version and date, set the version in `winres/winres.json`, check `THIRD_PARTY_LICENSES`, and write the release notes for users into `release-notes/1.0.0.md`. The notes name every embedded library with its version and the fork's tag, with a link to the fork (SPEC-thirdparty TP-7).
2. On `main`, with a clean working tree, run `.\scripts\build-release.ps1` ([GUIDE-development.md](GUIDE-development.md) section 3). Start `sandbox\DeskSafe.exe` and check that it shows the version.
3. Tag that commit; the script prints the command: `git tag -a v1.0.0 main -m "Release version 1.0.0"`, `git push origin v1.0.0`.
4. Create the GitHub release as a **draft**: `gh release create v1.0.0 --draft --title "DeskSafe 1.0.0" --notes-file release-notes\1.0.0.md dist\DeskSafe-1.0.0.zip dist\SHA256SUMS.txt`. Check the links in the draft. Download the ZIP into an empty folder, compare its checksum, and start the program.
5. Publish: `gh release edit v1.0.0 --draft=false`.
6. With a pull request, replace [PLAN.md](PLAN.md) with the plan of the next release ([SPEC-docs.md](SPEC-docs.md) section 3).
