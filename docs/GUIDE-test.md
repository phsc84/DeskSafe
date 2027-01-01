# Guide: manual test

| | |
|---|---|
| Status | Living, last updated 2026-12-27 |
| Covers | The test with real files: everything that needs them or a person, in one go; the rest is covered by automated tests |

## What is new since your last test

**A native window**, like TidySafe's, instead of Chrome

- Starts at once, needs no browser, opens no port. All tools and options are the
  same; every page looked at so far only with made-up files.
- Files **and folders** can now be dropped everywhere, also on Rename and the audio
  pages; pictures dropped on a page can be written next to their originals.
- Copied passwords stay out of the clipboard history (Win+V).

**PDF previews**

- *Edit pages* shows the pages as pictures. Drag them into order,
  or press `Enter` for a large view.
- *Merge* and the image pages have a *List / Thumbnails* switch.
- Speed: the first page appears about 0.6 s after opening a PDF; 20 pages take
  about 3 s.

**Archive (PDF/A)**

- About five times faster: 100 pages take 39 s instead of 3 min 22 s.
- PDFs with "Type 3" fonts are no longer wrongly reported as having missing
  fonts. In folder runs, their originals were kept for no reason.
- After *Cancel*, a folder run no longer briefly starts one more file.

**Audio (three new tools)**

- **Clean up tags**: shows what is wrong with the tags of MP3s and FLACs,
  previews the changes and writes them safely, with *Undo*.
- **ReplayGain**: measures each file's loudness (track gain only, no album gain)
  and writes the values in the usual format, e.g. `-6.21 dB`. *Remove
  ReplayGain* takes them out again. Files whose audio data is damaged, or that
  are silent, are reported and left alone.
- **Edit tags**: edits fields for one or many files at once (‹multiple values›
  stays as it is unless you type over it; `A; B` gives two values), adds or
  removes fields, replaces, removes or saves the cover, and numbers tracks
  (*Number tracks…*). Unsaved changes stay when you go to another page; closing the window asks.
- Both ReplayGain and Edit tags keep each file's tag types and ID3v2 version
  (RG-6a, ED-9). The tag options only apply to tags DeskSafe has to add.

## Tested so far

A ticked box has passed. *Open* says what is left.

| Area | Tools | Result | Open |
|---|---|---|---|
| Audio | Edit tags, Clean up tags, ReplayGain | passed 2026-12-26 | — |
| Passwords | Proton Pass viewer | passed 2026-12-26 | — |
| Images | Convert, Resize, Compress | passed 2026-12-27 | — |
| Files | Rename | passed 2026-12-27, also with SF-108 to SF-115 | — |
| PDF | Merge, Edit pages, Compress, Archive (PDF/A) | not reported yet | sections 3 to 6 for PDFs, 7a |
| The window | all | not reported yet | section 7 |

What the test found is in [PLAN.md](PLAN.md), from SF-92 on. Changed after an area had passed, so worth a short look: the line below the page (section 7, SF-111), and the last box of section 5 (SF-117).

## Good to know

- **HEIC speed** may miss its 1 s target: an artificial 12 MP picture took
  1.1–1.7 s here. If your real photos feel slow, say so; DeskSafe can then
  decode parts of each picture in parallel.
- **Not measured yet**: speed with real Office PDFs (tested with printed web
  pages and an artificial scan), and audio speed with your music (tested
  with generated files).
- **Word** may show a recovery message the next time you open it, because two
  hung Word processes from making test PDFs were ended. Dismiss it.
- **Copies only**, everywhere: *Delete originals* moves originals to the Recycle
  Bin or deletes them, and the audio tools change files in place. Never commit
  music files to the repository.

## How to go about it

1. **Prepare the files** (section 1).
2. **Start DeskSafe** (it no longer needs start options):

   ```
   C:\dev\DeskSafe\sandbox\DeskSafe.exe
   ```

3. **Work through** what is open in sections 2 to 9, on **copies** of your files throughout.
   Tick what passes and note what looks wrong (a screenshot helps).
