# Specification: DeskSafe Proton Pass viewer

| | |
|---|---|
| Status | Draft 3 (2026-12-24): the viewer is a page of the native window (SPEC-gui decision 14); before, it was a WebAssembly module in Chrome. Implemented behind `-experimental` (SPEC-gui decision 12). Tested with Philip's own export on 2026-12-26 (PS-1). Section 12 lists what changed. |
| Builds on | [SPEC-gui.md](SPEC-gui.md): shell, security, dialogs. |

## 0. How to use this document

Same rules as SPEC-gui section 0. Requirement IDs (`PW-1`, `PS-1`, `PIN-1`, `PC-1`, `PUI-1`, `PSEC-1`, …) are testable. Security (SPEC-gui section 4 and section 7 here) is not weakened by anything in this document.

## 1. Purpose and scope

**Goal:** read the passwords in an encrypted Proton Pass export offline, in an emergency: no internet, Proton not reachable, account locked. Read-only.

**Input:** Proton Pass exports either a ZIP with a PGP-encrypted JSON file, an unencrypted ZIP, or a CSV file. Only the first is supported: a ZIP containing `Proton Pass/data.pgp`, OpenPGP encrypted symmetrically with the passphrase chosen at export (not the Proton account password).

**In scope (v1):** a new tool **Proton Pass viewer** (category **Passwords**): open the encrypted ZIP or an extracted `data.pgp`, unlock with the passphrase, list the items with search, show details, reveal and copy single secrets, show TOTP codes, show the export's age, lock.

**Out of scope, permanently:** editing items; writing decrypted content anywhere (file, export, print view); network access.

**Not offered (yet):** unencrypted ZIP and CSV exports (refused with a note, PIN-3); other password managers; opening file attachments (only their names are shown); using passkeys (only marked, PC-3).

## 2. How it works

```
 the page in internal/app          internal/core            internal/protonpass
 list, search, reveal, copy  ───▶  ReadExport(path)  ───▶  Extract  data.pgp out of the ZIP
 lock                        ───▶  Unlock(passphrase) ──▶  Open     decrypt, parse
                             ◀───  items without secrets; one secret at a time by its id
```

- **PW-1** Everything happens in the process of DeskSafe.exe. The passphrase and the decrypted content are in its memory only, while the export is unlocked.
- **PW-2** Leaving the page (sidebar, breadcrumb, shortcut), **Lock** and closing the window discard everything decrypted. The page is the only place that holds a reference to it.
- **PW-3** The engine is the package `internal/protonpass` (pure Go: open ZIP or PGP, decrypt, parse, item model, TOTP). It is tested like every other package.
- **PW-4** The list and the details hold only values that aren't secret, and each secret field as id, name and kind. The value of a secret is asked for by its id, for one reveal or one copy. So controls, tooltips and what a screen reader sees never contain a secret that wasn't revealed.
- **PW-6** Dependencies: `github.com/ProtonMail/go-crypto` (its `openpgp` package) and, through it, `github.com/cloudflare/circl`, both BSD-3-Clause, compatible with GPL-3.0 and listed in `THIRD_PARTY_LICENSES`. gopenpgp, a wrapper around go-crypto from the same maintainer, isn't needed for one symmetric decryption. Security fixes follow the targets of SPEC-thirdparty TP-11 (14 days for high or critical) and TP-12 (tool disabled if a fix can't be taken over within 30 days). CI runs `govulncheck`.

## 3. Spike (gate before release)

- **PS-1** Format, from Proton's published source (ProtonMail/WebClients, 2026-12) and test exports made with the libraries Proton uses (OpenPGP.js 6.3.3, client-zip) *(done)*: the ZIP holds `Proton Pass/data.pgp`, and attachments in `Proton Pass/files/`; the message is armored, AES-256, passphrase hashed with iterated and salted SHA-256 (S2K 3, 65,011,712 bytes), integrity-protected. No Argon2 yet; a comment in Proton's source announces it, and the viewer reads it already. Section 5 is corrected from this. Philip's own export, on his PC: works *(2026-12-26)*.
- **PS-2**, **PS-3** Cost *(measured in WebAssembly, draft 2)*: iterated S2K and Argon2 (OpenPGP.js defaults, with AEAD) unlocked in under 1 s, 5,009 items (8.3 MB encrypted) in 2.9 s. Native code is faster. Limit: 1,000 items in under 5 s on the reference PC (Ryzen 5 PRO 3400GE).

## 4. Opening a file

