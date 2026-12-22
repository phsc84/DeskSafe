// When a failed request means that the server has ended (SPEC-webui UI-10).
import test from "node:test";
import assert from "node:assert/strict";
import { call, upload } from "../js/api.js";

globalThis.sessionStorage = { getItem: () => "token", setItem() {} };

/** fetch that fails for some paths, as a browser does without an answer. */
function failing(...paths) {
  const asked = [];
  globalThis.fetch = async (path) => {
    asked.push(path);
    if (paths.includes(path)) throw new TypeError("Failed to fetch");
    return { ok: true, status: 200, json: async () => ({}) };
  };
  return asked;
}

test("a file that can't be sent doesn't count as the end of the server", async () => {
  const asked = failing("/api/upload");
  await assert.rejects(upload({ name: "a.pdf" }), (e) => e.status === -1 && /couldn't be read/.test(e.message));
  assert.deepEqual(asked, ["/api/upload", "/api/ping"]);
});

test("another failed request doesn't either, while the server answers", async () => {
  failing("/api/reveal");
  await assert.rejects(call("reveal", {}), (e) => e.status === -1);
});

test("without an answer to the ping, the server has ended", async () => {
  failing("/api/upload", "/api/ping");
  await assert.rejects(upload({ name: "a.pdf" }), (e) => e.status === 0);
  const asked = failing("/api/ping");
  await assert.rejects(call("ping"), (e) => e.status === 0);
  assert.equal(asked.length, 1);
});
