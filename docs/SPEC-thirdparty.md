# Specification: DeskSafe third-party code compiled to WASM

| | |
|---|---|
| Status | Draft 11 (2026-12-26): the same protection of `main` in all forks, with the rules as files (TP-1d). Draft 10 (2026-12-24): the forks share files that are identical in all of them (TP-1c). Draft 9 (2026-12-24): all forks share one folder and code structure (TP-1c). Draft 8 (2026-12-20): forks `wazero-libflac` and `wazero-mpg123` created, released as v0.1.0 and embedded (section 8); mpg123 is pinned as a release tarball, not a submodule (TP-1b). Draft 7 (2026-12-20): two planned forks for the audio tools (section 2, TP-3, TP-14, decision 14). Draft 6 (2026-12-10): wazero/wazero#2522 is no longer a release condition; instead the exception-handling pattern is checked (TP-8a, TP-8b). Draft 5 (2026-12-10): every patch must reference the upstream issue/fix (TP-1a). Draft 4 (2026-12-09): libde265 shim ABI 2 (VUI colour description), used by the image tools (SPEC-images); released as v0.2.0. Draft 3: both forks released as v0.1.0 and embedded in DeskSafe (section 8). Draft 2: forks set up and verified. Draft 1 (2026-12-08). |
| Used by | [SPEC-pdfa.md](SPEC-pdfa.md) (Ghostscript), [SPEC-images.md](SPEC-images.md) (libde265), [SPEC-audio.md](SPEC-audio.md) (libFLAC, libmpg123). |

## 0. How to use this document

Same rules as SPEC-gui section 0. Requirement IDs `TP-1`, `TP-2`, … are testable. This document defines how DeskSafe forks, builds, embeds, runs and updates C libraries compiled to WebAssembly. The feature specs say *which* library and *what* it does; this one says *how* it is maintained.

## 1. Principle

DeskSafe owns the C code it ships: no third-party Go module or intermediate fork stands between DeskSafe and the upstream library. Each library is forked, stripped down to what DeskSafe needs, built to WASM by DeskSafe's own scripts with a standard toolchain, and run in a sandbox through one shared runtime package. Lean comes from build settings, not from deleting upstream code, so upstream fixes stay cheap to take over.

## 2. Fork repositories

The prefix `wazero-` keeps the repositories together and says what they are built for. The names were checked by web search on 2026-12-08: no existing repositories with these names were found (`ghostscript-wasm` was avoided because several unrelated projects use it).

