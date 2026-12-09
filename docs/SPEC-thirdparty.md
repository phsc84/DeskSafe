# Specification: DeskSafe third-party code compiled to WASM

| | |
|---|---|
| Status | Draft 4 (2026-12-09): libde265 shim ABI 2 (VUI colour description), used by the image tools (SPEC-images); release v0.2.0 to be created. Draft 3: both forks released as v0.1.0 and embedded in DeskSafe (section 8). Draft 2: forks set up and verified. Draft 1 (2026-12-08). |
| Used by | [SPEC-pdfa.md](SPEC-pdfa.md) (Ghostscript), [SPEC-images.md](SPEC-images.md) (libde265). |

## 0. How to use this document

Same rules as SPEC-webui section 0. Requirement IDs `TP-1`, `TP-2`, … are testable. This document defines how DeskSafe forks, builds, embeds, runs and updates C libraries compiled to WebAssembly. The feature specs say *which* library and *what* it does; this one says *how* it is maintained.

## 1. Principle

DeskSafe owns the C code it ships: no third-party Go module or intermediate fork stands between DeskSafe and the upstream library. Each library is forked, stripped down to what DeskSafe needs, built to WASM by DeskSafe's own scripts with a standard toolchain, and run in a sandbox through one shared runtime package. Lean comes from build settings, not from deleting upstream code, so upstream fixes stay cheap to take over.

## 2. Fork repositories

The prefix `wazero-` keeps the repositories together and says what they are built for. The names were checked by web search on 2026-12-08: no existing repositories with these names were found (`ghostscript-wasm` was avoided because several unrelated projects use it).