4. **Send Claude**:
   - what looks wrong, with the section number;
   - where the converted PDFs and the photos exported on the Mac are (checked
     with veraPDF and against the Mac versions);
   - DeskSafe's ReplayGain values (sort by gain, copy the list or a screenshot)
     and the foobar2000 list;
   - whether foobar2000 writes positive gains with `+` (e.g. `+2.10 dB`);
   - the times on the result lines (photo conversion, an hour of music).

## 1. What you need

- [ ] **iPhone photos** (HEIC, copied as they are, at least two iPhone generations): a normal 12 MP photo, a 48 MP one (HEIF Max), portrait mode, HDR, front camera, one rotated and one edited in the Photos app, a Live Photo, a burst photo.
- [ ] The same photos exported on the Mac as 16-bit PNG (Preview → Export). Claude compares them with DeskSafe's output (HS-3).
- [ ] **About 20 PDFs**: scans, Word and Excel exports, print data in CMYK, a form with fields, one with attachments, a digitally signed one, one that needs a password to open, one that only restricts printing, one with fonts that aren't embedded, one over 50 MB, a broken one.
- [ ] A copied folder of a few hundred photos with subfolders, and a copied folder of documents. One of them also on the NAS.
- [ ] **Music** (SPEC-audio section 12): a copied folder of a few hundred MP3s and FLACs, including old ones from different programs (iTunes, Windows Media Player, EAC, Mp3tag, foobar2000) and some you know are messy; a copy of it on the NAS too. Never commit these files anywhere.
- [ ] **ReplayGain reference**: 20 of these files (one mono file among them) scanned in foobar2000 2.x (*ReplayGain → Scan per-file track gain*), the result exported as a list (columns: file, track gain, track peak).

## 2. Pictures (Convert, Resize, Compress)

- [x] Photos are upright, also front camera, rotated and edited ones.
- [x] Colours look like in the Windows Photos app.
- [x] Explorer (Properties → Details) and Photos show date, camera and place. With *Remove location (GPS)* the place is gone, the rest stays.
- [x] A scanned page (JPEG or PNG with 300 dpi) shows the same resolution in Explorer (Properties → Details) after *Convert* and *Compress*.
- [x] No row says that a file is damaged, not kept or has other data that isn't kept, for photos that look right in the Photos app (IM-4c, FC-5). Else send Claude the row's text and the photo's model of phone.
- [x] A photo saved from a web page as WebP, converted to JPEG: next to the original, the colours are the same, black is black (SF-68).
- [x] Converting a 12 MP photo feels fast enough (target: about 1 s).

## 3. Archive (PDF/A)

- [ ] The warnings above the button match each file (form, attachments, signature, fonts, password).
- [ ] Converted files look like the originals in Edge, and in Acrobat Reader and SumatraPDF if installed. Acrobat shows the PDF/A bar. In the properties, the title, the author and the date of creation are those of the original.
- [ ] A form you filled in: the values are readable in the converted file, also "€" and umlauts (SF-74). A PDF with a watermark or hidden layers, if you have one, shows the same as before, with all its pictures (SF-73, SF-83). Pages in landscape are still turned as before (SF-77).
- [ ] A scan and a PDF with photos look as sharp as before when enlarged to 400 % (SF-88). The files may be larger than the originals.
- [ ] In the archived copy of a letter from Word, search for a word with an umlaut and one with "ffi" or "fi"; both are found (SF-90).
- [ ] Cancel works in the middle of a large file.
- [ ] Give Claude the converted files: they are checked with veraPDF (SP-2; target: 90 % pass).

## 4. Previews

- [ ] **Edit pages**: the pages are recognisable, dragging one page and several feels right, `Enter` shows a page large.
- [ ] Save, and check the new order in the saved file.
- [x] The image pages: *Thumbnails*, sizes S, M and L.
- [ ] **Merge**: the same.
- [ ] A PDF of 100 pages or more: scrolling stays smooth.

## 5. Whole folders, without deleting

- [x] Convert → Folder: the number of files is right, the run ends with a sensible summary, *Save report…* opens in Excel.
- [x] Cancel a run and start it again: it continues where it stopped.
- [x] The converted files have the originals' dates.
- [ ] The same with Archive (PDF/A).
- [ ] Resize → Folder and Compress (pictures) → Folder (SF-117): the outputs are in the output folder with the same subfolders, the originals stay, and a second run skips everything.

