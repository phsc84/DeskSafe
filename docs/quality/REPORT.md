# desksafe: quality report

Written by `go run ./tools/quality` from the files beside it; do not edit it. [SPEC-quality.md](../SPEC-quality.md) says what the measures and levels mean.

**Level 1 (Clean).** The goal is level 3. Measured 2026-12-24 at `c2cb728`.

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
| 2 | Functions with a complexity over 20 | 0 without a reason | 22, and 5 with a reason | **open** |
| 2 | Functions over 100 lines | 0 without a reason | 5, and 3 with a reason | **open** |
| 2 | Files over 500 lines | 0 without a reason | 1 | **open** |
| 2 | Test coverage of the program | 75 % | 76.9 % | met |
| 2 | Critical packages with 90 % coverage | all | 3 of 10 | **open** |
| 3 | Deliberate bugs that the tests of the critical packages notice | 80 % | 63.3 % | **open** |
| 3 | Failures with a test, for each operation that changes files | all | 9 of 16 | **open** |
| 3 | Serious defects in the last full review | 0 | 2 (2026-12-24) | **open** |
| 4 | Full reviews in a row without a serious defect | 2 | 0 | **open** |
| 4 | Manual checklist passed | yes | no | **open** |
| 4 | Days of real use without a serious defect | 90 | not in use | **open** |

## Critical packages

Only a package's own tests count. A mutant is a deliberate bug.

| Package | Coverage | Mutants noticed | Tried |
|---|---|---|---|
| `internal/audio` | 86.4 % | 67 % | 60 of 453 |
| `internal/audiotag` | 84.9 % | 63 % | 60 of 1082 |
| `internal/core` | 85.1 % | 73 % | 60 of 292 |
| `internal/folderrun` | 91.1 % | 80 % | 60 of 226 |
| `internal/fsutil` | 88.6 % | 55 % | 60 of 118 |
| `internal/img` | 81.5 % | 48 % | 60 of 561 |
| `internal/pdf` | 77.0 % | 53 % | 60 of 491 |
| `internal/protonpass` | 91.9 % | 77 % | 60 of 215 |
| `internal/recycle` | 80.6 % | 44 % | 54 of 54 |
| `internal/rename` | 93.9 % | 78 % | 60 of 282 |

## Above a size limit, without a reason

Measured: 190 files, 1576 functions.

| Where | Value |
|---|---|
| `internal/audiotag/id3v2_write.go encodeID3v2` | 43 complexity |
| `internal/gui/focus_windows.go native.key` | 38 complexity |
| `internal/gui/input_windows.go builder.field` | 37 complexity |
| `internal/audio/clean.go Clean` | 35 complexity |
| `internal/gui/render_windows.go native.renderNow` | 32 complexity |
| `internal/audiotag/id3v2_write.go id3Targets` | 31 complexity |
| `internal/gui/signature_windows.go signature` | 30 complexity |
| `internal/audio/clean.go tagChanges` | 28 complexity |
| `internal/folderrun/run.go run.file` | 28 complexity |
| `internal/audiodec/audiodec.go decode` | 27 complexity |
| `internal/rename/names.go template` | 27 complexity |
| `internal/img/meta.go jpegMeta` | 26 complexity |
| `internal/folderrun/scan.go Find` | 25 complexity |
| `internal/rename/regex/class.go parser.character` | 24 complexity |
| `internal/rename/regex/class.go parser.class` | 24 complexity |
| `internal/app/tagpanel.go editTags.cover` | 23 complexity |
| `internal/audiotag/flac.go readFLAC` | 23 complexity |
| `internal/pdf/edit.go editor.removeRest` | 23 complexity |
| `internal/pdf/edit.go editor.trimResources` | 23 complexity |
| `internal/audiotag/id3v2.go readID3v2At` | 22 complexity |
| `internal/gui/render_windows.go native.renderBody` | 21 complexity |
| `internal/pdf/editbookmarks.go editor.outline` | 21 complexity |
| `internal/gui/widget/tiles.go` | 505 lines in the file |
| `internal/audiotag/id3v2_write.go encodeID3v2` | 125 lines |
| `internal/gui/input_windows.go builder.field` | 116 lines |
| `internal/heif/heiftest/mux.go File.Bytes` | 108 lines |
| `internal/audiodec/audiodec.go decode` | 107 lines |
| `internal/audio/clean.go Clean` | 106 lines |

