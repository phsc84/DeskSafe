# Specification: DeskSafe audio tools

| | |
|---|---|
| Status | Draft 6 (2026-12-20): phase C implemented behind `-experimental` (Edit tags; ED-9 added, ED-2, ED-6, ED-7 made precise). Draft 5 (2026-12-20): phase B implemented behind `-experimental` (loudness meter, decoders, ReplayGain page; RG-6a and the failures of RG-8 added). Draft 4 (2026-12-20): decoder spike done, go (AS-7); forks `wazero-libflac` and `wazero-mpg123` released and embedded. Draft 3 (2026-12-20): phase A implemented behind `-experimental` (tag engine, section 4, Clean up tags). Draft 2 (2026-12-20): track gain only, defaults confirmed (decisions 8, 9). Draft 1 (2026-12-20). Order: tag engine with Clean up tags (phase A), ReplayGain (phase B, gated by the spike in section 2a), Edit tags (phase C). |
| Builds on | [SPEC-gui.md](SPEC-gui.md): shell, security, dialogs. [SPEC-thirdparty.md](SPEC-thirdparty.md): fork, toolchain, runtime and update rules for libFLAC and mpg123. [SPEC-folders.md](SPEC-folders.md): the scan rules reused by AU-2. |

## 0. How to use this document

Same rules as SPEC-gui section 0: requirement IDs (`AU-1`, `AT-1`, `CL-1`, `RG-1`, `ED-1`, `AS-1`, …) are testable, text wins over wireframes, security (SPEC-gui section 4) is not weakened by anything here.

## 1. Purpose and scope

**Goal:** look after a music collection of MP3 and FLAC files locally, with the metadata features known from foobar2000: clean tags, the right tag types, compact files, ReplayGain, and editing tags of many files at once.

**In scope (v1):** a new category **Audio** with three tools that share one tag engine (section 3) and one way of changing files (section 4):

| Tool | Id | What it does | Phase |
|---|---|---|---|
| Clean up tags | `#tagclean` | Tidies tags by rules, chooses which tag types a file carries, removes padding (foobar2000: *Optimize file layout + minimize file size*) | A |
| ReplayGain | `#replaygain` | Measures loudness and writes track gain and peak per file; can also remove ReplayGain | B |
| Edit tags | `#tags` | Shows and changes the tags of one or many files, including cover art | C |

Unlike the PDF and image tools, **all three change the user's files in place** (decision 2). Section 4 makes that safe: the audio data is never touched, every write is checked before it replaces the original, and the last run can be undone.

The category is shown only with `-experimental` (or `DESKSAFE_EXPERIMENTAL=1`) until its tests with real files are done (section 12).

**Never offered** (decision 9): album gain and true peak.

**Not offered (yet):** other formats (M4A/AAC, Opus, Ogg Vorbis, WAV, WavPack, Ogg FLAC); changing the audio itself (lossless MP3 gain as in MP3Gain, re-encoding FLAC at a higher level, AS-5); tags from file names and file names from tags (a later addition to Rename, SPEC-gui 6.4); online lookups (MusicBrainz, freedb, cover search); playing audio; CUE sheets as separate files.

## 2. Formats

- **AU-1** Files: MP3 (`.mp3`: MPEG-1, MPEG-2 and MPEG-2.5, Layer III; Layer I/II streams named `.mp3` are accepted too) and native FLAC (`.flac`). The format is detected from the content (an ID3v2 header followed by MPEG frames, or `fLaC`), not from the extension; a mismatch ends as a failed row.

## 2a. Decoder spike (gate before phase B)

- **AS-1** Build libFLAC (decoder only) and libmpg123 to WASM with wasi-sdk in `phsc84/wazero-libflac` and `phsc84/wazero-mpg123`, each with the shim of RG-9. Neither library is expected to need setjmp/longjmp, so both are built **without exception handling** and don't depend on SPEC-thirdparty TP-8a; the spike confirms that.
- **AS-2** Correctness in wazero: libFLAC decodes the fork's test files to the same samples as the native `flac -d` and reports matching MD5s; mpg123 decodes the fork's test files to the same samples as the native `mpg123 -s` with the same build options (generic decoder, float output).
- **AS-3** Go if, on the reference PC (Ryzen 5 PRO 3400GE): one hour of CD-quality FLAC decodes in under 30 s and one hour of 320 kbit/s MP3 in under 45 s, in one instance; each module is at most 1 MB; each instance stays under 32 MB of memory.
- **AS-4** Upstream for mpg123: mpg123 is developed in Subversion, not git. The spike settles how TP-1's pinned submodule is replaced: the official release tarball pinned by SHA-256 in `UPSTREAM`, or an official git mirror if there is one. The choice goes into SPEC-thirdparty section 8.
- **AS-5** Not part of the spike: building the libFLAC encoder. It stays possible later (re-encoding, section 1) from the same fork.
- **AS-6** Results go into this document (RG-9 ABI, APERF numbers), and the status changes to Draft 2.
- **AS-7** **Done (2026-12-20), go.** Forks created and released as `v0.1.0`; both builds reproducible (the same SHA-256 locally on Windows and in CI), without patches and without exception handling (AS-1):
  - `wazero-libflac`: libFLAC 1.5.0, decoder only (11 source files), 66 KB. Streams with known samples (16 and 24 bit, mono to 5.1) and the output of the `flac` command at levels 0, 5 and 8 decode exactly, with the MD5 confirmed (AS-2). One hour of CD-quality FLAC: about 14–17 s on a GitHub runner, in one instance.
  - `wazero-mpg123`: mpg123 1.34.1, generic C decoder with float output, 197 KB. MP3s made by lame (CBR 320, VBR V2 with LAME tag, mono, MPEG-2 22.05 kHz) give exactly the original number of samples (gapless) and the values of a native mpg123 built from the same tarball within 2.3·10⁻⁶ of full scale (−113 dB): clang for WebAssembly and gcc for x86 round some float operations differently, which changes a loudness value by far less than 0.001 dB (AS-2). One hour of MP3: about 10–19 s on a GitHub runner.
  - Upstream of mpg123 (AS-4): the release tarball, pinned by SHA-256 in `UPSTREAM.env`, from mpg123.de with the SourceForge mirror as fallback. The weekly check reads mpg123.de for new releases and asks OSV.dev for advisories in the Debian ecosystem, since OSV can't match mpg123 by commit (checked: 1.25.0 lists eight advisories, 1.34.1 none).
  - Neither fork uses CMake or configure: wasi-sdk's `clang` compiles a fixed list of sources with a hand-written `config.h`, so the same script runs in the pinned container and on Windows.
  - Speed on the reference PC is measured with real files in phase B (APERF-4); the runner numbers are well inside AS-3.

