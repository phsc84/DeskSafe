# DeskSafe – Development guide (Windows)

How to set up a machine for DeskSafe, make its icon, build it, and test it by hand. Branches, commits, pull requests and releases are in [CONTRIBUTING.md](CONTRIBUTING.md), the CI jobs in [GUIDE-ci.md](GUIDE-ci.md).

## 1. Set up a machine

You need Windows 10 or 11 (64-bit), [Go](https://go.dev/dl/) and [Git](https://git-scm.com/download/win), and for pull requests and releases the [GitHub CLI](https://cli.github.com/) (`gh`):

```powershell
winget install --id GoLang.Go -e
winget install --id Git.Git -e
winget install --id GitHub.cli -e
```

In a new terminal, get the source, check it and build it:

```powershell
git clone https://github.com/phsc84/DeskSafe.git
cd DeskSafe
go tool ci fast
.\scripts\build-dev.ps1
```

`go.mod` names the exact Go version, the oldest one that may build DeskSafe; an older Go downloads it by itself. The checks install their tools on first use. If Windows blocks the scripts, allow your own ones once with `Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`.

In Visual Studio Code, open the project folder and accept the extensions of `.vscode/extensions.json`. Its settings are in `.vscode/settings.json`, line ends and indentation in `.editorconfig`.

## 2. Create the icon with Greenfish Icon Editor Pro

Goal: create `assets\icon\DeskSafe_light.ico`, the icon of the Windows executable (`icon` in `winres\winres.json`). The sources (SVG and PNG) are in the same folder. RestoreSafe and TidySafe have their icons in `assets\icon\` too, in the same style and sizes, and are made the same way.

1. Open Greenfish Icon Editor Pro.
2. Import the SVG source from `assets\icon\`.
3. Icon > Generate Windows icon from image.
4. Include these sizes; 20, 24 and 64 are for screens at 125%, 150% and 200%:
   - 16x16
   - 20x20
   - 24x24
   - 32x32
   - 48x48
   - 64x64
   - 256x256
5. Keep the default settings:
   - Pad with transparency to keep aspect ratio
   - Dither method: Floyd-Steinberg
6. Save as `assets\icon\DeskSafe_light.ico`.

`build-release.ps1` and `build-dev.ps1` embed the icon, the application manifest and the version information. The tool `winres` of [safekit](https://github.com/phsc84/safekit) makes them from `winres\winres.json`; the manifest is the same in RestoreSafe, TidySafe and DeskSafe (`docs/SPEC-winres.md` there). It is pinned in `go.mod` like the other tools, so there is nothing to install.

The scripts `build-common.ps1`, `build-dev.ps1` and `build-release.ps1` are the same in all three programs; a change is made in all of them. What differs is in `build-app.ps1`.

## 3. Build

**For testing:** `.\scripts\build-dev.ps1` writes `DeskSafe.exe` to `sandbox\` and leaves `dist\` as it is. `-Licenses` adds the licence texts, for a program that is passed on.

**From the source:** `go run` needs `build-dev.ps1` once before: it writes the manifest that the window needs.

```powershell
go run ./cmd/desksafe
```

The window and its dialogs need Windows; everything else runs anywhere.

**A release:** `.\scripts\build-release.ps1` builds the released state, whatever branch you are on: it brings the local `main` up to date with `origin/main`, switches to it, builds, and switches back, also when the build fails. It needs a clean working tree and changes no tracked file. It writes `DeskSafe-<version>.zip`, its checksum `SHA256SUMS.txt` and the release notes (from `release-notes\`) to `dist\`, and `DeskSafe.exe` to `sandbox\`. The ZIP holds the program and the folder `licenses`. It fails when the release notes are missing, and when the tag of the version already marks another commit.

**The version** is set in `winres\winres.json`, the only place. A development build names the time and the commit in it, for example `1.0.0+dev.20261226T1010Z.5c924b2`; with uncommitted changes it ends in `.modified`.

The scripts `build-common.ps1`, `build-dev.ps1` and `build-release.ps1` are the same in RestoreSafe, TidySafe and DeskSafe; a change is made in all of them. What differs is in `build-app.ps1`.

### Third-party WebAssembly modules

Ghostscript, libde265, libFLAC and mpg123 are compiled to WebAssembly in DeskSafe's own forks and embedded from `third_party/`; [wazero](https://wazero.io) runs them, without CGo, DLLs or files unpacked to disk. To take over a new release of a fork, in Git Bash:

```bash
third_party/update.sh ghostscript v0.3.1   # downloads, checks SHA-256
go test ./...
```

The rules for the forks, updates and security are in [SPEC-thirdparty.md](SPEC-thirdparty.md).

## 4. Manual testing

- What a person has to judge is in [GUIDE-test.md](GUIDE-test.md). Use copies of your files, never the originals.
- `.\scripts\check-files.ps1 <folder>` gives all PDFs of a folder to the PDF tools and compares the results with the originals; it only reads them. Without a folder, it takes the made-up files of the tests, as CI does. It gets veraPDF and a Java for it into `sandbox\tools` (`scripts\get-verapdf.ps1`, fixed versions and checksums); neither is part of DeskSafe.
- `sandbox\` is the personal folder for builds and test files. It is ignored by Git.
- `.\scripts\check-start.ps1` starts the built program, checks that its window answers, and closes it; CI does the same (job `gui`).

### Go benchmarks

Benchmarks are in the packages `audiodec`, `heif`, `img`, `loudness` and `rename`. CI runs each once, to see that it works, and compares no numbers. How to compare them before and after a change: the [general CI guide](https://github.com/phsc84/safekit/blob/main/docs/GUIDE-ci.md), section 4.

### Fuzzing

What fuzzing does, how to run it on the PC, and what to do when a target fails: [GUIDE-ci.md](GUIDE-ci.md) section 6.
