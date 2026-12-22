# Specification: DeskSafe Proton Pass export viewer

| | |
|---|---|
| Status | Draft 2 (2026-12-22). Implemented behind `-experimental` (SPEC-webui decision 12). Open: Philip's own export (PS-1) and Chrome on Windows (PS-4). Section 12 lists what differs from draft 1. |
| Builds on | [SPEC-webui.md](SPEC-webui.md): shell, security, dialogs, API. Section 10 lists what changes there. |

## 0. How to use this document

Same rules as SPEC-webui section 0. Requirement IDs (`PW-1`, `PS-1`, `PIN-1`, `PC-1`, `PUI-1`, `PSEC-1`, …) are testable. Security (SPEC-webui section 4 and section 7 here) is not weakened by anything in this document.

## 1. Purpose and scope

**Goal:** read the passwords in an encrypted Proton Pass export offline, in an emergency: no internet, Proton not reachable, account locked. Read-only.

**Input:** Proton Pass exports either a ZIP with a PGP-encrypted JSON file, an unencrypted ZIP, or a CSV file. Only the first is supported: a ZIP containing `Proton Pass/data.pgp`, OpenPGP encrypted symmetrically with the passphrase chosen at export (not the Proton account password).

**In scope (v1):** a new tool **Proton Pass export** (`/passwords.html`, category **Passwords**): open the encrypted ZIP or an extracted `data.pgp`, unlock with the passphrase, list the items with search, show details, reveal and copy single secrets, show TOTP codes, show the export's age, lock.

**Out of scope, permanently:** editing items; writing decrypted content anywhere (file, export, print view); network access.

**Not offered (yet):** unencrypted ZIP and CSV exports (refused with a note, PIN-3); other password managers; opening file attachments (only their names are shown); using passkeys (only marked, PC-3).

## 2. How it works

```
 DeskSafe.exe (Go)                          Chrome app window: /passwords.html
 ┌────────────────────────────────┐         ┌───────────────────────────────────────┐
 │ Open dialog → handle            │         │ passview.wasm (Go, GOOS=js)            │
 │ POST /api/passwords/read        │────────▶│  · dropped ZIP → data.pgp              │
 │  returns data.pgp, encrypted    │ bytes   │  · decrypt with passphrase (go-crypto) │
 │ never sees passphrase or data   │         │  · parse JSON, compute TOTP            │
 └────────────────────────────────┘         │ JS: table, search, reveal, copy, lock  │
                                             └───────────────────────────────────────┘
```

- **PW-1** The passphrase and the decrypted content exist only inside the passwords document (its JavaScript and WebAssembly memory). No API endpoint receives either; the server only ever handles the encrypted file.
- **PW-2** The viewer is a separate document (`/passwords.html`), not a page of the single-page interface: it gets its own CSP (PSEC-3), and leaving it (sidebar, breadcrumb, Lock, closing the window) discards everything it held. The session token stays in `sessionStorage` (AR-3), which survives same-origin navigation.
- **PW-3** The engine is the package `internal/protonpass` (pure Go: open ZIP or PGP, decrypt, parse, item model, TOTP). The exe uses only its `Extract`, which takes the encrypted message out of the ZIP. It is tested natively like every other package. `cmd/passview` is the thin `syscall/js` glue compiled to WebAssembly.
- **PW-4** Secrets stay in WebAssembly memory until revealed. `load(bytes)` takes the encrypted file, `unlock(passphrase)` returns the item list with non-secret values only, each secret field as `{id, name, kind}`. `secret(id)` returns one value, `totp(id)` returns `{code, remaining}`, `quit()` ends the instance. So JavaScript and the DOM only ever hold the value the user has revealed or copied.
- **PW-5** Build: `go run ./cmd/passview/build` compiles `cmd/passview` (`GOOS=js GOARCH=wasm`, `-trimpath -ldflags="-s -w"`), packs it as `web/passwords/passview.wasm.gz` and copies `wasm_exec.js` of the same Go version. `build.ps1` and CI run this before building the exe; neither file is committed. The server sends the module with `Content-Encoding: gzip`. Without the files the page says "This build doesn't include the password viewer." and the rest of DeskSafe works.
- **PW-6** Dependencies: `github.com/ProtonMail/go-crypto` (its `openpgp` package) and, through it, `github.com/cloudflare/circl`, both BSD-3-Clause, compatible with GPL-3.0 and listed in `THIRD_PARTY_LICENSES`. gopenpgp, a wrapper around go-crypto from the same maintainer, isn't needed for one symmetric decryption. Security fixes follow the targets of SPEC-thirdparty TP-11 (14 days for high or critical) and TP-12 (tool disabled if a fix can't be taken over within 30 days). `govulncheck` in CI is open.