## 3. Tag engine (`internal/audiotag`)

Own Go code, no third-party module (decision 4). It reads every tag type that occurs in practice and writes a clean subset.

### 3.1 Reading

- **AT-1** MP3. Of the tags at the end, ID3v1 is looked for last: only its first three letters tell it, `TAG`, and these can be part of another tag, of the `APETAGEX` of an APE tag of 131 bytes or of lyrics (SF-20).
  - ID3v2.2, 2.3 and 2.4 at the start of the file, including several ID3v2 tags in a row (written by broken programs: all are read, the first wins per field, and the file is marked "duplicate tags", with a word that a write makes them one);
  - APEv2 (with or without header) and APEv1 at the end, before an ID3v1 tag. Whether there is a header, as whether an ID3v2.4 tag has a footer, is looked up in the file: what the tag says of it can be wrong, and 32 bytes of the audio would count as its header (SF-33);
  - Lyrics3 v1/v2 before an ID3v1 tag (only detected: *Clean up tags* removes it, the other tools keep it byte for byte, SF-22);
  - ID3v1 and ID3v1.1 (the last 128 bytes);
  - an ID3v2.4 tag with footer at the end (rare; read).
- **AT-2** ID3v2 details: tag-level unsynchronisation (v2.2/2.3) and frame-level unsynchronisation (v2.4) are undone; zlib-compressed frames are decompressed (standard library); the extended header is skipped; encrypted frames can't be read and are carried over unchanged; v2.2's three-letter frames are mapped to their v2.3/2.4 names. A v2.2 tag that is compressed as a whole (never defined) is "damaged": a write would remove what can't be read (SF-4). A tag or frame that says it is unsynchronised but holds `FF` followed by `E0` or more isn't, and is read as it is (SF-32). Frame sizes of v2.4 that iTunes and others wrote as plain numbers are recognised by what follows the frame: another frame, or nothing but zeros up to the end of the tag (SF-31). Anything else behind the last frame is ignored, and the row says that it goes when the file is written.
- **AT-3** FLAC: the `fLaC` marker and all metadata blocks (STREAMINFO, PADDING, APPLICATION, SEEKTABLE, VORBIS_COMMENT, CUESHEET, PICTURE). An ID3v2 tag before `fLaC` and ID3v1/APEv2 at the end (written by some programs, not allowed by the format) are read too, so their fields aren't lost when they are removed (AT-12). Several VORBIS_COMMENT blocks (not allowed) are read in order and merged; what two of them say alike counts once (SF-36).
- **AT-4** Text: ID3v2 encodings 0 to 3; encoding 0 ("Latin-1") and ID3v1 are decoded as Windows-1252, which is what Windows programs really wrote; UTF-16 without a BOM is read as little-endian in v2.2/2.3. Vorbis comments and APEv2 are UTF-8; invalid UTF-8 is shown with U+FFFD and marked on the row, and the raw bytes are kept as long as the field isn't changed (AT-11). Text in other code pages (e.g. Cyrillic written as "Latin-1") can't be detected reliably and is shown as it is.
- **AT-5** Bounds: every size and offset is checked against the file size before it is read; nothing is read outside the file; a tag whose size doesn't fit, or one with more in it than it says (items of an APE tag, SF-21; comments, or data behind a picture, in a FLAC block, SF-34; music in an ID3v2 tag that says it is larger than it is, SF-44), is "damaged" and its file ends as a failed row, never a crash. A read that fails (network, drive) fails the file, too: it never counts as "no tag there". No recursion (as IM-4c). Limits: ID3v2 tag 256 MB (the format's maximum), APEv2 tag 16 MB, all metadata of one file 512 MB.

### 3.2 The audio region

- **AT-6** The **audio region** of a file is everything that isn't metadata, and it is never changed:
  - MP3: from the end of the leading ID3v2 tag(s) to the start of the trailing tags (APE, Lyrics3, ID3v1, v2.4 footer tag). It includes the Xing/Info/VBRI frame with the LAME tag (gapless information) and any junk bytes before the first frame.
  - FLAC: the audio frames after the last metadata block, plus STREAMINFO, SEEKTABLE, CUESHEET and APPLICATION blocks and those of a type that DeskSafe doesn't know (SF-23), which are carried over byte for byte (only their order may change, AT-10).
- **AT-7** Before a file is changed, the engine computes the SHA-256 of its audio region; the write is accepted only when the new file's audio region has the same hash (AU-6).

### 3.3 The field model