## 6. Whole folders with *Delete originals* (copies only)

With Convert:

- [x] Local folder: the originals are in the Recycle Bin and can be restored.
- [x] Files that lose something keep their original, and the summary says why.
- [x] NAS folder: the second question appears. *Keep these originals* keeps them; *Delete permanently* needs the tick first.
- [x] Live Photo videos (`.MOV`) and other files are untouched.

With Archive (PDF/A):

- [ ] The first three of these with a folder of PDFs. Passed 2026-12-30: the second and the third; open: restoring an original from the Recycle Bin.
- [x] *Check kept originals…* (SF-132): *Open both* shows both files; after *Mark as fine* and *Replace*, the original is in the Recycle Bin and the PDF/A has its name. On the NAS, the question about deleting permanently appears. Passed in iCloud Drive 2026-12-30 with six files, also the colour of selected rows (SF-134) and the way back to *Archive (PDF/A)* (SF-135), and on the NAS.
- [ ] *Check kept originals…* names the same reasons as the summary of the run, also a failed check (SF-133). It takes about as long to open as the conversion of these files took.
- [x] After *Delete* in iCloud Drive, no new file is still called `-pdfa` (SF-130), except those whose originals were kept.

*Move to this folder* (SF-118), with Resize or Compress:

- [ ] The originals are in `<folder>-originals`, with the same subfolders; the new files are where they should be, and videos stayed.
- [x] The same on the NAS.
- [x] The same in iCloud Drive (SF-125): after a minute, the originals are still in `<folder>-originals`.
- [ ] *Choose…* in the row *Originals* (SF-127): a folder on another drive gets the originals, and they are gone from their old place.
- [ ] After a run and *Close*, *Originals* and its folder are still as chosen (SF-126); after *Delete*, it is back at *Leave where they are*.
- [ ] A second run doesn't make the new files smaller again.

## 7. The window

- [ ] It feels like TidySafe: starts at once, scrolling and typing are smooth, nothing flickers.
- [ ] Click through the sidebar and start a job: each page changes at once, without flicker, and a long page scrolls without flicker (SF-140).
- [ ] Drop files and folders from Explorer: on the start page (it asks for the tool), on Rename, Merge, Convert (a folder switches to *Folder*) and the audio pages.
- [ ] The native dialogs open in front of the window.
- [ ] Display scaling of 150 % and a high-contrast theme look right; also when you drag the window to a monitor with another scaling.
- [ ] Everything can be reached with the keyboard alone: Tab, `Alt` + underlined letter, `Alt+0` to `Alt+9`, `Alt+←` and the mouse's back button.
- [ ] The PC doesn't go to sleep during a run that is longer than its sleep time, nor during a long single conversion to PDF/A.
- [ ] Closing the window during a folder run asks first, then finishes the file in work and ends (Task Manager).
- [ ] Click *Add files…* and switch to another program at once: the dialog stands in front of DeskSafe and doesn't block the other program.
- [ ] Start DeskSafe twice: dialogs belong to the window that asked.
- [ ] Put the PC to sleep for 10 minutes with files in a list, wake it and go on working: the list and *Save as…* still work.
- [ ] Close the window while it is minimized and start DeskSafe again: it opens at the old place in the old size.
- [ ] Delete the folder `%LOCALAPPDATA%\DeskSafe\Chrome` (left over from the versions in Chrome): DeskSafe works as before.

- [ ] The line below the page is always there, also empty: nothing jumps when a job starts or ends (SF-111).
- [x] Rename: the small *?* at *Use regular expressions* shows examples in a small panel when the mouse rests on it, and a click shows them on the page, in several columns when the window is wide (SF-108, SF-112, SF-113).

- [x] Make a column of a list wider, then open every other tool: nothing crashes, and each list keeps its own widths (SF-114).
- [x] Rename: a click on a column header sorts the list, another one reverses it; *Enumerate items* numbers in the order by name (SF-115).

## 7a. PDFs: pages, several files, next step