## 3. Spike (gate before release)

- **PS-1** Format, from Proton's published source (ProtonMail/WebClients, 2026-12) and test exports made with the libraries Proton uses (OpenPGP.js 6.3.3, client-zip) *(done)*: the ZIP holds `Proton Pass/data.pgp`, and attachments in `Proton Pass/files/`; the message is armored, AES-256, passphrase hashed with iterated and salted SHA-256 (S2K 3, 65,011,712 bytes), integrity-protected. No Argon2 yet; a comment in Proton's source announces it, and the viewer reads it already. Section 5 is corrected from this. **Open:** Philip's own export, with his passphrase, once on his PC.
- **PS-2** S2K cost *(done)*: iterated S2K and Argon2 (OpenPGP.js defaults, with AEAD) both unlock in under 1 s in Chrome on Linux.
- **PS-3** Size and speed *(done on Linux)*: the module is 8.9 MB, 2.5 MB packed; the exe grows by the packed size. Unlocking takes 0.5–0.8 s for a small export and 2.9 s for 5,009 items (8.3 MB encrypted). Limits: packed module at most 4 MB (tested), 1,000 items in under 5 s on the reference PC (Ryzen 5 PRO 3400GE, *open*).
- **PS-4** Chrome on Windows 11, in DeskSafe's app window *(open)*:
  - a) Chrome doesn't offer to save the passphrase (PSEC-4);
  - b) the clipboard is cleared after 30 s while another program has the focus, and on Lock; something copied meanwhile stays (PUI-4);
  - c) whether extensions forced by policy load despite `--disable-extensions` (PSEC-6), tested with an `ExtensionInstallForcelist` entry under HKCU.

## 3a. Engine: go-crypto as WebAssembly, OpenPGP.js as fallback

| | go-crypto in Go WebAssembly (chosen) | OpenPGP.js embedded with `go:embed` (fallback) |
|---|---|---|
| Maintainer | Proton | Proton; Proton Pass creates the export with it |
| Reads Proton's export | yes, as far as PS-1 is done | certain |
| Language and tests | Go: ZIP, decryption, JSON and TOTP in `internal/protonpass`, tested with `go test` like the rest of DeskSafe | JavaScript: decryption and parsing tested with the JS unit tests |
| ZIP | `archive/zip` | not built into browsers: own ZIP parsing on `DecompressionStream('deflate-raw')`, or a second library (e.g. fflate) |
| Updates | Go module: Dependabot, `govulncheck`, TP-11/TP-12 targets | copied minified file: releases followed by hand (no npm, no build step) |
| Plaintext in JavaScript | only the list and revealed values (PW-4) | the whole decrypted JSON as a string, then as objects |
| CSP of `passwords.html` | needs `'wasm-unsafe-eval'` | SEC-5 unchanged |
| Size | 2.5 MB packed | smaller |
| Build | WebAssembly build plus `wasm_exec.js` of the same Go version (PW-5) | none |
| Licence | BSD-3-Clause | LGPL-3.0-or-later |

