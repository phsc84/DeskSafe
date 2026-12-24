# desksafe: quality report

Written by `go run ./tools/quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 2 (Maintainable).** The goal is level 3. Measured 2026-12-24 at `3555879`.

## Conditions

| Level | Condition | Target | Now | State |
|---|---|---|---|---|
| 1 | Findings of gofmt | 0 | 0 | met |
| 1 | Findings of vet | 0 | 0 | met |
| 1 | Findings of staticcheck | 0 | 0 | met |
| 1 | Findings of govulncheck | 0 | 0 | met |
| 1 | Findings of deadcode | 0 | 0 | met |
| 1 | Findings of tests | 0 | 0 | met |
| 1 | Checks run before every merge | yes | CI on every pull request into `main` | met |
| 2 | Functions with a complexity over 20 | 0 without a reason | 0, and 4 with a reason | met |
| 2 | Functions over 100 lines | 0 without a reason | 0, and 2 with a reason | met |
| 2 | Files over 500 lines | 0 without a reason | 0 | met |
| 2 | Test coverage of the program | 75 % | 81.4 % | met |
| 2 | Critical packages with 90 % coverage | all | 10 of 10 | met |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 85.3 % | met |
| 3 | Failures with a test, for each operation that changes files | all | 16 of 16 | met |
| 3 | Serious defects in the last full review | 0 | 5 (2026-12-24) | **open** |
| 4 | Full reviews in a row without a serious defect | 2 | 0 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | not in use | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `internal/audio` | 97.5 % | 84 % | 150 of 464 |
| `internal/audiotag` | 99.1 % | 93 % | 150 of 1131 |
| `internal/core` | 96.0 % | 83 % | 150 of 294 |
| `internal/folderrun` | 93.8 % | 86 % | 150 of 225 |
| `internal/fsutil` | 96.0 % | 84 % | 131 of 131 |
| `internal/img` | 97.6 % | 81 % | 150 of 598 |
| `internal/pdf` | 93.6 % | 77 % | 150 of 510 |
| `internal/protonpass` | 95.7 % | 83 % | 150 of 228 |
| `internal/recycle` | 97.7 % | 83 % | 54 of 54 |
| `internal/rename` | 96.0 % | 84 % | 150 of 271 |

## Above a size limit, without a reason

Measured: 194 files, 1685 functions.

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

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.

<details><summary>internal/audio: 24</summary>

- `apply.go:116 writeTemp: return nil for the error err`
- `apply.go:126 writeTemp: without err = out.Sync()`
- `apply.go:151 check: n != size || string(h.Sum(nil)) != string(sum[:]) with &&`
- `apply.go:164 sameAsBefore: now.Size() != before.Size() || !now.ModTime().Equal(before.ModTime()) with &&`
- `apply.go:192 describe: return nil for the error gone (no test gets there)`
- `clean.go:117 Clean: padding > 0 with >=`
- `clean.go:202 cleaner.remove: name != "" && m.Get(name) != nil with ||`
- `clean.go:261 cleaner.tagTypes: without removed[t.Kind] = true`
- `clean.go:386 Size: n >= 1<<20 with >`
- `edit.go:112 Edit.pictures: without c.Type = audiotag.PictureFront`
- `edit.go:47 FieldName: len(n) > 64 with >=`
- `edit.go:51 FieldName: r >= '0' with >`
- `edit.go:71 LoadCover: without p.Depth = 32`
- `list.go:48 List: return nil for the error err (no test gets there)`
- `replaygain.go:143 GainPlan: without m.Delete(FieldTrackPeak)`
- `replaygain.go:69 Measure: return nil for the error fmt.Errorf("%w: %d channels at %d Hz", audiodec.ErrDecode, info.Cha...`
- `undo.go:168 Undo.forget: without os.Remove(e.data)`
- `undo.go:170 Undo.forget: without u.order = slices.DeleteFunc(u.order, func(p string) bool { return p...`
- `undo.go:226 restore: without err = cerr`
- `undo.go:238 restore: without os.Remove(tmp)`
- `undo.go:73 Undo.save: u.n-- for u.n++`
- `undo.go:86 Undo.save: without err = w.Flush()`
- `undo.go:88 Undo.save: not (err == nil)`
- `undo.go:89 Undo.save: without err = cerr`

</details>

<details><summary>internal/audiotag: 10</summary>

- `ape.go:239 apeWriter.field: without w.done[upper] = true`
- `ape.go:301 lyrics3EndingAt: pos >= start with >`
- `audiotag.go:325 reader.read: n < 0 with <=`
- `audiotag.go:449 readTrailing: n > 1 with >=`
- `flac.go:157 parseFLACPicture: ok1 && ok2 && ok3 with ||`
- `flac.go:86 parseVorbis: return nil for the error damaged("Vorbis comment")`
- `id3v1.go:48 encodeID3v1: n < 256 with <=`
- `id3v2.go:52 validFrameID: len(id) > 0 with >=`
- `verify.go:87 expected: return nil for the error checkFailed("ID3v2 encoding") (no test gets there)`
- `write.go:94 AudioHash: without h.Write(b.Data)`

</details>

<details><summary>internal/core: 26</summary>

- `audio.go:102 Core.newUndo: without old.Clear()`
- `audio.go:109 Core.newUndo: without os.RemoveAll(dir)`
- `audio.go:158 ListAudio: without f.Error = sentence(err) (no test gets there)`
- `audio.go:245 audioJob: without res.Before += r.Before`
- `audio.go:246 audioJob: without res.After += r.After`
- `audio.go:325 Core.RemoveGain: without row.Changes = []string{"removed: " + strings.Join(removed, ", ")}`
- `audio.go:357 Core.Undo: without report(Progress{Done: done, Total: total})`
- `audio.go:421 TagPictureData: i >= len(m.Pictures) with >`
- `audio.go:433 DecodePicture: err != nil || c.Width*c.Height > maxShown with &&`
- `audio.go:436 DecodePicture: return nil for the error err`
- `audio.go:450 OpenCover: fi.Size() > audio.MaxPicture with >=`
- `core.go:129 Core.Close: without c.preview.Close()`
- `core.go:238 Core.PictureThumb: not (ctx.Err() == nil)`
- `core.go:252 Core.Forget: without c.preview.Forget(ids...)`
- `folder.go:56 WriteReport: return nil for the error err (no test gets there)`
- `folder.go:60 WriteReport: without err = cerr`
- `folder.go:62 WriteReport: return nil for the error err`
- `jobs.go:121 Core.CompressAll: not (r.Error == "")`
- `jobs.go:126 Core.CompressAll: without report(p)`
- `jobs.go:131 Core.CompressAll: without rows[i] = img.FileResult{}`
- `jobs.go:38 Core.Rearrange: return nil for the error err`
- `jobs.go:54 Core.Compress: return nil for the error err`
- `jobs.go:56 Core.Compress: return nil for the error err`
- `jobs.go:80 Core.Analyze: return nil for the error err`
- `passwords.go:23 ReadExport: return nil for the error errUnreadable (no test gets there)`
- `passwords.go:30 ReadExport: return nil for the error errUnreadable (no test gets there)`

</details>

<details><summary>internal/folderrun: 21</summary>

- `report.go:15 WriteReport: return nil for the error err (no test gets there)`
- `run.go:118 Run: without rows[i].Outcome, rows[i].Reason = Failed, f.Fail (no test gets there)`
- `run.go:127 Run: without r.pending = len(todo)`
- `run.go:128 Run: without r.report()`
- `run.go:174 run.file: without row.Before = before.Size()`
- `run.go:226 run.convert: return nil for the error err (no test gets there)`
- `run.go:266 run.whyKeep: written < 0 with <=`
- `run.go:266 run.whyKeep: written < 0 || size(out) != written with &&`
- `run.go:268 run.whyKeep: err != nil || now.Size() != before.Size() || !now.ModTime().Equal(b... with &&`
- `run.go:331 run.finished: without r.p.EtaMs = eta(time.Since(r.start), r.worked, r.pending)`
- `run.go:346 run.count: without r.p.Before += row.Before`
- `run.go:347 run.count: without r.p.After += row.After`
- `scan.go:106 finder.folder: return nil for the error errUnreachable (no test gets there)`
- `scan.go:123 finder.folder: fi.Mode().IsRegular() && f.t.Picks(e.Name()) with ||`
- `scan.go:150 finder.info: not (e.Type()&fs.ModeIrregular == 0)`
- `scan.go:154 finder.info: err != nil || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 with &&`
- `scan.go:192 Summarize: without s.Bytes += f.Info.Size()`
- `tools.go:101 Images.Convert: not (c.Note != "")`
- `tools.go:79 Images.OutputName: without e = ".png" (no test gets there)`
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

<details><summary>internal/img: 28</summary>

- `batch.go:114 processOne: o.Tool == Compress && r.Note == "" with ||`
- `batch.go:114 processOne: r.After >= r.Before with >`
- `batch.go:154 writeNew: not (err == nil)`
- `exif.go:182 tiffHdr.empty: without t.bo.PutUint32(t.b[next:], 0)`
- `exif.go:195 tiffHdr.zeroValue: size <= 4 with <`
- `exif.go:29 parseTIFF: len(b) < 8 with <=`
- `file.go:135 losses: i < bytes.Index(b, []byte("IDAT")) with <=`
- `file.go:45 ConvertFile: return nil for the error err (no test gets there)`
- `file.go:63 ConvertFile: without res = nil`
- `file.go:82 formatOf: return nil for the error err (no test gets there)`
- `img.go:86 readFile: return nil for the error err`
- `meta.go:121 pngText: len(b) < 2 with <=`
- `meta.go:200 webpMeta: pos+8 <= len(b) with <`
- `meta.go:203 webpMeta: pos+8+n > len(b) with >=`
- `meta.go:245 jpegWithMeta: len(m.Exif) > 0 with >=`
- `meta.go:252 jpegWithMeta: len(m.XMP) > 0 with >=`
- `meta.go:284 pngWithMeta: len(m.ICC) > 0 with >=`
- `meta.go:29 jpegMeta: len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 with &&`
- `meta.go:291 pngWithMeta: len(m.Exif) > 0 with >=`
- `meta.go:43 jpegMeta: len(seg) > len(iccHeader)+2 with >=`
- `meta.go:69 jpegSegment: n < 2 with <=`
- `meta.go:83 pngChunks: pos+12 <= len(b) with <`
- `ops.go:109 Process: return nil for the error err (no test gets there)`
- `ops.go:80 Process: without asPNG = p.Format == PNG`
- `thumb.go:53 Thumbnail: int64(cfg.Width)*int64(cfg.Height) > MaxPixels with >=`
- `thumb.go:54 Thumbnail: return nil for the error tooLarge(cfg.Width, cfg.Height) (no test gets there)`
- `thumb.go:77 shrink: long > side with >=`
- `thumb.go:82 shrink: w == b.Dx() && h == b.Dy() with ||`

</details>

<details><summary>internal/pdf: 35</summary>

- `compress.go:189 recompressOne: int64(c.Width)*int64(c.Height) > maxPixels with >=`
- `compress.go:222 recompressOne: without sd.Dict["Filter"] = types.Name("DCTDecode")`
- `edit.go:129 rearrange: return nil for the error err (no test gets there)`
- `edit.go:151 rearrange: return nil for the error err (no test gets there)`
- `edit.go:161 rearrange: return nil for the error err (no test gets there)`
- `edit.go:197 own: d["Rotate"] == nil && inh.Rotate != 0 with ||`
- `edit.go:215 editor.removeRest: return nil for the error err (no test gets there)`
- `edit.go:218 editor.removeRest: return nil for the error err (no test gets there)`
- `edit.go:234 editor.removeRest: without delete(p.d, "B")`
- `edit.go:235 editor.removeRest: without delete(p.d, "StructParents")`
- `edit.go:236 editor.removeRest: without delete(p.d, "PieceInfo")`
- `edit.go:311 editor.trimResources: err != nil || o == nil with &&`
- `edit.go:318 editor.trimResources: return nil for the error err (no test gets there)`
- `edit.go:354 editor.hasMask: err != nil || d == nil with &&`
- `edit.go:392 mentions: r <= ' ' || r > '~' || strings.ContainsRune("#()<>[]{}/%", r) with &&`
- `edit.go:44 Rearrange: return nil for the error err`
- `edit.go:85 copyPages: return nil for the error err (no test gets there)`
- `edit.go:94 copyPages: return nil for the error err (no test gets there)`
- `editbookmarks.go:104 editor.dropTree: not (err == nil)`
- `editbookmarks.go:143 editor.annotations: a["Dest"] != nil && e.toGone(a["Dest"], true) with ||`
- `editbookmarks.go:206 editor.outline: without delete(it, "Dest")`
- `editbookmarks.go:207 editor.outline: without delete(it, "A")`
- `editbookmarks.go:211 editor.outline: without visible += open`
- `editbookmarks.go:218 editor.outline: without delete(d, "Count")`
- `editbookmarks.go:219 editor.outline: *c < 0 with <=`
- `editbookmarks.go:221 editor.outline: not (depth == 0) (no test gets there)`
- `editbookmarks.go:238 chain: without link(it, "Prev", i-1)`
- `editbookmarks.go:241 chain: without link(d, "First", 0)`
- `editbookmarks.go:264 editor.form: without form["Fields"] = left`
- `editbookmarks.go:302 editor.fields: not (ok) (no test gets there)`
- `editbookmarks.go:58 editor.prune: len(n.Kids) > 0 with >=`
- `editbookmarks.go:79 editor.prune: without keys = append(keys, k)`
- `ops.go:37 plainConf: without conf.Optimize = false`
- `ops.go:40 plainConf: without conf.OptimizeDuplicateContentStreams = false`
- `resize.go:19 downscale: h > w with >=`

</details>

<details><summary>internal/protonpass: 26</summary>

- `model.go:179 parse: without slices.SortStableFunc(e.Items, func(a, b Item) int { return strings...`
- `model.go:215 Export.item: without it.Title = "(no title)"`
- `model.go:253 shown.extra: without name = "Field"`
- `model.go:270 shown.content: err == nil && n >= 0 with ||`
- `model.go:270 shown.content: n < len(names) with <=`
- `model.go:270 shown.content: n >= 0 with >`
- `model.go:314 subtitle: f.Name == name && f.Section == "" && f.Value != "" with ||`
- `model.go:397 object: ok && !slices.Contains(keys, s) with ||`
- `model.go:59 Export.Reveal: id < 0 with <=`
- `model.go:68 Export.Code: id < 0 with <=`
- `open.go:112 message: bytes.HasPrefix(t, []byte("{")) && bytes.Contains(t, []byte('"vault... with ||`
- `open.go:134 decrypt: return nil for the error err (no test gets there)`
- `open.go:162 decrypt: return nil for the error ErrNotExport (no test gets there)`
- `open.go:168 decrypt: err != nil && !bytes.HasPrefix(b, []byte("{")) with ||`
- `open.go:168 decrypt: not (err != nil)`
- `open.go:169 decrypt: return nil for the error ErrPassphrase (no test gets there)`
- `open.go:173 decrypt: return nil for the error ErrTooLarge`
- `open.go:56 Extract: return nil for the error err`
- `open.go:69 Extract: without name = dir`
- `open.go:82 Extract: return nil for the error ErrNotExport (no test gets there)`
- `open.go:90 Extract: return nil for the error ErrTooLarge (no test gets there)`
- `open.go:93 Extract: not (len(f.Extra) == 0)`
- `open.go:94 Extract: without made = time.Date(made.Year(), made.Month(), made.Day(), made.Hour()...`
- `totp.go:27 Code: len(secret) >= 10 with >`
- `totp.go:40 Code: return nil for the error errKey (no test gets there)`
- `totp.go:54 Code: period > 3600 with >=`

</details>

<details><summary>internal/recycle: 9</summary>

- `recycle_windows.go:140 New: int32(hr) >= 0 with >`
- `recycle_windows.go:140 New: not (int32(hr) >= 0)`
- `recycle_windows.go:185 recycleFile: return nil for the error err (no test gets there)`
- `recycle_windows.go:204 recycleFile: without pin.Pin(s)`
- `recycle_windows.go:205 recycleFile: without pin.Pin(s.vtbl)`
- `recycle_windows.go:282 finalPath: err != nil || n == 0 with &&`
- `recycle_windows.go:282 finalPath: err != nil || n == 0 || int(n) > len(buf) with &&`
- `recycle_windows.go:282 finalPath: int(n) > len(buf) with >=`
- `recycle_windows.go:308 KeepAwake: without runtime.LockOSThread()`

</details>

<details><summary>internal/rename: 24</summary>

- `list.go:47 List: return nil for the error err`
- `list.go:50 List: d != nil && d.IsDir() with || (no test gets there)`
- `list.go:50 List: not (d != nil) (no test gets there)`
- `list.go:61 List: return nil for the error filepath.SkipDir (no test gets there)`
- `names.go:104 match.group: 2*n+1 >= len(m.loc) || m.loc[2*n] < 0 with &&`
- `names.go:131 curly: without n = min(n, MaxName)`
- `names.go:157 curly: without v = -v (no test gets there)`
- `names.go:201 variable: without b.WriteString(m.group(0))`
- `names.go:202 variable: o.Regex && s != "" with ||`
- `names.go:214 variable: end > 0 with >=`
- `names.go:234 groupVariable: n <= groups with <`
- `names.go:235 groupVariable: without digits = s[:2] (no test gets there)`
- `names.go:245 digit: c <= '9' with <`
- `names.go:245 digit: c >= '0' with >`
- `names.go:253 random: without t = (t ^ t>>15) * (t | 1)`
- `names.go:351 replacer.find: at <= len(texts[i]) with <`
- `names.go:460 Plan: without name = stem (no test gets there)`
- `rename.go:133 Execute: without errs[i] = describe(err, ops[i].From)`
- `rename.go:156 Execute: without errs[i] = fmt.Errorf("%v The item is now named %s.", errs[i], now[i])`
- `rename.go:172 patience.setAside: err == nil || !errors.Is(err, fs.ErrExist) with &&`
- `rename.go:233 describe: return nil for the error errors.New("Access denied. The item may be in use or protected.") (no test gets there)`
- `rename.go:235 describe: return nil for the error errors.New(fsutil.Reason(err) + ".") (no test gets there)`
- `rename.go:41 ValidName: name == "." || name == ".." with &&`
- `times_windows.go:13 created: not (ok)`

</details>
