# Specification: DeskSafe PDF/A conversion

| | |
|---|---|
| Status | Draft 4 (2026-12-10): no longer waits for a wazero fix of #2522; SP-7 is now an own check (SPEC-thirdparty TP-8a, TP-8b). Draft 3 (2026-12-09): implemented; spike tests with real files (SP-1 to SP-3) and SP-7 still open. Draft 2: engine part of the spike done (SP-4, SP-6). Draft 1 (2026-12-08). |
| Builds on | [SPEC-gui.md](SPEC-gui.md): shell, security, dialogs. [SPEC-thirdparty.md](SPEC-thirdparty.md): fork, toolchain, runtime and update rules for Ghostscript. |

## 0. How to use this document

Same rules as SPEC-gui section 0: requirement IDs (`PA-1`, `AN-1`, `CK-1`, …) are testable, text wins over wireframes, security (SPEC-gui section 4) is not weakened by anything here. Numbers marked *(spike)* are proposals that the spike confirms or replaces.

## 1. Purpose and scope

**Goal:** make PDFs fit for long-term storage, so they still open and look the same in decades.

**Why PDF/A instead of a newer PDF version:** readers stay backward compatible, so an old version number is not a risk in itself, and raising it alone changes nothing about durability. Files become hard to use later through what they depend on: fonts that aren't embedded, device-dependent colours, encryption, JavaScript, external content. PDF/A (ISO 19005) removes these dependencies. The tool converts to **PDF/A-2b** (based on PDF 1.7): it guarantees that the pages look the same later and is widely supported.

**In scope (v1):** a new tool **Archive (PDF/A)** (`#pdfa`) in the category PDF, for one file at a time: analysis, conversion, basic checks of the result.

Whole folders are converted in folder mode ([SPEC-folders.md](SPEC-folders.md)); the Files mode stays one file at a time.

**Not offered (yet):** PDF/A-1b, -2u, -2a, -3b or -4; OCR of scans (a scanned PDF becomes a valid PDF/A, but its text is not searchable); full validation as veraPDF does it; removing a user password.

## 2. Spike (gate before release)

