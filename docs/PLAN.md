# Plan: 1.0

| | |
|---|---|
| Status | All tools are built; round 4 done: level 3 (2026-12-25). Next: the test with real files, then 1.0 |
| Goal | Release 1.0 at level 3 of [SPEC-quality.md](SPEC-quality.md) |
| Earlier plans | The phases 0 to 6: `git show e945568:docs/PLAN.md`; refactoring rounds 1 to 3: `docs/PLAN-refactoring.md` at `8be5873`, `def3556` and `e945568` |

## Open

| ID | What | Who | State |
|---|---|---|---|
| RF-36 | Tests that notice 80 % of the deliberate bugs | Developer | done 2026-12-24: 85.3 % |
| RF-37 | A test for each failure of an operation that changes files | Developer | done 2026-12-24 |
| RF-38 | Full review of all critical packages | Developer | done 2026-12-24: 5 serious, SF-1 to SF-7 |
| RF-39 | Second full review, after the fixes | Developer | done 2026-12-24: 5 serious, SF-8 to SF-13 |
| RF-40 | Third full review, after the fixes | Developer | done 2026-12-24: 4 serious, SF-14 to SF-17 |
| RF-41 | Fourth full review, after the fixes | Developer | done 2026-12-24: 9 serious, SF-18 to SF-30 |
| RF-42 | Fifth full review, after the fixes | Developer | done 2026-12-24: 8 serious, SF-31 to SF-41 |
| RF-43 | Sixth full review. Questions: are the fixes of SF-31 to SF-41 right themselves; what does a file say about itself that the code believes without looking (sizes, numbers, flags, types); and what does a write or a deletion take away that no row names? | Developer | done 2026-12-24: 7 serious, SF-42 to SF-49 |
| RF-44 | Seventh full review. Questions: are the fixes of SF-42 to SF-49 right themselves; what do the libraries (pdfcpu, Ghostscript, the picture decoders) leave out or change without an error; and what happens when two inputs have the same name, number or key? | Developer | done 2026-12-25: 8 serious, SF-50 to SF-58 |
| RF-45 | Eighth full review. Questions: are the fixes of SF-50 to SF-58 right themselves; what does DeskSafe say to the user that isn't so (a result line, an info line, a report) or not say; and what happens at the borders: an empty file, one of a page, a frame or a sample, the largest one? | Developer | done 2026-12-25: 2 serious, SF-59 to SF-61 |
| RF-46 | Ninth full review. Questions: are the fixes of SF-59 to SF-61 right themselves; what happens when the output of one tool is the input of the next, or a run is repeated; and where is a value made up, cut or rounded: a date, a name, a number, a size? | Developer | done 2026-12-25: 4 serious, SF-62 to SF-67 |
| RF-47 | Tenth full review. Questions: are the fixes of SF-62 to SF-67 right themselves; what does a library do on its own that DeskSafe doesn't ask for (a default, a second pass, a clean-up); and which path, name or text means something else to Windows or to another program than to DeskSafe? | Developer | done 2026-12-25: 2 serious, SF-68 and SF-69 |
| RF-48 | Eleventh full review. Questions: are the fixes of SF-68 and SF-69 right themselves; does another program see the same in the output as in the original (compared with the decoders and the PDF viewer of Windows, not with our own reading); and what do pages, rows and reports say when only a part of the work was done? | Developer | done 2026-12-25: 5 serious, SF-70 to SF-74. 198 pictures and 1,400 pages of 135 sample PDFs before and after compared with the decoders of Windows; tags read back by Windows |
| RF-49 | Twelfth full review: read all critical packages. Questions: are the fixes of SF-68 to SF-76 right themselves; what does a program that we call (Ghostscript, pdfcpu, a decoder) do with input that is allowed but rare; and what holds for the picture on the page but not for what is stored behind it? | Developer | done 2026-12-25: 2 serious, SF-77 and SF-78. 65 PDFs with one rare feature each, before and after, compared with the PDF viewer of Windows; audio, audiotag, core, fsutil, protonpass and recycle read |
| RF-50 | Thirteenth full review: read all critical packages. Questions: are the fixes of SF-70 to SF-78 right themselves; which sentence that DeskSafe shows is untrue for some file; and what does another program take from the input that we don't look at? | Developer | done 2026-12-25: 2 serious, SF-79 and SF-81. Every sentence that the pages show was compared with what the code does; 66 public HEIC files were converted and the 33 that both read were compared with the decoder of Windows; bookmarks, links, notes and field values of 135 PDFs were compared before and after each tool: nothing else is lost without a word. |
| RF-51 | Fourteenth full review: read all critical packages. Questions: are the fixes of SF-77 to SF-81 right themselves; which default do we assume when a file says nothing; and which order or place of its parts do we take for granted? | Developer | done 2026-12-25: 3 serious, SF-82 to SF-84. All critical packages read; 78 more PDFs with one rare feature each, before and after *Archive*, *Compress* and *Edit pages*, compared with the PDF viewer of Windows |
| RF-52 | Fifteenth full review: read all critical packages. Questions: are the fixes of SF-79 to SF-85 right themselves; which setting or answer of a library do we rely on without a test that shows that it works; and what of a file is only right together with another part of it? | Developer | done 2026-12-25: 2 serious, SF-86 and SF-88. All critical packages read; 78 PDFs with one rare feature each compared with the PDF viewer of Windows after *Archive*, *Compress*, *Edit pages* and *Merge*; the size and the kind of the pictures in 135 PDFs compared before and after *Archive* |
| RF-53 | Sixteenth full review: read all critical packages. Questions: are the fixes of SF-82 to SF-89 right themselves; what gets worse without being lost (quality, precision, order); and what happens with a file that is right but unusually large, small or empty? | Developer | done 2026-12-25: 1 serious, SF-90. All critical packages read; the text that Windows' search and an own reader find in 135 PDFs compared before and after *Archive*; pictures with few colours, very small and very large pages compared as well |
| RF-54 | Seventeenth full review: read all critical packages. Questions: is the fix of SF-90 right itself; what of a file do other programs use that nobody sees on the page (text, links, bookmarks, names, order); and which part of the result has no check? | Developer | done 2026-12-25: no serious one. All critical packages read; 336 pages of 135 archived PDFs look the same with and without the fix of SF-90; links, bookmarks, named places and page labels of these PDFs lead to the same places after *Archive* and *Compress*; one of low severity, SF-91 |
| RF-55 | The checks and the quality measurement come from the shared module [safekit](https://github.com/phsc84/safekit). New in CI: the race detector on Windows, a fixed version of govulncheck, all fuzz targets without a list | Developer | done 2026-12-25 |
| RF-56 | The window toolkit (`gui/win32`, `gui/widget`) comes from safekit too, instead of a copy; then a complete measurement again | Developer | done 2026-12-25: level 3 again |
| RF-57 | Tests of the pages wait for the end of the work instead of taking the next event: `TestPictures` failed on a busy PC when a timer of an earlier job came first | Developer | done 2026-12-26 |
| RF-58 | The tests of the previews get five minutes for a run instead of one: `TestPages` failed on a busy GitHub machine with the race detector. DeskSafe itself still stops after 60 s (PD-4) | Developer | done 2026-12-30 |
| RF-59 | safekit 1.0.0 instead of 0.7.0, with what its changelog asks of DeskSafe: SF-138, SF-139, and the text of SPEC-quality | Developer | done 2026-12-30 |
| RF-60 | safekit 1.1.0 instead of 1.0.0: `widget.Cover` (SF-140), pages that scroll without flicker, and texts that are measured only once | Developer | done 2027-01-01 |
| RF-61 | As much of the manual test as possible done by tests: PDFs compared with the PDF reader of Windows, `pdftotext` and veraPDF, in CI and with one command for a folder of real files; all dialogs, dropping from Explorer, another scaling, high contrast, staying awake, closing during a run. GUIDE-test has only what a person must judge | Developer | done 2027-01-02: found SF-141 to SF-145 |
| RF-62 | Eighteenth full review. Questions: what do three other programs say of the results for 251 public PDFs; and what of the changes since RF-54 (folder runs, moved originals, iCloud Drive) can lose a file? | Developer | open |
| — | The test with real files, once, after round 4: [GUIDE-test.md](GUIDE-test.md). It answers SP-1 to SP-3 (PDFs), HS-2 and HS-3 (photos), RG-5 and RG-12 (loudness), PS-1 (Proton Pass) | User | running since 2026-12-26; audio, Proton Pass, images and Rename passed; PDFs and the window are open |
| — | Release 1.0, with a CHANGELOG | Developer, with the user's OK | after the test |

Next free IDs: SF-146, RF-63.

## Found by the full reviews (RF-38: SF-1 to SF-7, RF-39: SF-8 to SF-13, RF-40: SF-14 to SF-17, RF-41: SF-18 to SF-30, RF-42: SF-31 to SF-41, RF-43: SF-42 to SF-49, RF-44: SF-50 to SF-58, RF-45: SF-59 to SF-61, RF-46: SF-62 to SF-67, RF-47: SF-68, SF-69, RF-48: SF-70 to SF-76, RF-49: SF-77, SF-78, RF-50: SF-79 to SF-81, RF-51: SF-82 to SF-85, RF-52: SF-86 to SF-89, RF-53: SF-90, RF-54: SF-91) and by the test with real files (from SF-92)

"Serious" as in SPEC-quality section 6: data lost or damaged, private data exposed, or a wrong result nobody is told about. Each has a test that fails on the old code.

| ID | Priority | Finding | Change | Status |
|---|---|---|---|---|
| SF-1 | Serious | A folder run with *Delete originals* flushed the content of an output, but not its new name, before the original went. After a power cut, the only copy could be left under a temporary name, which the next run deletes. On a drive without a Recycle Bin both would be gone. | The name is flushed, too; if that fails, the original stays (FR-9). Files that replace another are flushed before that. | Done |
| SF-2 | Serious | ReplayGain and Edit tags wrote the merged content of all tags into each tag of an MP3. Where ID3v2, APEv2 and ID3v1 didn't agree, the values of the last two were overwritten, and pictures of the APEv2 tag left out, without a word. | Each tag keeps its own (RG-6a, ED-8). | Done |
| SF-3 | Serious | The preview of *Clean up tags* didn't name what the new tags can't hold: musician credits and other frames of one ID3v2 version, encrypted frames, month and day of a date, another picture in a second tag, links in an APEv2 tag. | The preview names each (CL-6). Pictures of a type that the first tag doesn't have are taken over. | Done |
| SF-4 | Serious, rare | A v2.2 tag that is compressed as a whole was read as empty, so that a write removed it. | The file counts as damaged and stays as it is (AT-2). | Done |
| SF-5 | Low | When a drive or share went away, Rename said that the items no longer exist, and replacing a file could report the original as gone. Subfolders that can't be read were missing on the audio pages without a word. | The reason is named (RN-9, AU-6, AU-2). | Done |
| SF-6 | Serious | A folder run didn't notice that compressed XMP and texts of a PNG, or comment, IPTC data and extended XMP of a JPEG, aren't in the output, and deleted the original. | Compressed XMP is kept; for the others the original stays (FC-5). | Done |
| SF-7 | Low | Content of a Proton Pass export in a form that DeskSafe doesn't know was left out in a few places instead of shown as it is. | It is shown (PC-1). | Done |
| SF-8 | Serious | ReplayGain, Edit tags and *Clean up tags* wrote fields of an ID3v2 tag anew that they didn't change, when the tag held them in a way DeskSafe wouldn't: an album artist in two frames became "X; X", several v2.3 values and genres by number became one text, a TDAT without a year went. | Frames whose fields don't change are copied byte for byte (AT-11); two frames that say the same give one value. | Done |
| SF-9 | Serious, rare | When a PDF can't be changed and its pages are copied instead, pictures, form values and other content of deleted pages could stay in the new file, which said nothing of it. | All pages are copied first, and the pages are deleted from the copy; if that fails, there is no new file (PE-4). | Done |
| SF-10 | Serious, rare | A soft mask that only a deleted page used stayed in the new PDF when the pages share one list of resources. | It goes (PE-2). | Done |
| SF-11 | Serious, rare | *Compress* gave a JPEG picture wrong colours when the PDF says that it is stored as RGB (`ColorTransform` 0). | Such a picture stays as it is. | Done |
| SF-12 | Serious, rare | *Clean up tags* kept only the first value of a track or disc number like "3/12" that has several, and didn't name the others. | Such a field stays as it is (CL-1). | Done |
| SF-13 | Low | A finished PDF or picture got its name before its content was on the drive for certain, so that a power cut right afterwards could leave a damaged file. The original isn't touched by that. | The content is flushed first (IM-11). | Done |
| SF-14 | Serious | *Edit pages* kept pictures of deleted pages in the new file when something drawn on a kept page (a form, pattern, mask, drawn font or annotation) had the list of pictures of the whole document. The parts of a document for printing (PDF/VT) stayed, too. | The lists on all levels lose what isn't used (PE-2). | Done |
| SF-15 | Serious, rare | *Compress* changed JPEG pictures whose values are numbers of a colour table, which gave wrong colours. | They stay as they are (CP-2). | Done |
| SF-16 | Serious, rare | Changing the version of an ID3v2 tag damaged long titles and pictures of chapters. | The frames in a chapter are converted, too (AT-11). | Done |
| SF-17 | Serious, rare | *Convert* didn't name that the video of an Android motion photo, colours described with numbers or further pages of a TIFF were missing; a folder run with *Delete originals* could remove such an original. | All of it is named, in the rows, too, and keeps the original (FC-5, IU-3). | Done |
| SF-18 | Serious, rare | The audio tools and a folder run with *Delete originals* noticed a change by another program only by size and time. A program that keeps both (tags of the same length with "keep date"; any on FAT and exFAT within the steps of their times, or as long as it has the file open) had its change overwritten, or the changed original deleted. | Windows lets nobody change the file meanwhile; one that is open for writing isn't touched (AU-6, FR-9). | Done |
| SF-19 | Serious | *Undo* of an audio tool recognised files changed since only by size and time. With *Keep modification date*, tags of the same length set afterwards, also with another tool of DeskSafe, were set back without a word. | The content is compared, too (AU-9). | Done |
| SF-20 | Serious, rare | An APE tag of exactly 131 bytes, or lyrics with "TAG" at a certain place, was read as an ID3v1 tag. A write then removed its fields or left a part of it in the audio. | ID3v1 is looked for last (AT-1). | Done |
| SF-21 | Serious, very rare | An APE tag that holds more items than it says lost the others with a write. | It counts as damaged and stays (AT-5). | Done |
| SF-22 | Serious, rare | ReplayGain and Edit tags removed Lyrics3 lyrics without a word. | They stay (AT-1, RG-6a). | Done |
| SF-23 | Low | FLAC metadata blocks of a type that DeskSafe doesn't know went with a write. None is defined yet. | They stay (AT-6). | Done |
| SF-24 | Serious, very rare | The preview of *Clean up tags* didn't name what a frame in a chapter loses with another version of ID3v2, nor the further values of a track number. | It does; the row warns of the numbers (CL-6). | Done |
| SF-25 | Serious, rare | In a tagged PDF 2.0, links and bookmarks can lead into the structure tree. Through them, texts of deleted pages (descriptions of pictures, headings) stayed in the new file. | These destinations go (PE-2). | Done |
| SF-26 | Serious, rare | A WebP or PNG picture that is to be turned when it is shown, as after a conversion with some programs, came out on its side, and the mark for turning was removed. | It is turned (IM-5). | Done |
| SF-27 | Serious, rare | *Remove location* left the maker note, in which some cameras write the names of places. | It is emptied, except that of iPhones, and the row says so (IM-7d). | Done |
| SF-28 | Low | The rows of the picture tools didn't say when XMP was too large for a JPEG, and showed only one of several notes. | They name all (IM-7c). | Done |
| SF-29 | Low | After the PC had slept for more than a day, a second DeskSafe could delete the temporary folder of the first, with its Undo. | A running DeskSafe keeps its folder (AR-6a). | Done |
| SF-30 | Low | *Compress* changed a JPEG whose two markers contradict each other on its colours; programs don't agree on what it looks like. | It stays as it is (CP-2). | Done |
| SF-31 | Serious, rare | In an ID3v2.4 tag with plain frame sizes, as iTunes wrote it, a zero byte at the wrong place of a picture or text looked like the end of the frames. A write then cut that frame and lost those behind it, without a word. | What follows must be a frame that fits or nothing but zeros; if something else is left over, the row says so (AT-2). | Done |
| SF-32 | Serious, rare | Some programs mark a tag as unsynchronised without doing it. DeskSafe removed the zeros behind each `FF` all the same, which damages a JPEG cover; a write kept the damaged one. | Such a tag is read as it is (AT-2). | Done |
| SF-33 | Serious, rare | An APE tag that says it has a header but hasn't took 32 bytes of the audio for it, an ID3v2.4 tag without its footer 10; a write removed them. | DeskSafe looks whether they are there (AT-1). | Done |
| SF-34 | Serious, very rare | FLAC comments beyond the number that their block gives, and data behind a picture in its block, went with a write (as SF-21 for APE). | The file counts as damaged and stays (AT-5). | Done |
| SF-35 | Serious | *Clean up tags*: an empty title in the ID3v2 tag hid the one in the APE or ID3v1 tag, so that both went. And the preview didn't name the conflict of a field that gets its standard name at the same time. | An empty field doesn't count; the conflict is named (CL-3). | Done |
| SF-36 | Low | Two comment blocks of a FLAC that say the same gave each value twice. The row didn't say that several tags of a kind become one when ReplayGain or Edit tags writes the file. | Once; the row says it (AT-1, AT-3). | Done |
| SF-37 | Low | Comments with a description, links and other texts that DeskSafe copies kept an encoding that ID3v2.3 doesn't have when a v2.4 tag was converted. | They are converted (AT-11). | Done |
| SF-38 | Serious, rare | A folder run deleted originals with a second picture (spatial photos of an iPhone, 3D photos, HDR maps in a JPEG), with data of other programs in a PNG, a comment in a GIF or a colour profile in a BMP, though the output lacks them. | The original stays, and the rows of the picture tools name it (FC-5). | Done |
| SF-39 | Serious, very rare | *Remove location* left a location that the EXIF data lists elsewhere than in its first IFD, and some names for it in XMP. | It goes, too (IM-7d). | Done |
| SF-40 | Serious, rare | Links and bookmarks that name their page by its number instead of a reference led to another page after sorting, deleting or merging, and the bookmarks of deleted pages stayed. | The numbers become references first (PE-1). | Done |
| SF-41 | Low | Entries of websites, passkeys and extra fields of a Proton Pass export in a form that DeskSafe doesn't know were left out (as SF-7). | They are shown (PC-1). | Done |
| SF-42 | Serious, rare | Merging files whose bookmarks or links lead to named places of the old kind (PDF 1.1, as Ghostscript writes them): when two files have the same name, those of the first led to a page of the other. | The names become places before merging (SPEC-pdf, Merge). | Done |
| SF-43 | Serious, rare | Merging kept only the list of layers of the first file, and copying the pages of a PDF that can't be changed kept none. What was hidden in another file was visible in the new one. | The lists are joined, and each layer keeps its state; where that isn't possible, there is no new file (PE-4). | Done |
| SF-44 | Serious, very rare | An ID3v2 tag that says it is larger than it is reaches into the music; a write removed that part of it. | The file counts as damaged and stays (AT-5). | Done |
| SF-45 | Serious, rare | ReplayGain and Edit tags wrote an ID3v2.2 tag as v2.4, which lacks some of its frames (volume, time), without naming them. | It becomes v2.3, which has them (RG-6a). | Done |
| SF-46 | Serious, rare | A folder run deleted originals with data that the output lacks: temperatures of thermal photos, the proof of where a picture comes from (C2PA), paths of Photoshop, unknown parts of a WebP, data behind the end of a picture. | The original stays, and the rows of the picture tools name it (FC-5). | Done |
| SF-47 | Serious | Converting to PDF/A leaves out notes and links that aren't marked for printing, as those of LaTeX, films, and links that start programs; nothing named them, and a folder run deleted the original. The tags for screen readers go, too. | The analysis names them; the original stays, except for the tags (AN-3, FP-5). | Done |
| SF-48 | Serious | When files that are merged have attachments of the same name, only the first stayed, as with two electronic invoices (`factur-x.xml`). | All stay (SPEC-pdf, Merge). | Done |
| SF-49 | Low | Since SF-40, a merged file with numbers of pages in its links stood in the bookmarks as "2.pdf" instead of by its name. The row of a FLAC with a comment without a name didn't say that a write removes it. | Its own name; the row says it. | Done |
| SF-50 | Serious | A merged file kept the description of the first one, so it said that it is PDF/A when only the first was. Folder runs skip such files, and an archive would take it. | A merged file says nothing of itself; the info line names it (SPEC-pdf, Merge). | Done |
| SF-51 | Serious, rare | With *Optimize losslessly*, and in Compress, two layers with the same name counted as one: a drawing on the hidden one could become visible, or the other way round. | Each layer stays its own (SPEC-pdf, Merge). | Done |
| SF-52 | Serious, rare | Merging files with forms: the calculations of the second form name their fields, whose names change; they calculated with the fields of the first. | They go; the amounts stay as they are, and the info line names it (SPEC-pdf, Merge). | Done |
| SF-53 | Low | The tags for screen readers and the page labels of the first file counted for the pages of all. | They go; the info line names the tags. | Done |
| SF-54 | Serious, rare | A PDF with a picture or a page from a PDF/A file counted as PDF/A: a folder run skipped it. | Only what the document says of itself counts (AN-1). | Done |
| SF-55 | Serious | Ghostscript leaves out what it can't read, such as a damaged picture or the content of a page, and reports success. The result line said "basic checks passed", and a folder run deleted the original. | What Ghostscript says is read; the check fails, and the original stays (CK-1, FP-4). | Done |
| SF-56 | Serious | Of a damaged HEIC photo, the decoder shows wrong or empty parts without an error, and of a WebP whose copying was interrupted a grey rest. A folder run deleted the original. | The decoder reports it (shim ABI 3); the row says it, and the original stays (IM-4c). | Done |
| SF-57 | Serious, rare | A BMP with 32 bits whose fourth value isn't used, as many programs write it, became a white JPEG or an invisible PNG. | It is opaque, as browsers show it (IM-8). | Done |
| SF-58 | Serious, rare | As SF-46, for HEIC: EXIF or XMP that can't be read disappeared without a word, and so did large data of other programs, such as the proof of origin (C2PA). | The row names it, and the original stays (FC-5). | Done |
| SF-59 | Serious, rare | A GIF whose first frame is smaller than the picture came out as that frame alone: another size, without a word. | The frame is at its place in the picture (IM-1). | Done |
| SF-60 | Serious | A PDF converted to PDF/A lost what its properties say beyond title, author, subject and keywords, such as a copyright, without a word, and a folder run deleted the original. The date of creation became today's, and a document without a title got the title "Title". | The date stays, no title is made up, a warning names the rest, and the original stays (PA-4, AN-3, FP-5). | Done |
| SF-61 | Low | Some texts weren't true: that ID3v2.3 keeps only the year of a whole date, that *Remove location* keeps everything else, that a cancelled Undo was complete, that a WebP with plain transparency is damaged. The confirmation of a folder run didn't name all reasons to keep an original. | Corrected. | Done |
| SF-62 | Low | A PDF without a title got the title "Untitled" in its metadata when it was converted to PDF/A, and DeskSafe then warned about properties that would be lost in a file that it had made itself. | No title is made up, and "Untitled" of Ghostscript counts as none (PA-4). | Done |
| SF-63 | Serious | Compress and Edit pages gave the document today's date as its date of creation, and what only its metadata (XMP) say, such as a copyright, was gone, all without a word. | It stays the same document: only the date of change is new. Where the metadata go, with deleted pages and in merged files, the page names it (SPEC-pdf PE-6, PG-6a, MG-6). | Done |
| SF-64 | Serious, rare | Rename: Windows leaves out a dot or space at the end of a path. A file called "a." from another system was listed, but its neighbour "a" got the new name. | Such an item isn't renamed, and the row says why (RN-9). | Done |
| SF-65 | Serious, rare | A genre with brackets of its own, such as "(Neo) Classical", was read as " Classical", and written like that when the tag was converted or the genre edited. | Only a reference to an ID3 genre is taken out (AT-8). | Done |
| SF-66 | Serious | Convert, Resize and Compress lost the resolution of a scan (300 dpi) without a word: it is printed in another size, and a folder run deletes the original. | It is kept (IM-7e). | Done |
| SF-67 | Low | Proton Pass: of a date with a time, only the day was shown, which can be another one here. | Only midnight is left out (PC-2). | Done |
| SF-68 | Serious | Every photo-like (lossy) WebP came out pale: black as dark grey, white as light grey. The format stores brightness from 16 to 235, and the decoder returns these numbers as they are. Convert, Resize, Compress and the preview; a folder run deletes the original. | They are converted as the format says, and the result compared with the decoder of Windows (IM-1a). | Done |
| SF-69 | Serious | Damaged PDFs: what pdfcpu can't read it leaves out, a whole page becomes a blank one, and nothing said so in Merge, Edit pages and Compress. | The pages say that the file is damaged and that a part will be missing; Archive names it, too, and a folder run keeps the original (PE-7). | Done |
| SF-70 | Serious, rare | When one bookmark of a PDF leads nowhere, pdfcpu removes all of them, and Merge, Edit pages and Compress didn't say so. | The file counts as damaged, which the pages say (PE-7). | Done |
| SF-71 | Serious, rare | Forms in Adobe's format (XFA): after merging one with other PDFs, Adobe Reader would show only the form in the place of all pages; a form that has only this format went without a word, also in Compress. | It stays as long as the pages do, goes when they change, and the pages say so (PE-8). | Done |
| SF-72 | Serious | A JPEG for printing (CMYK) without a colour profile looks different after the conversion, and a folder run deleted the original. | The row says so and the original stays (FC-5). | Done |
| SF-73 | Serious | Archive: hidden layers became visible when they hold a drawing used as a whole (as watermarks are), depend on several layers, or were only for printing. | Before the conversion, layers are written in the way that Ghostscript keeps (PA-12). | Done |
| SF-74 | Serious | Archive: the text of form fields that don't say how they look came out wrong: "5 €" as "5", others with spaces between all letters. | It is written in the encoding of the font first; text that can't be drawn is named (PA-12). | Done |
| SF-75 | Low | PDFs whose signature lacks an optional entry couldn't be compressed, edited or merged ("Internal error"). | The entry is added; a signature isn't valid in a new file in any case. | Done |
| SF-76 | Low | A PDF 2.0 could only be merged as the first file. | At any place; the new file is a PDF 2.0, too. | Done |
| SF-77 | Serious | Archive turned pages whose text runs sideways, and pages that were turned already, until most of their text was upright: Ghostscript does so unless it is told not to. | Every page keeps its direction. | Done |
| SF-78 | Serious | Archive: form fields that aren't marked for printing were missing in the new file with what was filled in, although the page said that they keep their content; so were a checkbox or stamp with several pictures that doesn't say which one it shows. | They are marked, and show their value, or "Off" as in other programs (PA-12). Fields and notes that are only seen when printed are named. | Done |
| SF-79 | Serious | *Remove location* left the names of the city, the state and the country in XMP, although the page said that the location is removed. Lightroom fills them in from GPS by itself. | They go with the location. The tip on the page names them (IM-7d). | Done |
| SF-80 | Medium | HEIC files of most programs other than the iPhone were refused as "not a valid HEIC file": the list of places (`iloc`) comes before the list of items there. | The order no longer matters (IM-4a). | Done |
| SF-81 | Serious | HEIC photos that don't say which range their colours have became pale, and the row didn't say so. Photos of iPhones say it and were right. | The range that the standard gives for this case (IM-4b). | Done |
| SF-82 | Serious, rare | TIFF files whose bits are stored in reversed order, without the compression of fax machines, came out scrambled, and nothing said so. | They are refused with that reason (IM-1). | Done |
| SF-83 | Serious | Archive left out every picture that names its layer itself, also when the layer is shown or the document has no list of layers. | A picture on a layer is written in the way that Ghostscript keeps; without a list, everything is shown, as in other programs (PA-12). | Done |
| SF-84 | Serious, rare | Compress, and Merge with *Optimize losslessly*: a drawing without a list of what it uses takes it from the page. pdfcpu removed from the page what only the drawing uses, so a transparent area became solid or a text disappeared. | What a page lists stays; that costs 0.01 % of the size (SPEC-pdf, Compress). | Done |
| SF-85 | Medium | Archive refused PDFs with a mask that names the colour around it in grey or in print colours, as layout programs write it: "the converted file can't be read". Ghostscript converts the mask, but not this colour. | It is converted before (PA-12). | Done |
| SF-86 | Serious | The colour profile of a TIFF was dropped, so a scan or photo in Adobe RGB came out paler. The row only said that TIFF metadata isn't kept. | The profile is kept, as with the other formats (IM-7). | Done |
| SF-87 | Low | HEIC: with a colour profile on the whole picture, the colour numbers that only its tiles name were ignored. | They are used (IM-4b). | Done |
| SF-88 | Serious | Archive turned pictures stored without loss, such as scans, into strongly compressed JPEGs with coarse colours, and nothing said so; a folder run could then delete the original. | A document with such a picture keeps all pictures without loss; one that only has JPEGs gets the quality for printing houses. The files get larger (PA-13). | Done |
| SF-89 | Low | Archive ended with "Internal error" for a layer condition with an empty list. | What hangs on it is shown (PA-12). | Done |
| SF-90 | Serious | The text of many archived PDFs couldn't be searched or copied any more, and nothing said so: Ghostscript forgets which letters a TrueType font shows if only its encoding says it, as Word and macOS write it. It also cut the text of a glyph for several letters, as in "ffi". | Each such font gets a table of its letters first, and the text of such glyphs is put back afterwards; a result whose text can't be searched is told (PA-14, CK-1). | Done |
| SF-91 | Low | A damaged or prepared PDF whose table of letters repeats large ranges could keep *Archive* busy for a very long time; one with a stray `]` in such a table was refused with an internal error. | The codes read are counted, also those that come again, and a damaged entry is skipped. | Done |
| SF-92 | Serious | Found in the test with real files: DeskSafe crashed on *Edit tags* when the last selected file was deselected, or when only a file that can't be read was selected after another. Changes that weren't saved were lost. | The panel closes; the changes stay (ED-2, ED-7). | Done |
| SF-93 | Serious | Found in the test with real files: *Scan and write* and *Remove ReplayGain* changed all files of the list, also when only some were selected. | They change the selected files, or all if none is selected (RG-1a). | Done |
| SF-94 | Serious | *Clean up tags* changed all files of the list, also when only some were selected, as ReplayGain did (SF-93). | It changes the selected files, or all if none is selected; the others keep their preview (CL-7). | Done |
| SF-95 | Low | Found in the test with real files: the tool *Proton Pass export* sounds as if it made an export. | It is called *Proton Pass viewer*, and the sidebar is wider, so that the name fits (UI-2). | Done |
| SF-96 | Low | Found in the test with real files: only a grey line said that an export can be dropped on the page. | An area with a dotted border shows it (PIN-1, DND-1a). | Done |
| SF-97 | Low | Found in the test with real files: the vaults of an export were listed in the order of the file. | They are sorted by name (PUI-2a). | Done |
| SF-98 | Low | Found in the test with real files: the list of the Proton Pass viewer couldn't be sorted. | A click on a column header sorts it (PUI-2a). | Done |
| SF-99 | Low | Asked for by the user 2026-12-26: DeskSafe, TidySafe and RestoreSafe should look like one family. The icon had one size only, which Windows scaled. | A new icon, a desk, in the style of RestoreSafe's, with seven sizes from 16 to 256 px; it is in `assets/icon/`. | Done |
| SF-100 | Low | Asked for by the user 2026-12-26: the three programs were built in different ways. The version in the properties of the exe was typed by hand and stayed at 0.5.0. | The same scripts and the same resources in all three (GUIDE-development section 3); the version is set in `winres/winres.json` only. Test builds are in `sandbox/`, releases in `dist/`. safekit 0.6.0 replaces `go-winres`. | Done |
| SF-101 | Low | Asked for by the user 2026-12-26: the dot folders of the three programs differed, and GitHub allowed a merge into `main` with red checks. | The same `.github`, `.vscode` and `.editorconfig` in all three; `main` requires green checks (`.github/rulesets`). | Done |
| SF-102 | Low | Asked for by the user 2026-12-26: `main` was not protected in `wazero-libflac`, `wazero-mpg123` and safekit, and the rules of the other two forks were on GitHub only. | The same rules in all four forks, as files in each repository (SPEC-thirdparty TP-1d); safekit also protects its version tags. | Done |
| SF-103 | Low | Asked for by the user 2026-12-26: DeskSafe had no guide for development and none for CI, and its CONTRIBUTING had other sections than RestoreSafe's. | GUIDE-development and GUIDE-ci as in RestoreSafe and TidySafe; CONTRIBUTING has the same seven sections in all three. | Done |
| SF-104 | Low | Asked for by the user 2026-12-26: differences to RestoreSafe and TidySafe without a reason. Nothing compared THIRD_PARTY_LICENSES with what is built: safekit was missing in it, and one module had an old path. Coverage could fall unnoticed. | `go tool licences` of safekit 0.7.0 checks the list; coverage floors, and every benchmark once, in CI; all checks of staticcheck but ST1005; the tools pinned in `go.mod`; a SECURITY.md, with private reports turned on at GitHub. | Done |
| SF-105 | Low | Asked for by the user 2026-12-27: most tools were hidden without `-experimental`, and *Delete originals* without `-experimental-delete`. Nothing is released yet, so this protected nobody. | Both start options and their environment variables are gone. All tools, the thumbnails and *Delete originals* (off by default, FR-8) are always there. Replaces PX-4. | Done |
| SF-106 | Low | Asked for by the user 2026-12-27: *Edit tags* was the last of the audio tools. | It is the first, on the dashboard and in the sidebar; then *Clean up tags* and *ReplayGain*. | Done |
| SF-107 | Low | Asked for by the user 2026-12-27: the gap between the pillar and the drawers of the desk in the icon looked wrong. | A dark back panel closes it, in a colour of RestoreSafe's icon. All sizes are made again. | Done |
| SF-108 | Low | Found in the test with real files 2026-12-27: *Use regular expressions* in Rename gave no help with writing one. | A small *?* beside it shows basic examples: in the tooltip, and after a click on the page (RN-4). A test runs every example. | Done |
| SF-109 | Low | Found in the test with real files 2026-12-27: *Compress* for pictures started with *Medium*, though *Light* already saves a lot and keeps the quality. | *Light* is preselected and recommended (IC-1). A level used before stays remembered. | Done |
| SF-110 | Low | Found in the test with real files 2026-12-27: a file that is open elsewhere was reported in different words, for audio as "in use, e.g. by a music player". | It is "in use" everywhere (UI-5c, AU-10). | Done |
| SF-111 | Low | Found in the test with real files 2026-12-27: the result line below the page came and went, and the page jumped each time. | It is always there, empty without a result, and as high as with buttons (UI-5). | Done |
| SF-112 | Low | Found by the user 2026-12-27: the *?* of SF-108 stood closer to the next option than to its own, and its tooltip was hard to read, as tooltips of Windows have no columns. | It is close to its option. The examples are in a small panel with columns, which stays while the mouse is on the *?* (RN-4). | Done |
| SF-113 | Low | Found by the user 2026-12-27: in a wide window, the examples and the variables of Rename took one column, and the list got little room. | Both use as many columns as fit, and *Include* goes on the line above it when there is room. Pages are tested in a window 1700 wide, too. | Done |
| SF-114 | High | Found by the user 2026-12-27: DeskSafe crashed on the way from Rename to Edit tags. The widths a user gave the columns of one list were used for the lists of all pages, which have the same ID but other columns. A page with more columns crashed, one with fewer got wrong widths. | The widths are kept by page. A test sets them on every page and goes through all pages again. | Done |
| SF-115 | Low | Asked for by the user 2026-12-27: the list of Rename couldn't be sorted. | A click on a column header sorts, another one reverses (RN-7a). Counters follow the order by name or folder. | Done |
| SF-116 | Low | Found by the user 2026-12-27: *All tools* in the sidebar sounded as if there were more tools behind it, but the sidebar lists them all. | It is called *Home*, also as the title of the page and in the breadcrumbs (UI-2). | Done |
| SF-117 | Low | Asked for by the user 2026-12-27: Resize and Compress for pictures couldn't take a whole folder. | They have the switch *Files / Folder* like Convert, but never delete originals (SPEC-folders 7.3). The outputs of an earlier run are never processed again, also without *Skip files* (FR-7). | Done |
| SF-118 | Low | Asked for by the user 2026-12-28: after Resize or Compress of a folder, the originals had to be picked out of all subfolders by hand. | All folder runs can move them to `<folder>-originals` with the same subfolders (SPEC-folders FM-1). | Done |
| SF-119 | Low | Found by the user 2026-12-28: a PDF chosen on Archive (PDF/A) couldn't be taken back. | Archive has the list of Compress, with *Remove* and *Clear*, and takes several PDFs (SPEC-pdfa PU-1). Edit pages, where it was the same, has *Close PDF* (PG-1a). | Done |
| SF-120 | Low | Asked for by the user 2026-12-28: Compress for PDFs couldn't take a folder. | It has the switch *Files / Folder* (SPEC-folders 7.4). All five pages that make one new file of each are the same page now. | Done |
| SF-121 | Low | Found by the user 2026-12-28: the levels of Compress could mean the compression or the quality of the result. | All pages say *Quality*, with the JPEG value, from High to Low. PDFs have a new one, High (85). | Done |
| SF-122 | Serious | Found by the user 2026-12-28: in iCloud Drive, a run reported 7 originals as moved, but iCloud put all of them back some seconds later. It does so with files that arrive in a folder it doesn't know yet. Nothing was lost. | An original waits until the cloud service knows its new folder; if that takes too long, it stays and the summary says so (SPEC-folders FM-1). | Done |
| SF-123 | Low | Found by the user 2026-12-28: the summary of a folder run listed only the files with a problem, so the finished ones seemed to be missing. | It lists all files, those with a problem first (FR-22). | Done |
| SF-124 | Low | Asked for by the user 2026-12-28: *Low* meant quality 55 for PDFs and 60 for pictures. | 60 for both (SPEC-gui CP-2). | Done |
| SF-125 | Serious | Found by the user 2026-12-28 after SF-122: in iCloud Drive, 5 of 7 originals came back again. Each time iCloud undoes a move, it keeps an entry of it, and undoes the next move of that file to the same place, too. Nothing was lost. | In a cloud folder, an original is copied, the copy is checked, and the original is deleted; nothing waits for the service any more (FM-1). | Done |
| SF-126 | Low | Found by the user 2026-12-28: after a folder run, and each time the page opened, *Originals* was back at *Leave where they are*. | Moving stays selected, with its folder, until DeskSafe is closed. Only *Delete* has to be chosen for each run (FR-8). | Done |
| SF-127 | Low | Found by the user 2026-12-28: the folder for moved originals couldn't be chosen. | *Choose…* is always in the row *Originals*. To another drive or share, originals are moved by the checked copy (FM-1, FM-2). | Done |
| SF-128 | Low | Asked for by the user 2026-12-28: the three buttons for folders in a folder run had three names, and only one folder had a colon before it. | All are called *Choose…*, and a text with a colon stands before each folder; *Move to a separate folder* is now *Move to this folder:* (FR-1, FR-8). | Done |
| SF-129 | Low | Found by the user 2026-12-29: "Done with problems", "Original kept" and "fonts are not embedded" read as if the conversion to PDF/A had failed. | Without a failed file, the heading is *Done – please check N files*; the outcome is *Converted, original kept*, and the details say what may be different in the new file (FR-20, FR-22). | Done |
| SF-130 | Low | Found by the user 2026-12-29: after *Delete* in iCloud Drive, two PDF/A files kept `-pdfa` in their names, "in use". The Recycle Bin takes about 3 s there; meanwhile iCloud uploads the new file and holds it, 2 to 10 s for 17 MB (measured). | A name that is in use is tried again after the last file, as long as others get theirs or for 30 s (FP-3). | Done |
| SF-131 | Low | Found by the user 2026-12-29: long details in the summary didn't fit. | The selected row is shown in full below the table; a file that is PDF/A already no longer gets a note about it when converting it again was chosen (FR-22). | Done |
| SF-132 | Low | Asked for by the user 2026-12-29: originals that a run kept had to be compared and deleted by hand, and `-pdfa` taken out of the names. | Page *Check kept originals* in Archive (SPEC-folders section 6a). | Done |
| SF-133 | Serious | Found by a check for serious bugs on 2026-12-29: *Check kept originals* said "no difference known" of PDF/A files whose conversion had failed a check, such as one with an empty page because Ghostscript couldn't read it; the good original could then be deleted without a warning. | The page converts the original again and names the checks that fail; an original that needs a password or is too large can't be replaced (KO-2). | Done |
| SF-134 | Low | Found by the user 2026-12-30: in a selected row, columns with a path (*Original*, *File*, *Folder*) were light blue, the others strong blue. | Paths, which DeskSafe draws itself, get the colours that Windows gives the rest of the row, with and without the focus. | Done |
| SF-135 | Low | Found by the user 2026-12-30: on *Check kept originals*, neither the breadcrumbs nor the sidebar led back to *Archive (PDF/A)*, only *Back*. | The later steps of a folder run name their tool in the breadcrumbs; it and the sidebar lead to its options (UI-2b). | Done |
| SF-136 | Low | Found by the user 2026-12-30: next to *Leave where they are*, *Check kept originals…* seemed to make no sense, as "kept" sounds like that choice. | The text beside the button says that it is about earlier runs, and what the page is for (section 6a). | Done |
| SF-137 | Low | Found by the user 2026-12-30: while the window got wider, the cards of the dashboard suddenly became smaller, each time one more column fitted; the end of a description could be cut off. | All cards have one fixed width, in which three columns fit into the window as it opens and every description into two lines (DB-1). | Done |
| SF-138 | Low | Found by the reviews of safekit 1.0: a release lacked three licence texts of code inside modules (LZW in tiff and in pdfcpu, PKCS #7 in pdfcpu), and nothing named the font Roboto inside pdfcpu. | safekit 1.0.0 writes the three texts; the font is in THIRD_PARTY_LICENSES (TP-16). | Done |
| SF-139 | Low | Found by the reviews of safekit 1.0: a text field takes 30,000 characters, and Windows cut a longer paste there without a word. | The line below the field says so until there is room again (UI-10c). | Done |
| SF-140 | Low | Found 2027-01-01, after the same in TidySafe (C238): when a click changes what is on a page, its controls are made anew, and each was painted in front of the user. Filmed from the screen, one page went through up to 8 pictures. | A picture of the old page covers the window until the new one is complete (UI-15, `widget.Cover` of safekit). | Done |
| SF-141 | Serious, rare | Found by RF-61 with veraPDF: the archived file of a PDF with layers without a name or an order, as some programs write them, wasn't valid PDF/A, and neither was one in which Ghostscript left an empty object. The result said "basic checks passed". | The prepared copy names and lists the layers (PA-12); empty objects go (PA-15). | Done |
| SF-142 | Low | Found by RF-61: the warning says that attachments are removed, but Ghostscript kept them. The check failed then, and the original stayed. | They are removed first (PA-12). | Done |
| SF-143 | Low | Found by RF-61: for a PDF that restricts printing or copying, the result said "has errors, so something may be missing", because of a harmless remark of Ghostscript on its encryption. Folder runs kept the original for no reason. | The remark doesn't count (CK-1). | Done |
| SF-144 | Serious, rare | Found by RF-62: a form field, stamp or note that reaches over the edge of its page, even by a fraction of a millimetre, was missing in the archived file, and nothing said so. Ghostscript leaves out its whole picture. | The prepared copy cuts it at the edge (PA-12). | Done |
| SF-145 | Low | Found by RF-62: no preview of a page with a smoothed picture that has a transparent part, as many logos ("The page couldn't be drawn."). Ghostscript had only 64 KB of stack, and ended. | 8 MB, as on Linux (fork v0.3.1). | Done |

## Refactoring: round 4, level 3

| | |
|---|---|
| Follows | [SPEC-refactoring.md](SPEC-refactoring.md) |
| Baseline | `e945568` |
| Scope | What the quality report shows as open for level 3 |

| Measure | Start | Result |
|---|---|---|
| Deliberate bugs noticed | just under 80.0 % (`recycle` 44 %, `fsutil` 68 %) | 80.6 %, with a new choice of 150 for each package, after RF-54 |
| Failures without a test | 7 of 16 | 0 |
| Serious defects in the last full review | 2 (round 2, fixed) | 5 (RF-38), then 5 (RF-39), then 4 (RF-40), 9 (RF-41), 8 (RF-42), 7 (RF-43), 8 (RF-44), 2 (RF-45), 4 (RF-46), 2 (RF-47), 5 (RF-48), 2 (RF-49), 2 (RF-50), 3 (RF-51), 2 (RF-52) and 1 (RF-53), all fixed; **0 (RF-54)** |

**RF-36 (P2) The tests notice 80 % of the deliberate bugs.** Evidence: the report; `recycle` deletes and `fsutil` replaces files, and they are the lowest.
Change: tests for what the surviving mutants show, first in these two.
Acceptance: the report.

**RF-37 (P2) Each failure has a test.** Evidence: the report names seven: a missing drive while a file is written, renamed or tagged; a crash and a cancel while files are renamed; a crash and a full disk in a folder run with *Delete originals*.
Change: a test for each, against the real operation.
Acceptance: no open cell in the table "Failure tests" of the report.

**RF-38 (P1) Full review of the critical packages.** Evidence: the last one found two serious defects.
Change: all ten packages read with the checklist of SPEC-refactoring section 4; each finding becomes an item with a test that fails on the old code.
Acceptance: the review is entered in `quality/evidence.json` with its count.

## Decisions

| Date | Decision |
|---|---|
| 2026-12-10 | *Delete originals* stays unavailable until SP-1 to SP-3 and HS-2, HS-3 have passed, since deleting relies on the converters being right. |
| 2026-12-10 | FP-3 naming: the PDF/A output is written as `<name>-pdfa.pdf`, verified, the original deleted, then renamed to `<name>.pdf`. A crash in between leaves `<name>-pdfa.pdf`, which FR-7 recognises as converted. |
| 2026-12-14 | The test with real files comes last, as one thorough test. No upstream pull request for the libde265 patch. |
| 2026-12-24 | Level 3 is a condition for 1.0. |
| 2026-12-24 | AC-5: the Windows code shared with TidySafe and RestoreSafe stays copied. How to find differences is still being discussed. |
| 2026-12-25 | AC-5 changed: the Windows code of the window moves into the shared module safekit (RF-56). Code that writes or deletes files stays in each program. |
| 2026-12-24 | AC-8: the repository is the source of the specifications. |

## Done

| Date | What |
|---|---|
| 2026-12-14 | Phases 0, 2, 3: blockers in the code, folder runs, previews |
| 2026-12-20 | Phase 4: audio tools (PRs #23 to #29) |
| 2026-12-22 | Phase 5: review, 22 patches (PR #31) |
| 2026-12-24 | Phase 6: native window (PR #35); refactoring rounds 1 to 3 (PRs #36, #37, #42, #43): level 2 |
| 2026-12-25 | Refactoring round 4 (PRs #46 to #48): level 3 |

Comments and tests still name the IDs of phase 5. Their rules are now here:

| IDs | What | Now in |
|---|---|---|
| PE-1 to PE-8 | Edit pages keeps the document and leaves nothing of deleted pages; rotate, save selection | SPEC-pdf "Page editing", SPEC-gui 6.2 |
| UX-1, UX-2 | Undo and redo; no changes lost | SPEC-gui UI-10a, UI-10b |
| UX-3 | Drop on the start page | DB-4 |
| UX-4 | Open, Use in… | UI-5a |
| UX-5 | Options remembered | AR-9 |
| UX-6 | Cancel, progress of Compress | UI-5b, CP-6 |
| UX-7 | Several PDFs in Compress | CP-1 to CP-5 |
| UX-8 | Alt+digit belongs to the tool | UI-3 |
| WN-1, WN-2 | Dialogs and icon with several windows | DLG-2, AR-2 |
| WN-3 | Every job keeps the PC awake | SPEC-gui |
| WN-4 | Leftovers of a crash | DLG-2a |
| WN-5 | Checks on Windows | GUIDE-test |
| AC-1 to AC-4 | One batch engine, jobs with a reporter, handles by kind, files released | SPEC-gui section 7 |
| AC-6 | `govulncheck`, fuzzing, tests of the window in CI | CONTRIBUTING section 4 |
| AC-7 | Licence texts of the Go modules in a release | THIRD_PARTY_LICENSES |
