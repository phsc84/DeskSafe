# Specification: DeskSafe image tools

| | |
|---|---|
| Status | Draft 6 (2026-12-09): implemented; libde265 shim ABI 3; HS-4 done; HS-2, HS-3 and the Windows check open. Draft 5: HS-1 done, fork `wazero-libde265` released. Draft 2: metadata is kept (IM-7), licences settled. Draft 3: decoder updates (IM-3a), patent note (section 11). Draft 4: own HEIC decoder for iPhone photos (Go HEIF reader + own libde265 fork), HEIC spike (section 2a). |
| Builds on | [SPEC-gui.md](SPEC-gui.md): shell, dashboard, security, dialogs. [SPEC-thirdparty.md](SPEC-thirdparty.md): fork, toolchain, runtime and update rules for libde265. |

## 0. How to use this document

Same rules as SPEC-gui section 0: requirement IDs (`IM-1`, `CV-1`, `RS-1`, `IC-1`, …) are testable, text wins over wireframes, security (SPEC-gui section 4) is not weakened by anything here.

## 1. Purpose and scope

**Goal:** batch-process pictures locally, above all to get rid of HEIC from the iPhone on Windows.

**In scope (v1):** a new category **Images** with three tools that share one batch engine:

| Tool | Id | What it does |
|---|---|---|
| Convert | `#convert` | HEIC (iPhone), WebP and other formats → JPEG or PNG |
| Resize | `#resize` | Scales every picture down in proportion: the longer side shrinks by a given percentage |
| Compress | `#imgcompress` | Makes pictures smaller by re-encoding them |

Convert also works on whole folders ([SPEC-folders.md](SPEC-folders.md)); Resize and Compress don't (yet).

**Not offered (yet):** HEIC from devices other than the iPhone; writing HEIC, WebP or AVIF; reading AVIF or RAW; cropping, rotating, watermarks; chaining several steps in one run.

## 2. Formats

