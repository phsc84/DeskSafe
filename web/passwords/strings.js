// The texts of the Proton Pass export viewer (SPEC-webui UI-7).

export const P = {
  missing: "This build doesn't include the password viewer.",
  openTitle: "Open Proton Pass export",
  noFile: "No file open.",
  reading: "Reading…", unlocking: "Unlocking…",
  exported: (date, age) => `Exported ${date} (${age})`,
  today: "today", daysAgo: (n) => (n === 1 ? "1 day ago" : `${n} days ago`),
  locked: "Locked.", lockedIdle: "Locked after 5 minutes without input.", lockedHidden: "Locked because the window was hidden.",

  noWindow: "Not opened in DeskSafe's window. Browser extensions may be able to read this page.",
  extensions: "This PC installs browser extensions by policy. They may be able to read this page.",
  old: "This export is old. Passwords changed since then are missing.",
  version: (v) => `This export has an unknown version (${v}). Something may be missing here.`,

  tooLarge: "The file is too large to be dropped here. Click Open export… instead.",
  oneFile: "Drop one file only.",
  failRead: "The file couldn't be read.",
  failEngine: "The password viewer couldn't be started.",

  colTitle: "Title", colUser: "Username / email", colType: "Type", colVault: "Vault",
  table: "Items", allVaults: "All", trashed: "in trash",
  items: (n, all) => (n === all ? plural(all, "item") : `${n.toLocaleString("en-US")} of ${plural(all, "item")}`),
  vaults: (n) => plural(n, "vault"),
  choose: "Select an item to see its details.",
  where: (type, vault, folder) => [type, vault, folder].filter(Boolean).join(" · "),
  changed: (date) => `changed ${date}`,
  files: "Attached files", filesNote: "They are in the ZIP file, and aren't shown here.",
  reveal: "Reveal", hide: "Hide", copy: "Copy",
  revealOf: (name) => `Reveal ${name}`, hideOf: (name) => `Hide ${name}`, copyOf: (name) => `Copy ${name}`,
  hidden: "hidden", seconds: (n) => `${n} s`,
  badKey: "The 2FA key isn't valid.",

  copied: "Copied. The clipboard is cleared in 30 s.",
  copiedText: "Copied.",
  history: " Windows clipboard history may keep a copy.",
  failCopy: "The clipboard can't be used right now.",
};

const plural = (n, unit) => (n === 1 ? `1 ${unit}` : `${n.toLocaleString("en-US")} ${unit}s`);