- **PIN-1** **Open export…** (Ctrl+O) opens the native Open dialog with the filter "Proton Pass export (*.zip;*.pgp)" and "All files (*.*)". A file dropped on the page is opened the same way. While no file is open, an area with a dotted border shows it: "Drop a Proton Pass export here" (SF-96).
- **PIN-2** Only the encrypted message is read: `data.pgp` taken out of the ZIP, so attachments are never read, or the file itself when it is a `.pgp`. A message above 100 MB is refused, and so is anything that isn't an encrypted export, with the reason (PIN-3, PIN-5).
- **PIN-3** In a ZIP the viewer uses `Proton Pass/data.pgp` (or `data.pgp` at the top; never one in `files/`). A ZIP with an unencrypted `data.json`, or a CSV file, is refused: "This export isn't encrypted. DeskSafe opens only encrypted Proton Pass exports. Export again with a passphrase, then delete the unencrypted file."
- **PIN-4** Export age: the modified time of the ZIP entry, otherwise the file's modified time. The file line shows "Exported 12 Oct 2026 (70 days ago)". From 90 days on, there is a warning: "This export is old. Passwords changed since then are missing."
- **PIN-5** Errors: wrong passphrase → "Wrong passphrase.", and the empty field has the focus again; damaged file → "The file is damaged or isn't a Proton Pass export."; an export version other than 1.x is still read, with a warning line. A file that can't be used leaves the open one in place. Nothing is shown before the message's integrity has been checked to its end.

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

- **PC-1** Parsing never fails on unknown fields or types: unknown types show as "Other" (row above); unknown fields of known types are listed in the details as secret name/value pairs, and so is a list whose entries aren't all understood (SF-41).
- **PC-2** Every item's note is secret. Extra fields and sections, of every type: text and date → shown, hidden → secret, TOTP → as TOTP, unknown kinds → secret. A date is shown without the time only if that is midnight (SF-67).
- **PC-3** Items not in the active state (trash) are hidden; **Show trash** shows them, marked. A passkey shows as "Stored for <site> (<user>)" and can't be used.
- **PC-4** TOTP: `otpauth://totp/` URIs and bare Base32 secrets give RFC 6238 codes (SHA-1, SHA-256, SHA-512; 6–8 digits; any period up to an hour). Own implementation of a few dozen lines, tested with the RFC 6238 test vectors. A code is shown only while revealed, with the seconds remaining, and updates on its own.

## 6. Interface

