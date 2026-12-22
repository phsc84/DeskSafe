// The real server with fake dialogs, in the installed Chrome. For what only
// shows there: the page, the server and the browser together. Run it with
//   go run ./cmd/passview/build && cd web/e2e && npm ci && npm test
// DESKSAFE_CHROME names another Chrome.
import test, { before, after, beforeEach, afterEach } from "node:test";
import assert from "node:assert/strict";
import { spawn, spawnSync } from "node:child_process";
import { cpSync, existsSync, mkdtempSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright-core";

const repo = fileURLToPath(new URL("../..", import.meta.url));
const dir = mkdtempSync(join(tmpdir(), "desksafe-e2e-"));
const exe = join(dir, process.platform === "win32" ? "server.exe" : "server");
const data = (name) => join(repo, "internal", name);
let browser, server, page, printed, errors;

before(async () => {
  const b = spawnSync("go", ["build", "-o", exe, "./web/e2e/server"], { cwd: repo, encoding: "utf8" });
  assert.equal(b.status, 0, b.stderr);
  browser = await chromium.launch(process.env.DESKSAFE_CHROME ? { executablePath: process.env.DESKSAFE_CHROME } : { channel: "chrome" });
});
after(async () => { await browser?.close(); rmSync(dir, { recursive: true, force: true }); });

let work; // a folder per test
beforeEach(async () => {
  work = mkdtempSync(join(dir, "w-"));
  cpSync(data("pdf/testdata/five-pages.pdf"), join(work, "five.pdf"));
  cpSync(data("pdf/testdata/photo.pdf"), join(work, "photo.pdf"));
  server = spawn(exe);
  printed = "";
  server.stdout.on("data", (d) => { printed += d; });
  while (!printed.includes("\n")) await new Promise((r) => setTimeout(r, 20));
  page = await browser.newPage({ viewport: { width: 1000, height: 720 } });
  errors = [];
  page.on("pageerror", (e) => errors.push(e.stack));
  page.on("dialog", (d) => d.accept());
  await page.goto(printed.split("\n")[0]);
});
afterEach(async () => {
  await page.close();
  server.stdin.end();
  assert.deepEqual(errors, []);
});

/** Answers the next dialog. */
const answer = (...paths) => server.stdin.write(paths.join("|") + "\n");
const info = (id) => page.locator(`#page-${id} [data-info]`).first();
const result = (id) => page.locator(`#page-${id} [data-result]`).first();
const says = (loc, text, timeout = 20000) => loc.filter({ hasText: text }).waitFor({ timeout });
const press = (...keys) => keys.reduce((p, k) => p.then(() => page.keyboard.press(k)), Promise.resolve());

async function drop(...files) {
  const list = files.map(([name, b]) => [name, Buffer.from(b).toString("base64")]);
  const transfer = await page.evaluateHandle((l) => {
    const d = new DataTransfer();
    for (const [n, b] of l) d.items.add(new File([Uint8Array.from(atob(b), (c) => c.charCodeAt(0))], n));
    return d;
  }, list);
  await page.dispatchEvent("body", "drop", { dataTransfer: transfer });
}

test("a file that breaks the reader doesn't end DeskSafe (review 0001)", async () => {
  await press("Alt+5");
  await drop(["bad.heic", Buffer.from("\0\0\0\x01ftypheic\0\0\0\0", "latin1")]);
  await says(info("convert"), "can't be read");
  assert.ok(await page.locator("#ended").isHidden());
});

test("a file that vanished isn't the end of the server (review 0002)", async () => {
  await press("Alt+2");
  await page.route("**/api/upload", (r) => r.abort());
  await drop(["gone.pdf", "x"]);
  await result("pages").locator(".glyph").waitFor();
  assert.ok(await page.locator("#ended").isHidden());
});

test("renaming 12,000 files (review 0005)", { timeout: 240000 }, async () => {
  const many = join(work, "many");
  mkdirSync(many);
  for (let i = 0; i < 12000; i++) writeFileSync(join(many, `a rather long name of a file ${String(i).padStart(5, "0")}.txt`), "");
  await press("Alt+8");
  answer(many);
  await page.click('#page-rename [data-action="addFolder"], #page-rename button:has-text("folder")');
  await says(info("rename"), "12,001 items");
  await page.locator("#page-rename input[type=text]").first().fill("rather");
  await page.locator("#page-rename input[type=text]").nth(1).fill("very");
  await says(info("rename"), "12000 to rename");
  await press("Control+s");
  // Windows needs about 2 ms per file, more on a busy PC.
  await says(result("rename"), "Renamed 12,000 items", 120000);
  assert.ok(readdirSync(many).every((n) => n.startsWith("a very long")));
});

test("edit pages: delete, rotate, undo, save", async () => {
  await press("Alt+2");
  answer(join(work, "five.pdf"));
  await press("Control+o");
  await says(info("pages"), "5 of 5 pages");
  await page.check('#page-pages input[value="list"]');
  await page.click("#page-pages tbody tr >> nth=0");
  await press("Delete");
  await says(info("pages"), "4 of 5 pages · 1 deleted");
  await press("Control+z");
  await says(info("pages"), "unchanged");
  await press("Control+y");
  await page.click("#page-pages tbody tr >> nth=1");
  await press("Alt+g");
  await says(info("pages"), "1 rotated");
  const out = join(work, "out.pdf");
  answer(out);
  await press("Control+s");
  await says(result("pages"), "Saved out.pdf (4 pages)");
  assert.ok(existsSync(out));
});

test("from the start page to Merge, Compress and Open", async () => {
  await drop(["a.pdf", readFileSync(join(work, "five.pdf"))], ["b.pdf", readFileSync(join(work, "photo.pdf"))]);
  await page.click('dialog.choose button[value="merge"]');
  await says(info("merge"), "2 files · 6 pages");
  answer(join(work, "merged.pdf"));
  await press("Control+s");
  await says(result("merge"), "Merged 2 files");
  await page.selectOption("#page-merge [data-result] select", "compress");
  await says(info("compress"), "1 file");
  answer(join(work, "small.pdf"));
  await press("Control+s");
  await says(result("compress"), "1 of 1 images re-encoded");
  await page.click('#page-compress [data-result] button:has-text("Open")');
  await page.waitForTimeout(200);
  assert.match(printed, /opened .*small\.pdf/);
});

test("several PDFs in Compress, options after a reload", async () => {
  await press("Alt+3");
  answer(join(work, "five.pdf"), join(work, "photo.pdf"));
  await press("Control+o");
  await says(info("compress"), "2 files");
  await page.check('#page-compress input[value="high"]');
  await press("Control+s");
  await says(result("compress"), "2 compressed");
  assert.ok(existsSync(join(work, "photo-compressed.pdf")));
  await page.reload();
  assert.ok(await page.isChecked('#page-compress input[value="high"]'));
});

const viewer = existsSync(join(repo, "web/passwords/passview.wasm.gz"));
test("Proton Pass export: nothing decrypted leaves the page", { skip: !viewer && "not built" }, async () => {
  const sent = [];
  page.on("request", (r) => sent.push(r.url() + (r.postData() || "")));
  await press("Alt+9");
  await page.waitForURL("**/passwords.html");
  await page.locator("#open:enabled").waitFor();
  answer(data("protonpass/testdata/proton.zip"));
  await press("Control+o");
  await page.fill("#passphrase", "wrong");
  await press("Enter");
  await says(page.locator("#result"), "Wrong passphrase.");
  await page.fill("#passphrase", "correct horse");
  await press("Enter");
  await page.locator("#items").waitFor();
  await page.fill("#search", "galaxus");
  const secret = "pw-Galaxus";
  assert.ok(!(await page.content()).includes(secret));
  await page.click('button[aria-label="Reveal Password"]');
  assert.ok((await page.content()).includes(secret));
  await press("Alt+l");
  assert.ok(!(await page.content()).includes("Galaxus"));
  assert.deepEqual(sent.filter((s) => /correct horse|Galaxus/.test(s)), []);
  assert.deepEqual(await page.evaluate(() => [Object.keys(localStorage), Object.keys(sessionStorage)]), [[], ["desksafe-token"]]);
});
