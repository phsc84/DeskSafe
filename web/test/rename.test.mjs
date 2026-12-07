// Run: node --test web/test/*.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { plan, split, capitalize, nameProblem, parseTemplate, compile } from "../js/rename.js";

const file = (name, more = {}) => ({ name, folder: "C:\\x", dir: false, inner: false, created: 0, modified: 0, seed: 1, ...more });
const dir = (name, more = {}) => file(name, { dir: true, ...more });
const names = (items, opts) => plan(items, opts).rows.map((r) => r.name);

test("split (RN-3)", () => {
  assert.deepEqual(split("a.b.txt", false), ["a.b", "txt"]);
  assert.deepEqual(split(".gitignore", false), [".gitignore", null]);
  assert.deepEqual(split("README", false), ["README", null]);
  assert.deepEqual(split("v1.2", true), ["v1.2", null]);
});

test("plain search, apply to, match all, case (RN-3, RN-4)", () => {
  const items = [file("Foo foo.foo"), dir("foo.d"), file("bar.txt")];
  assert.deepEqual(names(items, { search: "foo", replace: "x" }), ["x x.foo", "x.d", "bar.txt"]);
  assert.deepEqual(names(items, { search: "foo", replace: "x", matchAll: false }), ["x foo.foo", "x.d", "bar.txt"]);
  assert.deepEqual(names(items, { search: "foo", replace: "x", caseSensitive: true }), ["Foo x.foo", "x.d", "bar.txt"]);
  assert.deepEqual(names(items, { search: "foo", replace: "x", applyTo: "ext" }), ["Foo foo.x", "foo.d", "bar.txt"]);
  assert.deepEqual(names(items, { search: "o", replace: "0", applyTo: "both" }), ["F00 f00.f00", "f00.d", "bar.txt"]);
  assert.deepEqual(names(items, { search: "a.t", replace: "-" }), ["Foo foo.foo", "foo.d", "bar.txt"], "the dot is literal");
});

test("include options (RN-2)", () => {
  const items = [file("a1"), dir("a2"), file("a3", { inner: true })];
  const o = { search: "a", replace: "b" };
  assert.deepEqual(names(items, o), ["b1", "b2", "b3"]);
  assert.deepEqual(names(items, { ...o, files: false }), ["a1", "b2", "a3"]);
  assert.deepEqual(names(items, { ...o, folders: false }), ["b1", "a2", "b3"]);
  assert.deepEqual(names(items, { ...o, inner: false }), ["b1", "b2", "a3"]);
});

test("regular expressions (RN-4, RN-5)", () => {
  const items = [file("IMG_2024_0001.jpg"), file("img_7.JPG")];
  assert.deepEqual(names(items, { regex: true, search: "^img_(\\d+)_(\\d+)$", replace: "$2-$1" }), ["0001-2024.jpg", "img_7.JPG"]);
  assert.deepEqual(names(items, { regex: true, search: "(?<n>\\d+)$", replace: "[$<n>]", applyTo: "name" }),
    ["IMG_2024_[0001].jpg", "img_[7].JPG"]);
  assert.deepEqual(names(items, { regex: true, search: "(?<=_)\\d", replace: "#", matchAll: false }), ["IMG_#024_0001.jpg", "img_#.JPG"], "lookbehind");
  assert.deepEqual(names(items, { regex: true, search: "^", replace: "x_$&" }), ["x_IMG_2024_0001.jpg", "x_img_7.JPG"]);
  assert.deepEqual(names([file("a.txt")], { regex: true, search: "a", replace: "$$1 $9" }), ["$1 $9.txt"], "escape and missing group");
  const r = plan(items, { regex: true, search: "(" });
  assert.match(r.error, /Invalid regular expression/);
  assert.equal(r.changes, 0);
});

test("dates (RN-5)", () => {
  const t = new Date(2024, 2, 5, 7, 8, 9, 45).getTime(); // 5 March 2024, a Tuesday, local time
  const items = [file("x.jpg", { created: t, modified: new Date(2020, 0, 1).getTime() })];
  const o = { search: "x", replace: "$YYYY-$MM-$DD $hh.$mm.$ss.$fff $YY $MMMM $MMM $M $DDDD $DDD $D $h $m $s" };
  assert.deepEqual(names(items, o), ["2024-03-05 07.08.09.045 24 March Mar 3 Tuesday Tue 5 7 8 9.jpg"]);
  assert.deepEqual(names(items, { search: "x", replace: "$YYYY", dateFrom: "modified" }), ["2020.jpg"]);
  assert.deepEqual(names(items, { search: "x", replace: "$$YYYY $Q" }), ["$YYYY $Q.jpg"]);
});

