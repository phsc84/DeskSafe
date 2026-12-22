// Talking to the local server (SPEC-webui sections 2–3).

import { S } from "./strings.js";

const TOKEN_KEY = "desksafe-token";

/** Takes the token from the URL fragment (AR-3) into sessionStorage and
 * removes it from the address bar. Returns the page from the fragment. */
export function takeToken() {
  const m = location.hash.match(/(?:^#|&)t=([0-9a-f]+)/);
  if (m) {
    sessionStorage.setItem(TOKEN_KEY, m[1]);
    history.replaceState(null, "", location.pathname + "#home");
  }
}

export class ApiError extends Error {
  constructor(message, status, data = {}) { super(message); this.status = status; this.data = data; }
}

/** Whether the server still answers. */
async function alive() {
  try {
    await fetch("/api/ping", { method: "POST", headers: { "X-DeskSafe-Token": sessionStorage.getItem(TOKEN_KEY) || "" } });
    return true;
  } catch {
    return false;
  }
}

/** Calls the API; resolves with the parsed JSON (or null for 204). */
export async function call(path, body, { method = "POST", raw = null, headers = {}, keepalive = false } = {}) {
  let res;
  try {
    res = await fetch("/api/" + path, {
      method, keepalive,
      headers: {
        "X-DeskSafe-Token": sessionStorage.getItem(TOKEN_KEY) || "",
        ...(raw ? {} : { "Content-Type": "application/json" }),
        ...headers,
      },
      body: raw ?? (body === undefined ? undefined : JSON.stringify(body)),
    });
  } catch {
    // Not necessarily the end of the server: a dropped file that was moved,
    // deleted or locked since makes fetch fail in the same way. Status 0
    // closes the window (UI-10), so ask first.
    if (path === "ping" || !(await alive())) throw new ApiError("gone", 0);
    throw new ApiError(raw ? S.failSendFile : S.failRequest, -1);
  }
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(data.error || `HTTP ${res.status}`, res.status, data);
  return data;
}

export const openDialog = (title, multiple) => call("dialog/open", { title, multiple });
/** Open dialog for pictures (SPEC-images IU-1). */
export const openImages = (title) => call("dialog/open", { title, kind: "image" });
/** Folder dialog for the output folder (OUT-1), or with purpose "input" for
 * the folder of a folder run (SPEC-folders FR-1): {folder} or {cancelled}. */
export const folderDialog = (title, purpose = "output") => call("dialog/folder", { title, purpose });
export const saveDialog = (title, near, opts) => call("dialog/save", { title, near, ...opts });
export const reveal = (handle) => call("reveal", { handle });
export const revealSettings = () => call("settings/reveal");

/** Proton Pass exports (SPEC-passwords): the Open dialog, and the encrypted
 * message in the chosen file with the time it was made. */
export const openExport = (title) => call("dialog/open", { title, kind: "export" });
export async function readExport(handle) {
  const res = await fetch("/api/passwords/read", {
    method: "POST", body: JSON.stringify({ handle }),
    headers: { "X-DeskSafe-Token": sessionStorage.getItem(TOKEN_KEY) || "", "Content-Type": "application/json" },
  }).catch(() => { throw new ApiError("gone", 0); });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new ApiError(data.error || `HTTP ${res.status}`, res.status, data);
  }
  return { bytes: new Uint8Array(await res.arrayBuffer()), made: Number(res.headers.get("X-File-Modified")) };
}
/** step: "expect", "copied" or "clear" (PUI-4). */
export const clipboard = (step, keepalive = false) => call("clipboard", { step }, { keepalive });

/** Files the page doesn't need any more: dropped ones are deleted (UP-4). */
/** An output as the input of another tool, and opened in its default program
 * (UX-4). */
export const reuse = (handle) => call("files/reuse", { handle });
export const openFile = (handle) => call("files/open", { handle });
/** The options of a tool, for the next start (AR-9). */
export const saveOptions = (tool, options) => call("options", { tool, options });
export const release = (handles) => call("files/release", { handles });

/** Rename (SPEC-webui 6.4). */
export const renameAdd = (folders, title) => call("rename/add", { folders, title });
export const rename = (items) => call("rename", { items });
export const renameUndo = () => call("rename/undo");

/** Audio tools (SPEC-audio section 10). With tags, saves the Tag options. */
export const audioOptions = (tags) =>
  tags ? call("audio/options", { tags }) : call("audio/options", undefined, { method: "GET" });
export const audioAdd = (folders, title, listed) => call("audio/add", { folders, title, listed });
export const audioItems = (handles) => call("audio/items", { handles });
export const audioTags = (handles) => call("audio/tags", { handles });
export const audioCover = (title) => call("audio/cover", { title });
export const audioPictureSave = (handle, index, title) => call("audio/picture/save", { handle, index, title });

/** A picture of an audio file, or a chosen cover (i empty), as an object
 * URL (ED-6). */
export async function audioPicture(handle, i) {
  const res = await fetch(`/api/audio/picture/${handle}${i === "" ? "" : `?i=${i}`}`, {
    headers: { "X-DeskSafe-Token": sessionStorage.getItem(TOKEN_KEY) || "" },
  });
  if (!res.ok) throw new ApiError(`HTTP ${res.status}`, res.status, {});
  return URL.createObjectURL(await res.blob());
}

/** Uploads a dropped file (DND-1); kind "image" for the image tools. */
export const upload = (file, kind) =>
  call("upload", undefined, {
    raw: file,
    headers: { "X-File-Name": encodeURIComponent(file.name), ...(kind ? { "X-File-Kind": kind } : {}) },
  });

/** Reads a PDF's structure for Archive (PDF/A) (SPEC-pdfa section 4). */
export const analyze = (handle) => call("pdf/analyze", { handle });

/** Asks a running job to stop; it then ends as failed, "Cancelled.". */
export const cancelJob = (id) => call(`jobs/${id}/cancel`);

/** Starts a job and resolves when it has finished (done or failed).
 * onStart gets the job id, for Cancel; onPoll each running state. Scans
 * (SPEC-folders FR-4) are jobs started with path "scan". */
export async function runJob(req, onStart, onPoll, { path = "jobs", interval = 150 } = {}) {
  let job = await call(path, req);
  onStart?.(job.id);
  while (job.state === "running") {
    await new Promise((r) => setTimeout(r, interval));
    job = await call("jobs/" + job.id, undefined, { method: "GET" });
    if (job.state === "running") onPoll?.(job);
  }
  return job;
}

/** Results per file of a finished folder run; group: failed, kept or
 * skipped (SPEC-folders section 8). */
export const jobResults = (id, group, limit) =>
  call(`jobs/${id}/results?group=${group}&limit=${limit}`, undefined, { method: "GET" });

/** Saves the report of a folder run: {output} or {cancelled} (FR-23). */
export const saveReport = (id) => call(`jobs/${id}/report`);

/** A preview of a picture or a PDF page (from 1) as a blob: URL
 * (SPEC-preview section 6); the caller revokes it. */
export async function preview(handle, page, large, signal) {
  const q = new URLSearchParams({ size: large ? "large" : "thumb", ...(page ? { page } : {}) });
  const res = await fetch(`/api/preview/${handle}?${q}`, {
    signal, headers: { "X-DeskSafe-Token": sessionStorage.getItem(TOKEN_KEY) || "" },
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new ApiError(data.error || `HTTP ${res.status}`, res.status, data);
  }
  return URL.createObjectURL(await res.blob());
}

/** Reports the window's place (AR-7) so the next start opens it there.
 * Browsers have no event for moving a window, so this checks once a second
 * and reports only changes, plus once more when the page goes, so a move in
 * the last second isn't lost. When the window is maximized, the last normal
 * bounds are kept, so un-maximizing after the next start restores them. */
export function watchWindow() {
  let normal = null, sent = "";
  const check = (closing = false) => {
    const maximized = outerWidth >= screen.availWidth && outerHeight >= screen.availHeight;
    if (!maximized) normal = { x: screenX, y: screenY, width: outerWidth, height: outerHeight };
    if (!normal) return; // started maximized: the saved normal bounds stay as they are
    const body = { ...normal, maximized };
    const key = JSON.stringify(body);
    if (key !== sent) {
      sent = key;
      call("window", body, { keepalive: closing }).catch(() => { sent = ""; });
    }
  };
  check();
  setInterval(check, 1000);
  addEventListener("pagehide", () => check(true));
}

/** Keeps the server alive while the page is open and tells it when the
 * page goes (AR-5). onStatus gets each ping answer; onGone is called once
 * when the server can't be reached any more. */
export function keepAlive(onStatus, onGone) {
  let gone = false;
  const ping = async () => {
    try {
      onStatus(await call("ping"));
    } catch (e) {
      if (e.status === 0 && !gone) { gone = true; onGone(); }
    }
  };
  ping();
  setInterval(ping, 20000);
  addEventListener("pagehide", () => {
    // keepalive fetch, not sendBeacon: it can carry the token header.
    fetch("/api/bye", {
      method: "POST", keepalive: true,
      headers: { "X-DeskSafe-Token": sessionStorage.getItem(TOKEN_KEY) || "" },
    }).catch(() => {});
  });
}
