# Test checklist (phase 1)

Everything that needs real files or a person, in one go. Everything else is
covered by automated tests. Start DeskSafe with:

```
dist\DeskSafe.exe -experimental-delete
```

That shows the experimental tools **and** *Delete originals*. Work on
**copies** of your files throughout.

## 1. What you need

- [ ] **iPhone photos** (HEIC, copied as they are, at least two iPhone generations): a normal 12 MP photo, a 48 MP one (HEIF Max), portrait mode, HDR, front camera, one rotated and one edited in the Photos app, a Live Photo, a burst photo.
- [ ] The same photos exported on the Mac as 16-bit PNG (Preview → Export). Claude compares them with DeskSafe's output (HS-3).
- [ ] **About 20 PDFs**: scans, Word and Excel exports, print data in CMYK, a form with fields, one with attachments, a digitally signed one, one that needs a password to open, one that only restricts printing, one with fonts that aren't embedded, one over 50 MB, a broken one.
- [ ] A copied folder of a few hundred photos with subfolders, and a copied folder of documents. One of them also on the NAS.

## 2. Pictures (Convert, Resize, Compress)

- [ ] Photos are upright, also front camera, rotated and edited ones.
- [ ] Colours look like in the Windows Photos app.
- [ ] Explorer (Properties → Details) and Photos show date, camera and place. With *Remove location (GPS)* the place is gone, the rest stays.
- [ ] Converting a 12 MP photo feels fast enough (target: about 1 s).

## 3. Archive (PDF/A)

- [ ] The warnings above the button match each file (form, attachments, signature, fonts, password).
- [ ] Converted files look like the originals in Edge, and in Acrobat Reader and SumatraPDF if installed. Acrobat shows the PDF/A bar.
- [ ] Cancel works in the middle of a large file.
- [ ] Give Claude the converted files: they are checked with veraPDF (SP-2; target: 90 % pass).

## 4. Previews

- [ ] **Sort and delete pages**: the pages are recognisable, dragging one page and several feels right, `Enter` shows a page large.
- [ ] Save, and check the new order in the saved file.
- [ ] **Merge** and the image pages: *Thumbnails* (Alt+W), sizes S, M and L.
- [ ] A PDF of 100 pages or more: scrolling stays smooth.

## 5. Whole folders, without deleting

- [ ] Convert → Folder: the number of files is right, the run ends with a sensible summary, *Save report…* opens in Excel.
- [ ] Cancel a run and start it again: it continues where it stopped.
- [ ] The converted files have the originals' dates.
- [ ] The same with Archive (PDF/A).

## 6. Whole folders with *Delete originals* (copies only)

- [ ] Local folder: the originals are in the Recycle Bin and can be restored.
- [ ] Files that lose something keep their original, and the summary says why.
- [ ] NAS folder: the second question appears. *Keep these originals* keeps them; *Delete permanently* needs the tick first.
- [ ] Live Photo videos (`.MOV`) and other files are untouched.

## 7. Windows

- [ ] The native dialogs open in front of the window.
- [ ] The PC doesn't go to sleep during a run that is longer than its sleep time.
- [ ] Display scaling of 150 % and a high-contrast theme look right.
- [ ] Everything can be reached with the keyboard alone.
- [ ] Closing the window ends DeskSafe (Task Manager), during a folder run only once the run is finished.

## Afterwards

If 2 and 3 pass, the tools lose their *experimental* mark. *Delete originals*
follows when 5 and 6 pass, too.