- **IM-1** Readable: HEIC from the iPhone (IM-4a), WebP, JPEG, PNG, GIF (first frame, at its place in the picture, which is transparent around it when the frame is smaller; SF-59), BMP, TIFF. A TIFF with the bits of its bytes in reversed order (`FillOrder` 2) is refused unless it is compressed as a fax (SF-82). The format is detected from the file content, not the extension.
- **IM-2** Writable: JPEG and PNG (standard library).
- **IM-1a** The lossy kind of WebP stores brightness from 16 to 235 and colour from 16 to 240 (BT.601), unlike JPEG. It is converted to RGB with these ranges (`internal/img/webp.go`, SF-68); `golang.org/x/image` returns the numbers as if they were those of a JPEG.
- **IM-3** HEIC is decoded in two parts: `internal/heif` (Go) reads the HEIF container, and libde265, compiled to WASM with wasi-sdk from DeskSafe's own fork (SPEC-thirdparty, `phsc84/wazero-libde265`), decodes the HEVC tiles. It runs through `internal/wasmrt` (wazero, no CGo, no DLLs). libheif is not used. WebP uses `golang.org/x/image/webp`; BMP and TIFF use `golang.org/x/image`.
- **IM-3b** Interface to the module (fork's `shim/de265_shim.h`, **ABI version 3**): per tile, `internal/heif` passes the VPS/SPS/PPS NAL units from `hvcC`, then the tile's NAL units, each with a 4-byte big-endian length prefix (as stored in HEIF), to `ds_decode`; it gets back the Y, Cb and Cr planes with size, stride, bit depth and chroma format, plus the stream's VUI colour description (full range, matrix coefficients, colour primaries, transfer characteristics) (`ds_frame`, 19 × int32 = 76 bytes). With a decoded tile, `de265_error` is 0, or says that the tile is damaged: libde265's first warning about its content, or that not every part of it was decoded (IM-4c). The module is a WASI reactor and needs no file system. `internal/heif` refuses a module that reports another ABI version.
- **IM-3a** Decoder updates follow SPEC-thirdparty section 5 (TP-10 to TP-13). The WASM sandbox keeps memory errors in the decoder inside its own memory; this reduces the risk of crafted files but doesn't replace updating.
- **IM-4** HEIC details: only the primary image is used (bursts, Live Photo frames and thumbnails are ignored; previews use the thumbnail, SPEC-preview PI-3); 10-bit images are reduced to 8 bit; HDR gain maps and depth maps are ignored.
- **IM-4a** Supported HEIC structure (what iPhones write):
  - brand `heic` or `heix` in `ftyp`;
  - the primary item (`pitm`) is either a `grid` of `hvc1` tiles (the normal case) or a single `hvc1` item;
  - properties used: `ispe`, `hvcC`, `colr` (ICC profile and/or `nclx`), `pixi`, `irot`, `imir`; others are ignored unless marked essential;
  - chroma 4:2:0, 8 or 10 bit;
  - the grid's output size (`ImageGrid` box) cuts off the extra edge of the tiles;
  - the boxes in `meta` in any order (SF-80); `iloc` versions 0 to 2, item data in the file or in `idat`; `infe` versions 2 and 3.

  Anything else (overlay `iovl`, crop `clap`, an essential property not listed above, alpha or other auxiliary images that are required for display, 4:2:2 or 4:4:4, codecs other than HEVC, more than 256 tiles) ends as a failed row: "HEIC variant not supported (iPhone photos only)". Damaged structures end as "Damaged or invalid HEIC file".
- **IM-4b** Pixel conversion: YCbCr to RGB with the matrix and range from `nclx` if present, otherwise from the HEVC stream's VUI; an `nclx` that only the tiles have counts too (SF-87); if neither says it, BT.601 with the limited range, as H.265 (E.3.1) says (SF-81; until then the full range, which made such photos pale). Checked against Windows' own decoder with 33 public files of several phones and programs (2026-12-25): unedited iPhone photos differ by 0.5 to 0.7 per channel on average. Chroma upsampling bilinear, with chroma co-sited horizontally and centred vertically (HEVC's default for 4:2:0), in integer arithmetic. The defaults and rounding are confirmed by the reference comparison (HS-3). Against FFmpeg (swscale, bilinear) on the fork's test tiles: mean difference 1.3 per channel; single pixels at hard colour edges differ more, because the two upsample chroma differently.
- **IM-4c** The HEIF reader checks every offset and length against the file size before reading; it never reads outside the file, and invalid structures end as a failed row. It doesn't recurse: it only descends the fixed levels `meta`, `iprp`/`ipco` and `iinf`/`iref`, so nesting needs no limit of its own.
- **IM-4d** `imir` axis 0 mirrors left-right, axis 1 top-bottom (ISO/IEC 23008-12); transforms apply in the order of the primary item's properties. To be confirmed with front-camera and edited photos (HS-2).

## 2a. HEIC spike (gate before implementing IM-3)

- **HS-1** Build libde265 to WASM with wasi-sdk in `phsc84/wazero-libde265`, with a shim that decodes one tile. **Done (2026-12-09):** libde265 v1.1.3, wasi-sdk 34, single-threaded, no SIMD; one patch (unused `<signal.h>` includes). libde265 uses setjmp/longjmp only in ARM-specific code, so the module is built **without exception handling and doesn't depend on TP-8a**. Module 324 KB, reproducible. In wazero v1.12.0, 8- and 10-bit 512×512 tiles decode bit-exactly like FFmpeg, and malformed input is rejected.
- **HS-2** Test set from real iPhones: standard 12 MP photo, 48 MP "HEIF Max", portrait mode (depth map), HDR (gain map), front camera, a photo rotated in the Photos app, an edited photo, a Live Photo still, a burst frame; at least two iPhone generations. These photos contain GPS and other personal metadata: they stay in DeskSafe's repository only in a private place or with the location removed, never in the public fork. *(open)*
- **HS-3** Reference: the same photos exported as 16-bit PNG on a Mac (Preview or `sips`) or decoded with `heif-dec`. Go if: per-channel difference after conversion to 8-bit at most 2, mean at most 0.5; orientation identical; a 12 MP photo decodes in under 1 s on the reference PC (Ryzen 5 PRO 3400GE); WASM module at most 3 MB (met: 324 KB). Speed so far (IPERF-3): 1.16 s for a synthetic 12 MP grid (48 tiles of 512×512) including container and colour conversion, on a 2-core 2.1 GHz Xeon build machine, where the fork's tile benchmark is 24 ms per tile against 11 ms on a GitHub runner. On the reference PC (2026-12-14) the same synthetic picture takes 1.1–1.7 s to decode, so the 1 s target is at risk; decoding tiles in parallel is the way out. *(open)*
- **HS-4** Fuzzing: `go test -fuzz` on `internal/heif` for at least one hour without a panic or an out-of-range read. The seeds are small files with fake tiles; Parse doesn't decode, and large seeds stall the fuzzer's minimisation. **Done (2026-12-09):** 1 hour, 131.5 million inputs, no failure (Go 1.27, one worker).
- **HS-5** Results go into this document (IM-4b defaults, section 7 numbers), and the status changes to Draft 7.

## 3. Shared processing rules

- **IM-4c** Damaged pictures (SF-56): libde265 decodes a damaged tile without an error; parts of it are then wrong or empty. The shim reports it, the picture is converted all the same, and its row says "the file is damaged: a part of the picture is wrong or missing"; a folder run keeps the original (SPEC-folders FC-5). The same holds for a WebP whose data ends in 256 zeros or more, as after an interrupted copy: its decoder takes them for a grey picture. A JPEG or PNG that is cut off is refused. *Limit:* a JPEG with a damaged place in the middle, or a WebP with other damage, is shown and converted as every viewer shows it: the formats have nothing to check it with.
- **IM-5** Orientation: the EXIF orientation (JPEG, TIFF, and PNG and WebP, where programs that convert photos leave it and browsers follow it; SF-26) and the HEIC transforms (`irot`, `imir`) are applied before any other step. Outputs are always written upright (IM-7b).
- **IM-6** Colour: an ICC profile in the source (e.g. Display P3 from iPhones) is embedded unchanged in the output (JPEG `APP2`, PNG `iCCP`). No colour conversion between colour spaces takes place (IM-4b only converts YCbCr to RGB). Outputs are always RGB, so a CMYK or greyscale profile is left out, and the row says "colour profile not kept". A JPEG in print colours (CMYK) is converted by the simple formula; the row says "print colours (CMYK) are now RGB and may look different" (SF-72).
- **IM-7** Metadata is kept completely: EXIF (including GPS and maker notes) and XMP are copied from the source to the output.

  | Source | Read from |
  |---|---|
  | JPEG | `APP1` segments (`Exif`, XMP), `APP2` ICC |
  | HEIC | `Exif` and `mime` (XMP) items, located via `iinf`/`iloc`, read by `internal/heif`; ICC from `colr` |
  | WebP | `EXIF`, `XMP ` and `ICCP` chunks |
  | PNG | `eXIf`, `iTXt` (`XML:com.adobe.xmp`, also compressed) and `iCCP` chunks |
  | TIFF | the colour profile (tag 34675; SF-86), nothing else in v1 |
  | GIF, BMP | nothing is carried over in v1 |

  | Output | Written as |
  |---|---|
  | JPEG | `APP1 Exif`, then `APP1` XMP, then `APP2` ICC |
  | PNG | `iCCP`, `eXIf` and `iTXt` (`XML:com.adobe.xmp`) |

- **IM-7a** The EXIF block is patched in place, never rebuilt, so offsets inside maker notes stay valid.
- **IM-7b** Patches, the only changes to the metadata: Orientation is set to 1 (EXIF and XMP `tiff:Orientation`); `PixelXDimension`/`PixelYDimension` are set to the output size; the embedded thumbnail (IFD1) is unlinked, because it would show the old orientation and size.
- **IM-7c** JPEG allows at most 64 KB per `APP1` segment. If the EXIF block is still larger after IM-7b, it is left out for that file, and its row says "EXIF too large, not kept" (XMP is still written). XMP over 64 KB (extended XMP) isn't written in v1, and the row says "XMP too large, not kept" (SF-28).
- **IM-7e** The resolution (pixels per inch, how large a scan is on paper) is kept: JFIF and `pHYs` are written from those of JPEG, PNG, BMP and TIFF, whole numbers per inch in JPEG, and swapped when the picture is turned by 90° (`internal/img/resolution.go`, SF-66). What EXIF says of it stays in EXIF.
- **IM-7d** Option **Remove location (GPS)**, off by default, on all three pages: empties the GPS IFD in place, in whichever IFD it is listed (SF-39), and removes the location from XMP: `exif:GPS*` and what cameras write in namespaces of their own (`drone-dji:GpsLatitude`, `HomeLatitude`, `geo:lat`, …), and the names of places (`photoshop:City`, `State`, `Country`, `Iptc4xmpCore:Location`, `Iptc4xmpExt:LocationCreated`, …), as Lightroom looks up the address by itself (SF-79). If the EXIF block is damaged so that it isn't certain that the location is gone, the block is left out and the row says "damaged EXIF with the location not kept"; the same holds for XMP that isn't UTF-8 ("XMP that may have the location not kept"). The maker note, the camera's own data that only its maker can read, is emptied, too, except that of iPhones: some cameras write the names of places there. The row then says "the camera's own data that may have the location not kept" (SF-27). A place in the title, the description or the keywords stays, and so does the photographer's address.
- **IM-8** Transparency: a picture with transparency that has to become a JPEG is flattened onto white. A BMP with 32 bits in which every pixel would be invisible is opaque: the program that wrote it didn't use the fourth value (SF-57).
- **IM-9** Size guard: pictures over 100 megapixels are refused ("Too large: N MP, limit 100 MP") before they are decoded, as protection against decompression bombs. For HEIC the size comes from the grid or `ispe`. Files over 512 MB aren't read. The module's memory is limited to 64 MB.
- **IM-10** Originals are never modified (as in SPEC-pdf); only folder mode may move them (SPEC-folders FM-1) or, for Convert, delete them (FR-9).
- **IM-11** Existing files are never overwritten: when the output name is taken, ` (1)`, ` (2)`, … is added before the extension. The output is written to a temporary file and renamed without replacing (`fsutil.RenameNoReplace`) once its content is on the drive (flushed); if the name was taken meanwhile, the next one is tried. Two inputs that give the same name in one run get different names, in the order they finish.
- **IM-12** A failed file doesn't stop the batch: it is skipped, and the result line counts it (as in MG-2).
- **IM-13** Up to `min(NumCPU, 4)` files are processed at the same time; outputs keep the input order in the result list.
- **IM-14** A running batch can be cancelled. Files that are already finished stay; the files being processed are discarded. A HEIC file stops after the tile being decoded (IPERF-3); other formats after the current step.

## 4. Output location and names

- **OUT-1** Output options on every image page: **Next to each original** (default) or **In this folder:** `<folder>` with **Choose…** (native folder dialog).
- **OUT-2** Dropped files have their folder like chosen ones, so *Next to each original* works for them too.
- **OUT-3** Names: Convert `<name>.jpg` / `<name>.png`; Resize `<name>-resized.<ext>`; Compress `<name>-compressed.<ext>`; then IM-11.

## 5. Interface

### 5.0 Common to the three pages

```
 Home › Images
 Convert pictures
 Turn iPhone HEIC, WebP and other pictures into JPEG or PNG
 ( tool options )
 ┌ card ──────────────────────────────────────────────────────────┐  [ Add pictures… ]
 │ # │ File          │ Format │ Size (px) │ File size │ Result │ … │  [ Remove        ]
 │ 1 │ IMG_0412.HEIC │ HEIC   │ 4032×3024 │ 2.1 MB    │        │   │  [ Clear         ]
 │ 2 │ banner.webp   │ WebP   │ 1600×400  │ 180 KB    │        │   │
 └────────────────────────────────────────────────────────────────┘
 Output  (•) Next to each original   ( ) In this folder: …  [Choose…]   [ ] Remove location (GPS)
 12 pictures · 31.4 MB                                             [ Cancel ] [[ Convert ]]
 ███████████░░░░░░  7 of 12 · IMG_0419.HEIC
 (ok) 12 converted · 31.4 MB → 18.9 MB · 9.2 s                    ‹Show in Explorer›
```

- **IU-1** *Add pictures…* opens the Open dialog with multiple selection and the filter "Pictures (*.heic;*.heif;*.webp;*.jpg;*.jpeg;*.png;*.gif;*.bmp;*.tif;*.tiff)" plus "All files (*.*)". Dropping pictures appends them too; a dropped folder switches to folder mode (SPEC-folders FR-1).
- **IU-2** (Or as thumbnails, SPEC-preview.) Rows `# · File · Format · Size (px) · File size · Result · Folder`. Unreadable files, and HEIC files outside IM-4a, are listed with their error and are skipped when the batch runs.
- **IU-3** After a run, the **Result** column shows the new file size (and a note such as "PNG kept (transparency)", and what the output lacks of the file, FC-5: "only the first page is converted") or the error per row; the summary line shows `k converted|resized|compressed · before → after · duration`, plus ` · m failed` (tooltip lists the files and errors).
- **IU-4** During a run: a progress bar with `done of total · current file`, and **Cancel** (IM-14). The rest of the page is disabled (UI-6). After a cancel the line says how many finished pictures were kept.
- **IU-5** *Show in Explorer* opens the folder of the first output with it selected.
- **IU-6** Shortcuts as in UI-3: `Ctrl+O` add, `Ctrl+S` start, `Del` remove, `Esc` cancel a run; access keys on every control (Alt + underlined letter).

### 5.1 Convert

- **CV-1** Target format: **JPEG** (default) or **PNG**, as radio buttons.
- **CV-2** For JPEG, Quality: **High (90)** (default) / **Medium (80)** / **Low (70)**; disabled for PNG.
- **CV-3** Files that are already in the target format are still processed (orientation is applied, IM-7b patches are made). Not in folder mode (SPEC-folders FC-2).

### 5.2 Resize

- **RS-1** Field **Shrink the longer side by** `[ 50 ] %`, from 1 to 99, default 50. Both sides are scaled by the same factor, so the proportions stay the same. Sizes are rounded to whole pixels, at least 1 px.
- **RS-2** Next to the field, a preview of the first readable row: `4032×3024 → 2016×1512`.
- **RS-3** Scaling uses `golang.org/x/image/draw` with Catmull-Rom.
- **RS-4** Output format: JPEG and PNG stay as they are; every other format becomes JPEG (High, 90). The page says so: "HEIC, WebP and other formats are saved as JPEG."

### 5.3 Compress

- **IC-1** Quality **High** (85, recommended, preselected) / **Medium** (75) / **Low** (60). All tools name the quality of the result, never the strength of the compression (SF-121). The settings call them `light`, `medium` and `strong`. High already makes files much smaller and keeps the quality (SF-109).
- **IC-2** Output is JPEG. Pictures with transparency stay PNG, written with the best PNG compression; the result column says "PNG kept (transparency)".
- **IC-3** As in CP-4, an output that isn't smaller is still written, and its row says "already well optimized".

## 6. Packages

| Package | Role |
|---|---|
| `internal/heif` | HEIF container reader for IM-4a (boxes, items, grid, properties, Exif/XMP items), bounds checks (IM-4c), tile assembly, YCbCr→RGB (IM-4b), 10→8 bit |
| `internal/heif/heiftest` | Writes small HEIF files (grids of the fork's test tiles, properties, metadata items) for the tests; not used by the exe |
| `internal/wasmrt` | Shared wazero runtime (SPEC-thirdparty section 4); option `Uninterruptible` (IPERF-3) |
| `third_party/libde265/` | Embedded `libde265.wasm`, `VERSION`, `SHA256SUMS`, licence (SPEC-thirdparty TP-5) |
| `internal/img` | Format detection, decoding (IM-1 to IM-4, HEIC via `internal/heif`), orientation, ICC, metadata (IM-7: EXIF in-place patcher, JPEG/PNG/WebP segment and chunk I/O), encoding, Convert/Resize/Compress, batch engine with context, progress and names (IM-11) |
| `internal/core` (`jobs.go`) | Looking at pictures, batches with progress and results per file |
| `internal/dialog` | Picture Open dialog (IU-1) and folder picker for one folder (OUT-1) |
| `internal/app` (`batch.go`) | The three pages, which share their list and output options with Compress (PDF) |

A command-line version (`img convert`, …) is left for later: DeskSafe has no CLI yet.

## 7. Size and performance

- **IPERF-1** Exe size: the libde265 module adds 324 KB (budget +4 MB).
- **IPERF-2** A decoded picture is held fully in memory (exception to PERF-3). With IM-9 and IM-13, the peak stays under about 1.6 GB (4 × 100 MP × 4 bytes). Memory limit of one libde265 instance: 64 MB; tiles are decoded one after the other into the Go image.
- **IPERF-3** The libde265 module is compiled once per process; one instance decodes all tiles of a picture, since `ds_decode` keeps no state between calls (TP-8). It runs **uninterruptible** (wazero without close-on-context-done): the checks that let a cancel stop running code made decoding three times slower (3.8 s instead of 1.2 s for 12 MP on the build machine). `internal/heif` checks for cancel between tiles instead, so a cancel waits for at most one tile (about 10 to 25 ms).

## 9. Test plan

- HEIC regression set: the HS-2 photos with their HS-3 references; every release decodes them and compares within the HS-3 limits. Also run after each update of the libde265 module or of wazero (TP-6, TP-11). *(open)*
- The fork's CI already covers: reproducible build, bit-exact decoding of 8- and 10-bit tiles against FFmpeg in wazero, malformed input, benchmark.
- Go unit tests (`internal/heif`), **done**: single tiles (8-bit, 10-bit, full range) against FFmpeg; grid with edge cropping and `irot`, with item data in the file and in `idat`, `iloc` v0 to v2; `imir` both axes; metadata items (Exif, XMP, ICC, nclx); refused variants (brand, `clap`, unknown essential property, alpha, more than 256 tiles, grid larger than its tiles, truncated file, not HEIF); cancel; fuzz target `FuzzParse` (CI runs it for 60 s); benchmarks.
- Damaged pictures, **done (2026-12-25)**: the fork's CI damages the 8- and 10-bit tiles at 100 places each, and every one is reported, the intact ones never; `internal/img` checks the row and the loss for a damaged tile, also when it isn't the last one, and for a WebP with an empty end. *Open:* that no intact iPhone photo is reported (GUIDE-test 2).
- Go unit tests (`internal/img`), **done**: every input format (HEIC from `heiftest`), JPEG with each EXIF orientation 1 to 8, metadata kept and patched (orientation, pixel size, IFD1, maker note, GPS removal in EXIF and XMP) for JPEG and PNG output, EXIF over 64 KB (IM-7c), resize sizes and rounding, transparency (flattening, PNG kept, WebP with alpha), the 100 MP guard, names (OUT-3, IM-11), a failed file in the middle of a batch, cancel, option checks.
- Page tests (`internal/app`), **done**: drops, options, a batch with a failed file, results, output folder, *Use in…*, the large view.
- Trap in the WASM module, **done (2026-12-10)**: a stand-in module (`heiftest.TrapModule`) traps in `ds_decode`; the picture fails with "HEIC decoder failed (libde265 error)" (`heif.ErrDecoder`, without wazero's stack trace) and the batch goes on.
- Still to do: iPhone sample files (portrait, Display P3, GPS) with `exiftool -a -G1` comparisons (HS-2); end-to-end run on Windows.
- Manual check on Windows 11: HEIC photos from an iPhone look correct (orientation, colours) and show date, camera and location in Explorer's Properties and in the Photos app.

## 10. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | Resize scales the whole picture in proportion; it never crops. | 2026-12-08 |
| 2 | ~~HEIC via libheif/libde265 as WASM (gen2brain/heic, `nodynamic`).~~ Replaced by decision 7. | 2026-12-08 |
| 3 | Three separate tools on one shared batch engine, instead of one combined page. | 2026-12-08 |
| 4 | Metadata is kept completely (IM-7); only orientation, pixel size and thumbnail are adjusted; GPS can be removed on request. | 2026-12-08 |
| 5 | Licences: DeskSafe is GPL-3.0; libde265 is LGPL-3.0, which may be combined into a GPL-3.0 work (SPEC-thirdparty TP-14). `THIRD_PARTY_LICENSES` lists it; the release notes link the fork tag as corresponding source (TP-7). | 2026-12-08 |
| 6 | HEVC patents: DeskSafe ships the HEIC decoder like Debian, ImageMagick and GIMP do, as a free, non-commercial project, with a note in the README (section 11). No patent licence is obtained or granted. | 2026-12-08 |
| 7 | HEIC from the iPhone only, with an own HEIF reader in Go and libde265 from an own fork (`phsc84/wazero-libde265`, built with wasi-sdk) as WASM, without libheif: smaller, the untrusted container is parsed in memory-safe Go, one C library less to maintain; other devices are out of scope. | 2026-12-08 |
| 8 | The HEIC tools don't wait for the wazero exception-handling fix (SPEC-thirdparty TP-8a): the libde265 module uses no exception handling (HS-1). | 2026-12-09 |
| 9 | libde265 runs uninterruptible, with cancel checked between tiles (IPERF-3): three times faster, at the cost of at most one tile's delay on cancel. A tile that never finished would keep one worker busy until DeskSafe ends; libde265's loops are bounded by the tile's data, and the module's memory is limited. | 2026-12-09 |
| 10 | The image tools are integrated behind `-experimental` before HS-2/HS-3 (SPEC-gui decision 12), so they can be tried with real photos on Windows. Replaced by SPEC-gui decision 17. | 2026-12-09 |

## 11. README notes

The README gets this section (wording may be adjusted, content not):

> ### Third-party code and patents
>
> DeskSafe is licensed under GPL-3.0. To read HEIC pictures from the iPhone it includes libde265 (LGPL-3.0), compiled to WebAssembly from [phsc84/wazero-libde265](https://github.com/phsc84/wazero-libde265). Licence texts are in `THIRD_PARTY_LICENSES`; the release notes name the exact versions and link their source code.
>
> HEIC pictures use the HEVC (H.265) codec, which may be covered by patents in some countries. DeskSafe is free, non-commercial software and does not grant any patent licence. Whether you need one depends on where you live and how you use the software; that is your responsibility.
>
> Security fixes in the included libraries are shipped in a new DeskSafe release as soon as they are available. Please use the latest release.
