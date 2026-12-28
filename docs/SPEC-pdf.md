# SPEC – PDF tools (v0.3)

## Goals
- Single Windows executable with a native window (SPEC-gui.md), no
  installer, no telemetry. The PDF operations write no files besides the
  requested output (pdfcpu config dir disabled); the app itself keeps only
  `%LOCALAPPDATA%\DeskSafe` (SPEC-gui AR-7).
- Fast: typical operations on office documents finish in milliseconds; work runs
  off the UI thread.
- Safe: inputs are never modified; outputs are atomic; overwriting needs explicit
  confirmation (Save dialog).
- Core logic in `internal/pdf` is UI-agnostic; the GUI is a thin front end.
- Target: Windows 11 (as RestoreSafe), x64. UI language English.

## GUI

Specified in [SPEC-gui.md](SPEC-gui.md).

## Core operations (`internal/pdf`)

All functions take a `context.Context`.

Each operation does only what its name says. Merge and Rearrange run pdfcpu
without optimizing (no deduplication, no dropping of unused objects, no
resource-dict cleanup) and write a classic xref table without object or xref
streams; making files smaller is Compress's job, or Merge's when the user
asks for it (`optimize`).

- `Merge(inputs, out, optimize)` – ≥ 2 inputs, order preserved; with
  `optimize` also the lossless optimizing of Compress step 3 (SPEC-gui MG-7).
  Each file is listed in the bookmarks with its name, its own bookmarks below.
  Everything keeps leading to the pages of its own file: numbers of pages are
  handled as in PE-1 (SF-40), and named destinations of the old kind (`Dests` in
  the catalog) are replaced by the place they stand for, as two files can have the
  same name (SF-42). Attachments with the same name all stay (SF-48). The lists of
  layers (`OCProperties`) are joined so that each layer is shown or hidden as in
  its own file (SF-43). When equal things are stored once, two layers with the
  same name still count as different (SF-51).
  What was said of the first file isn't true of all pages, so it goes: the
  description (XMP, with the mark as PDF/A, SF-50), the tags for screen readers
  and the page labels (SF-53). Fields of a second form with a name that the first
  one has get another name. Its scripts would still use the old one and calculate
  with the fields of the first, so scripts that name fields go from the second
  form on, also when the first document has no such field; the values stay as they
  are (SF-52). The info line names what goes (SPEC-gui MG-6).
- `Rearrange(in, out, pages)` – exactly the given pages (`{page, rotate}`) in
  the given order; each at most once, at least one. Covers sorting, deleting,
  turning and extracting. Section "Page editing".
- `Compress(in, out, level)`:
  1. Read + validate (relaxed mode).
  2. Light/Medium/Strong (SPEC-gui CP-2: JPEG quality 85, 75, 55; at most 3600, 2400, 1600 px): image XObjects whose filter chain ends in `DCTDecode` (preceding
     lossless filters allowed), 8 bpc, Gray or RGB, no `/Decode`, no `/ImageMask`,
     no color-key `/Mask`, no `ColorTransform` other than 1, no JPEG with the markers of both JFIF and
     RGB, SF-30 (the colours are stored
     differently then), no soft mask with `/Matte` (picture and mask must keep
     their sizes then), no colour table (`/Indexed`: the values are numbers of
     colours then) are decoded, box-filter downscaled to the level's max
     dimension, re-encoded (parallel, one worker per CPU) and replaced only if
     smaller. Filter chain becomes plain `DCTDecode`.
  3. pdfcpu optimise (dedupe resources, drop unused objects, object/xref streams);
     layers with the same name stay apart (SF-51). What a page lists as its
     resources stays, also when its own content doesn't name it: a drawing
     without a list of its own uses that of the page (SF-84).
- `PageCount(in)`.

## Page editing

