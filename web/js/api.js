// Talking to the local server (SPEC-webui sections 2–3).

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
  constructor(message, status) { super(message); this.status = status; }
}

/** Calls the API; resolves with the parsed JSON (or null for 204). */
export async function call(path, body, { method = "POST", raw = null, headers = {} } = {}) {
  let res;
  try {
    res = await fetch("/api/" + path, {
      method,
      headers: {
        "X-DeskSafe-Token": sessionStorage.getItem(TOKEN_KEY) || "",
        ...(raw ? {} : { "Content-Type": "application/json" }),
        ...headers,
      },
      body: raw ?? (body === undefined ? undefined : JSON.stringify(body)),
    });
  } catch {
    throw new ApiError("gone", 0); // the server has ended
  }
  if (res.status === 204) return null;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(data.error || `HTTP ${res.status}`, res.status);
  return data;
}

export const openDialog = (title, multiple) => call("dialog/open", { title, multiple });
export const saveDialog = (title, near, opts) => call("dialog/save", { title, near, ...opts });
export const reveal = (handle) => call("reveal", { handle });
export const quit = () => call("quit");

/** Uploads a dropped file (DND-1). */
export const upload = (file) =>
  call("upload", undefined, { raw: file, headers: { "X-File-Name": encodeURIComponent(file.name) } });

/** Starts a job and resolves when it has finished (done or failed). */
export async function runJob(req) {
  let job = await call("jobs", req);
  while (job.state === "running") {
    await new Promise((r) => setTimeout(r, 150));
    job = await call("jobs/" + job.id, undefined, { method: "GET" });
  }
  return job;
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