- **ENG-1** go-crypto is chosen for one language, the existing update process and PW-4. The security difference is small: neither JavaScript nor Go memory can be wiped (PSEC-7).
- **ENG-2** Fallback, should an export turn up that go-crypto can't read: the page bundles OpenPGP.js's browser build in `web/passwords/vendor/`, with its version, checksum and licence in `THIRD_PARTY_LICENSES`. A scheduled CI job (weekly, as TP-10) compares the version with the newest release and queries OSV.dev; anything new opens an issue. PW-4 then no longer applies; PSEC-3 drops `'wasm-unsafe-eval'`; `internal/protonpass` and `cmd/passview` are replaced by `web/passwords/` modules for ZIP, parsing and TOTP, with the same tests (PSEC-8) as JS unit tests.

## 4. Opening a file

- **PIN-1** **Open export…** (Ctrl+O) opens the native Open dialog with the filter "Proton Pass export (*.zip;*.pgp)" and "All files (*.*)". A dropped file is read in the page (`File.arrayBuffer()`) and not uploaded: an exception to SPEC-webui DND-1. At most 100 MB can be dropped, because the page holds the ZIP in memory; larger ones (attachments) go through Open export….
- **PIN-2** `POST /api/dialog/open` with `kind: "export"` shows the dialog; only its handles are accepted by `POST /api/passwords/read` with `{handle}`. That returns the encrypted message (`application/octet-stream`, `Cache-Control: no-store`): `data.pgp` taken out of the ZIP, so attachments are never read or sent, or the file itself when it is a `.pgp`. `X-File-Modified` is the time of the export (ms since 1970, PIN-4). A message above 100 MB → `413`; anything that isn't an encrypted export → `422` with the reason (PIN-3, PIN-5).
- **PIN-3** In a ZIP the viewer uses `Proton Pass/data.pgp` (or `data.pgp` at the top; never one in `files/`). A ZIP with an unencrypted `data.json`, or a CSV file, is refused: "This export isn't encrypted. DeskSafe opens only encrypted Proton Pass exports. Export again with a passphrase, then delete the unencrypted file."
- **PIN-4** Export age: the modified time of the ZIP entry, otherwise the file's modified time (PIN-2, or `File.lastModified` for a drop). The file line shows "Exported 12 Oct 2026 (70 days ago)". From 90 days on, there is a warning: "This export is old. Passwords changed since then are missing."
- **PIN-5** Errors: wrong passphrase → "Wrong passphrase.", the field keeps its content selected; damaged file → "The file is damaged or isn't a Proton Pass export."; an export version other than 1.x is still read, with a warning line. A file that can't be used leaves the open one in place. Nothing is shown before the message's integrity has been checked to its end.

## 5. Content

The JSON is Proton's internal format and undocumented; the mapping follows Proton's source (PS-1): `vaults` by share id, each with `name`, `folders` and `items`; each item with `state` (1 active, 2 trash), `aliasEmail`, `modifyTime`, `files` and `data` (`type`, `metadata` with `name` and `note`, `content`, `extraFields`).

| Type (`data.type`) | Shown | Secret (masked until revealed) |
|---|---|---|
| Login (`login`) | username, email, websites, passkeys (PC-3) | password, 2FA |
| Note (`note`) | — | note |
| Credit card (`creditCard`) | cardholder, card type, expiry | number, security code, PIN |
| Identity (`identity`) | full name | every other built-in field |
| Alias (`alias`) | alias address | — |
| Wi-Fi (`wifi`) | network, security | password |
| SSH key (`sshKey`) | public key | private key |
| Custom (`custom`) | — | see PC-2 |
| Other or unknown | — | every field, with its name |

Every item shows its title, type, vault, folder, date of the last change and the names of attached files.