- **PE-1** `Rearrange` changes the page tree of the document that was read and
  writes that document, so bookmarks, attachments, forms, title and author stay
  (PE-6).
  Every page gets the attributes it inherited (`Resources`, `MediaBox`,
  `CropBox`, `Rotate`), then a new, flat `Pages` node lists the kept pages.
  Links, bookmarks and named destinations of some programs name their page by its
  number, not by reference; they get the reference first, as the number would be
  another page in the new file (SF-40).
- **PE-2** Nothing of a deleted page may stay in the file. People delete pages to
  get rid of what is on them. So these go with it:
  - the page, its content, pictures, thumbnail and annotations;
  - pictures, forms, patterns, fonts, property lists and soft masks (`ExtGState`
    with an `SMask`) that a list of resources names, but nothing kept uses. This
    holds for the list of each page and for those of everything drawn on it, on
    all levels: forms, patterns, soft masks, fonts made of drawings (Type 3) and
    the appearance of annotations. A name counts as used if it appears in the
    content, or in that of something it draws that doesn't list it itself. The
    list for form fields (`DR`) keeps its fonts and colours only;
  - bookmarks that lead to it. One with children that stay loses its target;
  - named destinations on it, and links on other pages that lead there;
  - form fields shown only on it, with their values, and `XFA`, which holds all
    values once more;
  - the structure tree (tags for screen readers, may hold the text of any page)
    and the destinations of links and bookmarks that lead into it (`SD`, SF-25),
    article threads, document parts (`DPart`, for whom each page is),
    `PieceInfo`, captured web content, the metadata stream (XMP, may hold a small
    picture of a page). What the Info dictionary says stays; the page says when
    XMP says more, such as a copyright (`Described`, SF-63).
- **PE-3** Attachments stay: they belong to the document, not to a page.
- **PE-4** When a document can't be changed this way, all its pages are copied
  into a new one (`pdfcpu` Collect), which is changed then, so that PE-2 holds
  there, too; the result names what the file lacks. If that fails as well, there
  is no new file but an error; nor when the document has layers, as the copy would
  show the hidden ones (SF-43).
- **PE-5** `PageLabels` go when the order or number of pages changes.
- **PE-6** After Compress and page editing it is still the same document
  (`writeSame`, SF-63): the date of creation and all other properties stay; only
  the date of change and the program (`Producer`) are new. The metadata stream
  (XMP) stays as well unless pages are deleted, without the mark as PDF/A, which
  nobody checks the new file for (SF-50); if the mark can't be taken out, the
  stream goes. A document is validated only once: the second time, pdfcpu takes
  the stream for missing and removes it. A merged file is a new document with
  today's date and the title and author of the first file.
- **PE-7** Damaged files (`Read`, SF-69): pdfcpu leaves out what it can't read, and
  puts a blank page in the place of such a page, without a word. So the file is
  checked between reading and that: an object that the file lists but that can't be
  read, or a reference that leads nowhere after pdfcpu had to look for the objects
  itself, makes it `Damaged`. It can still be used, and Merge, Edit pages and
  Compress say beforehand that a part will be missing. A file that ends too early
  isn't opened at all. When one bookmark leads nowhere, pdfcpu removes all of them;
  such a file counts as damaged as well (SF-70).
- **PE-8** A form in Adobe's format (`XFA`, SF-71) stays in Compress and when pages
  are only turned. When pages are deleted, moved or merged it goes, as Adobe Reader
  would show it in the place of all pages; the usual fields stay with their values.
  A form that has nothing else (`OnlyXFA`) is named beforehand.

Tests build a document with a marker text for each page in all of these places
and search every object of the output for it.

## Out of scope (v0.3)
Encrypted PDFs,
recompression of non-JPEG images, DPI-based downsampling,
Explorer context-menu integration (if added: `DeskSafe.exe` accepts file paths
and opens the matching tool page; no separate CLI), cancelling a running
operation. A command line was dropped (2026-12-07): the audience uses the GUI,
and scripting users have pdfcpu/qpdf.