| Repository | Upstream (tracked) | Starting point (one-time, not tracked) | Used for |
|---|---|---|---|
| [`phsc84/wazero-ghostscript`](https://github.com/phsc84/wazero-ghostscript) | Ghostscript (ArtifexSoftware/ghostpdl, release tags) | none taken over: the wasi-sdk build needs no patches; `karelbilek/ghostscriptwazero` is credited in the README | PDF/A conversion |
| [`phsc84/wazero-libde265`](https://github.com/phsc84/wazero-libde265) | strukturag/libde265 (release tags) | none, own build | HEVC decoding of iPhone HEIC tiles |
| [`phsc84/wazero-libflac`](https://github.com/phsc84/wazero-libflac) | xiph/flac (release tags) | none, own build | FLAC decoding for ReplayGain (SPEC-audio RG-7); later also encoding |
| [`phsc84/wazero-mpg123`](https://github.com/phsc84/wazero-mpg123) | mpg123 (release tarballs from mpg123.de, TP-1b) | none, own build | MP3 decoding for ReplayGain (SPEC-audio RG-7) |
| `phsc84/wazero-emscripten` | none | the emscripten fork used by `karelbilek/ghostscriptwazero` | **Not created.** Fallback only (TP-3a); not needed so far |

- **TP-0** "Upstream" always means the original library project. Starting points are copied once into the fork (patches, build scripts) and from then on belong to DeskSafe; their original repositories are neither tracked nor needed for a build. The README of each fork names the starting point and the commit it was taken from, as credit and for the licence record.
- **TP-1** Each library fork is a separate public repository containing: the upstream source as a shallow git submodule pinned to a release tag (`upstream/<name>`); `UPSTREAM.env` with repo, tag, commit and tag pattern; `patches/` with numbered patches, each starting with a comment saying why it is needed; `build/` with a Dockerfile (base image pinned by digest, wasi-sdk pinned by version and SHA-256) and one build script; a small C shim with the functions DeskSafe calls (`shim/`, for reactors; Ghostscript is a command and needs none); tests; licence files. The layout is in TP-1c.
- **TP-1b** Exception for upstreams without a git repository (mpg123, developed in Subversion and released as tarballs): instead of the submodule, `UPSTREAM.env` names the release tarball with its URLs (main and mirror) and SHA-256; the build downloads it and refuses it unless the SHA-256 matches. The weekly check (TP-10) reads the release page instead of git tags, and asks OSV.dev for advisories by package and version (Debian ecosystem) instead of by commit.
- **TP-1c** All library forks have the same folder and code structure; a new fork starts as a copy of an existing one:
  - `upstream/`, `patches/` (with `.gitkeep` while there are none), `build/` (`Dockerfile`, `build.sh`, `common.sh`, `docker-build.sh` and the library's own build files), `shim/<library>_shim.h` and `.c` (reactors only). `build.sh` works in `work/src` and writes to `out/`.
  - `test/wazero/`: a Go module of its own (package `wazero`) that tests `out/<name>.wasm`. `module_test.go` loads and calls the module; the tests are in `decode_test.go` or `convert_test.go`; test files are in `testdata/`.
  - Tests that don't run in wazero get their own folder under `test/`: `test/node/` and `test/exnref/` (TP-8b) in `wazero-ghostscript`.
  - `.github/`: `dependabot.yml` is identical in all forks; `build.yml` and `upstream-check.yml` have the same steps in the same order, plus what only one library needs. The README has the same sections.
  - Identical in all forks, so a change is made in all of them at once: `build/common.sh` (everything in the build that does not depend on the library), `build/docker-build.sh`, `.github/open-issue.sh`, `.github/dependabot.yml`, `.github/rulesets/release-branch.json` and `scripts/apply-rulesets.ps1` (the last one also in RestoreSafe, TidySafe, DeskSafe and safekit). `test/wazero/module_test.go` is identical in `wazero-libflac` and `wazero-mpg123`, which have the same interface (SPEC-audio RG-9). A refactoring keeps the built module byte-identical (same SHA-256 as the last release), so it needs no new release.
- **TP-1d** GitHub protects `main` in all forks: no direct push, no force push, no deletion, and a merge only by a pull request whose `build` job is green. The rules are in `.github/rulesets/release-branch.json`. Files alone change nothing on GitHub: for a new fork, and after every change of a rule, run `scripts\apply-rulesets.ps1`. Set by hand in the settings of a new fork: only merge commits are allowed, and a branch is deleted after its merge.
- **TP-1a** Every patch, workaround or stub that deviates from upstream — in a fork (`patches/`, `build/wasi-stubs.c`, build flags that work around a bug) or in DeskSafe itself (e.g. a workaround for a wazero bug) — names the related upstream issue and/or fix (issue, pull request, commit or release) with its URL, if one exists. The reference goes into the patch header comment and into the fork README's patch list (or a code comment and the spec in DeskSafe). If none exists, the header says so with the date checked (`Upstream: none found (checked YYYY-MM-DD)`), and if an upstream issue or pull request is opened for it, its URL is added. TP-13 uses these references to decide when a patch can be dropped.
- **TP-2** No upstream file is deleted or rewritten in place. Stripping happens through configure and build options (e.g. Ghostscript with only the `pdfwrite` device, no X11, CUPS or printer drivers) and, where unavoidable, through small patches. Functions that WASI lacks are provided by the fork's own C files (e.g. `build/wasi-stubs.c`), not by patching upstream.
- **TP-3** Toolchain: **wasi-sdk** for both libraries, at a fixed version (currently 34), targeting WASI preview 1 (`wasm32-wasip1`). No forked compiler.
  - Code that uses setjmp/longjmp (Ghostscript) is compiled with `-mllvm -wasm-enable-sjlj -mllvm -wasm-use-legacy-eh=false` and linked with wasi-libc's `libsetjmp`. This produces the current form of the WebAssembly exception-handling instructions (`try_table`/`exnref`), the only form wazero accepts.
  - A module that doesn't need setjmp/longjmp is built without exception handling. libde265 needs none: it uses setjmp only in ARM-specific code. libFLAC and libmpg123 are expected to need none either (checked by SPEC-audio AS-1).
- **TP-3a** Fallback: if Ghostscript can't be built or run correctly with wasi-sdk, the emscripten fork from `karelbilek/ghostscriptwazero` is taken over once as `phsc84/wazero-emscripten`, pinned by commit, and changed only when a new Ghostscript release needs it. Not needed as of Ghostscript 10.08.0 and wasi-sdk 34.
- **TP-4** A tagged release (`v*`) of a library fork publishes `<name>.wasm`, `SHA256SUMS` and `VERSION` (upstream tag and commit, fork commit, toolchain version and flags, patch count). The tag is pushed with git, or the release is created in the GitHub UI; CI attaches the files either way. CI builds twice and fails if the SHA-256 differs. Build times embedded by upstream are fixed with `SOURCE_DATE_EPOCH` set to the upstream commit time.

## 3. Embedding in DeskSafe

- **TP-5** The DeskSafe repository holds each module in `third_party/<name>/`: the `.wasm` file, `VERSION`, `SHA256SUMS` and the licence texts, plus `embed.go`, a Go package of the same name that embeds them (`Wasm []byte`, `Version string`). Only packages that import it put the module into the exe.
- **TP-6** `embed_test.go` checks that the embedded module matches its `SHA256SUMS`. Updating a module: `third_party/update.sh <name> <tag>` downloads the fork's release, checks the checksum and replaces the three files; then run the tests and the regression sets (SPEC-pdfa section 12, SPEC-images section 9), and update the licence texts if they changed.
- **TP-7** The release notes of each DeskSafe release name every embedded module with its upstream version and fork tag, linked to the fork repository. This is the "corresponding source" for LGPL-3.0 and AGPL-3.0. `THIRD_PARTY_LICENSES` lists all third-party code; `scripts\build-release.ps1` puts it and the licence texts into the ZIP.

## 4. Runtime (`internal/wasmrt`)

- **TP-8** One package wraps wazero for every module: compile once per process (`Compile`, also callable ahead of time); a fresh instance per call (`Run` for WASI commands, `Instantiate` for reactors), so no state carries over between files; the runtime closes an instance when its context ends (cancel, timeout), unless the module is marked `Uninterruptible`, which makes it three to four times faster. Then the caller of a reactor checks the context between calls (libde265, SPEC-images IPERF-3), and a command ends at its next access to a file in its folder (Ghostscript: within about 40 ms). A command that computes for 5 s after its context ended without touching a file is abandoned: `Run` returns, and the instance goes on until it ends by itself or the process does (Go can't interrupt compiled WebAssembly: a garbage collection that starts meanwhile stops the whole program until the module next calls the host. With ordinary heavy pages that took up to 0.2 s, at the large preview size up to 0.5 s, measured 2026-12-24; only an endless loop would take longer, see SPEC-refactoring section 6); a per-module memory limit; non-zero exit codes and traps become Go errors (`*ExitError` with the tail of stderr), never a crash of the exe.
- **TP-8a** wazero version: at least v1.12.0 (first release with exception handling). Exception handling is enabled only for modules that need it (`Options.ExceptionHandling`); without it, wazero refuses the Ghostscript module at compile time, so a missing flag can't go unnoticed.
  - **Known bug:** wazero's exception handling has a use-after-free ([wazero/wazero#2522](https://github.com/wazero/wazero/issues/2522)); proposed fix [wazero/wazero#2523](https://github.com/wazero/wazero/pull/2523), not merged as of the last check. DeskSafe **doesn't wait for the fix**, because its modules can't trigger the bug:
    - The bug needs a caught `exnref` to be kept while another exception is thrown, and rethrown later.
    - `ghostscript.wasm` uses `exnref` only as `catch_all_ref` followed directly by `throw_ref` (8 sites, nothing in between; no `exnref` in globals, tables or function signatures). All other handlers (16) catch the longjmp tag by value, without `exnref`. Analysed on v0.1.0, 2026-12-10.
    - In wazero v1.12.0's compiler engine, `callEngine.pendingException` keeps the caught exception rooted until the next exception is allocated (`ExitCodeThrowAlloc`), so it is still alive at the `throw_ref`.
  - **Conditions** that keep this true; each is a test, and a failure blocks the release of every tool that uses exception handling:
    - The module only uses the safe pattern: TP-8b.
    - **Compiler engine only:** `wasmrt` uses `wazero.NewRuntimeConfigCompiler()` for modules with `Options.ExceptionHandling` and returns an error where the compiler isn't supported, instead of falling back to the interpreter, whose exception handling hasn't been analysed. A Go test checks that such a module isn't run by the interpreter. wazero doesn't export its platform check, so `wasmrt` repeats it (`compiler.go`, from `internal/platform` in v1.12.0); it is compared again on every wazero update. **Done (2026-12-10).**
    - **wazero updates:** until #2522 is fixed in a release, every wazero update (Dependabot, TP-10) is merged only after the rooting in `internal/engine/wazevo/call_engine.go` (`pendingException`, `ExitCodeThrowAlloc`, `ExitCodeThrow`) has been checked again and the result noted in the pull request.
  - Once a wazero release fixes #2522, the manual check on updates is dropped; TP-8b stays as a cheap guard.
- **TP-8b** The CI of every fork whose module uses exception handling (currently `wazero-ghostscript`) disassembles the built module (`wasm-tools print`, pinned version) and fails if `exnref` is used in any other way than the TP-8a pattern: each `catch_ref`/`catch_all_ref` must be followed, at its block's end, directly by `local.set n; local.get n; throw_ref` with the same local; no `exnref` in globals, tables, function types or imports/exports. The CI log names the number of sites found. A failure blocks the fork's release.
- **TP-9** Sandbox: modules get no network, only the environment variables the caller passes (Ghostscript: `TMPDIR`), and at most one host folder, mounted at a fixed guest path: for Ghostscript a private work folder per run inside the instance's temp folder, removed afterwards (SPEC-pdfa PA-1a). Single host files can be shown in that folder read-only (`Command.ReadOnly`): the input PDF is read in place, and every attempt to write, delete or replace it fails (tested). Reactors (libde265) get no file system at all; data passes through linear memory. Commands get the real wall clock and a cryptographic random source (Ghostscript writes dates and document IDs).

## 5. Updates and security

- **TP-10** Each library fork has a scheduled GitHub Actions job (weekly) that compares the pinned upstream tag (Ghostscript or libde265, TP-0) with the newest upstream release and queries OSV.dev for advisories affecting the pinned commit. Anything new opens an issue in the fork repository. In addition, the upstream repositories are watched for releases on GitHub. Starting points (TP-0) are not checked. Dependabot keeps the Go modules (wazero), the GitHub Actions and the fork's base image up to date, in the forks and in DeskSafe.
- **TP-11** Response to a security fix upstream: update the submodule and `UPSTREAM.env`, reapply the patches, build, release the fork, update DeskSafe (TP-6), release DeskSafe. Target: within 14 days of the upstream fix for advisories rated high or critical, otherwise with the next DeskSafe release. The same target applies to security fixes in wazero.
- **TP-12** If a fix can't be taken over within 30 days (patches no longer apply and can't be fixed, toolchain broken), the affected tool is disabled in the next DeskSafe release, with a short note on its page, rather than shipped with a known vulnerability.
- **TP-13** Every patch in `patches/` is checked against each new upstream release: patches that upstream has made unnecessary (per the reference in TP-1a) are removed. The number of patches is listed in the fork's README; a growing count is a warning sign that the fork is drifting.

## 6. Licences

- **TP-14** DeskSafe is GPL-3.0. libde265 is LGPL-3.0 and may be combined with it. Ghostscript is AGPL-3.0; GPL-3.0 section 13 allows combining it, and the Ghostscript part keeps its AGPL terms. The AGPL network clause doesn't come into play because DeskSafe has no network interface. Fork repositories keep the upstream licences: `wazero-ghostscript` under AGPL-3.0 (`LICENSE`), `wazero-libde265` under LGPL-3.0-or-later (`COPYING.LESSER` with `COPYING`). libFLAC is BSD-3-Clause; only the library is built, not Xiph's GPL command-line tools, and `wazero-libflac` keeps upstream's licence files. libmpg123 is LGPL-2.1, which may be combined into a GPL-3.0 work; `wazero-mpg123` keeps upstream's `COPYING`. DeskSafe's `THIRD_PARTY_LICENSES` lists every module (TP-7).
- **TP-15** Data of others: `third_party/glyphlist` has the Adobe Glyph List (`glyphlist.txt`, table version 2.0 of 2002, BSD-3-Clause), unchanged and with its licence. It says which letters the names of glyphs in fonts stand for (SPEC-pdfa PA-14). It is a finished table, so nothing checks for updates.
- **TP-16** What a Go module embeds counts as third-party code too. `go tool licences` finds the modules and their licence texts, but not a font or a picture inside one: after an update of pdfcpu, look at its `go:embed` lines. Today it has the font Roboto (Apache-2.0), which is in `THIRD_PARTY_LICENSES`.

## 7. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | Own forks from the start for Ghostscript and libde265, instead of depending on `karelbilek/ghostscriptwazero` and `gen2brain/heic`: independent, stripped to what DeskSafe needs, update timing under own control. | 2026-12-08 |
| 2 | libheif is not used; the HEIF container is read in Go (SPEC-images IM-3). | 2026-12-08 |
| 3 | Forks live in separate repositories, so each keeps a clean upstream history and its own release; DeskSafe embeds only the built `.wasm` with its hash. | 2026-12-08 |
| 4 | Stripping by build options and minimal patches only (TP-2). | 2026-12-08 |
| 5 | Only the original libraries are tracked as upstream; intermediate projects (`karelbilek/ghostscriptwazero`, its emscripten fork) are one-time starting points (TP-0). | 2026-12-08 |
| 6 | Repository names `wazero-ghostscript`, `wazero-libde265`, `wazero-emscripten`. | 2026-12-08 |
| 7 | wasi-sdk as the one standard toolchain for both libraries; setjmp/longjmp via WebAssembly exception handling, which wazero supports since v1.12.0. No compiler fork to maintain. | 2026-12-09 |
| 8 | The emscripten fallback isn't needed: Ghostscript 10.08.0 builds with wasi-sdk 34 without patches and runs in wazero v1.12.0. `wazero-emscripten` is not created. | 2026-12-09 |
| 9 | Each module in its own Go package under `third_party/`, so a tool only adds the modules it imports. | 2026-12-09 |
| 10 | Patches and workarounds always reference the upstream issue and/or fix, in the forks and in DeskSafe (TP-1a). | 2026-12-10 |
| 11 | ~~Release of exception-handling tools waits for a wazero release fixing #2522.~~ Replaced: no wait; the modules' use of `exnref` can't trigger #2522, which is guarded by TP-8b, the compiler engine and a check on each wazero update (TP-8a). No wazero patch or fork. | 2026-12-10 |
| 12 | The `<signal.h>` patch for libde265 stays DeskSafe's own: no upstream pull request. It is still needed, because wasi-libc refuses `<signal.h>` without signal emulation; TP-13 checks that on every update. | 2026-12-14 |
| 13 | Ghostscript runs uninterruptible (TP-8): PDF/A conversion is about five times faster (100 pages: 39 s instead of 3 min 22 s, identical size), and previews become possible. Cancel and time limits work through file access instead; a run that never touches a file can only be abandoned. | 2026-12-14 |
| 14 | The audio tools get two more forks, `wazero-libflac` and `wazero-mpg123`, instead of small Go or single-file C decoders (go-mp3 is unmaintained, minimp3 too): large, long-maintained upstream projects under the same rules as Ghostscript and libde265. Both are reactors with the same shim shape (SPEC-audio RG-9), fed through a host read function, with no file system. Created and released in phase B0 of SPEC-audio (2026-12-20). | 2026-12-20 |
| 15 | The Adobe Glyph List is embedded as a file instead of writing the names down in code or adding a Go module for it: 4281 names, from the source that all PDF programs use (TP-15). | 2026-12-25 |

## 8. Status of the forks (2026-12-09)

| | `wazero-ghostscript` | `wazero-libde265` |
|---|---|---|
| Upstream | `ghostpdl-10.08.1` | `v1.1.3` |
| Patches | 0 (`build/wasi-stubs.c`: `popen`/`pclose` fail cleanly, counter-based `mktemp`; `build/arch-wasm32.h` replaces `genarch`) | 1: `0001-remove-unused-signal-include.patch` (unused `<signal.h>` in `motion.cc` and `slice.cc`). Upstream: none found (checked 2026-12-10: no issue or PR in strukturag/libde265; the includes are still in `master` at `4fb298e`). Kept as DeskSafe's own patch; no upstream PR is opened (decision 12). Patch header in the TP-1a form since wazero-libde265#5 (2026-12-10) |
| Exception handling | yes (setjmp/longjmp); `exnref` pattern safe for #2522 (TP-8a); checked in CI on every build since wazero-ghostscript#6 (TP-8b: `test/exnref`, wasm-tools 1.264.0; 8 sites) | no |
| Module | 17.6 MB (about 11 MB gzip), WASI command | 324 KB, WASI reactor with shim (`ds_decode`, ABI 3) |
| Reproducible | yes, same SHA-256 locally, in CI and in the release | yes, same SHA-256 locally, in CI and in the release |
| Verified in wazero v1.12.0 | PDF → PDF/A-2b; veraPDF 1.28.2 PASS; second run in a fresh instance; cancel; refusal without exception handling; in DeskSafe's tests on Linux and Windows | 8- and 10-bit tiles bit-exact with FFmpeg; malformed input rejected; damaged tiles reported; instantiated in DeskSafe's `wasmrt` test |
| Speed (GitHub runner, wazero) | 6-page sample PDF about 3.4–4.0 s (Node/V8: 0.5 s) | about 11 ms per 512×512 tile, so about 0.5 s per 12 MP photo; DeskSafe runs it uninterruptible (SPEC-images IPERF-3) |
| Release | `v0.1.0` (SHA-256 `f1d3affd…`); `v0.2.0` with `ppmraw` (2026-12-14); `v0.3.0` with Ghostscript 10.08.1 (SHA-256 `3fe18062…`, 2026-12-24); `v0.3.1` with 8 MB of stack (SHA-256 `1cf10e37…`, 2027-01-02) | `v0.1.0` (SHA-256 `1244a50f…`); `v0.2.0` with ABI 2 (SHA-256 `48198579…`); `v0.3.0` with ABI 3, which reports damaged tiles (SHA-256 `f66060a1…`, 2026-12-25) |
| In DeskSafe | `third_party/ghostscript`, run by `internal/ghostscript` for `internal/pdfa` and `internal/preview` | `third_party/libde265`, used by `internal/heif` |

### Audio forks (2026-12-20)

| | `wazero-libflac` | `wazero-mpg123` |
|---|---|---|
| Upstream | libFLAC `1.5.0` (submodule) | mpg123 `1.34.1` (tarball, TP-1b) |
| Patches | 0 | 0 |
| Build | wasi-sdk `clang` on a fixed source list with a hand-written `config.h` (no CMake or configure) | the same |
| Exception handling | no | no |
| Module | 66 KB, WASI reactor, shim ABI 1 (SPEC-audio RG-9), imports `env.ds_read` | 197 KB, the same interface |
| Reproducible | yes, same SHA-256 on Windows and in CI | yes, same SHA-256 on Windows and in CI |
| Verified in wazero v1.12.0 | known samples and `flac` output at levels 0, 5, 8 exact, MD5 confirmed; damaged, truncated, aborted streams | lame output (CBR, VBR, mono, MPEG-2) against native mpg123 from the same tarball: same sample count, values within 2.3·10⁻⁶; non-audio and aborted streams |
| Speed (GitHub runner) | 1 h of CD-quality FLAC in about 14–17 s | 1 h of MP3 in about 10–19 s |
| Release | `v0.1.0` | `v0.1.0` |
| In DeskSafe | `third_party/libflac` (not yet imported; phase B) | `third_party/mpg123` (not yet imported; phase B) |