## Failure tests

| Operation | crash | disk full | drive missing | cancel |
|---|---|---|---|---|
| Write a new file | `internal/fsutil TestSweepTemp` | `internal/fsutil TestWriteAtomic` | **open** | `internal/app TestArchiveAndCancel` |
| Rename files | **open** | n/a: renaming writes no content | **open** | **open** |
| Save audio tags | `internal/fsutil TestSweepTemp` | `internal/audio TestApplyLeavesOriginal` | **open** | `internal/audio TestApplyLeavesOriginal` |
| Folder run with Delete originals | **open** | **open** | `internal/folderrun TestFolderDisappears` | `internal/folderrun TestRunCancel` |

## Full reviews

| Date | Review | Serious defects | Items |
|---|---|---|---|
| 2026-12-24 | Refactoring round 1 | 2 | RF-1, RF-11 |
| 2026-12-24 | Refactoring round 2 | 2 | RF-20, RF-23 |

## Mutants no test noticed

After each of these changes all tests of the package still passed. Some change nothing that matters; the others show what a test is missing.

<details><summary>internal/audio: 20</summary>

- `apply.go:131 writeTemp: without os.Remove(tmp)`
- `apply.go:61 Apply: return nil for the error err (no test gets there)`
- `apply.go:77 Apply: without fsutil.SweepTemp(filepath.Dir(path))`
- `apply.go:80 Apply: without err = check(tmp, size, sum, f.Format, hash, p)`
- `clean.go:186 Clean: without c.After = int64(p.PaddingBytes(f))`
- `clean.go:233 tagChanges: without keep = true`
- `clean.go:258 tagChanges: len(p.Meta.Fields) > 0 || len(p.Meta.Pictures) > 0 with && (no test gets there)`
- `clean.go:258 tagChanges: not (len(p.Meta.Fields) > 0) (no test gets there)`
- `clean.go:284 standardName: not (format == audiotag.FLAC)`
- `edit.go:65 LoadCover: not (format != "jpeg")`
- `edit.go:90 EditPlan: without c.Type = audiotag.PictureFront`
- `list.go:61 List: err != nil || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 with &&`
- `replaygain.go:124 keepPlan: not (tag.Version == 4)`
- `undo.go:142 Undo.Restore: e != nil && e.after != nil with ||`
- `undo.go:158 Undo.Restore: without progress(i+1, len(list)) (no test gets there)`
- `undo.go:193 restore: return nil for the error err (no test gets there)`
- `undo.go:239 restore: return nil for the error err (no test gets there)`
- `undo.go:67 Undo.Clear: without u.entries = map[string]*undoEntry{} (no test gets there)`
- `undo.go:68 Undo.Clear: without u.order = nil (no test gets there)`
- `undo.go:82 Undo.save: not (err == nil)`

</details>

<details><summary>internal/audiotag: 22</summary>

- `ape.go:121 apePicture: i < 0 with <=`
- `ape.go:235 lyrics3EndingAt: i >= 0 with >`
- `audiotag.go:264 Metadata.Set: i >= 0 with > (no test gets there)`
- `audiotag.go:264 Metadata.Set: not (i >= 0) (no test gets there)`
- `audiotag.go:323 reader.read: off < 0 || n < 0 || off > rd.size with &&`
- `flac.go:133 parseFLACPicture: len(b) < 4 with <=`
- `flac.go:195 vorbisName: r < 0x20 || r > 0x7D with &&`
- `flac.go:244 encodeFLACHead: len(m.Fields) > 0 || m.Vendor != "" with &&`
- `flac.go:28 readFLAC: off+4+n > end with >=`
- `flac.go:28 readFLAC: typ == 127 || off+4+n > end with &&`
- `flac.go:55 readFLAC: not (typ == BlockPicture)`
- `id3v1.go:26 readID3v1: without comment = comment[:28]`
- `id3v2.go:108 readID3v2At: off > len(body) with >= (no test gets there)`
- `id3v2.go:164 parseFrames: ver == 3 || !isSyncsafe(b) with &&`
- `id3v2.go:196 parseFrames: ver > 2 with >=`
- `id3v2.go:233 decodeFrame: skip-- for skip++ (no test gets there)`
- `id3v2.go:55 deunsync: i+1 < len(b) with <=`
- `id3v2.go:86 readID3v2At: without total += 10 (no test gets there)`
- `id3v2_write.go:212 id3Targets: without id = "USLT" (no test gets there)`
- `mpeg.go:76 findMPEG: frameLen(rd.peek(next, 4)) > 0 with >=`
- `text.go:58 fitsLatin1: not (r <= 0x9F)`
- `verify.go:85 expected: return nil for the error err (no test gets there)`