- [ ] **Edit pages** with a real document that has bookmarks (e.g. a manual): reorder, delete a chapter, rotate a scan, *Save as…*. In Adobe Reader or Edge the other bookmarks lead to the right pages, the rotation is right, forms can still be filled in.
- [ ] Search the new file in Adobe Reader for a word that stood only on a deleted page: not found.
- [ ] *Save selection as…* writes only the selected pages.
- [ ] `Ctrl+Z` and `Ctrl+Y` in Edit pages and Merge; opening another PDF with changes asks; closing the window asks.
- [ ] Drop a PDF, several PDFs and a photo on the start page: the offered tools make sense.
- [ ] After Merge: *Open* starts the PDF program; *Use in…* → Compress, then → Archive.
- [ ] **Compress** with several PDFs at once, next to the originals and into a folder; *Cancel* during a large one. In the properties, the date of creation is still that of the original.
- [ ] Compression level, format, quality and percentage are as you left them after a restart; *Remove location* and *Delete originals* are off.

## 8. Audio (copies only)

**Clean up tags**

- [x] *Add folder…* lists every MP3 and FLAC; the *Tags* column and the warnings (⚠) make sense for the messy files.
- [x] Select two files, *Clean up*: only these two are changed, the others keep their preview and can be cleaned next.
- [x] The preview's changes are plausible; after *Clean up*, Explorer (Details view and Properties) shows title, artist, album and track of ID3v2.4 and ID3v2.3 MP3s and of FLACs.
- [x] foobar2000 and a second program (Mp3tag or MusicBee) show the same fields; the files still play, and a gapless album stays gapless.
- [x] *Undo* puts the files back (same size and date as before).

**ReplayGain**

- [x] *Scan and write* on the 20 reference files. Give Claude DeskSafe's values (sort by gain, copy the list or a screenshot) and the foobar2000 list. Target: FLAC gain equal to two decimals and peak within 0.000001; MP3 gain within ±0.02 dB and peak within 0.001; the mono file too (RG-5, RG-12).
- [x] Note whether foobar2000 writes a positive gain with `+` (e.g. `+2.10 dB`); DeskSafe writes `2.10 dB`.
- [x] Scan about an hour of music and note the time on the result line (targets: FLAC 15 s, MP3 25 s).
- [x] foobar2000 shows DeskSafe's values; songs play at similar volume with ReplayGain on.
- [x] Select two files, *Scan and write*: only these two are written. With nothing selected, all are.
- [x] *Remove ReplayGain*, then *Undo*.

**Edit tags**

- [x] Select an album: change album and artist, *Number tracks…*, *Replace…* the cover, *Save*. Check in Explorer and foobar2000 (and the car or phone if you use one).
- [x] Two artists typed as `A; B` show as two values in foobar2000 (FLAC, ID3v2.4); in ID3v2.3 they stay one value `A; B`.
- [x] Unsaved changes are still there after a look at another page; closing the window and *Clear* ask first.
- [x] An MP3 with both ID3v2 and APEv2 (if you have one): after an edit, the fields you didn't touch are the same in both (Mp3tag shows each tag).
- [x] A read-only file and a file that foobar2000 is playing fail with a reason; the others are saved.
- [x] The same on the NAS copy (slower is fine).
- [x] *Keep modification date* keeps the date in Explorer; without it the date is now.

## 9. Proton Pass viewer

Export and passphrase stay with you: nothing of them goes to Claude or into the repository.

- [x] Before a file is open, a dotted border shows where to drop an export; dropping one there opens it.
- [x] *Open export…* with your own export: it unlocks, in under 5 s, and the number of items fits Proton Pass (count the trash with *Show trash*).
- [x] The vaults are sorted by name; a click on a column header sorts the list, another one reverses it.
- [x] Spot checks against Proton Pass: a login with 2FA (same code), a card, a note, an item with extra fields.
- [x] Copy a password, paste it into Notepad and stay there: after 30 s Ctrl+V pastes nothing. Copy a password, then other text: that text is still there after 30 s.
- [x] Copy a password and close the window: the clipboard is empty.
- [x] With clipboard history (Win+V) on: a copied password isn't in it.
- [x] The page locks after 5 minutes without input, after 1 minute minimized, and right after waking the PC from a longer sleep.
- [x] It works with the network unplugged.

## Afterwards

When all sections pass, version 1.0 can be released.
