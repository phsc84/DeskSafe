// The Proton Pass export viewer (docs/SPEC-passwords.md).
import test from "node:test";
import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import { index, filter, age, spaced, lockReason, DAY } from "../passwords/list.js";

const dir = new URL("../passwords/", import.meta.url);
const read = (name) => readFileSync(new URL(name, dir));

test("nothing here stores, prints or sends data (PSEC-2)", () => {
  const own = readdirSync(dir).filter((f) => f.endsWith(".js") && f !== "wasm_exec.js");
  assert.ok(own.includes("page.js") && own.includes("engine.js"));
  for (const f of own) {
    const code = read(f).toString().replace(/\/\*[^]*?\*\/|(^|\s)\/\/.*$/gm, "");
    const bad = code.match(/localStorage|sessionStorage|indexedDB|caches\b|serviceWorker|document\.cookie|console\b|history\.|sendBeacon|XMLHttpRequest|WebSocket|innerHTML|\beval\b/);
    assert.equal(bad, null, `${f} uses ${bad}`);
    // The only request of its own is for the engine; the others are in api.js.
    assert.deepEqual([...code.matchAll(/fetch\(([^)]*)\)/g)].map((m) => m[1]), f === "engine.js" ? ['"/passwords/passview.wasm"'] : [], f);
  }
  const html = readFileSync(new URL("../passwords.html", import.meta.url), "utf8");
  assert.doesNotMatch(html, /<form|\son\w+=|https?:/i);
  assert.match(html, /id="passphrase" type="password"[^>]*autocomplete="off" spellcheck="false"/); // PSEC-4
  assert.ok(html.indexOf("quiet.js") < html.indexOf("wasm_exec.js"));
});

const items = () => index([
  { title: "Zürich", type: "Login", vault: "Work", fields: [{ name: "Email", kind: "text", value: "a@example.com" }, { name: "Password", kind: "secret" }] },
  { title: "Bank", type: "Login", vault: "Personal", trashed: true, fields: [] },
]);
const titles = (l) => l.map((it) => it.title).join();

test("search, vault and trash (PUI-2, PC-3)", () => {
  assert.equal(titles(filter(items())), "Zürich");
  assert.equal(titles(filter(items(), { trash: true })), "Zürich,Bank");
  assert.equal(titles(filter(items(), { query: "zurich EXAMPLE" })), "Zürich");
  assert.equal(titles(filter(items(), { query: "zurich other" })), "");
  assert.equal(titles(filter(items(), { vault: "Personal" })), "");
});

test("age, codes and locking", () => {
  assert.equal(age(0, 2.5 * DAY), 2);
  assert.equal(age(DAY, 0), 0);
  assert.equal(spaced("123456"), "123 456");
  assert.equal(spaced("1234567"), "1234 567");
  const min = 60000;
  assert.equal(lockReason({ now: 10 * min, input: 5 * min + 1, hiddenAt: 0 }), "");
  assert.equal(lockReason({ now: 10 * min, input: 5 * min, hiddenAt: 0 }), "idle");
  assert.equal(lockReason({ now: 10 * min, input: 10 * min, hiddenAt: 9 * min }), "hidden");
});

// go run ./cmd/passview/build makes it; CI does that before the tests.
const built = existsSync(new URL("passview.wasm.gz", dir));
test("the engine: opens, gives single secrets, ends (PW-4)", { skip: !built && "not built" }, async () => {
  const printed = [];
  const log = console.log;
  console.log = (...a) => printed.push(a);
  try {
    (0, eval)(read("quiet.js").toString());
    (0, eval)(read("wasm_exec.js").toString());
    const wasm = gunzipSync(read("passview.wasm.gz"));
    assert.ok(read("passview.wasm.gz").length < 4 * 2 ** 20, "larger than 4 MB"); // PPERF-1
    globalThis.fetch = async () => new Response(wasm);
    const engine = await import("../passwords/engine.js");
    assert.ok(await engine.available());
    const e = await engine.start();
    const zip = readFileSync(new URL("../../internal/protonpass/testdata/proton.zip", import.meta.url));
    assert.equal(new Date(e.load(new Uint8Array(zip))).getFullYear(), 2026);
    assert.throws(() => e.unlock("wrong"), (x) => x.passphrase && x.message === "Wrong passphrase.");
    const list = e.unlock("correct horse");
    assert.equal(list.items.length, 10);
    assert.ok(!JSON.stringify(list).includes("pw-Galaxus"));
    const field = (name) => list.items.find((it) => it.title === "Galaxus").fields.find((f) => f.name === name);
    assert.equal(e.secret(field("Password").id), "pw-Galaxus-ä€😀");
    assert.equal(e.secret(field("Email").id), ""); // not a secret field
    assert.match(e.totp(field("2FA code").id).code, /^\d{8}$/);
    assert.throws(() => e.totp(field("Password").id));
    assert.throws(() => e.load(new Uint8Array([1, 2, 3])), /isn't a Proton Pass export/);
    e.quit();
  } finally {
    console.log = log;
  }
  assert.deepEqual(printed, []);
});