</details>

<details><summary>internal/core: 16</summary>

- `audio.go:151 ListAudio: without f.Error = sentence(err) (no test gets there)`
- `audio.go:152 ListAudio: p.Done-- for p.Done++`
- `audio.go:182 readAudio: return nil for the error err`
- `audio.go:203 CheckTags: o.Padding > audiotag.PadNone with >=`
- `audio.go:220 audioJob: without p.Current = files[i].Name()`
- `audio.go:221 audioJob: p.Done-- for p.Done++`
- `audio.go:228 audioJob: without *r = AudioRow{}`
- `audio.go:254 Core.PreviewClean: without o.Tags = CheckTags(o.Tags)`
- `audio.go:277 Core.Clean: without row.Changes = changes`
- `audio.go:295 Core.Gain: not (gr.Measurement.NoMD5)`
- `audio.go:296 Core.Gain: without row.Note = "no MD5 to check" (no test gets there)`
- `audio.go:471 PictureName: without kind = "Picture" (no test gets there)`
- `audio.go:85 Core.Renamed: without c.undo.mu.Lock() (no test gets there)`
- `folder.go:56 WriteReport: return nil for the error err (no test gets there)`
- `jobs.go:103 sum: without b.Before += r.Before`
- `passwords.go:23 ReadExport: return nil for the error errUnreadable (no test gets there)`

</details>

<details><summary>internal/folderrun: 12</summary>

- `run.go:102 Run: return nil for the error err (no test gets there)`
- `run.go:147 Run: without r.p.Current, r.p.EtaMs = "", 0`
- `run.go:165 run.file: without r.stop(errors.New("The output drive is full.")) (no test gets there)`
- `run.go:256 run.complete: return nil for the error err (no test gets there)`
- `run.go:260 run.complete: without err = cerr`
- `run.go:290 run.started: without r.p.Current = rel`
- `run.go:295 run.finished: r.worked-- for r.worked++`
- `run.go:297 run.finished: without r.p.EtaMs = eta(time.Since(r.start), r.worked, r.pending)`
- `scan.go:179 Summarize: none && s.Files > 0 with ||`
- `scan.go:191 sameDir: not (err1 == nil)`
- `scan.go:93 Find: not (rel == "") (no test gets there)`
- `scan.go:94 Find: return nil for the error errUnreachable (no test gets there)`

</details>

<details><summary>internal/fsutil: 27</summary>

- `atomic.go:34 WriteAtomic: without done = true`
- `atomic.go:50 SameFile: not (a == b) (no test gets there)`
- `atomic.go:57 SameFile: err1 == nil && err2 == nil with ||`
- `atomic.go:69 GoneError.Unwrap: return nil for the error e.Err`
- `info_windows.go:24 CopyTimes: not (ok)`
- `info_windows.go:25 CopyTimes: without created = windows.Filetime(d.CreationTime)`
- `info_windows.go:29 CopyTimes: return nil for the error &os.PathError{Op: "settime", Path: path, Err: err} (no test gets there)`
- `info_windows.go:38 CopyTimes: return nil for the error &os.PathError{Op: "settime", Path: path, Err: err} (no test gets there)`
- `names.go:39 Names.Place: not (!errors.Is(err, fs.ErrExist)) (no test gets there)`
- `names.go:41 Names.Place: return nil for the error err (no test gets there)`
- `names.go:45 Names.Place: return nil for the error fmt.Errorf("no free name for %s", name) (no test gets there)`
- `names.go:72 Names.reserve: return nil for the error err`
- `names.go:74 Names.reserve: without n.taken[key] = true`
- `rename_windows.go:17 RenameNoReplace: return nil for the error &os.LinkError{Op: "rename", Old: from, New: to, Err: err} (no test gets there)`
- `rename_windows.go:21 RenameNoReplace: return nil for the error &os.LinkError{Op: "rename", Old: from, New: to, Err: err} (no test gets there)`
- `replace_windows.go:104 keepCreation: not (!ok)`
- `replace_windows.go:109 keepCreation: not (err != nil)`
- `replace_windows.go:114 keepCreation: not (err != nil)`
- `replace_windows.go:118 keepCreation: without windows.SetFileTime(h, &created, nil, nil)`
- `replace_windows.go:123 InUse: errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, w... with &&`
- `replace_windows.go:42 replace: return nil for the error &os.LinkError{Op: "replace", Old: src, New: dst, Err: err} (no test gets there)`
- `replace_windows.go:46 replace: return nil for the error &os.LinkError{Op: "replace", Old: src, New: dst, Err: err} (no test gets there)`
- `replace_windows.go:52 replace: errors.Is(e, windows.ERROR_SHARING_VIOLATION) || errors.Is(e, windo... with &&`
- `replace_windows.go:62 replace: return nil for the error &os.LinkError{Op: "replace", Old: src, New: dst, Err: err} (no test gets there)`
- `replace_windows.go:64 replace: not (statErr == nil)`
- `replace_windows.go:88 rescue: without time.Sleep(50 * time.Millisecond)`
- `temp.go:67 isTemp: len(name) > len(AuxSuffix)+1 with >=`