| Repository | Upstream (tracked) | Starting point (one-time, not tracked) | Used for |
|---|---|---|---|
| [`phsc84/wazero-ghostscript`](https://github.com/phsc84/wazero-ghostscript) | Ghostscript (ArtifexSoftware/ghostpdl, release tags) | none taken over: the wasi-sdk build needs no patches; `karelbilek/ghostscriptwazero` is credited in the README | PDF/A conversion |
| [`phsc84/wazero-libde265`](https://github.com/phsc84/wazero-libde265) | strukturag/libde265 (release tags) | none, own build | HEVC decoding of iPhone HEIC tiles |
| `phsc84/wazero-emscripten` | none | the emscripten fork used by `karelbilek/ghostscriptwazero` | **Not created.** Fallback only (TP-3a); not needed so far |

- **TP-0** "Upstream" always means the original library project. Starting points are copied once into the fork (patches, build scripts) and from then on belong to DeskSafe; their original repositories are neither tracked nor needed for a build. The README of each fork names the starting point and the commit it was taken from, as credit and for the licence record.
- **TP-1** Each library fork is a separate public repository containing: the upstream source as a shallow git submodule pinned to a release tag (`upstream/<name>`); `UPSTREAM` with repo, tag, commit and tag pattern; `patches/` with numbered patches, each starting with a comment saying why it is needed; `build/` with a Dockerfile (base image pinned by digest, wasi-sdk pinned by version and SHA-256) and one build script; a small C shim with the functions DeskSafe calls (only for libde265); tests; licence files.
- **TP-2** No upstream file is deleted or rewritten in place. Stripping happens through configure and build options (e.g. Ghostscript with only the `pdfwrite` device, no X11, CUPS or printer drivers) and, where unavoidable, through small patches. Functions that WASI lacks are provided by the fork's own C files (e.g. `build/wasi-stubs.c`), not by patching upstream.
- **TP-3** Toolchain: **wasi-sdk** for both libraries, at a fixed version (currently 34), targeting WASI preview 1 (`wasm32-wasip1`). No forked compiler.
  - Code that uses setjmp/longjmp (Ghostscript) is compiled with `-mllvm -wasm-enable-sjlj -mllvm -wasm-use-legacy-eh=false` and linked with wasi-libc's `libsetjmp`. This produces the current form of the WebAssembly exception-handling instructions (`try_table`/`exnref`), the only form wazero accepts.
  - A module that doesn't need setjmp/longjmp is built without exception handling. libde265 needs none: it uses setjmp only in ARM-specific code.
- **TP-3a** Fallback: if Ghostscript can't be built or run correctly with wasi-sdk, the emscripten fork from `karelbilek/ghostscriptwazero` is taken over once as `phsc84/wazero-emscripten`, pinned by commit, and changed only when a new Ghostscript release needs it. Not needed as of Ghostscript 10.08.0 and wasi-sdk 34.
- **TP-4** A tagged release (`v*`) of a library fork publishes `<name>.wasm`, `SHA256SUMS` and `VERSION` (upstream tag and commit, fork commit, toolchain version and flags, patch count). The tag is pushed with git, or the release is created in the GitHub UI; CI attaches the files either way. CI builds twice and fails if the SHA-256 differs. Build times embedded by upstream are fixed with `SOURCE_DATE_EPOCH` set to the upstream commit time.

## 3. Embedding in DeskSafe

- **TP-5** The DeskSafe repository holds each module in `third_party/<name>/`: the `.wasm` file, `VERSION`, `SHA256SUMS` and the licence texts, plus `embed.go`, a Go package of the same name that embeds them (`Wasm []byte`, `Version string`). Only packages that import it put the module into the exe.
- **TP-6** `embed_test.go` checks that the embedded module matches its `SHA256SUMS`. Updating a module: `third_party/update.sh <name> <tag>` downloads the fork's release, checks the checksum and replaces the three files; then run the tests and the regression sets (SPEC-pdfa section 12, SPEC-images section 9), and update the licence texts if they changed.
- **TP-7** The release notes of each DeskSafe release name every embedded module with its upstream version and fork tag, linked to the fork repository. This is the "corresponding source" for LGPL-3.0 and AGPL-3.0. `THIRD_PARTY_LICENSES` lists all third-party code; `build.ps1` copies it and the licence texts to `dist\licenses`.

## 4. Runtime (`internal/wasmrt`)

- **TP-8** One package wraps wazero for every module: compile once per process (`Compile`, also callable ahead of time); a fresh instance per call (`Run` for WASI commands, `Instantiate` for reactors), so no state carries over between files; the runtime closes an instance when its context ends (cancel, timeout), unless the module is marked `Uninterruptible` (libde265, SPEC-images IPERF-3), whose caller checks the context between calls; a per-module memory limit; non-zero exit codes and traps become Go errors (`*ExitError` with the tail of stderr), never a crash of the exe.
- **TP-8a** wazero version: at least v1.12.0 (first release with exception handling) **and** a release in which the use-after-free in exception handling (wazero/wazero#2522) is fixed. Until such a release exists, tools whose modules use exception handling (TP-3) stay behind `-experimental` (SPEC-pdfa section 2a). Exception handling is enabled only for modules that need it (`Options.ExceptionHandling`). Without it, wazero refuses the Ghostscript module at compile time, so a missing flag can't go unnoticed.
- **TP-9** Sandbox: modules get no network, only the environment variables the caller passes (Ghostscript: `TMPDIR`), and at most one host folder, mounted at a fixed guest path: for Ghostscript a private work folder per conversion inside the instance's temp folder, removed afterwards (SPEC-pdfa PA-1a). Reactors (libde265) get no file system at all; data passes through linear memory. Commands get the real wall clock and a cryptographic random source (Ghostscript writes dates and document IDs).

## 5. Updates and security

- **TP-10** Each library fork has a scheduled GitHub Actions job (weekly) that compares the pinned upstream tag (Ghostscript or libde265, TP-0) with the newest upstream release and queries OSV.dev for advisories affecting the pinned commit. Anything new opens an issue in the fork repository. In addition, the upstream repositories are watched for releases on GitHub. Starting points (TP-0) are not checked. Dependabot keeps the Go modules (wazero), the GitHub Actions and the fork's base image up to date, in the forks and in DeskSafe.
- **TP-11** Response to a security fix upstream: update the submodule and `UPSTREAM`, reapply the patches, build, release the fork, update DeskSafe (TP-6), release DeskSafe. Target: within 14 days of the upstream fix for advisories rated high or critical, otherwise with the next DeskSafe release. The same target applies to security fixes in wazero.
- **TP-12** If a fix can't be taken over within 30 days (patches no longer apply and can't be fixed, toolchain broken), the affected tool is disabled in the next DeskSafe release, with a short note on its page, rather than shipped with a known vulnerability.
- **TP-13** Every patch in `patches/` is checked against each new upstream release: patches that upstream has made unnecessary are removed. The number of patches is listed in the fork's README; a growing count is a warning sign that the fork is drifting.

## 6. Licences

- **TP-14** DeskSafe is GPL-3.0. libde265 is LGPL-3.0 and may be combined with it. Ghostscript is AGPL-3.0; GPL-3.0 section 13 allows combining it, and the Ghostscript part keeps its AGPL terms. The AGPL network clause doesn't come into play because DeskSafe serves only `127.0.0.1` to the local user. Fork repositories keep the upstream licences: `wazero-ghostscript` under AGPL-3.0 (`LICENSE`), `wazero-libde265` under LGPL-3.0-or-later (`COPYING.LESSER` with `COPYING`). DeskSafe's `THIRD_PARTY_LICENSES` lists every module (TP-7).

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

## 8. Status of the forks (2026-12-09)

| | `wazero-ghostscript` | `wazero-libde265` |
|---|---|---|
| Upstream | `ghostpdl-10.08.0` | `v1.1.3` |
| Patches | 0 (`build/wasi-stubs.c`: `popen`/`pclose` fail cleanly, counter-based `mktemp`; `build/arch-wasm32.h` replaces `genarch`) | 1 (unused `<signal.h>` includes; candidate for an upstream pull request) |
| Exception handling | yes (setjmp/longjmp) | no |
| Module | 17.6 MB (about 11 MB gzip), WASI command | 324 KB, WASI reactor with shim (`ds_decode`, ABI 2) |
| Reproducible | yes, same SHA-256 locally, in CI and in the release | yes, same SHA-256 locally, in CI and in the release |
| Verified in wazero v1.12.0 | PDF → PDF/A-2b; veraPDF 1.28.2 PASS; second run in a fresh instance; cancel; refusal without exception handling; in DeskSafe's tests on Linux and Windows | 8- and 10-bit tiles bit-exact with FFmpeg; malformed input rejected; instantiated in DeskSafe's `wasmrt` test |
| Speed (GitHub runner, wazero) | 6-page sample PDF about 3.4–4.0 s (Node/V8: 0.5 s) | about 11 ms per 512×512 tile, so about 0.5 s per 12 MP photo; DeskSafe runs it uninterruptible (SPEC-images IPERF-3) |
| Release | `v0.1.0` (SHA-256 `f1d3affd…`) | `v0.1.0` (SHA-256 `1244a50f…`); `v0.2.0` with ABI 2 (SHA-256 `48198579…`) to be created |
| In DeskSafe | `third_party/ghostscript`, used by `internal/pdfa` | `third_party/libde265`, used by `internal/heif` |
