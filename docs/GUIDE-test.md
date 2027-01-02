# Guide: manual test

| | |
|---|---|
| Status | Living, last updated 2027-01-02 |
| Covers | What is left for a person: one command for your own PDFs, and a few things that only eyes and hands can judge. Everything else is checked by automated tests (section 4) |

## 1. Your own PDFs: one command

```powershell
cd C:\dev\DeskSafe
.\scripts\check-files.ps1 "C:\Users\me\Documents\Scans"
```

It gives every PDF of the folder and its subfolders to *Archive*, *Compress*, *Edit pages*, *Merge* and the preview, and compares the results with the original as other programs see them: the PDF reader of Windows (each page), `pdftotext` (the text; it comes with Git) and veraPDF (is it PDF/A-2b?).

- **Nothing happens to your files.** They are only read. What the check makes goes to a temporary folder and is deleted. Nothing leaves the PC.
- The first run downloads veraPDF and a Java for it (about 80 MB) into `sandbox\tools`. Nothing is installed. Without it: `-WithoutVeraPDF`.
- It takes about 10 to 20 seconds for each file, longer for large ones. Begin with a folder of 50 or so, as mixed as possible: scans, Word and Excel exports, forms, signed ones, invoices with attachments, a large one.
- The report is `sandbox\file-check.txt`; the beginning is shown at the end. **WRONG** is a defect of DeskSafe: send Claude that line (it has the file's name, but nothing of its content). **look** means that something is different and DeskSafe says so itself: open such a file now and then, and see whether you agree.

- [ ] A folder of your own PDFs has no line with WRONG.

## 2. What only you can judge

Start `C:\dev\DeskSafe\sandbox\DeskSafe.exe` and use **copies** of your files. About 15 minutes.

- [ ] **Window**: it feels like TidySafe. Scrolling, typing and changing the page are smooth, nothing flickers.
- [ ] **Your monitors**: letters are sharp and nothing is cut off, also after dragging the window to a monitor with another scaling.
- [ ] **Edit pages**: dragging one page and several pages feels right, and you recognise the pages.
- [ ] **Acrobat Reader**, if installed: an archived file opens with the PDF/A bar, and a form in an edited PDF can still be filled in.
- [ ] **Next step**: after *Merge*, *Open* starts your PDF program.
- [ ] **Recycle Bin**: run *Archive* on a small copied folder with *Delete originals*, and restore one original from the Recycle Bin.
- [ ] **Another drive**: the same with *Move to this folder* and a folder on another drive.
- [ ] **Sleep**: put the PC to sleep for 10 minutes with files in a list. Wake it: the list and *Save as…* still work.

## 3. Tested so far

| Area | Tools | Result |
|---|---|---|
| Audio | Edit tags, Clean up tags, ReplayGain | passed 2026-12-26 |
| Passwords | Proton Pass viewer | passed 2026-12-26 |
| Images | Convert, Resize, Compress | passed 2026-12-27 |
| Files | Rename | passed 2026-12-27, also with SF-108 to SF-115 |
| Whole folders | Convert with *Delete originals* on the PC and the NAS; *Check kept originals…*; iCloud Drive | passed by 2026-12-30 |
| PDF and the window | all | sections 1 and 2 are open |

The steps that led to these results are in `git show e5f2c51:docs/GUIDE-test.md`. What they found is in [PLAN.md](PLAN.md), from SF-92 on. When an area changes a lot, do its steps again.

Good to know for such a test: an export of Proton Pass and its passphrase stay with you, and nothing of them goes to Claude or into the repository. Music and photos never get into the repository either.

## 4. What the automated tests cover

They run with every push (CI), on a real Windows with a real window. Each row was a step of the manual test before.

| What | Test |
|---|---|
| Archived, compressed, edited and merged PDFs look the same, keep their text, bookmarks, title, author and dates, and the archived ones are valid PDF/A-2b; the original stays as it is | `internal/filecheck` `TestSamples`, in CI with veraPDF; `TestNoticed` proves that it would notice a missing line, another colour or a turned page |
| Forms, attachments, hidden layers, print colours, turned pages, damaged and protected files; the warnings fit the file | the same, the tests of `internal/pdfa` and `internal/pdf` |
| A word of a deleted page can't be found any more | `internal/filecheck`, `internal/pdf` `TestDeletedPagesAreGone` |
| Order, selection, *Undo*, the large view, questions before changes are lost | `internal/app` `TestEditPages`, `TestMerge`, `TestHistory`, `TestLargeView` |
| *Cancel* in a large file and in a folder run; what a second run skips | `internal/app` `TestArchiveAndCancel`, `internal/folderrun` `TestRunCancel`, `TestRunSmaller` |
| Folder runs that delete or move originals, subfolders, another drive, no Recycle Bin, why an original stays | `internal/folderrun` `TestRunDelete`, `TestMoveOriginals`, `TestMoveTo`, `TestRealDrives`, `TestReplaceKept` |
| Dropping files and folders, also while a question is open | `internal/gui` `TestDropFromExplorer`, `TestDropWhileAsking`; `internal/app` `TestDropOnDashboard` |
| All dialogs of Windows open in front of their own window, don't stay in front of other programs, and give back what was chosen | `internal/dialog` `TestDialogs`, `TestTwoWindows` |
| A monitor with another scaling, high contrast | `internal/gui` `TestOtherMonitor`, `TestHighContrast` (only in CI, as it changes all of Windows) |
| The keyboard alone, the mouse's back button | `internal/app` `TestAccessKeys`, `TestNavigation`; `internal/gui` `TestTabStops`, `TestKeysAndTyping`, `TestBackButton` |
| Scrolling a long document, no flicker, nothing jumps when a job begins or ends | `internal/gui` `TestScrollLongDocument`, `TestCoverOnlyForChanges`, `TestResultLineStays` |
| The PC stays awake during a job | `internal/app` `TestJobsKeepThePCAwake` |
| Closing during a folder run | `internal/app` `TestCloseDuringFolderRun` |
| Two DeskSafes at once; closed while minimized, it opens at its old place; no temporary files are left | `scripts/check-start.ps1` with the built program |
| Options are as you left them after a restart, except those that delete or remove something | `cmd/desksafe` `TestRemember` |