</details>

<details><summary>internal/img: 31</summary>

- `batch.go:112 processOne: without r.After = int64(len(out.Data))`
- `batch.go:157 writeNew: not (err == nil)`
- `batch.go:162 writeNew: return nil for the error err (no test gets there)`
- `batch.go:55 Run: return nil for the error err (no test gets there)`
- `exif.go:29 parseTIFF: len(b) < 8 with <=`
- `file.go:112 verifyFile: len(src.Exif) > 0 && len(m.Exif) == 0 with || (no test gets there)`
- `file.go:115 verifyFile: not (len(m.XMP) == 0) (no test gets there)`
- `file.go:116 verifyFile: without lost = append(lost, "XMP too large, not kept") (no test gets there)`
- `file.go:133 losses: i >= 0 with >`
- `file.go:158 gifFrames: pos-- for pos++`
- `file.go:166 gifFrames: pos+10 > len(b) || binary.LittleEndian.Uint16(b[pos+5:]) == 0 with &&`
- `file.go:36 ConvertFile: not (f == JPEG) (no test gets there)`
- `file.go:49 ConvertFile: without c.Losses = append(c.Losses, "transparency is not kept") (no test gets there)`
- `file.go:59 ConvertFile: not (!verify) (no test gets there)`
- `file.go:75 formatOf: not (err != nil) (no test gets there)`
- `file.go:98 verifyFile: without im, err = jpeg.Decode(bytes.NewReader(b)) (no test gets there)`
- `file.go:99 verifyFile: without m = jpegMeta(b) (no test gets there)`
- `img.go:245 toNRGBA: not (n.Rect.Min == (image.Point{}))`
- `meta.go:103 pngMeta: not (j >= 0)`
- `meta.go:121 webpMeta: len(b) < 12 with <=`
- `meta.go:121 webpMeta: len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" with &&`
- `meta.go:124 webpMeta: not (pos+8 <= len(b))`
- `meta.go:133 webpMeta: without m.ICC = bytes.Clone(data) (no test gets there)`
- `meta.go:136 webpMeta: without m.Exif = Exif(bytes.Clone(data)) (no test gets there)`
- `meta.go:41 jpegMeta: marker == 0xD8 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01 with &&`
- `meta.go:42 jpegMeta: pos-- for pos++ (no test gets there)`
- `meta.go:49 jpegMeta: n < 2 || pos+2+n > len(b) with &&`
- `meta.go:63 jpegMeta: len(icc) > 0 with >=`
- `meta.go:64 jpegMeta: without sort.Slice(icc, func(i, j int) bool { return icc[i].seq < icc[j].se...`
- `ops.go:80 Process: without asPNG = p.Format == PNG`
- `thumb.go:34 Thumbnail: max(im.Thumb.Width, im.Thumb.Height) >= minThumb with >`

</details>

<details><summary>internal/pdf: 28</summary>