- **PC-1** Parsing never fails on unknown fields or types: unknown types show as "Other" (row above); unknown fields of known types are listed in the details as secret name/value pairs.
- **PC-2** Every item's note is secret. Extra fields and sections, of every type: text and date → shown, hidden → secret, TOTP → as TOTP, unknown kinds → secret.
- **PC-3** Items not in the active state (trash) are hidden; **Show trash** shows them, marked. A passkey shows as "Stored for <site> (<user>)" and can't be used.
- **PC-4** TOTP: `otpauth://totp/` URIs and bare Base32 secrets give RFC 6238 codes, computed in WebAssembly (SHA-1, SHA-256, SHA-512; 6–8 digits; any period up to an hour). Own implementation of a few dozen lines, tested with the RFC 6238 test vectors. A code is shown only while revealed, with the seconds remaining, and updates on its own.

## 6. Interface

```
 All tools › Passwords
 Proton Pass export
 Read an encrypted Proton Pass export offline. Nothing is decrypted outside this window.
 Proton Pass_export_2026-10-12.zip                                             [ Open export… ]
 Exported 12 Oct 2026 (70 days ago)
 Passphrase [••••••••••••••••••••••••••••••••••••••••]                         [[   Unlock    ]]

 ── after unlocking, instead of the passphrase ──
 ┌ Search ──────────────────────────┐  Vault [All ▾]  ☐ Show trash                    [ Lock ]
 ┌ Title ───────┬ Username / email ─┬ Type ──┬ Vault ───┐  Galaxus
 │ Galaxus      │ philip            │ Login  │ Personal │  Login · Personal · Shopping
 │ Home Wi-Fi   │ home              │ Wi-Fi  │ Personal │  Username   philip            [Copy]
 │ Visa         │ Philip Test       │ Credit │ Work     │  Password   ••••••••  [Reveal][Copy]
 └──────────────┴───────────────────┴────────┴──────────┘  2FA code   123 456 (17 s) [Hide][Copy]
 412 items · 3 vaults
```