- **AT-8** Fields are named as in Vorbis comments and foobar2000 (upper case, multiple values allowed). Mapping:

  | Field | ID3v2.4 | ID3v2.3 | APEv2 |
  |---|---|---|---|
  | TITLE | TIT2 | TIT2 | Title |
  | ARTIST | TPE1 | TPE1 | Artist |
  | ALBUM | TALB | TALB | Album |
  | ALBUM ARTIST | TPE2 | TPE2 | Album Artist |
  | DATE | TDRC | TYER (+ TDAT) | Year |
  | TRACKNUMBER, TOTALTRACKS | TRCK `n/m` | TRCK `n/m` | Track `n/m` |
  | DISCNUMBER, TOTALDISCS | TPOS `n/m` | TPOS `n/m` | Disc `n/m` |
  | GENRE | TCON | TCON | Genre |
  | COMPOSER | TCOM | TCOM | Composer |
  | COMMENT | COMM (empty description) | COMM | Comment |
  | LYRICS | USLT | USLT | Lyrics |
  | PUBLISHER | TPUB | TPUB | Publisher |
  | COPYRIGHT | TCOP | TCOP | Copyright |
  | ENCODED BY | TENC | TENC | — |
  | ISRC | TSRC | TSRC | ISRC |
  | BPM | TBPM | TBPM | BPM |
  | COMPILATION | TCMP | TCMP | Compilation |
  | REPLAYGAIN_TRACK_GAIN etc. | TXXX:REPLAYGAIN_… | TXXX:REPLAYGAIN_… | REPLAYGAIN_… |
  | any other NAME | TXXX:NAME | TXXX:NAME | NAME |

  The complete table, with the less common frames, lives in `internal/audiotag` and is tested both ways. Numeric ID3 genres (`(17)`, `17`) are read as their names; other brackets belong to the name (SF-65). ID3v1 fields are only TITLE, ARTIST, ALBUM, DATE, COMMENT, TRACKNUMBER and GENRE.
- **AT-9** Multiple values: Vorbis comments repeat the field; ID3v2.4 separates values with a null character; APEv2 too. ID3v2.3 has no multiple values: they are written joined with `; `, and when read, a v2.3 value is never split (`AC/DC` stays one value).
- **AT-9a** Pictures: FLAC PICTURE blocks and ID3v2 APIC frames, with type (front cover, back cover, …), MIME type and description. Pictures in APEv2 (`Cover Art (Front)`) are read and turned into the main tag's picture format when the APEv2 tag is removed or a new ID3v2 tag is written; an APEv2 tag that stays keeps its own. A FLAC PICTURE block can hold at most 16 MB (format limit); a larger picture is refused when added (ED-6).

### 3.4 Writing

- **AT-10** Written tag types:
  - MP3: one ID3v2 tag at the start, **version 2.4** (default) or **2.3** (AU-8), text as UTF-8 (v2.4) or as ISO-8859-1 where it fits, otherwise UTF-16 with BOM (v2.3); never unsynchronised, compressed or with an extended header. Optional: an APEv2 tag at the end, an ID3v1.1 tag at the very end (truncated to its 30-byte fields).
  - FLAC: only native metadata blocks, in this order: STREAMINFO, SEEKTABLE, VORBIS_COMMENT, CUESHEET, APPLICATION, unknown ones, PICTURE, PADDING. The vendor string of the Vorbis comment is kept (it names the encoder).
