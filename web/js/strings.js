// Every user-visible string the scripts produce (SPEC-webui UI-7). Static
// texts are in index.html.

export const S = {
  folderDropped: "Dropped file",
  pageCell: (n) => `Page ${n}`,
  moved: "moved",
  noFile: "No file open.",
  fileLine: (name, pages, size) => `${name} · ${pages} · ${size}`,

  infoMerge: (files, pages) => `${files} · ${pages}`,
  infoPages: (n, total) => `${n} of ${total} pages`,
  infoDeleted: (k) => ` · ${k} deleted`,
  infoReordered: " · order changed",
  infoUnchanged: " · unchanged",

  colNumber: "#", colFile: "File", colPages: "Pages", colSize: "Size", colFolder: "Folder",
  colPosition: "Position", colPage: "Page", colChange: "Change",
  tableFiles: "Files to merge", tablePages: "Pages",

  titleAdd: "Add PDF files", titleOpen: "Open PDF",
  titleSaveMerged: "Save merged PDF", titleSaveEdited: "Save edited PDF", titleSaveCompressed: "Save compressed PDF",

  runMerge: "Merging…", runSave: "Saving…", runCompress: "Compressing…", runOpen: "Reading…",
  doneMerge: (files, name, dur) => `Merged ${files} into ${name} · ${dur}`,
  doneSave: (name, pages, dur) => `Saved ${name} (${pages}) · ${dur}`,
  doneCompress: (b, a, ch, k, n, dur) => `${b} → ${a} (${ch}) · ${k} of ${n} images re-encoded · ${dur}`,
  doneNoGain: " · already well optimized",
  showInExplorer: "Show in Explorer",

  failMerge: "The PDFs couldn't be merged.",
  failSave: "The PDF couldn't be saved.",
  failCompress: "The PDF couldn't be compressed.",
  failOpen: (name) => `${name} can't be read.`,
  failSkipped: (files, one) => `${files} couldn't be read and ${one ? "was" : "were"} skipped.`,
  failDrop: "Only PDF files can be dropped here.",
  failLastPage: "At least one page must stay.",
  failDialog: "The file dialog couldn't be shown.",
  failGone: "DeskSafe isn't running any more.",
  failSettings: "The settings file couldn't be shown.",

  // Archive (PDF/A) (SPEC-pdfa section 7)
  titleSavePdfa: "Save PDF/A",
  runAnalyze: "Reading the file structure…", runPdfa: "Converting…",
  pdfaLine: (version, claim) => `PDF ${version || "?"} · ${claim || "not PDF/A"}`,
  pdfaClaim: (c) => `PDF/A-${c.part}${(c.conformance || "").toLowerCase()}`,
  donePdfa: (b, a, pages, dur) => `${b} → ${a} · ${pages} · ${dur} · PDF/A-2b`,
  pdfaChecksPassed: " · basic checks passed",
  pdfaChecksFailed: (list) => ` · check failed: ${list}`,
  failPdfa: "The PDF couldn't be converted.",
  failAnalyze: "The PDF couldn't be read.",
  cancelled: "Cancelled. Nothing was written.",

  // Images (SPEC-images section 5)
  tableImages: "Pictures", colFormat: "Format", colPixels: "Size (px)", colFileSize: "File size", colResult: "Result",
  titleAddImages: "Add pictures", titleOutFolder: "Choose the output folder",
  unitPicture: "picture",
  infoImages: (pics, size) => `${pics} · ${size}`,
  infoUnreadable: (k) => ` · ${k} can't be read`,
  noFolder: "No folder chosen",
  droppedNeedFolder: "Dropped pictures have no folder: choose one.",
  preview: (w, h, nw, nh) => `${w}×${h} → ${nw}×${nh}`,
  runImages: (done, total, name) => `${done} of ${total}${name ? " · " + name : ""}`,
  verb: { convert: "converted", resize: "resized", imgcompress: "compressed" },
  doneImages: (k, verb, b, a, dur) => `${k} ${verb} · ${b} → ${a} · ${dur}`,
  doneImagesFailed: (m) => ` · ${m} failed`,
  failImages: "The pictures couldn't be processed.",
  cancelledImages: (k) => (k ? `Cancelled. ${k} finished ${k === 1 ? "picture was" : "pictures were"} kept.` : "Cancelled. Nothing was written."),
  failDropImages: "Only pictures can be dropped here.",
  dropImages: "Drop pictures to add them",
  dropPdfs: "Drop PDF files to add them",

  // Rename (6.4)
  tableRename: "Items to rename", colName: "Name", colNewName: "New name",
  titleAddItems: "Add files to rename", titleAddFolders: "Add folders to rename",
  unitItem: "item", unitProblem: "problem",
  infoRename: (items, k) => `${items} · ${k} to rename`,
  infoProblems: (p) => ` · ${p}`,
  infoRenameError: (msg) => `Search: ${msg}`,
  runRename: "Renaming…", runUndo: "Undoing…",
  doneRename: (items, dur) => `Renamed ${items} · ${dur}`,
  doneUndo: (items, dur) => `Restored the names of ${items} · ${dur}`,
  doneRenamePartly: (k, n, m) => `Renamed ${k} of ${n} items; ${m} failed.`,
  failRename: "The items couldn't be renamed.", failUndo: "The rename couldn't be undone.",
  failDropRename: "Dropped files can't be renamed: the browser doesn't tell where they are. Use Add files… or Add folder….",
  details: "Hover for details",

  unitFile: "file", unitPage: "page",

  home: "All tools",
  noMatch: (q) => `No tool matches "${q}".`,
  dropOnHome: "Open a tool first, then drop the files on it.",
};
