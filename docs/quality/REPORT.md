# desksafe: quality report

Written by `go run ./tools/quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 2 (Maintainable).** The goal is level 3. Measured 2026-12-24 at `14b2811`.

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
| 2 | Functions with a complexity over 20 | 0 without a reason | 0, and 5 with a reason | met |
| 2 | Functions over 100 lines | 0 without a reason | 0, and 3 with a reason | met |
| 2 | Files over 500 lines | 0 without a reason | 0 | met |
| 2 | Test coverage of the program | 75 % | 80.9 % | met |
| 2 | Critical packages with 90 % coverage | all | 10 of 10 | met |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 79.0 %, 8 packages missing or out of date | **unknown** |
| 3 | Failures with a test, for each operation that changes files | all | 10 of 16 | **open** |
| 3 | Serious defects in the last full review | 0 | 5 (2026-12-24) | **open** |
| 4 | Full reviews in a row without a serious defect | 2 | 0 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | not in use | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `internal/audio` | 97.0 % | 78 %, out of date | 60 of 464 |
| `internal/audiotag` | 99.1 % | 77 %, out of date | 60 of 1150 |
| `internal/core` | 96.6 % | 82 %, out of date | 60 of 294 |
| `internal/folderrun` | 91.0 % | 80 %, out of date | 60 of 225 |
| `internal/fsutil` | 95.1 % | 70 %, out of date | 60 of 128 |
| `internal/img` | 97.4 % | 87 %, out of date | 60 of 598 |
| `internal/pdf` | 94.0 % | 80 % | 60 of 493 |
| `internal/protonpass` | 91.9 % | 75 %, out of date | 60 of 228 |
| `internal/recycle` | 93.5 % | 46 % | 54 of 54 |
| `internal/rename` | 93.9 % | 82 %, out of date | 60 of 271 |

## Above a size limit, without a reason

Measured: 192 files, 1648 functions.

None.

## Failure tests

| Operation | crash | disk full | drive missing | cancel |
|---|---|---|---|---|
| Write a new file | `internal/fsutil TestSweepTemp` | `internal/fsutil TestWriteAtomic` | **open**, `internal/fsutil TestDriveGoneWhileWriting` does not exist | `internal/app TestArchiveAndCancel` |
| Rename files | **open**, `internal/rename TestStopWhileRenaming` does not exist | n/a: renaming writes no content | **open**, `internal/rename TestDriveGoneWhileRenaming` does not exist | n/a: a rename run can't be cancelled; closing the window waits for it |
| Save audio tags | `internal/fsutil TestSweepTemp` | `internal/audio TestApplyLeavesOriginal` | **open**, `internal/audio TestDriveGoneWhileSaving` does not exist | `internal/audio TestApplyLeavesOriginal` |
| Folder run with Delete originals | **open**, `internal/folderrun TestOriginalGoesLast` does not exist | **open**, `internal/folderrun TestDiskFull` does not exist | `internal/folderrun TestFolderDisappears` | `internal/folderrun TestRunCancel` |

## Full reviews

| Date | Review | Serious defects | Items |
|---|---|---|---|
| 2026-12-24 | Refactoring round 1 | 2 | RF-1, RF-11 |
| 2026-12-24 | Refactoring round 2 | 2 | RF-20, RF-23 |
| 2026-12-24 | Full review of the critical packages (RF-38) | 5 | SF-1, SF-2, SF-3, SF-4, SF-6 |

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.

<details><summary>internal/audio: 13</summary>

- `apply.go:131 writeTemp: without os.Remove(tmp)`
- `apply.go:77 Apply: without fsutil.SweepTemp(filepath.Dir(path))`
- `apply.go:80 Apply: without err = check(tmp, size, sum, f.Format, hash, p)`
- `clean.go:213 cleaner.remove: without m.Items = nil`
- `clean.go:246 cleaner.tagTypes: f.Format == audiotag.FLAC && strings.Contains(strings.Join(f.Warnin... with ||`
- `clean.go:280 cleaner.added: not (len(p.Meta.Pictures) > 0)`
- `clean.go:334 standardName: not (format == audiotag.FLAC)`
- `edit.go:108 Edit.pictures: len(e.RemoveTypes) > 0 with >=`
- `edit.go:65 LoadCover: not (format != "jpeg")`
- `list.go:65 List: err != nil || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 with &&`
- `replaygain.go:126 keepPlan: not (tag.Version == 4)`
- `undo.go:193 restore: return nil for the error err (no test gets there)`
- `undo.go:82 Undo.save: not (err == nil)`

</details>

<details><summary>internal/audiotag: 14</summary>

- `ape.go:137 apePicture: i < 0 with <=`
- `ape.go:212 apeWriter.inPlaceOf: without w.pics = slices.Delete(w.pics, i, i+1)`
- `ape.go:309 lyrics3EndingAt: i >= 0 with >`
- `flac.go:133 parseFLACPicture: len(b) < 4 with <=`
- `id3v1.go:27 readID3v1: without comment = comment[:28]`
- `id3v2.go:169 parseFrames: ver == 3 || !isSyncsafe(b) with &&`
- `id3v2.go:201 parseFrames: ver > 2 with >=`
- `id3v2.go:52 deunsync: i+1 < len(b) with <=`
- `id3v2_frames.go:199 textFrame: without record(id, values)`
- `id3v2_frames.go:239 dateWithDay: len(year) == 4 && isDigits(year) with ||`
- `id3v2_write.go:85 id3Writer.inPlaceOf: it.pic >= 0 with >`
- `verify.go:85 expected: return nil for the error err (no test gets there)`
- `write.go:169 File.merged: without from[up] = t.Label()`
- `write.go:201 Metadata.mergePictures: without p.Data = slices.Clone(p.Data)`

</details>

<details><summary>internal/core: 11</summary>

- `audio.go:158 ListAudio: without f.Error = sentence(err) (no test gets there)`
- `audio.go:161 ListAudio: p.Done-- for p.Done++`
- `audio.go:191 readAudio: return nil for the error err`
- `audio.go:229 audioJob: without p.Current = files[i].Name()`
- `audio.go:230 audioJob: p.Done-- for p.Done++`
- `audio.go:237 audioJob: without *r = AudioRow{}`
- `audio.go:263 Core.PreviewClean: without o.Tags = CheckTags(o.Tags)`
- `audio.go:286 Core.Clean: without row.Changes = changes`
- `folder.go:56 WriteReport: return nil for the error err (no test gets there)`
- `jobs.go:103 sum: without b.Before += r.Before`
- `passwords.go:23 ReadExport: return nil for the error errUnreadable (no test gets there)`

</details>

<details><summary>internal/folderrun: 12</summary>

- `run.go:102 Run: return nil for the error err (no test gets there)`
- `run.go:147 Run: without r.p.Current, r.p.EtaMs = "", 0`
- `run.go:226 run.convert: return nil for the error err (no test gets there)`
- `run.go:249 run.place: return nil for the error err (no test gets there)`
- `run.go:285 run.takeName: without row.Warnings = append(row.Warnings, "couldn't be renamed to "+final... (no test gets there)`
- `run.go:297 run.complete: return nil for the error err (no test gets there)`
- `run.go:324 run.started: without r.p.Current = rel`
- `run.go:329 run.finished: r.worked-- for r.worked++`
- `run.go:331 run.finished: without r.p.EtaMs = eta(time.Since(r.start), r.worked, r.pending)`
- `scan.go:129 finder.folder: without f.found(len(f.files)) (no test gets there)`
- `scan.go:154 finder.info: err != nil || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 with &&`
- `scan.go:197 Summarize: none && s.Files > 0 with ||`

</details>

<details><summary>internal/fsutil: 18</summary>

- `atomic.go:17 Sync: without err = f.Sync()`
- `atomic.go:19 Sync: without err = cerr`
- `atomic.go:55 WriteAtomic: without done = true`
- `atomic.go:71 SameFile: not (a == b) (no test gets there)`
- `atomic.go:78 SameFile: err1 == nil && err2 == nil with ||`
- `atomic.go:90 GoneError.Unwrap: return nil for the error e.Err`
- `info_windows.go:24 CopyTimes: not (ok)`
- `names.go:45 Names.Place: return nil for the error fmt.Errorf("no free name for %s", name) (no test gets there)`
- `names.go:74 Names.reserve: without n.taken[key] = true`
- `replace_windows.go:101 rescue: without time.Sleep(50 * time.Millisecond)`
- `replace_windows.go:117 keepCreation: not (!ok)`
- `replace_windows.go:122 keepCreation: not (err != nil)`
- `replace_windows.go:127 keepCreation: not (err != nil)`
- `replace_windows.go:131 keepCreation: without windows.SetFileTime(h, &created, nil, nil)`
- `replace_windows.go:62 replace: errors.Is(e, windows.ERROR_SHARING_VIOLATION) || errors.Is(e, windo... with &&`
- `replace_windows.go:75 replace: return nil for the error &os.LinkError{Op: "replace", Old: src, New: dst, Err: err} (no test gets there)`
- `replace_windows.go:77 replace: not (statErr == nil)`
- `temp.go:67 isTemp: len(name) > len(AuxSuffix)+1 with >=`

</details>

<details><summary>internal/img: 8</summary>

- `exif.go:29 parseTIFF: len(b) < 8 with <=`
- `file.go:135 losses: i >= 0 with >`
- `img.go:245 toNRGBA: not (n.Rect.Min == (image.Point{}))`
- `meta.go:170 unkept: typ == "tEXt" || typ == "zTXt" || typ == "iTXt" with &&`
- `meta.go:197 webpMeta: len(b) < 12 with <=`
- `meta.go:197 webpMeta: len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" with &&`
- `ops.go:80 Process: without asPNG = p.Format == PNG`
- `thumb.go:34 Thumbnail: max(im.Thumb.Width, im.Thumb.Height) >= minThumb with >`

</details>

<details><summary>internal/pdf: 12</summary>

- `compress.go:87 Compress: return nil for the error err (no test gets there)`
- `compress.go:97 recompressJPEGs: e == nil || e.Free with &&`
- `compress.go:97 recompressJPEGs: e == nil || e.Free || e.Object == nil with &&`
- `edit.go:171 rearrange: without pc.PageCount = len(edits)`
- `edit.go:180 own: d["MediaBox"] == nil && inh.MediaBox != nil with ||`
- `edit.go:186 own: d["Rotate"] == nil && inh.Rotate != 0 with ||`
- `edit.go:225 editor.removeRest: without delete(p.d, "PieceInfo")`
- `edit.go:228 editor.removeRest: without clear(p.d)`
- `edit.go:384 mentions: bytes.IndexByte(rest[:end], '#') >= 0 with >`
- `editbookmarks.go:237 chain: without it["Parent"] = self`
- `editbookmarks.go:307 editor.fields: without d["Kids"] = some`
- `editbookmarks.go:84 editor.prune: return nil for the error err`

</details>

<details><summary>internal/protonpass: 15</summary>

- `model.go:152 parse: err != nil || len(raw.Vaults) == 0 with &&`
- `model.go:270 shown.content: n >= 0 with >`
- `model.go:369 passkeys: not (site == "")`
- `model.go:370 passkeys: without site = k.RpID (no test gets there)`
- `model.go:397 object: ok && !slices.Contains(keys, s) with ||`
- `model.go:68 Export.Code: not (id < 0) (no test gets there)`
- `model.go:68 Export.Code: not (id >= len(e.fields)) (no test gets there)`
- `model.go:69 Export.Code: return nil for the error errKey (no test gets there)`
- `open.go:115 message: len(b) > 2 with >=`
- `open.go:172 decrypt: return nil for the error ErrTooLarge (no test gets there)`
- `open.go:52 Extract: return nil for the error ErrTooLarge (no test gets there)`
- `open.go:55 Extract: return nil for the error err`
- `open.go:89 Extract: return nil for the error ErrTooLarge (no test gets there)`
- `open.go:93 Extract: without made = time.Date(made.Year(), made.Month(), made.Day(), made.Hour()...`
- `totp.go:54 Code: period < 1 with <=`

</details>

<details><summary>internal/recycle: 29</summary>

- `recycle_windows.go:140 New: int32(hr) >= 0 with >`
- `recycle_windows.go:140 New: not (int32(hr) >= 0)`
- `recycle_windows.go:151 Bin.Close: without b.once.Do(func() { close(b.requests) })`
- `recycle_windows.go:151 Bin.Close: without close(b.requests)`
- `recycle_windows.go:171 recycleFile: return nil for the error err (no test gets there)`
- `recycle_windows.go:176 recycleFile: return nil for the error fail("starting", hr) (no test gets there)`
- `recycle_windows.go:181 recycleFile: return nil for the error fail("options", hr) (no test gets there)`
- `recycle_windows.go:191 recycleFile: without pin.Pin(s)`
- `recycle_windows.go:192 recycleFile: without pin.Pin(s.vtbl)`
- `recycle_windows.go:195 recycleFile: return nil for the error fail("preparing", hr) (no test gets there)`
- `recycle_windows.go:201 recycleFile: without op.call(vtAnyOperationsAbort, uintptr(unsafe.Pointer(&aborted)))`
- `recycle_windows.go:202 recycleFile: aborted != 0 || !s.recycled with &&`
- `recycle_windows.go:203 recycleFile: return nil for the error ErrNotRecycled (no test gets there)`
- `recycle_windows.go:206 recycleFile: return nil for the error ErrNotRecycled (no test gets there)`
- `recycle_windows.go:225 comObject.release: not (o != 0)`
- `recycle_windows.go:226 comObject.release: without o.call(vtRelease)`
- `recycle_windows.go:258 finalPath: not (err != nil)`
- `recycle_windows.go:263 finalPath: not (err != nil)`
- `recycle_windows.go:269 finalPath: err != nil || n == 0 with &&`
- `recycle_windows.go:269 finalPath: err != nil || n == 0 || int(n) > len(buf) with &&`
- `recycle_windows.go:269 finalPath: int(n) > len(buf) with >=`
- `recycle_windows.go:269 finalPath: not (err != nil)`
- `recycle_windows.go:269 finalPath: not (int(n) > len(buf))`
- `recycle_windows.go:269 finalPath: not (n == 0)`
- `recycle_windows.go:292 KeepAwake: without runtime.LockOSThread()`
- `recycle_windows.go:294 KeepAwake: without procSetThreadExecutionState.Call(esContinuous | esSystemRequired)`
- `recycle_windows.go:297 KeepAwake: without procSetThreadExecutionState.Call(esContinuous) (no test gets there)`
- `recycle_windows.go:301 KeepAwake: without close(stop)`
- `recycle_windows.go:301 KeepAwake: without once.Do(func() { close(stop) })`

</details>

<details><summary>internal/rename: 11</summary>

- `list.go:30 Stat: return nil for the error err (no test gets there)`
- `list.go:50 List: d != nil && d.IsDir() with || (no test gets there)`
- `list.go:60 List: not (d.IsDir())`
- `names.go:104 match.group: 2*n+1 >= len(m.loc) || m.loc[2*n] < 0 with &&`
- `names.go:131 curly: without n = min(n, MaxName)`
- `names.go:205 variable: end > 1 with >=`
- `names.go:351 replacer.find: at <= len(texts[i]) with <`
- `rename.go:133 Execute: without errs[i] = describe(err, ops[i].From) (no test gets there)`
- `rename.go:172 patience.setAside: err == nil || !errors.Is(err, fs.ErrExist) || n >= 1000 with &&`
- `rename.go:172 patience.setAside: n >= 1000 with >`
- `rename.go:41 ValidName: name == "." || name == ".." with &&`

</details>