test("counters (RN-5)", () => {
  const items = [file("a.jpg"), file("skip.txt"), file("b.jpg"), file("c.jpg")];
  const o = { regex: true, search: ".+", enumerate: true };
  assert.deepEqual(names(items, { ...o, replace: "p${}" }), ["p0.jpg", "p1.txt", "p2.jpg", "p3.jpg"]);
  assert.deepEqual(names(items, { ...o, search: "^[abc]$", replace: "p${start=1,padding=3}" }),
    ["p001.jpg", "skip.txt", "p002.jpg", "p003.jpg"], "counts matching items only");
  assert.deepEqual(names(items.slice(0, 3), { ...o, replace: "${start=10, increment=-5}" }), ["10.jpg", "5.txt", "0.jpg"]);
  assert.deepEqual(names([file("a")], { ...o, replace: "${start=x}", enumerate: true }), ["${start=x}"], "invalid stays literal");
  assert.deepEqual(names([file("a")], { ...o, replace: "${}", enumerate: false }), ["${}"], "disabled stays literal");
});

test("random values are stable per item (RN-5)", () => {
  const items = [file("a", { seed: 7 }), file("b", { seed: 8 })];
  const o = { regex: true, search: ".+", random: true, replace: "${rstringalnum=8}-${rstringdigit=4}-${rstringalpha=3}-${uuid}" };
  const one = names(items, o), two = names(items, o);
  assert.deepEqual(one, two);
  assert.notEqual(one[0], one[1]);
  assert.match(one[0], /^[A-Za-z0-9]{8}-\d{4}-[A-Za-z]{3}-[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  assert.deepEqual(names(items, { ...o, random: false }), ["${rstringalnum=8}-${rstringdigit=4}-${rstringalpha=3}-${uuid}", "${rstringalnum=8}-${rstringdigit=4}-${rstringalpha=3}-${uuid}"]);
});

test("capitalization (RN-6)", () => {
  assert.equal(capitalize("the lord OF the rings", "title"), "The Lord of the Rings");
  assert.equal(capitalize("o'neil and mcDONALD", "words"), "O'neil And Mcdonald");
  assert.equal(capitalize("ÄbC", "lower"), "äbc");
  assert.equal(capitalize("äbc", "upper"), "ÄBC");
  // Without a search, capitalization applies to every eligible item; to the chosen part only.
  assert.deepEqual(names([file("My File.PDF"), dir("Some Dir")], { capitalization: "lower" }), ["my file.PDF", "some dir"]);
  assert.deepEqual(names([file("My File.PDF")], { capitalization: "lower", applyTo: "ext" }), ["My File.pdf"]);
  assert.deepEqual(names([file("a b"), file("c d")], { search: "a", replace: "a", capitalization: "upper" }), ["A B", "c d"],
    "with a search, only matching items");
});

test("problems and duplicates (RN-7)", () => {
  for (const bad of ["", "a/b", "a:b", "a.", "a ", "CON", "nul.txt", "LPT1.x", "x".repeat(256), "a\u0001"]) {
    assert.notEqual(nameProblem(bad), "", bad);
  }
  for (const ok of ["CONsole", "COM10", ".git", "ä"]) assert.equal(nameProblem(ok), "", ok);

  const items = [file("a1.txt"), file("a2.txt"), file("B.txt"), file("a3.txt", { folder: "C:\\other" })];
  const r = plan(items, { regex: true, search: "^a\\d$", replace: "b" });
  assert.deepEqual(r.rows.map((x) => !!x.problem), [true, true, false, false]);
  assert.equal(r.problems, 2);
  assert.equal(r.changes, 3);
  const swap = plan([file("a.txt"), file("b.txt")], { regex: true, search: "^[ab]$", replace: "x" });
  assert.equal(swap.problems, 2);
  const caseOnly = plan([file("a.txt")], { search: "a", replace: "A", caseSensitive: true });
  assert.deepEqual([caseOnly.rows[0].name, caseOnly.problems], ["A.txt", 0]);
  const empty = plan([file("a.txt")], { search: "a", replace: "" });
  assert.equal(empty.rows[0].problem, "", "an empty name with an extension stays allowed: \".txt\"");
  assert.notEqual(plan([dir("a")], { search: "a", replace: "" }).rows[0].problem, "");
});

test("template parsing details", () => {
  const o = { regex: true, enumerate: true };
  assert.deepEqual(parseTemplate("$12", o, 1).map((p) => p.t ?? p), ["group", "2"]);
  assert.deepEqual(parseTemplate("$12", o, 12).map((p) => p.n ?? p), [12]);
  assert.deepEqual(parseTemplate("${", o, 0), ["${"]);
  assert.equal(compile({ search: "" }).re, null);
});
