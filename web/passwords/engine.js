// The engine (cmd/passview): one instance per opened export, thrown away on
// Lock (PUI-6). It keeps the decrypted export in its own memory; what leaves
// it is the list without secrets, and single values (PW-4).

let compiled; // the module without data, kept for the next unlock

/** Whether the build has the engine (PW-5). */
export async function available() {
  if (!globalThis.Go) return false;
  try {
    const res = await fetch("/passwords/passview.wasm");
    if (!res.ok) return false;
    compiled = await WebAssembly.compile(await res.arrayBuffer());
    return true;
  } catch {
    return false;
  }
}

/** Starts an engine: {load(bytes), unlock(passphrase), secret(id), totp(id),
 * quit()}. Failures are thrown as Error with .passphrase. */
export async function start() {
  const go = new globalThis.Go();
  const instance = await WebAssembly.instantiate(compiled, go.importObject);
  const api = await new Promise((resolve, reject) => {
    globalThis.passviewReady = resolve;
    go.run(instance).then(() => reject(new Error("ended")), reject);
  });
  delete globalThis.passviewReady;
  const checked = (r) => {
    if (!r || r.error) throw Object.assign(new Error(r?.error || "ended"), { passphrase: !!r?.passphrase });
    return r;
  };
  return {
    load: (bytes) => checked(api.load(bytes)).made,
    unlock: (passphrase) => JSON.parse(checked(api.unlock(passphrase)).list),
    secret: (id) => api.secret(id) ?? "",
    totp: (id) => checked(api.totp(id)),
    quit: () => { api.quit(); },
  };
}