- `compress.go:100 recompressJPEGs: ok && eligible(sd) with ||`
- `compress.go:145 eligible: f.Name == "DCTDecode" || f.Name == "JPXDecode" with && (no test gets there)`
- `compress.go:186 recompressOne: int64(c.Width)*int64(c.Height) > maxPixels with >=`
- `compress.go:87 Compress: return nil for the error err (no test gets there)`
- `compress.go:97 recompressJPEGs: e == nil || e.Free with &&`
- `compress.go:97 recompressJPEGs: e == nil || e.Free || e.Object == nil with &&`
- `edit.go:143 rearrange: return nil for the error errors.New("the page tree lists a page twice") (no test gets there)`
- `edit.go:171 rearrange: without pc.PageCount = len(edits)`
- `edit.go:180 own: d["MediaBox"] == nil && inh.MediaBox != nil with ||`
- `edit.go:186 own: d["Rotate"] == nil && inh.Rotate != 0 with ||`
- `edit.go:247 editor.removeRest: without delete(p.d, "PieceInfo")`
- `edit.go:330 editor.trimResources: return nil for the error err (no test gets there)`
- `edit.go:374 mentions: bytes.IndexByte(rest[:end], '#') >= 0 with >`
- `editbookmarks.go:103 editor.dropTree: without delete(e.Names, name)`
- `editbookmarks.go:144 editor.annotations: without delete(a, "Dest")`
- `editbookmarks.go:187 editor.outline: without seen[int(ref.ObjectNumber)] = true`
- `editbookmarks.go:209 editor.outline: visible-- for visible++`
- `editbookmarks.go:225 editor.outline: without link(it, "Next", i+1)`
- `editbookmarks.go:258 editor.form: not (len(left) == 0)`
- `editbookmarks.go:306 editor.fields: without d["Kids"] = some`
- `editbookmarks.go:62 editor.prune: not (err != nil)`
- `editbookmarks.go:65 editor.prune: not (left)`
- `editbookmarks.go:84 editor.prune: return nil for the error err (no test gets there)`
- `ops.go:86 Merge: return nil for the error fmt.Errorf("merge needs at least two input files") (no test gets there)`
- `resize.go:15 downscale: not (h <= maxDim)`
- `resize.go:65 boxFilter: not (x < x1) (no test gets there)`
- `resize.go:71 boxFilter: without acc[c] = (acc[c] + n/2) / n (no test gets there)`
- `resize.go:73 boxFilter: without write(dx, dy, acc) (no test gets there)`

</details>

<details><summary>internal/protonpass: 14</summary>

- `model.go:152 parse: err != nil || len(raw.Vaults) == 0 with &&`
- `model.go:343 passkeys: not (site == "")`
- `model.go:344 passkeys: without site = k.RpID (no test gets there)`
- `model.go:371 object: ok && !slices.Contains(keys, s) with ||`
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

<details><summary>internal/recycle: 30</summary>

- `recycle_windows.go:140 New: int32(hr) >= 0 with >`
- `recycle_windows.go:140 New: not (int32(hr) >= 0)`
- `recycle_windows.go:151 Bin.Close: without b.once.Do(func() { close(b.requests) })`
- `recycle_windows.go:151 Bin.Close: without close(b.requests)`
- `recycle_windows.go:167 recycleFile: return nil for the error err (no test gets there)`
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

<details><summary>internal/rename: 13</summary>

- `list.go:30 Stat: return nil for the error err (no test gets there)`
- `list.go:50 List: d != nil && d.IsDir() with || (no test gets there)`
- `list.go:60 List: not (d.IsDir())`
- `names.go:104 match.group: 2*n+1 >= len(m.loc) || m.loc[2*n] < 0 with &&`
- `names.go:131 curly: without n = min(n, MaxName)`
- `names.go:190 template: without add(func(b *strings.Builder, m *match) { b.WriteString(m.group(0)) })`
- `names.go:190 template: without b.WriteString(m.group(0))`
- `names.go:343 replacer.find: at <= len(texts[i]) with <`
- `rename.go:133 Execute: without errs[i] = describe(err) (no test gets there)`
- `rename.go:172 patience.setAside: err == nil || !errors.Is(err, fs.ErrExist) || n >= 1000 with &&`
- `rename.go:172 patience.setAside: n >= 1000 with >`
- `rename.go:218 describe: return nil for the error errors.New("The item no longer exists.") (no test gets there)`
- `rename.go:41 ValidName: name == "." || name == ".." with &&`

</details>
