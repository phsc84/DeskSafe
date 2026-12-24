# What to test now

A short overview of what is waiting for your test, and what to send back.
The individual checks are in [TEST-CHECKLIST.md](TEST-CHECKLIST.md); this page
says what is new, what to keep in mind, and the order to go in.

Last updated: 2026-12-24.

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
- Previews only show with the experimental start options, because they need
  Ghostscript.

**Archive (PDF/A)**

- About five times faster: 100 pages take 39 s instead of 3 min 22 s.
- PDFs with "Type 3" fonts are no longer wrongly reported as having missing
  fonts. In folder runs, their originals were kept for no reason.
- After *Cancel*, a folder run no longer briefly starts one more file.

**Audio (three new tools, all experimental)**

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

## Your turn

1. **Prepare the files** (checklist section 1): iPhone photos and their Mac PNG
   exports, about 20 different PDFs, copied photo and document folders (one of
   them on the NAS), a copied music folder (also on the NAS), and 20 music files
   scanned in foobar2000 2.x (*ReplayGain → Scan per-file track gain*, one mono
   file among them) with the result exported as a list.
2. **Start DeskSafe** with the experimental tools and *Delete originals*:

   ```
   C:\dev\DeskSafe\dist\DeskSafe.exe -experimental-delete
   ```

3. **Work through** [TEST-CHECKLIST.md](TEST-CHECKLIST.md), sections 2 to 9.
   Tick what passes and note what looks wrong (a screenshot helps).
4. **Send Claude**:
   - what looks wrong, with the section number;
   - where the converted PDFs and the photos exported on the Mac are (checked
     with veraPDF and against the Mac versions);
   - DeskSafe's ReplayGain values (sort by gain, copy the list or a screenshot)
     and the foobar2000 list;
   - whether foobar2000 writes positive gains with `+` (e.g. `+2.10 dB`);
   - the times on the result lines (photo conversion, an hour of music).

## What happens next

- Sections 2 and 3 pass: Pictures and Archive (PDF/A) lose their
  *experimental* mark.
- Sections 5 and 6 pass too: *Delete originals* follows.
- Section 8 passes: the audio tools lose theirs.
- Section 9 passes: Proton Pass export loses it.