- **PUI-1** Same shell as the other tools (UI-1): sidebar, breadcrumb, palette. Their links lead back into the main interface (`/#home`, `/#merge`, …). Opening the viewer from there asks first when other tools have files in their lists, because leaving the main interface clears them.
- **PUI-2** Search filters as you type, with DB-3's matching rules, over every value that isn't secret (title, email, username, URLs, vault, …). Secrets are never searched.
- **PUI-3** Reveal: one secret at a time. It is masked again after 30 s, when another one is revealed, when another item is selected, and on Lock. Not on window blur, because the point is often to read it and type it elsewhere.
- **PUI-4** Copy writes the value with `navigator.clipboard.writeText` and, for a secret, shows "Copied. The clipboard is cleared in 30 s.". A page may change the clipboard only while its window has the focus, and after 30 s the user is usually elsewhere; so the exe clears it. `POST /api/clipboard` with `{step}`: `expect` before the copy, `copied` after it, `clear` on Lock and when leaving the page; DeskSafe also clears when it ends. The exe uses the clipboard's sequence number, never its content, and clears only what the page copied: something copied meanwhile stays. Where the exe can't do it (not Windows, or the copy wasn't noticed), the page writes empty text as soon as it has the focus. If Windows clipboard history is on (`HKCU\Software\Microsoft\Clipboard`, `EnableClipboardHistory`), the message adds "Windows clipboard history may keep a copy."
- **PUI-5** URLs are plain text, never links.
- **PUI-6** **Lock** (Alt+L) and auto-lock after 5 min without input or after the window has been minimized or hidden for 1 min (Chrome counts a window as hidden, too, when others cover it completely): the WebAssembly instance and all item data are discarded and the passphrase is asked again; the selected file stays. The times are measured by the clock, so the page also locks when the PC wakes up from a longer sleep.
- **PUI-7** Banners above the page: extensions forced by policy (PSEC-6); not running in DeskSafe's app window (PSEC-5); old export (PIN-4); unknown version (PIN-5).
- **PUI-8** Keyboard: Alt+9 opens the tool (with `-experimental`, after Rename at Alt+8, UI-3; the audio tools have no digit then); Ctrl+O open; Enter in the passphrase field unlocks; `/` search; Enter in the list goes to the details; on a field's buttons Space presses and Ctrl+C copies the value. Ctrl+P and Ctrl+S do nothing. Access keys: **O**pen export, **P**assphrase, **U**nlock, **L**ock, show **t**rash.

## 7. Security

The threat, in addition to SPEC-webui section 4: secrets reaching the server, the disk, browser features (cache, password saving, extensions), the clipboard or other processes.

- **PSEC-1** PW-1 is enforced by the API's shape: under `/api/passwords/` only `read` exists, and it accepts only `{handle}`; `/api/clipboard` accepts only `{step}`. Unknown fields are refused. Tests check the endpoint.
- **PSEC-2** No persistence: the passphrase and decrypted content never go to `localStorage`, `sessionStorage`, IndexedDB, the Cache API, the URL, the console or error messages sent anywhere; no service worker. A JS test fails if `web/passwords/` uses any of these APIs or `console.*`. `quiet.js` drops what the Go program would print to the console, crash reports included.
- **PSEC-3** `passwords.html`, its scripts, `passview.wasm` and `/api/passwords/read` are sent with `Cache-Control: no-store`. `passwords.html` has its own policy: `Content-Security-Policy: default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'`, plus SEC-5's other headers. `'wasm-unsafe-eval'` allows compiling WebAssembly, not evaluating JavaScript; all other documents keep SEC-5 unchanged.
- **PSEC-4** Passphrase field: `type="password"`, `autocomplete="off"`, `spellcheck="false"`, no `<form>` element. It is emptied after a successful unlock. Chrome must not offer to save it (PS-4a).
- **PSEC-5** Extensions: Chrome is started with `--disable-extensions` in DeskSafe's own profile (SPEC-webui AR-2), so neither the user's extensions nor ones installed later into that profile can read the page. The server tells the page (`/passwords/env.js`) whether it launched the app window; with `-no-browser` (development) the viewer shows a banner: "Not opened in DeskSafe's window. Browser extensions may be able to read this page."
- **PSEC-6** Policy-forced extensions: the exe reads `ExtensionInstallForcelist` and `ExtensionSettings` (entries with `installation_mode` `force_installed` or `normal_installed`) under `SOFTWARE\Policies\Google\Chrome` in HKLM and HKCU. If any exist, the page shows a banner: "This PC installs browser extensions by policy. They may be able to read this page." The viewer still works.
- **PSEC-7** Accepted residual risks, documented in the README: malware running as the user or an admin (reads memory, screen, keystrokes); JavaScript strings and the Go heap can't be wiped, so data may reach the pagefile or a crash dump until overwritten; screenshots, screen sharing, people looking at the screen; Windows clipboard history.
- **PSEC-8** Tests: `internal/protonpass` with three test exports made with the libraries Proton uses and invented content (`testdata`: Proton's settings, a passphrase beyond ASCII, Argon2 with AEAD): wrong passphrases, damaged and changed files, every type, unknown types and fields, trash, no secret in the list; fuzzing; TOTP with the RFC 6238 vectors. JS: the engine in Node, search, locking, the source scan of PSEC-2. Server: `read` with token, foreign handle, file check, `no-store`, the CSP of `passwords.html`, everything `404` without `-experimental`. Playwright during development (SPEC-webui section 9): unlock, wrong passphrase, reveal and re-mask, copy, lock and auto-lock, storage APIs empty afterwards, data gone after leaving the page.

## 8. Packages

| Package | Role |
|---|---|
| `internal/protonpass` | Open ZIP or PGP, decrypt, parse, item model, TOTP |
| `cmd/passview`, `cmd/passview/build` | WebAssembly entry (`GOOS=js`) for the page (PW-4); the build step (PW-5) |
| `internal/clipboard` | Clears the clipboard after a copy, unless it changed (PUI-4) |
| `internal/launch` | Also: extensions forced by policy (PSEC-6) |
| `internal/server` | `/api/passwords/read`, `/api/clipboard`, headers and CSP of `passwords.html`, launch and policy flags for the page |
| `web/passwords.html`, `web/passwords/` | The page, its JS and CSS; `passview.wasm.gz` and `wasm_exec.js` produced by the build (PW-5) |

## 9. Size and performance

- **PPERF-1** Exe growth: the packed module (2.5 MB, at most 4 MB, PS-3) plus a few KB.
- **PPERF-2** Unlocking a 1,000-item export takes under 5 s on the reference PC, S2K included (PS-3). The page shows "Unlocking…" while it runs.

## 10. Changes in SPEC-webui

AR-2 (Chrome only, `--disable-extensions`), SEC-5 (separate documents may have their own policy), the API table (`/api/passwords/read`, `/api/clipboard`, `kind: "export"`), DND-1 (exception), UI-2a (tools with a document of their own), UI-3 (Alt+9), section 7 (packages).

## 11. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | Decrypt in the page, not in the exe: the server never handles plaintext (PW-1). Engine go-crypto (draft 1: gopenpgp) compiled to WebAssembly, with OpenPGP.js as the fallback (section 3a). | 2026-12-21 |
| 2 | No TLS on `127.0.0.1`: loopback traffic doesn't leave the PC, and anyone who can read it can read the browser's memory too. A trusted certificate would need a local root CA in the Windows certificate store, which is a bigger risk than the one it removes. | 2026-12-21 |
| 3 | A separate document instead of a page of the single-page interface: own CSP, and leaving discards all data (PW-2). | 2026-12-21 |
| 4 | Encrypted exports only; unencrypted ones are refused with advice to replace them (PIN-3). | 2026-12-21 |
| 5 | Read-only, permanently: DeskSafe is an emergency viewer, not a password manager. | 2026-12-21 |
| 6 | Secrets stay in WebAssembly until revealed (PW-4), so JavaScript and the DOM hold at most one revealed value. | 2026-12-21 |
| 7 | Chrome only, started with `--disable-extensions` (SPEC-webui AR-2, decision 3). | 2026-12-21 |
| 8 | No own fork and no `wazero-` repository for go-crypto: it is pure Go and runs in Chrome, not in wazero. SPEC-thirdparty covers C libraries run inside the exe; go-crypto is used as the upstream Go module, like pdfcpu. | 2026-12-21 |
| 9 | The exe clears the clipboard, without ever getting the text (PUI-4): the page alone couldn't do it reliably. *(Proposed while building; Philip to confirm.)* | 2026-12-22 |

## 12. Changes from draft 1

| Draft 1 | Now | Why |
|---|---|---|
| gopenpgp/v3 (PW-6) | go-crypto directly | One call is needed; fewer dependencies, same maintainer |
| `read` returns the whole file (PIN-2) | only `data.pgp` out of the ZIP | Attachments make the ZIP large and aren't used |
| The page clears the clipboard, even if something else was copied (PUI-4) | the exe does, and only the page's own copy | Chrome refuses it without focus |
| Module at most 8 MB, `passview.wasm` (PS-3, PW-5) | 8.9 MB, embedded packed with 2.5 MB | The size of the exe is what counts |
| Reveal and copy icons in the list | in the details only; the list shows the type | An item can have several secrets; no slip in the list reveals one |
| Test exports made in the test with gopenpgp (PSEC-8) | files made with OpenPGP.js, which Proton uses | Otherwise the library would only be tested against itself |
| Policy banner only if PS-4c shows that such extensions load (PSEC-6) | always when there is such a policy | Safe side until PS-4c is done |
| `govulncheck` in CI (PW-6) | open | Concerns all dependencies, so a change of its own |