- **AT-11** What a run doesn't change stays as it was: frames and fields that aren't touched are copied byte for byte when the tag type and version stay the same, including frames DeskSafe doesn't know (PRIV, GEOB, POPM, …) and those that DeskSafe would write differently: a field in two frames (TPE2 and TXXX:ALBUM ARTIST), several values in v2.3, genres by number, a TDAT without a year. When two frames say the same of a field, it has the value once; when the field changes, it is written once. When the ID3v2 version changes, the frames that differ between v2.3 and v2.4 (TDRC ↔ TYER/TDAT, TDOR ↔ TORY) are converted, and so are the frames inside chapters (CHAP, CTOC). Frames that only one version has (TIME, IPLS, EQUA, …; TIPL, TMCL, TDEN, …) and encrypted frames can't be converted and are left out; the preview names them (CL-6). All others are copied; their texts get an encoding that v2.3 has when that is written (SF-37). In an APEv2 tag, untouched items are copied with their key, order and flags; in an ID3v1 tag, untouched fields with their bytes.
- **AT-12** On every write, FLAC files lose ID3 and APE tags (AT-3), after their fields have been merged into the Vorbis comment (fields that already exist there win). This matches foobar2000.
- **AT-13** Padding after writing: **Standard** (default: FLAC 4 KB PADDING block, ID3v2 4 KB padding), **Keep** (the file's current amount, as long as it is at most 1 MB) or **None** (smallest file, CL-5).
- **AT-14** Reading a tag the engine has just written gives exactly the intended fields and pictures (round trip); tested for every tag type and version (section 12).

## 4. Changing files (shared by the three tools)

- **AU-2** Lists: **Add files…** (Open dialog with multiple selection, filter "Audio (*.mp3;*.flac)" and "All files (*.*)") and **Add folder…** (folder picker with multiple selection). An added folder contributes every `.mp3` and `.flac` in it, on all levels, with SPEC-folders FR-2's rules: links, junctions and mount points are neither listed nor followed; hidden and system files and names starting with a dot are skipped. At most 20,000 files per list; the same file is listed once. Files and folders dropped on the page are added the same way. A subfolder that can't be read is on the list as a failed row with the reason (SF-5).
- **AU-3** Only the files on the list of an audio page are changed, and only by a button of that page (SPEC-gui SEC-6).
- **AU-4** Each changed file is written as a whole new file in the same folder, under a hidden temporary name (`.<name>.desksafe-tmp`), never by writing into the original. Writing into existing padding, as some taggers do to save time, isn't used: it can't be checked before it takes effect, and a crash in the middle would damage the file.
- **AU-5** Before the new file replaces the original, it is read back and checked:
  - the audio region has the original's hash (AT-7);
  - the tags read back are exactly the intended ones (AT-14);
  - for FLAC, STREAMINFO is unchanged.

  A failed check deletes the temporary file, leaves the original unchanged and fails the row ("check failed: …").
- **AU-6** While a file is processed, Windows lets no other program write to it, rename or delete it; a file that a program has open for writing is "in use" (AU-10). Size and time alone don't show every change: FAT and exFAT keep times in steps, and some programs set the time back (SF-18). The original is replaced with `ReplaceFileW` (Windows), which keeps its creation time, attributes, permissions and alternate data streams; where it fails (some network shares), `MoveFileExW` with `MOVEFILE_REPLACE_EXISTING` is used, and the creation time is copied (as FR-7a). A crash at any moment leaves either the original or the checked new file, plus at most a hidden temporary file, which the next run deletes (it matches AU-4's name and belongs to a listed file). In one rare case Windows has already removed the original when the new file can't get its name (error 1177, e.g. while a virus scanner has it open). DeskSafe then tries again for 1 s; if that fails too, it keeps the new file, as `name-new.ext` or under its temporary name, and says where it is. The only copy is never deleted. When the drive or share goes away while a file is replaced, the error says so, and the new file isn't deleted either (SF-5).
- **AU-7** The modification time is set to the time of the change (default), so that music players and backups (RestoreSafe) see that the file changed. Option **Keep modification date**, off by default, on each of the three pages.
- **AU-8** Settings shared by the three tools, under **Tag options** (a small panel, remembered in `settings.json`):
  - MP3 tag version: **ID3v2.4** (default) or **ID3v2.3** (for older car radios and players);
  - **Also write APEv2 to MP3**: off by default (foobar2000 writes it by default; most other programs don't read it);
  - **Also write ID3v1 to MP3**: off by default;
  - Padding: AT-13.

  A run applies these to every file it writes; Clean up tags can additionally convert files that are otherwise unchanged (CL-4).
- **AU-9** Undo: before a run changes a file, its metadata (everything outside the audio region) is saved in DeskSafe's temporary folder (SEC-7). **Undo** writes it back around the file's current audio region, through AU-4 to AU-6, so the file is byte for byte as before. It is available for the last run of each tool, until the next run of that tool, until Clear, and while DeskSafe runs. Files changed since, by others or with another tool of DeskSafe, are skipped with a reason; besides size and modification time, the content is compared with what the run wrote, since a change can keep both (SF-19). Files that can't be restored for another reason (in use, drive gone) can be undone again. Files renamed with DeskSafe since are found under their new name. If the saved metadata of one run would exceed 2 GB (many large cover pictures), the confirmation says that Undo isn't available for this run.
- **AU-10** Files that can't be written fail with a reason, and the run goes on (as IM-12): read-only ("read-only file", no option to override in v1), in use by another program ("in use, e.g. by a music player"), and otherwise as SPEC-gui UI-5c.
- **AU-11** Up to `min(NumCPU, 4)` files are processed at the same time (as IM-13). A run can be cancelled: files already finished stay changed; files being processed stay as they were (their temporary files are deleted).
- **AU-12** While a run is going, Windows is kept from sleeping (FR-18).

## 5. Interface

### 5.0 Common to the three pages

```
 All tools › Audio
 Clean up tags
 Tidy tags, choose tag types and make files smaller. Nothing changes until you press Clean up.
 ( tool options )                                                    ‹Tag options›
 ┌ card ───────────────────────────────────────────────────────────┐  [ Add files…  ]
 │ # │ File                │ Format │ Tags          │ Size  │ Result │  [ Add folder… ]
 │ 1 │ 01 Intro.mp3        │ MP3    │ ID3v2.3 · APE │ 8.1 MB│        │  [ Remove ]
 │ 2 │ 02 Song.flac        │ FLAC   │ Vorbis · ID3v1│ 31 MB │        │  [ Clear  ]
 └─────────────────────────────────────────────────────────────────┘  [ Undo   ]
 2 files · 39.1 MB · 2 to change                ☐ Keep modification date  [[ Clean up ]]
 ███████████░░░░░░  1 of 2 · 02 Song.flac
 (ok) 2 changed · 39.1 MB → 39.0 MB · 0.4 s                         ‹Show in Explorer›
```

- **AU-13** Rows: `# · File · Format · Tags · Size · Result · Folder`. *Tags* lists the tag types found (e.g. `ID3v2.3 · APE · ID3v1`, `Vorbis · ID3v2`), with a warning mark for damaged, duplicate or illegal tags (tooltip: what was found). Unreadable files are listed with their error and skipped.
- **AU-14** After a run, *Result* shows what happened per row (e.g. "changed · −12 KB", "unchanged", the error); the summary line shows `k changed · before → after · duration`, plus ` · m failed` (tooltip lists files and errors). **Only problems** filters the list. *Show in Explorer* opens the first changed file's folder with it selected.
- **AU-15** During a run: progress bar with `done of total · current file`, **Cancel** (AU-11); the rest of the page is disabled (UI-6). Lists of thousands of files are virtualised (rows drawn only where visible).
- **AU-16** Shortcuts as UI-3: `Ctrl+O` Add files…, `Ctrl+S` the primary action, `Del` remove, `Esc` cancel a run; access keys on every control.

### 5.1 Clean up tags

- **CL-1** Rules, each a checkbox (default in brackets), applied to every field of every tag in the file:
  - Trim spaces at the start and end of values (on);
  - Remove empty fields and empty values (on);
  - Remove repeated identical values within a field (on);
  - Standard field names (on): known aliases become the names of AT-8 (`YEAR` → DATE, `TRACKTOTAL` → TOTALTRACKS, `DISCTOTAL` → TOTALDISCS, `ALBUMARTIST`, `ALBUM_ARTIST` → ALBUM ARTIST, …); lower-case Vorbis names become upper case;
  - Split track and disc numbers (on): a Vorbis TRACKNUMBER `3/12` becomes TRACKNUMBER 3 and TOTALTRACKS 12 (the same for discs); in ID3v2 the `n/m` form stays (AT-8); a field with several values stays as it is;
  - Merge duplicate tags (always): several ID3v2 tags or several Vorbis comment blocks become one (AT-1, AT-3).
- **CL-2** **Remove these fields:** a text field with field names separated by commas (empty by default), e.g. `COMMENT, ENCODED BY`; the page proposes a few common ones as buttons. Two more checkboxes, off by default: **Remove pictures** and **Remove unknown binary frames** (PRIV, GEOB, …; these can hold data of other programs such as play counts, so they are kept unless asked).
- **CL-3** Tag types, MP3: **ID3v2** is always written (version from AU-8). **APEv2**: *Merge into ID3v2 and remove* (default) / *Keep* (also updated) / *Write* (as AU-8). **ID3v1**: *Remove* (default) / *Write*. **Lyrics3** is always removed. Before an APE or ID3v1 tag is removed, its fields are merged into ID3v2; fields that already exist there win, unless they are empty (SF-35), and conflicts with different values are listed in the preview (CL-6). FLAC: always AT-12.
- **CL-4** **Convert ID3v2 to the chosen version** (on): files whose ID3v2 has a different version than AU-8 are converted, even if no rule changes a field.
- **CL-5** **Smallest file** (off): padding *None* (AT-13) for this run, whatever the Tag options say; with FLAC, the metadata blocks are also put in AT-10's order. Together with the rules this is foobar2000's *Optimize file layout + minimize file size*. The page explains the trade-off: "Without padding, every later tag change rewrites the whole file. On local disks that takes a moment; on the NAS it takes longer."
- **CL-6** Preview: as soon as files are listed and whenever an option changes, DeskSafe works out per file what would change, without writing (beside the window, API-5: a newer preview replaces it). The rows show `k changes` (after the run: the size difference); selecting a row shows the list: `ARTIST: "Beatles " → "Beatles"`, `TRACKNUMBER: "3/12" → 3, TOTALTRACKS: 12`, `APEv2 removed (fields merged)`, `conflict: ALBUM "Help" (ID3v2) vs "Help!" (APE), ID3v2 kept`, `padding 64 KB → 0`. Whatever the new tags can't hold is named, too: `TIPL removed (the new tag can't hold it)`, `DATE: "2020-05" → "2020" (the new tag can't hold it otherwise)`, `conflict: APE has another picture than ID3v2.4, ID3v2.4 kept` (SF-3); for a frame in a chapter with the chapter's: `CHAP TSST removed` (SF-24). A track or disc number with several values has only the first one read, which the row says. Files with nothing to change are marked *unchanged* and aren't written. The preview is the confirmation, as with Rename (RN-9); **Clean up** (Ctrl+S) starts the run.
- **CL-7** **Clean up** changes the selected files, or all files of the list if none is selected (SF-94); the preview always covers all. The line below the list counts what will be changed and says so (`1 to change · only the 2 selected`). After a run, files that weren't part of it, or that a cancel left out, keep their preview and can be cleaned next.

### 5.2 ReplayGain

- **RG-1** Actions: **Scan and write** (primary) and **Remove ReplayGain**, which deletes the REPLAYGAIN_* fields and the older ID3v2 frames RVA2 and RGAD. The iTunes `iTunNORM` comment (Sound Check) belongs to iTunes and isn't touched.
- **RG-1a** Both actions change the selected files, or all files of the list if none is selected (SF-93). The line below the list says so (`only the 2 selected`). If only files that can't be read are selected, both buttons are disabled.
- **RG-2** Track gain only, per file (decision 9): every file is measured on its own; there is no album gain and no grouping of files. Option **Skip files that already have ReplayGain** (off): files with REPLAYGAIN_TRACK_GAIN are left out.
- **RG-3** Loudness: ITU-R BS.1770-4 integrated loudness with the EBU R128 gating (400 ms blocks with 75 % overlap, absolute gate −70 LUFS, relative gate −10 LU), K-weighting filters computed for the file's sample rate, channel weights 1.0 for left, right and centre, 1.41 for the surround channels, LFE left out. Own Go code in `internal/loudness` (decision 6).
- **RG-4** Reference −18 LUFS (ReplayGain 2.0, as foobar2000). Gain = −18 − loudness, written with two decimals as `-7.23 dB` (a positive gain without a sign, `2.10 dB`; `-0.00` is written `0.00`; whether foobar2000 writes a `+` is checked in the real-file test, section 12). Peak: the largest absolute sample value (sample peak, as foobar2000's default), written with six decimals as `0.987654`; it can be above 1. True peak isn't offered (decision 9).
- **RG-5** Mono: one channel with weight 1.0, as BS.1770. If foobar2000 treats mono differently (checked with the reference set, RG-12), DeskSafe follows foobar2000 and this text is changed.
- **RG-6** Written fields: REPLAYGAIN_TRACK_GAIN and REPLAYGAIN_TRACK_PEAK. FLAC: Vorbis comment. MP3: ID3v2 `TXXX` with the upper-case names (as foobar2000), and in an APEv2 tag too if the file has one or AU-8 asks for one. REPLAYGAIN_ALBUM_* fields written by other programs are left as they are by *Scan and write* and removed by *Remove ReplayGain*. A file that already holds exactly the measured values (and whose tags need no other change) isn't written.
- **RG-6a** Tag types: both actions change only ReplayGain. A file keeps its tag types and its ID3v2 version (2.3 or 2.4; 2.2 becomes 2.3, which has all its frames, SF-45); the Tag options (AU-8) decide only what a file doesn't have yet (the version of a new ID3v2 tag, an APEv2 or ID3v1 tag to add) and the padding. Each tag keeps its own values: where the tags of an MP3 don't agree, only ReplayGain changes in each, and nothing moves from one to the other (SF-2). Only a tag that is new gets the content of the others. Converting and removing tag types is the job of Clean up tags. FLAC files lose ID3 and APE tags on every write all the same (AT-12).
- **RG-7** Decoding: MP3 through libmpg123 with gapless playback (the encoder delay and padding from the LAME tag are left out, as players do); FLAC through libFLAC. Both run as WASM reactors from DeskSafe's own forks (SPEC-thirdparty section 8). A file that can't be decoded fails with mpg123's or libFLAC's message.
- **RG-8** FLAC integrity: libFLAC checks the MD5 of the decoded audio against STREAMINFO. A mismatch fails the row ("audio data damaged: MD5 mismatch"), and nothing is written to that file. Files without an MD5 (all zeros) are marked "no MD5 to check". Frames libFLAC reports as damaged (lost sync, CRC mismatch) fail the row too ("audio data damaged: k damaged frames"), also without an MD5. mpg123 skips damaged MP3 frames and resynchronises without reporting them (AS-7), so MP3 rows get no such warning. A file that is silent or shorter than one 400 ms block has no loudness and fails with "silent or shorter than 0.4 s: nothing to measure"; nothing is written.
- **RG-9** Interface to the modules (shim **ABI 1**, the same for both; confirmed by the spike, AS-7):
  - Go passes only what the decoder needs: for MP3 the audio region (AT-6), so mpg123 never parses tags; for FLAC `fLaC`, STREAMINFO (marked as the last block) and the audio frames, so libFLAC never parses pictures or comments;
  - the module reads the data through one imported host function, `env.ds_read(ptr, len) → n` (0 at the end, −1 on error or cancel); no seeking;
  - exports: `ds_abi_version()`; `ds_open() → status`; `ds_info() → ptr` to 24 bytes (sample rate, channels, bits per sample, MD5 present, total samples per channel if known); `ds_decode() → frames` of the next block (one FLAC block or MPEG frame), interleaved float32 at `ds_buffer()`, nominally in [−1, 1], MP3 may exceed it; `ds_errors()` (libFLAC: damaged frames; mpg123: always 0); `ds_error()` (message); `ds_close() → status` (libFLAC: MD5 OK, mismatch or none; mpg123: none). `ds_close` frees everything, so one instance can decode many files;
  - `internal/wasmrt` gets support for host functions (the `env` module, `Options.HostFunctions`), which the image and PDF modules didn't need. `ds_read` finds the stream of its instance through the context of the call into the module, so one compiled module serves the parallel decodes of AU-11; each file gets a fresh instance;
  - the module has no file system (TP-9) and a memory limit of 32 MB; it runs uninterruptible (TP-8), and a cancel reaches it within one `ds_read`, which returns −1.
- **RG-10** Results: the rows show track gain and track peak (and *Result*); the list can be sorted by them (a click on the column header; again reverses; files without values last). Before a run the columns show the values the files already have. *Result* says `written`, `unchanged (same values)`, `skipped: has ReplayGain`, `removed`, `no ReplayGain` or the error; the panel below the list shows the selected file's values and notes. The values are written only after a file has been fully decoded; a cancel discards the files being measured.
- **RG-11** Speed: files are decoded in parallel (AU-11).
- **RG-12** Accuracy, checked with a reference set of the user's files measured in foobar2000 2.x (section 12): FLAC track gain identical when rounded to two decimals, peak within 0.000001; MP3 gain within ±0.02 dB and peak within 0.001 (decoders may differ slightly). Synthetic tests against EBU Tech 3341 (e.g. a 1 kHz stereo sine at −23 dBFS per channel measures −23.0 ±0.1 LUFS) run in CI.

### 5.3 Edit tags

```
 All tools › Audio
 Edit tags
 ┌ Files ────────────────────────────────────────────┐ ┌ 3 files selected ───────────────┐
 │ # │ File            │ Title     │ Artist  │ Album  │ │ Title         ‹multiple values› │
 │ 1 │ 01 Intro.mp3    │ Intro     │ Beatles │ Help!  │ │ Artist        Beatles           │
 │ 2 │ 02 Song.flac    │ Song      │ Beatles │ Help!  │ │ Album         Help!             │
 │ 3 │ 03 Other.flac   │ Other     │ Beatles │ Help!  │ │ Album artist                    │
 └───────────────────────────────────────────────────┘ │ Date          1965              │
 [ Add files… ] [ Add folder… ] [ Remove ] [ Clear ]   │ Track  ‹multiple› of 14         │
                                                       │ Genre         Rock              │
                                                       │ + Add field                     │
                                                       │ ┌─────┐ Front cover 600×600 JPEG│
                                                       │ │cover│ [Replace…] [Remove]     │
                                                       │ └─────┘ [Save as…]              │
                                                       └─────────────────────────────────┘
 3 files · 2 changed, not saved             [ Number tracks ] [ Undo ]  [[ Save ]]
```

- **ED-1** The list shows `# · File · Title · Artist · Album · Track · Date · Folder`, sortable by each column; changed, unsaved rows are marked.
- **ED-2** The panel shows the fields of the selected files: first the standard fields of AT-8 (Title, Artist, Album, Album artist, Date, Track/Total, Disc/Total, Genre, Composer, Comment), then every other field the selection has. A field that differs between the selected files shows ‹multiple values›; leaving it so keeps each file's value, typing replaces it in all of them; emptying it removes the field. Multiple values of one file are shown separated by `; ` and typed the same way. The panel is below the list (the list needs the width; text wins over the wireframe). A ‹multiple values› field that was typed into and emptied again is untouched again: each file keeps its value; ✕ removes a field.
- **ED-3** **+ Add field** adds a field by name (letters, digits, space, `_`; upper case; at most 64 characters) to all selected files. A ✕ next to a field removes it from all of them.
- **ED-4** Hints, which never block saving: a DATE in an unusual form or that ID3v2.3 can't hold; a track or disc number that isn't a number warns; a value that doesn't fit into ID3v1 (when written, AU-8) warns that it will be truncated there. As built: a DATE in another form warns "Use YYYY, YYYY-MM or YYYY-MM-DD"; `YYYY-MM` warns "ID3v2.3 keeps only the year" when an MP3 with ID3v2.3 is selected (a whole date has its place there, SF-61); ID3v1 limits are 30 bytes (28 for COMMENT) and apply to MP3s that have or will get ID3v1.
- **ED-5** **Number tracks** sets TRACKNUMBER 1, 2, … in list order for the selected files, and TOTALTRACKS to their count (option in a small dialog).
- **ED-6** Cover art: the panel shows the front cover (or the first picture) of the selection, ‹multiple values› if it differs. **Replace…** (Open dialog "Pictures (*.jpg;*.jpeg;*.png)" for one file; the content must be JPEG or PNG, at most 16 MB, AT-9a; its size in pixels goes into the FLAC PICTURE block) sets it as front cover in all selected files; **Remove** removes all pictures; **Save as…** writes the shown picture to a file (Save dialog for JPEG or PNG, proposing `<file name> - Front cover.jpg` in the audio file's folder; the dialog asks before overwriting). Other picture types (back cover, …) are listed by type and can be removed one by one..
- **ED-7** **Save** (Ctrl+S) writes all changed files through section 4, then shows the result per row (AU-14). Changes that aren't saved are kept while DeskSafe runs; they also stay when you go to another page. Closing the window and **Clear** ask first ("k files have unsaved changes."), with **Keep editing** as the default.
- **ED-8** Editing doesn't change other fields: only the fields edited are written anew; everything else follows AT-11, in each tag of the file by itself (SF-2).
- **ED-9** Tag types: as RG-6a, a file keeps its tag types and its ID3v2 version; the Tag options decide only tags that have to be added, and the padding. Undo is the tool's own (`{tool: "tags"}`).

## 6. Packages

| Package | Role |
|---|---|
| `internal/audiotag` | Reading and writing ID3v1, ID3v2.2–2.4, APEv1/v2, Lyrics3 (detection), FLAC metadata and Vorbis comments; field model and mapping (AT-8); audio region and its hash (AT-6, AT-7); bounds checks (AT-5) |
| `internal/audiotag/audiotest` | Writes small MP3 files (valid frame headers with silent frames) and FLAC files (from the fork's test files) with given tags, for the tests; not used by the exe |
| `internal/loudness` | BS.1770 / EBU R128: K-weighting, gating, sample peak (RG-3, RG-4) |
| `internal/audiodec` | Decoders through `internal/wasmrt`: the ABI 1 shim calls, the `ds_read` host function, cancel (RG-9) |
| `third_party/libflac`, `third_party/mpg123` | Embedded `libflac.wasm` and `mpg123.wasm`, `VERSION`, `SHA256SUMS`, licences (SPEC-thirdparty TP-5) |
| `internal/audio` | The three tools: listing (AU-2), Clean up rules and preview, ReplayGain runs, editor changes, writing and checking (AU-4 to AU-6), Undo store (AU-9), batch engine |
| `internal/fsutil` | New `ReplaceFile` (AU-6) beside `WriteAtomic` and `RenameNoReplace` |
| `internal/core` (`audio.go`) | Listing, preview, runs with progress, the Undo store of each page, covers |
| `internal/app` (`audio.go`, `tags.go`) | The three pages: list with sortable columns, panel, Tag options, runs, Undo |

## 7. Size and performance

- **APERF-1** Exe size: both modules together at most 1.5 MB (AS-3), measured 263 KB; the Go packages add about 1 MB.
- **APERF-2** Listing: 20,000 files are listed with their tag summary (AU-13) in under 60 s on a local SSD; only the metadata is read, never the audio.
- **APERF-3** Writing a file costs one full copy of it (AU-4); a 30 MB FLAC on a local SSD takes well under 1 s. Free space for `min(NumCPU, 4)` such copies is needed in the files' folders.
- **APERF-4** ReplayGain on the reference PC: 60 minutes of FLAC in under 15 s with four files at a time, the same as MP3 in under 25 s. Numbers from the spike (AS-3) replace these targets. Measured on the reference PC (2026-12-20, `BenchmarkFLAC`, synthetic CD-quality FLAC with uncompressed frames): decoding and measuring take about 21 s per hour in one instance, so about 6 s with four at a time; the loudness meter alone takes 2.4 s per hour (`BenchmarkHour`). MP3 is measured with real files in the user's test (section 12).
- **APERF-5** Memory: tags and pictures of one file are held in memory while it is written (at most AT-5's 512 MB, in practice a few MB); decoded audio is streamed through the loudness meter in blocks, never held as a whole.

## 8. Security

- **AU-17** Untrusted input: audio files from anywhere. Tags are parsed only by memory-safe Go (AT-5); decoders run in the WASM sandbox and see only the audio data (RG-9). Fuzz targets for the MP3 and FLAC parsers (section 12).
- **AU-18** Only files listed on an audio page are changed, and only by the three tools (AU-3). Nothing is written outside the listed file's folder (temporary file and replacement in the same folder), except Undo data in the temp folder (AR-6a).

## 9. Licences

DeskSafe is GPL-3.0. libFLAC is BSD-3-Clause (Xiph.Org; only the library is built, not the GPL command-line tools). libmpg123 is LGPL-2.1, which allows combining with a GPL-3.0 work. Both are listed in `THIRD_PARTY_LICENSES`; the release notes link the fork tags (TP-7). MP3 and FLAC are free of patents (the MP3 patents expired in 2017).

## 11. Implementation phases

| Phase | Content | Gate |
|---|---|---|
| A ✅ | `internal/audiotag` (all reading, writing, round trip, fuzzing), section 4 (writing, checking, replacing, Undo), Clean up tags with preview, Tag options, list and page | — |
| B0 ✅ | Spike AS-1 to AS-7: forks `wazero-libflac` and `wazero-mpg123` with CI, releases, embedding | Go/no-go AS-3: go (2026-12-20) |
| B ✅ | `internal/loudness` with EBU Tech 3341 tests, `internal/audiodec`, ReplayGain page (done 2026-12-20) | B0 go |
| C ✅ | Edit tags with pictures and Number tracks (done 2026-12-20) | A done |
| Test | Real-file tests by the user, once, at the end (section 12, added to GUIDE-test.md) | A, B, C done |

## 12. Test plan

- **Unit tests (`internal/audiotag`):** every tag type and version read and written; unsynchronisation, compressed frames, v2.2, extended header, footer tag; several ID3v2 tags; ID3 and APE inside FLAC; damaged sizes and truncated files (failed row, no read outside the file); Windows-1252, UTF-16 with and without BOM, invalid UTF-8; the mapping table both ways; v2.3 ↔ v2.4 conversion; multiple values; pictures; padding variants; unknown frames carried over byte for byte (AT-11); round trip (AT-14); the audio region's hash unchanged after every kind of write.
- **Fuzzing:** `FuzzParseMP3` and `FuzzParseFLAC`, each at least one hour without a panic or an out-of-range read before release (as HS-4); CI runs them for 60 s.
- **Interoperability in CI:** files written by DeskSafe are read with `metaflac --list` and mutagen (`mutagen-inspect`), and decoded with `flac -t` and FFmpeg without errors; the fields must match.
- **Section 4:** a failing check leaves the original unchanged; a simulated crash after the temporary file and after the replacement; a read-only file; a file held open by another process (Windows); creation time, attributes and alternate data streams kept (Windows); *Keep modification date*; Undo restores byte for byte; Undo skips a file changed since; cancel.
- **Clean up tags:** each rule; tag type choices with merging and conflicts; the preview matches what the run then does; unchanged files aren't written.
- **ReplayGain:** EBU Tech 3341 signals (synthetic, generated in the test) for loudness and gating; 44.1, 48 and 96 kHz; mono, stereo, 5.1; MD5 mismatch; a trap in a module ends as a failed row (as the libde265 test); cancel inside a file and inside an album.
- **Edit tags:** ‹multiple values› kept and replaced, fields added and removed, pictures replaced, removed and saved, Number tracks, unsaved-changes prompt (`internal/app`).
- **Real files (user, once at the end, on copies):** a few hundred of your own MP3s and FLACs, including old ones from different programs (iTunes, Windows Media Player, EAC, Mp3tag, foobar2000) and some known to be messy; the track gain and peak of 20 of them (one mono file among them) measured in foobar2000 2.x, exported as a list (RG-12). These files are never committed to a repository (copyright). Compare also how foobar2000 writes a positive gain (with or without `+`, RG-4) and the values DeskSafe writes for the same files.
- **Manual check on Windows 11:** after Clean up and Edit tags, Explorer's Details view and the Properties dialog show title, artist, album and track of v2.4 and v2.3 MP3s and of FLACs; foobar2000 shows the same fields and the same ReplayGain; a second program (e.g. Mp3tag or MusicBee) reads them too; files still play gaplessly.

## 13. Decisions

| # | Decision | Date |
|---|---|---|
| 1 | Order: tag engine with Clean up tags, then ReplayGain, then Edit tags. | 2026-12-20 |
| 2 | The audio tools change the originals in place, which the PDF and image tools never do; made safe by section 4: audio region never changed and checked by hash, new file checked before it replaces the original, Undo for the last run. | 2026-12-20 |
| 3 | No small third-party libraries that may stop being maintained (go-mp3, minimp3, mewkiz/flac, Go tag libraries): own Go code, or large, long-maintained C libraries as own WASM forks. | 2026-12-20 |
| 4 | Tags for all formats in own Go code (`internal/audiotag`), FLAC included, although libFLAC also has a metadata API: one engine for both formats, untrusted metadata parsed only in memory-safe Go, one check for both. | 2026-12-20 |
| 5 | Decoding through own forks of libFLAC (`wazero-libflac`) and libmpg123 (`wazero-mpg123`), the same pattern for both formats. libFLAC also brings the encoder for a later re-encoding feature. | 2026-12-20 |
| 6 | Loudness (BS.1770 / EBU R128) in own Go code instead of libebur128: small, precisely specified, testable with EBU Tech 3341. | 2026-12-20 |
| 7 | Always a full new file per write (AU-4), never writing into padding: slower for large files, but every change is checked before it takes effect and a crash can't damage a file. | 2026-12-20 |
| 8 | Defaults confirmed by the user: ID3v2.4 without APEv2 and ID3v1 for MP3 (AU-8); modification time updated (AU-7); sample peak (RG-4). | 2026-12-20 |
| 9 | ReplayGain is track gain per file only: no album gain and no true peak, now or later (user, 2026-12-20). | 2026-12-20 |
