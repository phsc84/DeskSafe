# desksafe: quality report

Written by `go tool quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 3 (Proven).** The goal is level 3. Measured 2027-01-02 at `e721029`.

## Conditions

| Level | Condition | Target | Now | State |
|---|---|---|---|---|
| 1 | Findings of gofmt | 0 | 0 | met |
| 1 | Findings of vet | 0 | 0 | met |
| 1 | Findings of staticcheck | 0 | 0 | met |
| 1 | Findings of govulncheck | 0 | 0 | met |
| 1 | Findings of deadcode | 0 | 0 | met |
| 1 | Findings of tests | 0 | 0 | met |
| 1 | Checks run before every merge | yes | CI on every pull request into `main`; the same jobs with `go tool ci` on the PC | met |
| 2 | Functions with a complexity over 20 | 0 without a reason | 0, and 2 with a reason | met |
| 2 | Functions over 100 lines | 0 without a reason | 0, and 1 with a reason | met |
| 2 | Files over 500 lines | 0 without a reason | 0 | met |
| 2 | Test coverage of the program | 75 % | 90.7 % | met |
| 2 | Critical packages with 90 % coverage | all | 10 of 10 | met |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 81.3 % | met |
| 3 | Failures with a test, for each operation that changes files | all | 16 of 16 | met |
| 3 | Serious defects in the last full review | 0 | 0 (2027-01-02) | met |
| 4 | Full reviews in a row without a serious defect | 2 | 1 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | not in use | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `internal/audio` | 97.3 % | 83 % | 150 of 462 |
| `internal/audiotag` | 99.1 % | 85 % | 150 of 1255 |
| `internal/core` | 93.7 % | 81 % | 150 of 314 |
| `internal/folderrun` | 93.6 % | 85 % | 150 of 439 |
| `internal/fsutil` | 97.2 % | 84 % | 142 of 142 |
| `internal/img` | 97.6 % | 85 % | 150 of 920 |
| `internal/pdf` | 90.9 % | 75 % | 150 of 1958 |
| `internal/protonpass` | 95.9 % | 87 % | 150 of 236 |
| `internal/recycle` | 97.7 % | 85 % | 66 of 66 |
| `internal/rename` | 96.1 % | 85 % | 150 of 278 |

## Above a size limit, without a reason

Measured: 183 files, 1607 functions.

None.

## Failure tests

| Operation | crash | disk full | drive missing | cancel |
|---|---|---|---|---|
| Write a new file | `internal/fsutil TestSweepTemp` | `internal/fsutil TestWriteAtomic` | `internal/fsutil TestDriveGoneWhileWriting` | `internal/app TestArchiveAndCancel` |
| Rename files | `internal/rename TestStopWhileRenaming` | n/a: renaming writes no content | `internal/rename TestDriveGoneWhileRenaming` | n/a: a rename run can't be cancelled; closing the window waits for it |
| Save audio tags | `internal/fsutil TestSweepTemp` | `internal/audio TestApplyLeavesOriginal` | `internal/audio TestDriveGoneWhileSaving` | `internal/audio TestApplyLeavesOriginal` |
| Folder run with Delete originals | `internal/folderrun TestOriginalGoesLast` | `internal/folderrun TestDiskFull` | `internal/folderrun TestFolderDisappears` | `internal/folderrun TestRunCancel` |

## Full reviews

| Date | Review | Serious defects | Items |
|---|---|---|---|
| 2026-12-24 | Refactoring round 1 | 2 | RF-1, RF-11 |
| 2026-12-24 | Refactoring round 2 | 2 | RF-20, RF-23 |
| 2026-12-24 | Full review of the critical packages (RF-38) | 5 | SF-1, SF-2, SF-3, SF-4, SF-6 |
| 2026-12-24 | Second full review of the critical packages (RF-39) | 5 | SF-8, SF-9, SF-10, SF-11, SF-12 |
| 2026-12-24 | Third full review of the critical packages (RF-40) | 4 | SF-14, SF-15, SF-16, SF-17 |
| 2026-12-24 | Fourth full review of the critical packages (RF-41) | 9 | SF-18, SF-19, SF-20, SF-21, SF-22, SF-24, SF-25, SF-26, SF-27 |
| 2026-12-24 | Fifth full review of the critical packages (RF-42) | 8 | SF-31, SF-32, SF-33, SF-34, SF-35, SF-38, SF-39, SF-40 |
| 2026-12-24 | Sixth full review of the critical packages (RF-43) | 7 | SF-42, SF-43, SF-44, SF-45, SF-46, SF-47, SF-48 |
| 2026-12-25 | Seventh full review of the critical packages (RF-44) | 8 | SF-50, SF-51, SF-52, SF-54, SF-55, SF-56, SF-57, SF-58 |
| 2026-12-25 | Eighth full review of the critical packages (RF-45) | 2 | SF-59, SF-60 |
| 2026-12-25 | Ninth full review of the critical packages (RF-46) | 4 | SF-63, SF-64, SF-65, SF-66 |
| 2026-12-25 | Tenth full review of the critical packages (RF-47) | 2 | SF-68, SF-69 |
| 2026-12-25 | Eleventh review: output compared with the decoders and the PDF viewer of Windows; folderrun, img, pdf, rename and parts of core read (RF-48) | 5 | SF-70, SF-71, SF-72, SF-73, SF-74 |
| 2026-12-25 | Twelfth review: PDFs with rare features compared with the PDF viewer of Windows; audio, audiotag, core, fsutil, protonpass and recycle read (RF-49) | 2 | SF-77, SF-78 |
| 2026-12-25 | Thirteenth review: every sentence shown compared with the code, HEIC files compared with the decoder of Windows, what is behind PDF pages compared before and after; core, folderrun, img, pdf and rename read (RF-50) | 2 | SF-79, SF-81 |
| 2026-12-25 | Fourteenth review: all critical packages read; 78 more PDFs with rare features compared with the PDF viewer of Windows after Archive, Compress and Edit pages (RF-51) | 3 | SF-82, SF-83, SF-84 |
| 2026-12-25 | Fifteenth review: all critical packages read; 78 PDFs with rare features compared with the PDF viewer of Windows after Archive, Compress, Edit pages and Merge; pictures in 135 PDFs compared before and after Archive (RF-52) | 2 | SF-86, SF-88 |
| 2026-12-25 | Sixteenth review: all critical packages read; the text that Windows' search and an own reader find in 135 PDFs compared before and after Archive; pictures with few colours and unusual page sizes compared (RF-53) | 1 | SF-90 |
| 2026-12-25 | Seventeenth review: all critical packages read; the pages of 135 archived PDFs compared with and without the fix of SF-90; links, bookmarks, named places and page labels compared before and after Archive and Compress (RF-54) | 0 |  |
| 2027-01-02 | Eighteenth review: the results of Archive, Compress, Edit pages and Merge for 251 public PDFs compared as Windows, pdftotext and veraPDF see them; the changes since RF-54 read (RF-62; SF-141 was found just before, by RF-61) | 4 | SF-141, SF-144, SF-146, SF-148 |
| 2027-01-02 | Nineteenth review: all critical packages read, with the fixes of SF-141 to SF-148; edges, limits and units; the 251 PDFs again with the finished code (RF-63) | 0 |  |

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.

<details><summary>internal/audio: 25</summary>

- `apply.go:185 ctxWriter.Write: return nil for the error err`
- `apply.go:195 describe: return nil for the error gone (no test gets there)`
- `apply.go:75 Apply: return nil for the error describe(err) (no test gets there)`
- `clean.go:202 cleaner.remove: name != "" && m.Get(name) != nil with ||`
- `clean.go:226 targetVersion: without want = 4`
- `clean.go:230 targetVersion: not (t.Version == 4) (no test gets there)`
- `clean.go:261 cleaner.tagTypes: without removed[t.Kind] = true`
- `clean.go:281 cleaner.added: len(p.Meta.Pictures) > 0 with >=`
- `clean.go:366 binaryFrame: f.ID[0] == 'T' || f.ID[0] == 'W' with &&`
- `clean.go:366 binaryFrame: f.ID[0] == 'T' || f.ID[0] == 'W' || f.ID == "COMM" with &&`
- `clean.go:390 Size: n >= 1<<20 with >`
- `clean.go:95 Clean: o.SplitNumbers && f.Format == audiotag.FLAC with ||`
- `edit.go:112 Edit.pictures: without c.Type = audiotag.PictureFront`
- `edit.go:51 FieldName: r <= '9' with <`
- `edit.go:61 LoadCover: len(data) > MaxPicture with >=`
- `edit.go:71 LoadCover: without p.Depth = 32`
- `undo.go:113 Undo.drop: not (e.after == nil)`
- `undo.go:114 Undo.drop: without os.Remove(e.data)`
- `undo.go:124 Undo.written: e != nil && err == nil with ||`
- `undo.go:171 Undo.forget: without os.Remove(e.data)`
- `undo.go:173 Undo.forget: without u.order = slices.DeleteFunc(u.order, func(p string) bool { return p...`
- `undo.go:199 restore: return nil for the error err (no test gets there)`
- `undo.go:241 restore: without os.Remove(tmp)`
- `undo.go:254 checkRestored: return nil for the error err (no test gets there)`
- `undo.go:91 Undo.save: not (err == nil)`

</details>

<details><summary>internal/audiotag: 23</summary>

- `ape.go:234 apeWriter.inPlaceOf: without w.field(it.fields[1])`
- `ape.go:80 parseAPEItems: k < 1 || n < 0 || n > len(b)-9-k with &&`
- `audiotag.go:346 reader.peek: without n = min(n, rd.size-off)`
- `chapters.go:67 chapterHeadLen: i < 0 with <=`
- `fields.go:157 genreName: n < len(genres) with <=`
- `flac.go:167 parseFLACPicture: ok1 && ok2 && ok3 && ok4 && ok5 with ||`
- `flac.go:55 readFLAC: t.Offset >= 0 with >`
- `flac.go:88 parseVorbis: return nil for the error damaged("Vorbis comment")`
- `id3v1.go:27 readID3v1: without comment = comment[:28]`
- `id3v2.go:155 frameSize: ss != plain && !fits(ss) && fits(plain) with ||`
- `id3v2.go:59 validFrameID: len(id) > 0 with >=`
- `id3v2.go:76 readID3v2At: ver == 4 && flags&0x10 != 0 with ||`
- `id3v2_frames.go:100 frameDecoder.decodeFrame: len(data) < 4 with <=`
- `id3v2_frames.go:223 frameDecoder.textFrame: without d.from(FieldOrigDate)`
- `id3v2_frames.go:263 dateWithDay: len(year) == 4 && isDigits(year) with ||`
- `id3v2_frames.go:275 decodePicture: len(rest) < 4 with <=`
- `id3v2_write.go:158 id3Targets: without l.fields = []string{FieldTrack, FieldTotalTracks}`
- `id3v2_write.go:161 id3Targets: without l.fields = []string{FieldDisc, FieldTotalDiscs}`
- `id3v2_write.go:244 yearOf: len(date) >= 4 with >`
- `keep.go:102 Plan.Losses: len(fl.Values) > 0 with >=`
- `text.go:152 decodeTextList: without out = out[:len(out)-1] (no test gets there)`
- `verify.go:96 expected: return nil for the error checkFailed("APE encoding") (no test gets there)`
- `write.go:97 AudioHash: without h.Write([]byte{b.Type})`

</details>

<details><summary>internal/core: 29</summary>

- `audio.go:109 Core.newUndo: without os.RemoveAll(dir)`
- `audio.go:158 ListAudio: without f.Error = sentence(err) (no test gets there)`
- `audio.go:188 readAudio: return nil for the error err (no test gets there)`
- `audio.go:190 readAudio: return nil for the error err`
- `audio.go:221 audioJob: without report(p)`
- `audio.go:229 audioJob: without report(p)`
- `audio.go:246 audioJob: without res.After += r.After`
- `audio.go:263 Core.PreviewClean: without o.Tags = CheckTags(o.Tags)`
- `audio.go:276 Core.Clean: without o.Tags = CheckTags(o.Tags)`
- `audio.go:421 TagPictureData: i >= len(m.Pictures) with >`
- `audio.go:437 DecodePicture: return nil for the error err`
- `audio.go:450 OpenCover: fi.Size() > audio.MaxPicture with >=`
- `core.go:104 New: without root = os.TempDir() (no test gets there)`
- `core.go:113 New: return nil for the error err (no test gets there)`
- `core.go:133 New: without os.Chtimes(tmp, now, now) (no test gets there)`
- `core.go:143 Core.Close: without close(c.stop)`
- `core.go:144 Core.Close: without c.preview.Close()`
- `folder.go:38 Core.CompressTool: return nil for the error err`
- `folder.go:73 Core.FindKept: without drive = name (no test gets there)`
- `folder.go:75 Core.FindKept: return nil for the error err (no test gets there)`
- `folder.go:90 WriteReport: return nil for the error err (no test gets there)`
- `folder.go:96 WriteReport: return nil for the error err`
- `jobs.go:130 Core.ArchiveAll: without note = "check failed: " + strings.Join(r.Failed, ", ") (no test gets there)`
- `jobs.go:144 eachPDF: not (r.Error == "")`
- `jobs.go:39 Core.Rearrange: return nil for the error err`
- `jobs.go:41 Core.Rearrange: return nil for the error err`
- `jobs.go:55 Core.Compress: return nil for the error err`
- `jobs.go:57 Core.Compress: return nil for the error err`
- `jobs.go:82 Core.Analyze: return nil for the error err`

</details>

<details><summary>internal/folderrun: 22</summary>

- `cloud.go:42 run.moveByCopy: without os.Remove(tmp.Name()) (no test gets there)`
- `counters.go:28 run.count: without r.p.Before += row.Before`
- `counters.go:7 run.started: without r.report()`
- `kept.go:122 ReplaceKept: return nil for the error err (no test gets there)`
- `kept.go:128 ReplaceKept: without r.p.Total = len(kept)`
- `kept.go:134 ReplaceKept: without r.started(k.Rel)`
- `kept.go:138 ReplaceKept: without r.nameLate(ctx, rows)`
- `kept.go:147 run.replace: without row.Original, row.Reason = Kept, keep (no test gets there)`
- `kept.go:34 FindKept: return nil for the error err (no test gets there)`
- `kept.go:52 FindKept: without k.Problem = fsutil.Reason(err) (no test gets there)`
- `kept.go:55 FindKept: without progress(p)`
- `kept.go:58 FindKept: p.Done-- for p.Done++`
- `kept.go:77 Pair.look: k.original.ModTime().Sub(k.output.ModTime()) > 2*time.Second with >=`
- `late.go:68 run.nameLate: time.Since(last) > patience with >=`
- `late.go:72 run.nameLate: without r.p.Current = row.Path`
- `run.go:172 RunOptions.settle: without o.DeleteOriginals, o.DeletePermanently = false, false`
- `scan.go:107 finder.folder: not (rel == "") (no test gets there)`
- `scan.go:108 finder.folder: return nil for the error errUnreachable (no test gets there)`
- `scan.go:152 finder.info: not (e.Type()&fs.ModeIrregular == 0)`
- `tools.go:123 warnings: without out = unique(append(out, c.Note))`
- `tools.go:233 SmallerPDF.Convert: return nil for the error fmt.Errorf("the written PDF failed its check: %w", err) (no test gets there)`
- `tools.go:270 unique: without seen[s] = true`

</details>

<details><summary>internal/fsutil: 23</summary>

- `atomic.go:17 Sync: without err = f.Sync()`
- `atomic.go:18 Sync: not (err == nil)`
- `atomic.go:19 Sync: without err = cerr`
- `atomic.go:21 Sync: return nil for the error err`
- `atomic.go:55 WriteAtomic: without done = true`
- `atomic.go:70 SameFile: err1 != nil || err2 != nil with &&`
- `atomic.go:71 SameFile: not (a == b) (no test gets there)`
- `atomic.go:78 SameFile: err1 == nil && err2 == nil with ||`
- `cloud_windows.go:16 InCloud: err != nil || procCfGetSyncRootInfoByPath.Find() != nil with &&`
- `cloud_windows.go:16 InCloud: not (err != nil)`
- `cloud_windows.go:16 InCloud: not (procCfGetSyncRootInfoByPath.Find() != nil)`
- `cloud_windows.go:21 InCloud: int32(hr) >= 0 with >`
- `info_windows.go:17 Hidden: ok && d.FileAttributes&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_... with ||`
- `info_windows.go:38 CopyTimes: return nil for the error &os.PathError{Op: "settime", Path: path, Err: err} (no test gets there)`
- `names.go:49 Names.Move: without err = RenameNoReplace(file, dst)`
- `names.go:53 Names.Move: not (!errors.Is(err, fs.ErrExist)) (no test gets there)`
- `names.go:54 Names.Move: return nil for the error err (no test gets there)`
- `names.go:57 Names.Move: return nil for the error fmt.Errorf("no free name for %s", name) (no test gets there)`
- `names.go:84 Names.reserve: return nil for the error err`
- `replace_windows.go:101 rescue: without time.Sleep(50 * time.Millisecond)`
- `replace_windows.go:77 replace: not (statErr == nil)`
- `replace_windows.go:78 replace: without keepCreation(before, dst)`
- `temp.go:53 sweep: time.Since(fi.ModTime()) > staleAge with >=`

</details>

<details><summary>internal/img: 23</summary>

- `exif.go:185 Exif.MakerNoteUnknown: int64(off)+6 <= int64(len(x)) with <`
- `exif.go:246 tiffHdr.zeroValue: int(off) < 8 with <=`
- `exif.go:47 tiffHdr.u16: off+2 > len(t.b) with >=`
- `file.go:63 ConvertFile: without res = nil`
- `file.go:82 formatOf: return nil for the error err (no test gets there)`
- `img.go:264 Load: int64(cfg.Width)*int64(cfg.Height) > MaxPixels with >=`
- `img.go:89 readFile: return nil for the error fmt.Errorf("file too large: %d MB", fi.Size()>>20)`
- `losses.go:140 about: d < -1000 with <=`
- `losses.go:176 gifContent: pos < len(b) with <=`
- `losses.go:38 losses: i >= 0 with >`
- `losses.go:71 webpEndsEmpty: len(data)-len(bytes.TrimRight(data, "\x00")) >= many with >`
- `meta.go:110 pngMeta: i >= 0 && i+2 <= len(data) with ||`
- `meta.go:228 jpegWithMeta: len(m.Exif) > 0 with >=`
- `meta.go:259 pngWithMeta: len(enc) < ihdrEnd with <=`
- `meta.go:84 pngChunks: len(b) < 8 with <=`
- `more.go:141 hasPath: i < 0 with <=`
- `more.go:144 hasPath: id <= 2998 with <`
- `more.go:54 jpegMore: marker >= 0xE3 && marker <= 0xEF && marker != 0xED && marker != 0xEE with ||`
- `more.go:54 jpegMore: marker >= 0xE3 && marker <= 0xEF && marker != 0xED with ||`
- `more.go:90 nextMarker: m > 0xD8 with >=`
- `ops.go:138 fitsRGB: len(icc) < 128 with <=`
- `ops.go:75 Process: without quality = o.Quality`
- `thumb.go:82 shrink: not (h == b.Dy())`

</details>

<details><summary>internal/pdf: 38</summary>

- `about.go:34 writeSame: return nil for the error err (no test gets there)`
- `compress.go:259 jpegBytes: without tmp.CSComponents = 0`
- `compress.go:85 Compress: return nil for the error err (no test gets there)`
- `editbookmarks.go:242 editor.outline: c != nil || depth == 0 with &&`
- `editbookmarks.go:243 editor.outline: without d["Count"] = types.Integer(visible)`
- `editbookmarks.go:313 editor.fields: d == nil || e.isGone(d["P"]) with &&`
- `editbookmarks.go:70 editor.prune: without n.Kmin, n.Kmax = kids[0].Kmin, kids[len(kids)-1].Kmax`
- `editresources.go:107 editor.appearance: without used.addAll(left)`
- `editresources.go:145 editor.trim: without left.addAll(more)`
- `editresources.go:211 editor.trimForm: err != nil || sd == nil with &&`
- `editresources.go:87 editor.appearance: without forms = append(forms, mk["I"], mk["RI"], mk["IX"])`
- `info.go:79 Open: return nil for the error err (no test gets there)`
- `layers.go:141 join: return nil for the error err (no test gets there)`
- `layers.go:96 namedStates: return nil for the error err (no test gets there)`
- `lettertable.go:42 readTable: without section = ""`
- `merge.go:24 Merge: without conf = Config()`
- `pagenumbers.go:103 pageRefs: return nil for the error err (no test gets there)`
- `pagenumbers.go:63 findPageNumbers: not (ok) (no test gets there)`
- `plain.go:16 Plain: return nil for the error err (no test gets there)`
- `plain.go:28 Plain: return nil for the error err (no test gets there)`
- `plain.go:36 Plain: !layers && !masks && !tables && !fields && !looks && !edges with ||`
- `plainedges.go:111 edged.cut: err != nil || sd == nil with &&`
- `plainlayers.go:121 layerSet.read: return nil for the error err (no test gets there)`
- `plainlayers.go:152 layerSet.onScreen: event == nil || *event != "View" || !slices.Contains(about, types.O... with &&`
- `plainlayers.go:166 layerSet.onScreen: without l.changed = true`
- `plainlayers.go:310 layerSet.expression: return nil for the error err (no test gets there)`
- `plainlayers.go:72 unlisted: ok && sd.Dict["OC"] != nil with ||`
- `plainletters.go:118 plainLetters: not (err == nil)`
- `plainletters.go:197 Restore: without out.WriteByte('\n')`
- `plainletters.go:209 Restore: return nil for the error err (no test gets there)`
- `plainnotes.go:38 unfit: r == nil || r.Width() > 0 || r.Height() > 0 with &&`
- `scripts.go:38 scripts.clean: without o = slices.DeleteFunc(slices.Clone(o), s.byName)`
- `shapeless.go:199 afterPicture: bytes.IndexByte([]byte(space), b[i-1]) >= 0 with >`
- `shapeless.go:244 literal: b[i+n] <= '7' with <`
- `shapeless.go:252 literal: b[i] == '\r' && i+1 < len(b) with ||`
- `shapeless.go:252 literal: i+1 < len(b) with <=`
- `shapeless.go:27 shapeless: len(fonts) > 0 with >=`
- `xmp.go:94 valueOf: without err = io.ErrUnexpectedEOF (no test gets there)`

</details>

<details><summary>internal/protonpass: 19</summary>

- `model.go:164 parse: return nil for the error ErrNotExport (no test gets there)`
- `model.go:179 parse: without slices.SortStableFunc(e.Items, func(a, b Item) int { return strings...`
- `model.go:215 Export.item: without it.Title = "(no title)"`
- `model.go:255 shown.extra: without name = "Field"`
- `model.go:272 shown.content: err == nil && n >= 0 with ||`
- `model.go:272 shown.content: n < len(names) with <=`
- `model.go:272 shown.content: n >= 0 with >`
- `model.go:417 object: ok && !slices.Contains(keys, s) with ||`
- `model.go:59 Export.Reveal: id < 0 with <=`
- `model.go:68 Export.Code: id < 0 with <=`
- `open.go:134 decrypt: return nil for the error err (no test gets there)`
- `open.go:168 decrypt: err != nil && !bytes.HasPrefix(b, []byte("{")) with ||`
- `open.go:56 Extract: return nil for the error err`
- `open.go:69 Extract: without name = dir`
- `open.go:82 Extract: return nil for the error ErrNotExport (no test gets there)`
- `open.go:87 Extract: return nil for the error ErrNotExport (no test gets there)`
- `open.go:90 Extract: return nil for the error ErrTooLarge (no test gets there)`
- `open.go:93 Extract: not (len(f.Extra) == 0)`
- `totp.go:40 Code: return nil for the error errKey (no test gets there)`

</details>

<details><summary>internal/recycle: 10</summary>

- `recycle_windows.go:140 New: int32(hr) >= 0 with >`
- `recycle_windows.go:140 New: not (int32(hr) >= 0)`
- `recycle_windows.go:185 recycleFile: return nil for the error err (no test gets there)`
- `recycle_windows.go:204 recycleFile: without pin.Pin(s)`
- `recycle_windows.go:205 recycleFile: without pin.Pin(s.vtbl)`
- `recycle_windows.go:282 finalPath: err != nil || n == 0 with &&`
- `recycle_windows.go:282 finalPath: err != nil || n == 0 || int(n) > len(buf) with &&`
- `recycle_windows.go:282 finalPath: int(n) > len(buf) with >=`
- `recycle_windows.go:300 setState: without procSetThreadExecutionState.Call(flags)`
- `recycle_windows.go:88 sinkVtbl: without *out = nil`

</details>

<details><summary>internal/rename: 23</summary>

- `list.go:47 List: return nil for the error err`
- `list.go:50 List: d != nil && d.IsDir() with || (no test gets there)`
- `list.go:50 List: not (d != nil) (no test gets there)`
- `names.go:104 match.group: 2*n+1 >= len(m.loc) || m.loc[2*n] < 0 with &&`
- `names.go:131 curly: without n = min(n, MaxName)`
- `names.go:156 curly: without b.WriteByte('-') (no test gets there)`
- `names.go:201 variable: without b.WriteString(m.group(0))`
- `names.go:202 variable: o.Regex && s != "" with ||`
- `names.go:214 variable: end > 0 with >=`
- `names.go:235 groupVariable: without digits = s[:2] (no test gets there)`
- `names.go:245 digit: c <= '9' with <`
- `names.go:253 random: without t = (t ^ t>>15) * (t | 1)`
- `names.go:254 random: without t ^= t + (t^t>>7)*(t|61)`
- `names.go:351 replacer.find: at <= len(texts[i]) with <`
- `names.go:460 Plan: without name = stem (no test gets there)`
- `rename.go:147 Execute: without errs[i] = describe(err, ops[i].From)`
- `rename.go:170 Execute: without errs[i] = fmt.Errorf("%v The item is now named %s.", errs[i], now[i])`
- `rename.go:186 patience.setAside: err == nil || !errors.Is(err, fs.ErrExist) with &&`
- `rename.go:196 asideName: units(ext) > 20 with >=`
- `rename.go:247 describe: return nil for the error errors.New("Access denied. The item may be in use or protected.") (no test gets there)`
- `rename.go:249 describe: return nil for the error errors.New(fsutil.Reason(err) + ".") (no test gets there)`
- `rename.go:41 ValidName: name == "." || name == ".." with &&`
- `times_windows.go:13 created: not (ok)`

</details>