- **SP-1** Test set of at least 20 real PDFs: scans, Word/Excel exports, a LaTeX file, an Office file with transparency, CMYK print data, a form with fields, a file with JavaScript, one with attachments, one with permissions-only encryption, one with a user password, one with unembedded fonts, a large file (> 50 MB), a PDF 2.0 file, a broken file. *(open)*
- **SP-2** Measured per file: passes veraPDF (PDF/A-2b profile) yes/no, visual difference (pages rendered before and after, compared), duration, peak memory, output size. Also measured once: exe size growth. *(open; veraPDF runs in the fork's CI already, see SP-6)*
- **SP-3** Go if *(spike)*: at least 90 % of the files pass veraPDF, and each failure is explained; no visible change except the expected ones (PA-6, AN-3); a typical 10-page Office PDF takes under 10 s on the reference PC (Ryzen 5 PRO 3400GE); exe growth at most +30 MB (measured: 17.6 MB module, PPERF-1). The time limit is the main risk: wazero runs the module about 7× slower than V8 (PPERF-3).
- **SP-4** Stripped build. **Done:** the fork is configured with `--with-drivers=pdfwrite` and without PCL, XPS, GhostPDL, CUPS, X11, fontconfig, threads, Tesseract and contributed drivers; the module contains only the devices `pdfwrite`, `ppmraw` (since v0.2.0, for SPEC-preview), `bbox` and `nullpage`, with init files, fonts and ICC profiles compiled in (`%rom%`).
- **SP-5** The results are written into this document and the status changes. *(engine results done in Draft 2; SP-1 to SP-3 results to follow)*
- **SP-6** Own build in the fork `phsc84/wazero-ghostscript`. **Done (2026-12-09):** Ghostscript 10.08.0 builds with wasi-sdk 34 (setjmp/longjmp via exception handling) without any Ghostscript patch; WASI gaps are filled by the fork's `build/wasi-stubs.c` (`popen`, `pclose`, `mktemp`), and `build/arch-wasm32.h` replaces `genarch`. In wazero v1.12.0 with exception handling, `examples/annots.pdf` (6 pages) converts to PDF/A-2b, and veraPDF 1.28.2 reports PASS (with the PA-3 arguments). The fork's CI builds twice (reproducible SHA-256), tests in Node and wazero, runs veraPDF, and publishes releases.
- **SP-7** Protection against the wazero exception-handling bug [wazero/wazero#2522](https://github.com/wazero/wazero/issues/2522) (proposed fix [#2523](https://github.com/wazero/wazero/pull/2523)). The release **doesn't wait for a wazero fix**: the analysis of 2026-12-10 showed that the Ghostscript module can't trigger the bug (SPEC-thirdparty TP-8a). Required instead, all implemented and passing:
  - the `exnref` pattern check in the fork's CI (TP-8b) **(done 2026-12-10: wazero-ghostscript#6, 8 sites safe)**;
  - Ghostscript runs on wazero's compiler engine only, with no fallback to the interpreter, plus the Go test for it (TP-8a) **(done 2026-12-10)**;
  - the check of the exception rooting on every wazero update, as long as #2522 isn't fixed in a release (TP-8a), noted in the update's pull request.

## 2a. Start

- **PX-3** Ghostscript is compiled in the background right after start, so the first preview or conversion doesn't wait for it.

## 3. Engine

- **PA-1** Ghostscript runs as WASM built with wasi-sdk from DeskSafe's own fork `phsc84/wazero-ghostscript` (SPEC-thirdparty), embedded from `third_party/ghostscript/` and run through `internal/wasmrt`: no CGo, no DLLs, no executable unpacked to disk. The Go code that calls Ghostscript is DeskSafe's own (`internal/pdfa`).
- **PA-1a** File system: for each conversion a private work folder is created in the instance's temp folder (`%TEMP%\desksafe-<random>`, AR-6a) and mounted as `/work`; it holds the definition file, the input (read in place and read-only, not copied since 2026-12-14), Ghostscript's temporary files and the output, and is removed when the conversion ends, also on error or cancel. Ghostscript can't reach anything else on the host (TP-9). This replaces the in-memory file system of Draft 2: wazero offers writable file systems only as host directories, and an own in-memory implementation isn't worth it here.
- **PA-2** Updates follow SPEC-thirdparty section 5 (TP-10 to TP-13). The WASM sandbox keeps memory errors inside its own memory, which reduces the risk of crafted files but doesn't replace updating.
- **PA-3** Arguments: `-dSAFER -dBATCH -dNOPAUSE -sDEVICE=pdfwrite -dPDFA=2 -dPDFACompatibilityPolicy=1 -sColorConversionStrategy=RGB -dWriteObjStms=false -dWriteXRefStm=false`, plus the PDF/A definition file (PA-4), with `--permit-file-read=/work/` and `TMPDIR=/work`. No `-dQUIET`, which would also silence what Ghostscript says about errors in the file (CK-1). Policy 1 means: what PDF/A forbids is dropped from the output and the conversion goes on, instead of failing. `-dWriteObjStms=false -dWriteXRefStm=false` are required: with pdfwrite's default object and xref streams, veraPDF rejects the output under PDF/A-2 rule 6.1.7.1-1 (stream `Length`); without them it passes. The fork's CI keeps checking the default variant, so a change upstream or in veraPDF shows up.
- **PA-4** The PDF/A definition file is upstream's `lib/PDFA_def.ps` with the ICC profile taken from the module itself: `/ICCProfile (%rom%iccprofiles/srgb.icc)` (`internal/pdfa/PDFA_def.ps`, embedded), and with an empty title instead of the sample one: the document has its own, or none (SF-62). The date of creation of the document is put in front of it, if it has a valid one; Ghostscript would write today's (SF-60). No separate ICC file is needed.
- **PA-5** Runtime as SPEC-thirdparty TP-8, TP-8a and TP-9: compiled once per process, a fresh instance per conversion, exception handling enabled, compiler engine only (TP-8a), memory limit 1 GB *(spike)*, real wall clock and random source (Ghostscript writes dates and document IDs).
- **PA-6** Expected changes from conversion: colours are converted to RGB (CMYK print data may shift slightly); JavaScript, attachments and transparency groups that PDF/A-2 doesn't allow are removed; annotations that PDF/A doesn't allow (e.g. non-printing ones) are dropped; form fields may lose their interactivity and keep only their current appearance. The analysis warns about these before converting (AN-3).

## 4. Analysis

Runs with pdfcpu when a file is opened, before anything is converted.

- **AN-1** Shown: PDF version, page count, size, and whether the file already claims PDF/A (`pdfaid` in the XMP metadata, with part and level). Only the metadata of the document itself counts, not that of a picture or a page that was taken from another file (SF-54).
- **AN-2** Blocking: a user password (the file can't be opened without it) → "This PDF needs a password to open. Remove the password first."; a file over the size limit (PA-7). A file pdfcpu can't read gets the warning "The file structure couldn't be read completely; Ghostscript will try to repair it." and conversion stays possible; if Ghostscript fails too, the result line shows the error.
- **AN-3** Warnings, shown as a list above the button; conversion stays possible:

  | Found | Warning |
  |---|---|
  | A part of the file that can't be read (SPEC-pdf PE-7, SF-69) | "The file is damaged: a part can't be read and may be missing." |
  | Encryption (owner password only) | "Encryption is removed (PDF/A doesn't allow it)." |
  | JavaScript (`JS` entries, `JavaScript` actions or name tree) | "Scripts are removed." |
  | Attachments (`EmbeddedFiles`, `EF`) | "Attachments are removed." |
  | Form fields | "Form fields keep their current content but may no longer be editable." |
  | Form fields with text but without an appearance (PA-12) | "Some form fields don't say how their text looks; it is drawn anew and may look different.", or, for letters that WinAnsi doesn't have, "The text of some form fields can't be drawn: it will be wrong in the new file." |
  | Fields and notes marked for printing but not for the screen | "Fields and notes that are only seen when printed will also be seen on the screen." |
  | Layers only for the screen or only for printing | "Layers that are only shown on the screen, or only printed, stay as they are on the screen." |
  | Digital signatures | "Digital signatures are lost: the converted file is a new, unsigned document." |
  | Fonts not embedded | "k fonts are not embedded; similar fonts are substituted, so text may look different." |
  | Annotations without the mark for printing (also links) or hidden ones (SF-146), sounds, films and other media; links and bookmarks that start programs or the like (SF-47) | "Notes, links and media that aren't printed, and links that start programs, are removed (PDF/A doesn't allow them)." |
  | Marks of a kind that Ghostscript doesn't know, such as the one for an insertion (`Caret`), a polygon or a redaction, with a comment: it draws the mark onto the page and forgets the comment (SF-148) | "The comments on some marks are removed; the marks themselves stay." |
  | More in the document's properties (Info dictionary, XMP) than title, author, subject, keywords and dates, such as a copyright, a company or a title that only XMP has. What only says how the file was made doesn't count: programs, IDs, history (`internal/pdf/xmp.go`, SF-60) | "Only the title, author, subject, keywords and date in the document's properties are kept." |
  | Structure tree | "The structure for screen readers is removed." |
  | CMYK or spot colours (`DeviceCMYK`, `Separation`, `DeviceN` in any object) | "Print colours are converted to RGB." |
  | Already PDF/A | "Already marked as PDF/A-xx. Converting again is possible but usually not needed." |

- **AN-4** No pages are rendered for the analysis; it reads only the file structure.

## 5. Checks after conversion

- **CK-1** After each conversion, pdfcpu checks the output: `pdfaid` part 2 conformance B in the XMP metadata; an output intent; every font embedded (Type 3 fonts have no font file and don't count, here and in AN-3); no encryption; no JavaScript; no attachments; no object streams (PA-3); page count equal to the input (when the input could be read); that the text can be searched, unless that of the input couldn't (each composite font has a table of its letters, PA-14); that every note and link is as PDF/A asks: printed, not hidden, and with a picture of its own (SF-146); that no text shows a letter which its composite font doesn't have, number 0 (SF-147); and that Ghostscript read everything. It leaves out what it can't read, such as a damaged picture or the content of a page, goes on and ends without an error; only what it says tells. Any error it names fails the check ("the PDF has errors, so something may be missing"), except those of a list in `internal/pdfa/said.go` that are known to lose nothing, such as a wrong entry in the table of objects (SF-55). After an update of Ghostscript, the list is compared with `pdf_errors.h` and `pdf_warnings.h`.
- **CK-2** All checks passed → result line ends with "PDF/A-2b · basic checks passed". A failed check → the file is still written, and the line says which check failed. The wording never says "validated" or "certified", because these checks are a subset of what veraPDF tests.
- **CK-3** veraPDF is used only during development, in the CI of DeskSafe (job `gui`, made-up files of every kind) and of the fork, not shipped. `scripts/check-files.ps1` runs it for a folder of real files (GUIDE-test section 1).

## 6. Limits and robustness

- **PA-7** Input limit 200 MB *(spike)*: Ghostscript's working memory and the copies in the work folder grow with the input. Larger files are refused before conversion: "Too large: N MB, limit 200 MB."
- **PA-8** Cancel: the job runs with a context; **Cancel** ends it, and Ghostscript stops at its next file access, within about 40 ms (TP-8). The job ends as failed with "Cancelled."; nothing is written.
- **PA-9** Timeout: a conversion that runs longer than 10 minutes is stopped as in PA-8, and the error says "stopped after 10 minutes". *(spike)*
- **PA-10** A non-zero exit code or a trap inside the WASM module ends as a failed job with "conversion failed (Ghostscript error)" plus Ghostscript's last error line, never as a crash of the exe. A result that can't be stored (disk full) isn't blamed on Ghostscript.
- **PA-11** Originals are never modified (as in SPEC-pdf); only folder mode may move or delete them (SPEC-folders section 4), and the output then takes their name (FP-3). Output through `fsutil.WriteAtomic`; overwriting only after confirmation in the Save dialog.
- **PA-12** Ghostscript gets a prepared copy (`pdf.Plain`) in the work folder when the PDF has layers, form fields, masks, attachments, fonts (PA-14) or something over the edge of a page that need it, so that it shows what other programs show. (a) Layers (SF-73): Ghostscript keeps, hidden or not, only a part of the content that names a layer directly. A drawing (form XObject) or picture on a layer is put into a drawing that has it as such a part (pictures: SF-83; without a list of layers they only lose the name of the layer, as everything is shown then); a condition (`OCMD`) is replaced by the layer it names, or by one of our own with the state it has when the document is opened; the state for the screen (`AS`, event `View`) is used; a condition with an empty list hides nothing (SF-89); each setting of the layers gets a name of its own, and its order lists every layer, as PDF/A asks (SF-141). If that fails, there is no conversion. (b) Form fields (SF-74): the text of a field without an appearance is written in WinAnsi, which is how Ghostscript reads it. (c) Fields and stamps (SF-78): a form field that is on the screen but not marked for printing gets the mark, as Ghostscript leaves out all others; an annotation with a picture for each state that doesn't say which one it shows (`AS`) gets the state that is its value, or `Off`. (d) Masks (SF-85): the colour around a mask of brightness (`BC`) that is in grey or in print colours is written in RGB, and its picture blended in RGB; Ghostscript converts only the picture. (e) The edge (SF-144): Ghostscript leaves out the whole picture of a field, stamp or note that reaches over the edge of its page (`MediaBox`), so it is cut there. (f) Attachments (SF-142), which Ghostscript would keep, are removed, and so are the notes that hold a file. (g) Notes (SF-146): Ghostscript keeps hidden ones, and those without a picture, as they are, which PDF/A doesn't allow. Hidden ones lose the mark for printing, so that it leaves them out (AN-3 says so); one that is only printed is put on the screen, as a form field is; a small note (`Text`) without a picture gets a symbol, a sheet in its colour, at its upper left corner. Other kinds without a picture fail the check (CK-1). Pages keep their direction (`AutoRotatePages` is off, SF-77).
- **PA-13** Pictures (SF-88): a JPEG whose colours need no conversion stays as it is. Ghostscript stores every other picture anew, and by itself as a JPEG of modest quality. A document with at least one picture that isn't a JPEG and has more than one bit per pixel therefore gets all of them without loss (`FlateEncode`); JPEG 2000 counts as such a picture, as it can be without loss. A document that only has JPEGs would become many times as large that way: those that are converted become JPEGs of the quality for printing houses (`QFactor` 0.15, full colour resolution). A document that can't be analysed gets its pictures without loss. Price: 135 sample files take 49 MB instead of 25 MB (originals 41 MB). *Limit:* pictures within the content of a page (inline) don't count, as they are small.
- **PA-14** Letters (SF-90): Ghostscript makes a composite font of each embedded TrueType font and writes a table of its letters (`ToUnicode`) only if the font had one. Word and macOS often write only the encoding, which says the same; without a table, nobody could search or copy the text any more. The prepared copy (PA-12) therefore gives each TrueType font a table for all codes: what its own table says, else what its encoding says, by the names of the glyphs (Adobe Glyph List, SPEC-thirdparty TP-15). Ghostscript also drops or cuts the text of a glyph that stands for several letters (more than one for simple fonts, more than two for others). Such text is replaced by a letter for private use that the document doesn't have, and put back into the result (`pdf.Restore`), which adds the changed tables at the end of the file as an update (ISO 32000-1, 7.5.6) and leaves the rest as Ghostscript wrote it. *Limits:* a font without a table and an encoding stays as it is, and so do the ornaments of ZapfDingbats.
- **PA-15** Empty objects (SF-141): Ghostscript sometimes leaves an object without content in the file, which PDF/A doesn't allow. Their numbers are freed (`pdf.DropEmpty`), without moving anything else.

## 7. Interface

```
 Home › PDF
 Archive (PDF/A)
 Convert PDFs to PDF/A-2b for long-term storage. The originals stay as they are.
 A newer PDF version alone doesn't make files more durable. …   ‹Hide›
 Source (•) Files ( ) Folder
 ┌ # ┬ File ─────────────┬ Pages ┬ Size ──┬ Changes ┬ Result ┬ … ┐  [ Add PDFs… ]
 │ 1 │ Invoice_2019.pdf  │    12 │ 3.4 MB │       2 │        │   │  [ Remove    ]
 └───┴───────────────────┴───────┴────────┴─────────┴────────┴───┘  [ Clear     ]
 PDF 1.4 · not PDF/A
 (!) 2 fonts are not embedded; similar fonts are substituted, so text may look different.
     Form fields keep their current content but may no longer be editable.
 1 file · 3.4 MB                                             [ Cancel ] [[ Convert… ]]
 ███████████░░░░░░  Converting…
 (ok) 3.4 MB → 3.9 MB · 12 pages · 6.1 s · PDF/A-2b · basic checks passed
                                                       ‹Show in Explorer›
```

- **PU-1** The same list as Compress (SPEC-gui CP-1, SF-119): **Add PDFs…** (or a drop), **Remove**, **Clear**, thumbnails, output choice, result column. The column *Changes* counts the warnings (AN-3) of each file.
- **PU-2** Below the list, the line from AN-1 and the warnings (AN-3) of the selected file, or of the only one. A blocking finding (AN-2) is shown instead, in the error colour; such a file is skipped.
- **PU-3** With one file, Convert… opens the Save dialog with `<name>-pdfa.pdf` next to the original.
- **PU-3a** With several, each output is `<name>-pdfa.pdf`, or the first free `… (n)`, next to its original or in the chosen folder, one after the other. The result column shows the size after, a failed check (CK-2) or the error. After a cancel, finished files stay.
- **PU-4** While it runs, the result line shows a progress bar with "Converting…" (Ghostscript reports no reliable progress) and **Cancel** (PA-8). The rest of the page is disabled (UI-6).
- **PU-5** Result line: `before → after · pages · duration · PDF/A-2b` and the outcome from CK-2. On failure: the error (PA-10, PA-9); after Cancel: "Cancelled. Nothing was written."
- **PU-6** A short note under the description, dismissible with **Hide** for the rest of the session: "A newer PDF version alone doesn't make files more durable. PDF/A does, by embedding everything needed to display the file."
- **PU-7** Shortcuts as UI-3: `Ctrl+O` add, `Ctrl+S` convert, `Del` remove, `Esc` cancel a run.
- **PU-8** A source switch **Files / Folder** above the list; Folder mode as SPEC-folders sections 2 to 6.

## 8. Size and performance

- **PPERF-1** Exe growth: the module is 17.6 MB (about 11 MB gzip), within the +30 MB budget. libde265 (0.3 MB) is embedded too, for the HEIC tools to come.
- **PPERF-2** Peak memory per conversion: noted here after SP-1. With PA-5, PA-7 and one job at a time (API-1), it is bounded.
- **PPERF-3** Duration, `examples/annots.pdf` (6 pages), on a GitHub runner: about 3.4–4.0 s in wazero, 0.5 s in Node (V8). On the reference PC (2026-12-14, Ghostscript uninterruptible, TP-8): 1 page 0.35 s, 20 pages 8 s, 100 pages 39 s; with cancel checks 1.4 s, 38 s and 3 min 22 s. For the SP-1 set: noted here after the spike.

## 10. Packages

| Package | Role |
|---|---|
| `internal/ghostscript` | The compiled module and its sandbox (PA-1, PA-1a, PA-5), shared with the previews |
| `internal/pdfa` | Conversion (PA-3, PA-4, PA-8 to PA-10), embedded definition file, analysis (section 4), checks (section 5) |
| `internal/wasmrt` | Shared wazero runtime (SPEC-thirdparty section 4) |
| `third_party/ghostscript/` | Embedded `ghostscript.wasm`, `VERSION`, `SHA256SUMS`, licence (SPEC-thirdparty TP-5) |
| `internal/core` (`jobs.go`) | Analysis and conversion for the page |
| `cmd/desksafe` | Background compile (PX-3) |
| `internal/app` (`folder.go`) | The page Archive |

## 11. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | Convert to PDF/A instead of raising the PDF version: only PDF/A addresses long-term readability. | 2026-12-08 |
| 2 | PDF/A-2b only in v1: same look guaranteed, PDF 1.7 base, widely supported; stricter levels need tagged structure that most files lack. | 2026-12-08 |
| 3 | Ghostscript as WASM, same pattern as HEIC: no CGo, no DLLs, no executable unpacked, no installation for the user. | 2026-12-08 |
| 4 | Own fork `phsc84/wazero-ghostscript` from the start, stripped to `pdfwrite` (SP-4), maintained under SPEC-thirdparty. If a security fix can't be taken over, the tool is disabled (TP-12). | 2026-12-08 |
| 5 | Licences: Ghostscript is AGPL-3.0 and may be combined with DeskSafe (GPL-3.0) under GPL-3.0 section 13 (SPEC-thirdparty TP-14). `THIRD_PARTY_LICENSES` lists it; `build.ps1` copies the licence texts next to the exe. | 2026-12-08 |
| 6 | Basic checks with pdfcpu instead of shipping veraPDF (Java); the interface never claims full validation. | 2026-12-08 |
| 7 | Toolchain wasi-sdk (SPEC-thirdparty decision 7). ~~Release waits for a wazero release with #2522 fixed (SP-7).~~ Replaced by decision 12. | 2026-12-09 |
| 8 | Write PDF/A without object streams and xref streams (PA-3): with them, veraPDF rejects pdfwrite's output (rule 6.1.7.1-1); without them it passes. Files get slightly larger (6-page sample: 386 → 415 KB). | 2026-12-09 |
| 9 | Integrated now, but only visible with `-experimental` until the spike (SP-1 to SP-3) and SP-7 are done. Replaced by SPEC-gui decision 17. | 2026-12-09 |
| 10 | A private work folder in the instance's temp folder instead of an in-memory file system (PA-1a). | 2026-12-09 |
| 11 | No command-line tool: DeskSafe has none (the earlier `desksafe-cli` was removed). | 2026-12-09 |
| 12 | No wait for a wazero fix of #2522: the module's use of `exnref` can't trigger it; guarded by own checks (SP-7, SPEC-thirdparty decision 11). | 2026-12-10 |

## 12. Test plan

- Spike test set (SP-1) becomes the regression set: each release, and each update of the Ghostscript module or of wazero (TP-6, TP-11), converts it and runs veraPDF during development; results are compared with the previous run.
- The fork's CI covers: reproducible build, conversion in Node and wazero, veraPDF PDF/A-2b, cancel, refusal without exception handling, benchmark, `exnref` pattern check (TP-8b).
- Go tests (`internal/pdfa`, in CI on Linux and Windows): claim parsing, analysis of a normal and an unreadable file, conversion of `five-pages.pdf` with every CK-1 check passing and a PDF/A-2b claim, cancel mid-conversion (work folder removed, nothing written), a file that isn't a PDF ends as an error, the size message. To add with SP-1 files: every AN-3 warning, AN-2 blocking, timeout with a shortened limit.
- Go tests (`internal/wasmrt`): reactor instantiation (libde265), broken module, stderr tail, a module with exception handling isn't run on the interpreter (TP-8a). (`third_party/...`): checksums.
- Page tests (`internal/app`): open, warnings, convert, cancel, drop, closing while it runs.
- Manual check on Windows 11: converted files open in Edge, Acrobat Reader and SumatraPDF, look like the originals, and Acrobat shows the PDF/A bar.

## 13. README notes

Added to the section "Third-party code and patents":

> To convert PDFs to PDF/A, DeskSafe includes Ghostscript (AGPL-3.0), compiled to WebAssembly from [phsc84/wazero-ghostscript](https://github.com/phsc84/wazero-ghostscript). The release notes name the exact version and link its source code.
>
> DeskSafe checks converted files for the most important PDF/A requirements, but it is not a certified validator. If you need proof of conformance, check the file with [veraPDF](https://verapdf.org).
