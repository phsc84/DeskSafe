# desksafe: quality report

Written by `go tool quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 3 (Proven).** The goal is level 3. Measured 2026-12-25 at `61e5cf7`.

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
| 2 | Functions with a complexity over 20 | 0 without a reason | 0, and 4 with a reason | met |
| 2 | Functions over 100 lines | 0 without a reason | 0, and 2 with a reason | met |
| 2 | Files over 500 lines | 0 without a reason | 0 | met |
| 2 | Test coverage of the program | 75 % | 81.4 % | met |
| 2 | Critical packages with 90 % coverage | all | 10 of 10 | met |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 80.6 % | met |
| 3 | Failures with a test, for each operation that changes files | all | 16 of 16 | met |
| 3 | Serious defects in the last full review | 0 | 0 (2026-12-25) | met |
| 4 | Full reviews in a row without a serious defect | 2 | 1 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | not in use | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `internal/audio` | 97.3 % | 86 % | 150 of 462 |
| `internal/audiotag` | 99.1 % | 85 % | 150 of 1254 |
| `internal/core` | 95.9 % | 81 % | 150 of 299 |
| `internal/folderrun` | 93.9 % | 85 % | 150 of 232 |
| `internal/fsutil` | 96.1 % | 84 % | 135 of 135 |
| `internal/img` | 97.6 % | 77 % | 150 of 916 |
| `internal/pdf` | 90.6 % | 74 % | 150 of 1565 |
| `internal/protonpass` | 95.9 % | 86 % | 150 of 236 |
| `internal/recycle` | 97.7 % | 85 % | 54 of 54 |
| `internal/rename` | 96.1 % | 90 % | 150 of 278 |

## Above a size limit, without a reason

Measured: 225 files, 1864 functions.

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

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.

<details><summary>internal/audio: 21</summary>

- `apply.go:129 writeTemp: without err = out.Sync()`
- `clean.go:114 Clean: f.Format == audiotag.FLAC && !f.InOrder() with ||`
- `clean.go:201 cleaner.remove: without name = strings.TrimSpace(name)`
- `clean.go:215 cleaner.remove: k > 0 with >=`
- `clean.go:230 targetVersion: not (t.Version == 4) (no test gets there)`
- `clean.go:366 binaryFrame: f.ID[0] == 'T' || f.ID[0] == 'W' || f.ID == "COMM" || f.ID == "USLT" with &&`
- `clean.go:390 Size: n >= 1<<20 with >`
- `edit.go:61 LoadCover: len(data) > MaxPicture with >=`
- `list.go:48 List: return nil for the error err (no test gets there)`
- `list.go:65 List: err != nil || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 with &&`
- `list.go:65 List: err != nil || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 || f... with &&`
- `replaygain.go:144 GainPlan: without m.Delete(FieldTrackPeak)`
- `replaygain.go:69 Measure: return nil for the error fmt.Errorf("%w: %d channels at %d Hz", audiodec.ErrDecode, info.Cha...`
- `undo.go:171 Undo.forget: without os.Remove(e.data)`
- `undo.go:173 Undo.forget: without u.order = slices.DeleteFunc(u.order, func(p string) bool { return p...`
- `undo.go:187 restore: return nil for the error err (no test gets there)`
- `undo.go:208 restore: without os.Remove(tmp)`
- `undo.go:226 restore: without err = out.Sync()`
- `undo.go:284 Undo.Renamed: without u.entries, u.order = entries, order`
- `undo.go:91 Undo.save: not (err == nil)`
- `undo.go:92 Undo.save: without err = cerr`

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

<details><summary>internal/core: 28</summary>

- `audio.go:102 Core.newUndo: without old.Clear()`
- `audio.go:105 Core.newUndo: meta > audio.UndoLimit with >=`
- `audio.go:158 ListAudio: without f.Error = sentence(err) (no test gets there)`
- `audio.go:191 readAudio: return nil for the error err`
- `audio.go:229 audioJob: without report(p)`
- `audio.go:246 audioJob: without res.After += r.After`
- `audio.go:263 Core.PreviewClean: without o.Tags = CheckTags(o.Tags)`
- `audio.go:325 Core.RemoveGain: without row.Changes = []string{"removed: " + strings.Join(removed, ", ")}`
- `audio.go:357 Core.Undo: return nil for the error ctx.Err()`
- `audio.go:357 Core.Undo: without report(Progress{Done: done, Total: total})`
- `audio.go:421 TagPictureData: i >= len(m.Pictures) with >`
- `audio.go:433 DecodePicture: c.Width*c.Height > maxShown with >=`
- `audio.go:433 DecodePicture: err != nil || c.Width*c.Height > maxShown with &&`
- `audio.go:437 DecodePicture: return nil for the error err`
- `core.go:104 New: return nil for the error err (no test gets there)`
- `core.go:138 Core.Close: without close(c.stop)`
- `core.go:156 removeStale: time.Since(info.ModTime()) <= age with <`
- `core.go:254 Core.PictureThumb: without err = errors.New(img.Message(err))`
- `core.go:267 Core.Forget: without c.preview.Forget(ids...)`
- `core.go:99 New: without root = os.TempDir() (no test gets there)`
- `folder.go:56 WriteReport: return nil for the error err (no test gets there)`
- `jobs.go:126 Core.CompressAll: without p.Current = files[i].Name()`
- `jobs.go:158 Core.compressOne: r.After >= r.Before with >`
- `jobs.go:174 Core.Pictures: without report(Progress{Done: p.Done, Total: p.Total, Current: p.Current})`
- `jobs.go:176 Core.Pictures: return nil for the error err`
- `jobs.go:38 Core.Rearrange: return nil for the error err`
- `jobs.go:56 Core.Compress: return nil for the error err`
- `jobs.go:80 Core.Analyze: return nil for the error err`

</details>

<details><summary>internal/folderrun: 23</summary>

- `report.go:15 WriteReport: return nil for the error err (no test gets there)`
- `report.go:33 WriteReport: return nil for the error c.Error()`
- `run.go:118 Run: without rows[i].Outcome, rows[i].Reason = Failed, f.Fail (no test gets there)`
- `run.go:127 Run: without r.pending = len(todo)`
- `run.go:247 run.convert: without err = ctx.Err()`
- `run.go:281 run.whyKeep: written < 0 with <=`
- `run.go:281 run.whyKeep: written < 0 || size(out) != written with &&`
- `run.go:283 run.whyKeep: err != nil || now.Size() != before.Size() || !now.ModTime().Equal(b... with &&`
- `run.go:303 run.takeName: without fsutil.CopyTimes(before, to)`
- `run.go:340 run.started: without r.report()`
- `run.go:362 run.count: without r.p.After += row.After`
- `scan.go:105 finder.folder: not (rel == "") (no test gets there)`
- `scan.go:106 finder.folder: return nil for the error errUnreachable (no test gets there)`
- `scan.go:108 finder.folder: without f.files = append(f.files, File{Rel: rel, Fail: "The folder can't be... (no test gets there)`
- `scan.go:123 finder.folder: fi.Mode().IsRegular() && f.t.Picks(e.Name()) with ||`
- `scan.go:129 finder.folder: without f.found(len(f.files)) (no test gets there)`
- `scan.go:150 finder.info: not (e.Type()&fs.ModeIrregular == 0)`
- `scan.go:187 Summarize: s.Unreadable-- for s.Unreadable++ (no test gets there)`
- `tools.go:101 Images.Convert: not (c.Note != "")`
- `tools.go:102 Images.Convert: without o.Warnings = unique(append(o.Warnings, c.Note)) (no test gets there)`
- `tools.go:175 PDFA.Convert: without o.Warnings = append(o.Warnings, failed)`
- `tools.go:95 Images.Convert: not (ctx.Err() == nil)`
- `tools.go:96 Images.Convert: without err = message{img.Message(err), err}`

</details>

<details><summary>internal/fsutil: 21</summary>

- `atomic.go:17 Sync: without err = f.Sync()`
- `atomic.go:18 Sync: not (err == nil)`
- `atomic.go:19 Sync: without err = cerr`
- `atomic.go:21 Sync: return nil for the error err`
- `atomic.go:55 WriteAtomic: without done = true`
- `atomic.go:70 SameFile: err1 != nil || err2 != nil with &&`
- `atomic.go:71 SameFile: not (a == b) (no test gets there)`
- `atomic.go:78 SameFile: err1 == nil && err2 == nil with ||`
- `info_windows.go:17 Hidden: ok && d.FileAttributes&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_... with ||`
- `info_windows.go:38 CopyTimes: return nil for the error &os.PathError{Op: "settime", Path: path, Err: err} (no test gets there)`
- `names.go:40 Names.Place: without err = RenameNoReplace(tmp, dst)`
- `names.go:44 Names.Place: not (!errors.Is(err, fs.ErrExist)) (no test gets there)`
- `names.go:45 Names.Place: without os.Remove(tmp) (no test gets there)`
- `names.go:46 Names.Place: return nil for the error err (no test gets there)`
- `names.go:49 Names.Place: without os.Remove(tmp) (no test gets there)`
- `names.go:50 Names.Place: return nil for the error fmt.Errorf("no free name for %s", name) (no test gets there)`
- `names.go:77 Names.reserve: return nil for the error err`
- `replace_windows.go:101 rescue: without time.Sleep(50 * time.Millisecond)`
- `replace_windows.go:77 replace: not (statErr == nil)`
- `replace_windows.go:78 replace: without keepCreation(before, dst)`
- `temp.go:53 sweep: time.Since(fi.ModTime()) > staleAge with >=`

</details>

<details><summary>internal/img: 34</summary>

- `batch.go:163 writeNew: not (err == nil)`
- `batch.go:85 processOne: not (err == nil)`
- `batch.go:86 processOne: without r.Before = fi.Size()`
- `exif.go:101 tiffHdr.setInline: without t.bo.PutUint16(t.b[e.at+10:], 0)`
- `exif.go:102 tiffHdr.setInline: e.typ == 4 && e.count == 1 with ||`
- `exif.go:184 Exif.MakerNoteUnknown: ok && m.typ == 2 with ||`
- `exif.go:207 tiffHdr.emptyMakerNote: not (n.count <= 4)`
- `exif.go:226 tiffHdr.empty: without clear(t.b[g.at : g.at+12])`
- `exif.go:242 tiffHdr.zeroValue: size <= 4 with <`
- `img.go:62 Detect: len(b) >= 12 && string(b[:4]) == "RIFF" with ||`
- `img.go:89 readFile: return nil for the error fmt.Errorf("file too large: %d MB", fi.Size()>>20)`
- `losses.go:181 gifContent: pos < len(b) with <=`
- `losses.go:217 jpegOthers: i > 0 && p.attributes&0xFFFFFF != primary with ||`
- `losses.go:257 unkeptChunk: typ == "tEXt" || typ == "zTXt" || typ == "iTXt" with &&`
- `losses.go:268 unkeptSegment: marker >= 0xC0 && marker <= 0xC2 && len(data) > 5 with ||`
- `losses.go:268 unkeptSegment: marker >= 0xC0 with >`
- `losses.go:93 lossesOfHEIC: im.Items > fewUnknown with >=`
- `meta.go:228 jpegWithMeta: len(m.Exif) > 0 with >=`
- `meta.go:245 jpegWithMeta: count <= 255 with <`
- `meta.go:271 pngWithMeta: len(m.ICC) > 0 with >=`
- `meta.go:61 jpegSegment: pos+4 <= len(b) with <`
- `meta.go:84 pngChunks: len(b) < 8 with <=`
- `more.go:130 listedPictures: there && whole with ||`
- `more.go:46 jpegMore: marker == 0xEB && len(data) > 8 with ||`
- `more.go:54 jpegMore: marker >= 0xE3 && marker <= 0xEF && marker != 0xED && marker != 0xEE with ||`
- `more.go:54 jpegMore: marker >= 0xE3 with >`
- `more.go:58 jpegMore: unknown > fewUnknown with >=`
- `ops.go:125 Process: return nil for the error err (no test gets there)`
- `ops.go:138 fitsRGB: len(icc) < 128 with <=`
- `ops.go:81 Process: without asPNG = p.Format == PNG`
- `ops.go:83 Process: without quality = levels[o.Level]`
- `thumb.go:77 shrink: long > side with >=`
- `thumb.go:82 shrink: not (h == b.Dy())`
- `thumb.go:82 shrink: w == b.Dx() && h == b.Dy() with ||`

</details>

<details><summary>internal/pdf: 39</summary>

- `about.go:60 removeMark: return nil for the error err (no test gets there)`
- `compress.go:228 recompressOne: without sd.StreamLengthObjNr = nil`
- `compress.go:71 Compress: q > 0 with >=`
- `damaged.go:110 leadsNowhere: not (look(v))`
- `damaged.go:116 leadsNowhere: not (look(v))`
- `damaged.go:70 counter.Println: not (strings.Contains(fmt.Sprint(args...), "repaired: xreftable"))`
- `edit.go:105 copyPages: return nil for the error err (no test gets there)`
- `edit.go:234 editor.removeRest: d != nil && e.toGone(d, true) with ||`
- `edit.go:277 editor.findGone: return nil for the error err (no test gets there)`
- `edit.go:87 copyPages: return nil for the error err (no test gets there)`
- `editbookmarks.go:105 editor.dropTree: not (d != nil)`
- `editbookmarks.go:242 editor.outline: not (depth == 0) (no test gets there)`
- `editbookmarks.go:331 editor.fields: without d["Kids"] = some`
- `editresources.go:185 editor.trimUsed: not (d == nil) (no test gets there)`
- `editresources.go:185 editor.trimUsed: not (err != nil)`
- `editresources.go:224 editor.trimForm: return nil for the error err`
- `editresources.go:261 editor.trimFont: not (ok)`
- `editresources.go:271 editor.fieldResources: err != nil || o == nil with &&`
- `editresources.go:86 editor.appearance: not (err == nil)`
- `layers.go:30 optimizeContext: return nil for the error err (no test gets there)`
- `layers.go:85 addLayers: not (err != nil)`
- `lettertable.go:191 letterTable.stream: without b.WriteString("endcmap\nCMapName currentdict /CMap defineresource p...`
- `merge.go:103 appendFile: return nil for the error err (no test gets there)`
- `merge.go:130 ownNames: without taken[name] = true`
- `merge.go:32 Merge: return nil for the error err (no test gets there)`
- `merge.go:63 onlyFirst: return nil for the error err (no test gets there)`
- `merge.go:98 appendFile: return nil for the error err (no test gets there)`
- `pagenumbers.go:69 findPageNumbers: x != nil && !p.other[nr] with ||`
- `plainlayers.go:126 layerSet.read: return nil for the error err (no test gets there)`
- `plainlayers.go:22 Plain: return nil for the error err (no test gets there)`
- `plainlayers.go:242 layerSet.plain: without l.changed = true`
- `plainlayers.go:30 Plain: return nil for the error err (no test gets there)`
- `plainlayers.go:366 layerSet.ownGroup: without name = "Shown"`
- `plainlayers.go:67 plainLayers: return nil for the error err (no test gets there)`
- `plainlayers.go:92 unlisted: not (x == nil)`
- `plainlayers.go:95 unlisted: not (sd.Subtype() != nil) (no test gets there)`
- `plainletters.go:118 plainLetters: not (sd != nil)`
- `scripts.go:65 scripts.byName: not (err != nil)`
- `xmp.go:129 moreInDescription: a.Name.Space == rdf || a.Name.Local == "about" with &&`

</details>

<details><summary>internal/protonpass: 21</summary>

- `model.go:152 parse: err != nil || len(raw.Vaults) == 0 with &&`
- `model.go:164 parse: return nil for the error ErrNotExport (no test gets there)`
- `model.go:179 parse: without slices.SortStableFunc(e.Items, func(a, b Item) int { return strings...`
- `model.go:215 Export.item: without it.Title = "(no title)"`
- `model.go:255 shown.extra: without name = "Field"`
- `model.go:272 shown.content: err == nil && n >= 0 && n < len(names) with ||`
- `model.go:272 shown.content: n >= 0 with >`
- `model.go:417 object: ok && !slices.Contains(keys, s) with ||`
- `model.go:59 Export.Reveal: id < 0 with <=`
- `model.go:68 Export.Code: id < 0 with <=`
- `open.go:143 decrypt: return nil for the error ErrNotExport (no test gets there)`
- `open.go:162 decrypt: return nil for the error ErrNotExport (no test gets there)`
- `open.go:168 decrypt: err != nil && !bytes.HasPrefix(b, []byte("{")) with ||`
- `open.go:169 decrypt: return nil for the error ErrPassphrase (no test gets there)`
- `open.go:171 decrypt: return nil for the error ErrNotExport`
- `open.go:173 decrypt: return nil for the error ErrTooLarge`
- `open.go:56 Extract: return nil for the error err`
- `open.go:69 Extract: without name = dir`
- `open.go:90 Extract: return nil for the error ErrTooLarge (no test gets there)`
- `open.go:93 Extract: not (len(f.Extra) == 0)`
- `open.go:94 Extract: without made = time.Date(made.Year(), made.Month(), made.Day(), made.Hour()...`

</details>

<details><summary>internal/recycle: 8</summary>

- `recycle_windows.go:140 New: int32(hr) >= 0 with >`
- `recycle_windows.go:140 New: not (int32(hr) >= 0)`
- `recycle_windows.go:185 recycleFile: return nil for the error err (no test gets there)`
- `recycle_windows.go:204 recycleFile: without pin.Pin(s)`
- `recycle_windows.go:205 recycleFile: without pin.Pin(s.vtbl)`
- `recycle_windows.go:282 finalPath: err != nil || n == 0 with &&`
- `recycle_windows.go:282 finalPath: err != nil || n == 0 || int(n) > len(buf) with &&`
- `recycle_windows.go:282 finalPath: int(n) > len(buf) with >=`

</details>

<details><summary>internal/rename: 15</summary>

- `list.go:50 List: d != nil && d.IsDir() with || (no test gets there)`
- `names.go:104 match.group: 2*n+1 >= len(m.loc) with >`
- `names.go:202 variable: o.Regex && s != "" with ||`
- `names.go:205 variable: end > 1 with >=`
- `names.go:214 variable: end > 0 with >=`
- `names.go:235 groupVariable: without digits = s[:2] (no test gets there)`
- `names.go:254 random: without t ^= t + (t^t>>7)*(t|61)`
- `names.go:327 newReplacer: without src = regexp.MustCompile('[.*+?^${}()|\[\]\\]').ReplaceAllString(sr...`
- `names.go:351 replacer.find: at <= len(texts[i]) with <`
- `names.go:460 Plan: without name = stem (no test gets there)`
- `rename.go:147 Execute: without errs[i] = describe(err, ops[i].From)`
- `rename.go:186 patience.setAside: err == nil || !errors.Is(err, fs.ErrExist) with &&`
- `rename.go:196 asideName: units(ext) > 20 with >=`
- `rename.go:247 describe: return nil for the error errors.New("Access denied. The item may be in use or protected.") (no test gets there)`
- `rename.go:41 ValidName: name == "." || name == ".." with &&`

</details>