```
 All tools › Passwords
 Proton Pass viewer
 Read an encrypted Proton Pass export offline. Nothing that is decrypted leaves this window.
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

- **PUI-1** A page like the others (SPEC-gui UI-1, UI-2): sidebar, breadcrumb. Unlike theirs, its decrypted state doesn't outlast leaving the page (PW-2); the chosen file does.
- **PUI-2** Search filters as you type, with DB-3's matching rules, over every value that isn't secret (title, email, username, URLs, vault, …). Secrets are never searched.
- **PUI-2a** The list is sorted by title. A click on a column header sorts by that column, another one reverses; items with the same value are by title, those without a value last. The vaults in **Vault** are sorted by name. Sorting ignores case and accents, and puts 2 before 10 (SF-97, SF-98).
- **PUI-3** Reveal: one secret at a time. It is masked again after 30 s, when another one is revealed, when another item is selected, and on Lock. Not on window blur, because the point is often to read it and type it elsewhere.
- **PUI-4** Copy puts the value on the clipboard. For a secret, the line below shows "Copied. The clipboard is cleared in 30 s."; it is cleared then, on Lock, when leaving the page and when DeskSafe ends, but only if it still holds what DeskSafe copied: `internal/clipboard` compares the clipboard's sequence number and never reads its content. A copied secret carries Windows' marks that keep it out of the clipboard history (Win+V), the cloud clipboard and clipboard monitors (`ExcludeClipboardContentFromMonitorProcessing`, `CanIncludeInClipboardHistory`, `CanUploadToCloudClipboard`).
- **PUI-5** URLs are plain text, never links.
- **PUI-6** **Lock** and auto-lock after 5 min without input in DeskSafe or after the window has been minimized for 1 min: everything decrypted is discarded and the passphrase is asked again; the selected file stays. The times are measured by the clock, so the page also locks when the PC wakes up from a longer sleep.
- **PUI-7** Warnings above the list: old export (PIN-4); unknown version (PIN-5).
- **PUI-8** Keyboard: Alt+9 opens the tool (SPEC-gui UI-3); Ctrl+O open; Enter in the passphrase field unlocks; `/` search. Access keys: **O**pen export, **P**assphrase, **U**nlock, **V**ault, **L**ock, show **t**rash.

## 7. Security

The threat, in addition to SPEC-gui section 4: secrets reaching the disk, the clipboard, other programs or the screen when they shouldn't.

- **PSEC-2** No persistence: the passphrase and decrypted content are never written to a file, `settings.json`, a log or an error message. DeskSafe opens no network connection (SPEC-gui SEC-1).
- **PSEC-4** The passphrase field is a password field of Windows: masked, Copy and Cut don't work in it, and other programs can't read its text by asking the control. DeskSafe reads it into bytes that are overwritten after use, and overwrites the control's text before emptying it, after every attempt.
- **PSEC-7** Accepted residual risks, documented in the README: malware running as the user or an admin (reads memory, screen, keystrokes); the memory of a Go program can't be wiped reliably, so data may reach the pagefile or a crash dump until overwritten; a revealed value is in a text control that other programs of the user can read, for at most 30 s; screenshots, screen sharing, people looking at the screen.
- **PSEC-8** Tests: `internal/protonpass` with three test exports made with the libraries Proton uses and invented content (`testdata`: Proton's settings, a passphrase beyond ASCII, Argon2 with AEAD): wrong passphrases, damaged and changed files, every type, unknown types and fields, trash, no secret in the list; fuzzing; TOTP with the RFC 6238 vectors. `internal/app`: unlock, wrong passphrase, no secret on the page or in the search before Reveal, reveal and mask again, copy as a secret, Lock, auto-lock by the clock and while minimized, everything gone after leaving the page. `internal/gui`: the masked field, reading and overwriting it, the marks on the clipboard.

## 8. Packages

| Package | Role |
|---|---|
| `internal/protonpass` | Open ZIP or PGP, decrypt, parse, item model, TOTP |
| `internal/app` (`passwords.go`) | The page: search, reveal, copy, lock |
| `internal/clipboard` | Clears the clipboard after a copy, unless it changed (PUI-4) |
| `internal/gui`, `win32` of safekit | The masked field, copying as a secret |

## 9. Performance

- **PPERF-2** Unlocking a 1,000-item export takes under 5 s on the reference PC, S2K included (PS-3). The page shows "Unlocking…" while it runs, and the window stays usable.

## 11. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | Decrypt in the page, not in the exe: the server never handles plaintext (PW-1). Engine go-crypto (draft 1: gopenpgp) compiled to WebAssembly, with OpenPGP.js as the fallback (section 3a). | 2026-12-21 |
| 2 | No TLS on `127.0.0.1`: loopback traffic doesn't leave the PC, and anyone who can read it can read the browser's memory too. A trusted certificate would need a local root CA in the Windows certificate store, which is a bigger risk than the one it removes. | 2026-12-21 |
| 3 | A separate document instead of a page of the single-page interface: own CSP, and leaving discards all data (PW-2). | 2026-12-21 |
| 4 | Encrypted exports only; unencrypted ones are refused with advice to replace them (PIN-3). | 2026-12-21 |
| 5 | Read-only, permanently: DeskSafe is an emergency viewer, not a password manager. | 2026-12-21 |
| 6 | Secrets stay in WebAssembly until revealed (PW-4), so JavaScript and the DOM hold at most one revealed value. | 2026-12-21 |
| 7 | Chrome only, started with `--disable-extensions` (SPEC-gui AR-2, decision 3). | 2026-12-21 |
| 8 | No own fork and no `wazero-` repository for go-crypto: it is pure Go and runs in Chrome, not in wazero. SPEC-thirdparty covers C libraries run inside the exe; go-crypto is used as the upstream Go module, like pdfcpu. | 2026-12-21 |
| 9 | The exe clears the clipboard, without ever getting the text (PUI-4): the page alone couldn't do it reliably. *(Proposed while building; Philip to confirm.)* | 2026-12-22 |
| 10 | A page of the native window instead of a document in Chrome (SPEC-gui decision 14). Decisions 1, 2, 3, 6, 7 and 8 no longer apply as far as they are about the browser: one process instead of three (exe, browser, page), no server, no extensions, no clipboard permission, no browser cache. go-crypto stays the engine; OpenPGP.js as the fallback is dropped. | 2026-12-24 |

## 12. Changes

**2026-12-26**, from the test with real files: the tool is called **Proton Pass viewer** instead of Proton Pass export (SF-95); the drop area (PIN-1, SF-96); vaults sorted by name, the list sortable by each column (PUI-2a, SF-97, SF-98).

**Draft 3 (2026-12-24)**, from the viewer in Chrome to a page of the window. Ended: PW-5 (build of the WebAssembly module), section 3a (engines compared), PS-4 (checks in Chrome), PSEC-1 (shape of the API), PSEC-3 (headers and Content-Security-Policy), PSEC-5 and PSEC-6 (browser extensions), section 10. New meaning: PW-1 to PW-4, PIN-2, PUI-1, PUI-4, PUI-6, PUI-7, PSEC-2, PSEC-4. The old text is in the Git history.

**Draft 2 (2026-12-22):** go-crypto directly instead of gopenpgp/v3; only `data.pgp` is taken out of the ZIP; Reveal and Copy in the details only, not in the list; test exports made with OpenPGP.js, which Proton uses.
