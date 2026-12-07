// Bulk rename (SPEC-webui 6.4, RN-2 to RN-8): computes every new name from
// the options. Pure functions without DOM access, tested with node. The
// server checks the result again and renames (RN-9).

/** The options and their defaults. */
export const defaults = Object.freeze({
  search: "", replace: "", regex: false, matchAll: true, caseSensitive: false,
  enumerate: false, random: false,
  applyTo: "name", // name | ext | both (RN-3)
  capitalization: "none", // none | lower | upper | title | words (RN-6)
  dateFrom: "created", // created | modified (RN-5)
  files: true, folders: true, inner: true, // RN-2
});

/** Splits a name into [name, extension]; extension is null for folders and
 * names without a dot after the first character (RN-3). */
export function split(name, dir) {
  const i = name.lastIndexOf(".");
  if (dir || i <= 0) return [name, null];
  return [name.slice(0, i), name.slice(i + 1)];
}

export const eligible = (it, o) => (it.dir ? o.folders : o.files) && (!it.inner || o.inner);

// --- Replace with: variables (RN-5) ------------------------------------------

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const DAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
const pad = (n, w) => String(n).padStart(w, "0");

// Date variables, longest first so $MMMM wins over $MM.
const DATES = [
  ["YYYY", (d) => pad(d.getFullYear(), 4)], ["YY", (d) => pad(d.getFullYear() % 100, 2)],
  ["MMMM", (d) => MONTHS[d.getMonth()]], ["MMM", (d) => MONTHS[d.getMonth()].slice(0, 3)],
  ["MM", (d) => pad(d.getMonth() + 1, 2)], ["M", (d) => String(d.getMonth() + 1)],
  ["DDDD", (d) => DAYS[d.getDay()]], ["DDD", (d) => DAYS[d.getDay()].slice(0, 3)],
  ["DD", (d) => pad(d.getDate(), 2)], ["D", (d) => String(d.getDate())],
  ["hh", (d) => pad(d.getHours(), 2)], ["h", (d) => String(d.getHours())],
  ["mm", (d) => pad(d.getMinutes(), 2)], ["m", (d) => String(d.getMinutes())],
  ["ss", (d) => pad(d.getSeconds(), 2)], ["s", (d) => String(d.getSeconds())],
  ["fff", (d) => pad(d.getMilliseconds(), 3)],
];

const RANDOM = {
  rstringalnum: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789",
  rstringalpha: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz",
  rstringdigit: "0123456789",
};

/** Parses the body of ${…}: a counter, a random value or null (literal). */
function curly(body, o) {
  const b = body.replace(/\s+/g, "");
  if (o.random) {
    if (b === "uuid") return { t: "uuid" };
    const m = /^(rstringalnum|rstringalpha|rstringdigit)=(\d{1,3})$/.exec(b);
    if (m) return { t: "rand", chars: RANDOM[m[1]], n: Math.min(Number(m[2]), 255) };
  }
  if (o.enumerate) {
    const c = { t: "counter", start: 0, increment: 1, padding: 0 };
    if (b === "") return c;
    for (const part of b.split(",")) {
      const m = /^(start|increment|padding)=(-?\d{1,9})$/.exec(part);
      if (!m) return null;
      c[m[1]] = Number(m[2]);
    }
    c.padding = Math.max(0, Math.min(c.padding, 32));
    return c;
  }
  return null;
}

/** Turns "Replace with" into parts: strings and variables. groups is the
 * regular expression's group count (0 without regular expressions). */
export function parseTemplate(s, o, groups = 0) {
  const parts = [];
  let lit = "";
  const flush = () => { if (lit) parts.push(lit), (lit = ""); };
  for (let i = 0; i < s.length;) {
    if (s[i] !== "$") { lit += s[i++]; continue; }
    const rest = s.slice(i + 1);
    let m;
    if (rest[0] === "$") { lit += "$"; i += 2; continue; }
    if (o.regex && rest[0] === "&") { flush(); parts.push({ t: "match" }); i += 2; continue; }
    if (o.regex && (m = /^\d{1,2}/.exec(rest))) {
      // $12 is group 12 if there is one, else group 1 followed by "2" (as JavaScript).
      let digits = m[0];
      if (digits.length === 2 && Number(digits) > groups) digits = digits[0];
      const n = Number(digits);
      if (n >= 1 && n <= groups) { flush(); parts.push({ t: "group", n }); i += 1 + digits.length; continue; }
    }
    if (o.regex && (m = /^<([^>]+)>/.exec(rest))) { flush(); parts.push({ t: "named", name: m[1] }); i += 1 + m[0].length; continue; }
    if (rest[0] === "{") {
      const end = rest.indexOf("}");
      const v = end > 0 ? curly(rest.slice(1, end), o) : null;
      if (v) { flush(); parts.push(v); i += end + 2; continue; }
    }
    const d = DATES.find(([k]) => rest.startsWith(k));
    if (d) { flush(); parts.push({ t: "date", f: d[1] }); i += 1 + d[0].length; continue; }
    lit += "$"; i++;
  }
  flush();
  return parts;
}

/** A small seeded random generator (mulberry32): an item's random values
 * stay the same while its seed does (RN-5). */
export function rng(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6D2B79F5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function uuid(rand) {
  const b = Array.from({ length: 16 }, () => Math.floor(rand() * 256));
  b[6] = (b[6] & 0x0f) | 0x40; // version 4
  b[8] = (b[8] & 0x3f) | 0x80; // variant 10
  const h = b.map((x) => x.toString(16).padStart(2, "0")).join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

/** Expands the parts for one match. ctx: {match, groups[], named, date, k, rand}. */
function expand(parts, ctx) {
  let out = "";
  for (const p of parts) {
    if (typeof p === "string") { out += p; continue; }
    switch (p.t) {
      case "match": out += ctx.match; break;
      case "group": out += ctx.groups[p.n - 1] ?? ""; break;
      case "named": out += ctx.named?.[p.name] ?? ""; break;
      case "date": out += p.f(ctx.date); break;
      case "counter": {
        const v = p.start + ctx.k * p.increment;
        out += (v < 0 ? "-" : "") + pad(Math.abs(v), p.padding);
        break;
      }
      case "rand": for (let i = 0; i < p.n; i++) out += p.chars[Math.floor(ctx.rand() * p.chars.length)]; break;
      case "uuid": out += uuid(ctx.rand); break;
    }
  }
  return out;
}

// --- Capitalization (RN-6) ------------------------------------------------------

const MINOR = new Set("a an and as at but by for from in into nor of on or over per the to up via vs with yet".split(" "));
const WORD = /[\p{L}\p{N}]+(?:['’][\p{L}]+)*/gu;
const cap = (w) => w.charAt(0).toUpperCase() + w.slice(1).toLowerCase();

export function capitalize(s, mode) {
  switch (mode) {
    case "lower": return s.toLowerCase();
    case "upper": return s.toUpperCase();
    case "words": return s.replace(WORD, cap);
    case "title": {
      let first = true;
      return s.replace(WORD, (w) => {
        const out = first || !MINOR.has(w.toLowerCase()) ? cap(w) : w.toLowerCase();
        first = false;
        return out;
      });
    }
    default: return s;
  }
}

// --- Checks (RN-7), the same rules as the server's rename.ValidName ----------

const RESERVED = /^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$/i;

/** Why name can't be used, or "". */
export function nameProblem(name) {
  if (name === "") return "The name is empty.";
  if (name === "." || name === "..") return "The name isn't allowed.";
  if (/[\\/:*?"<>|]/.test(name)) return 'Names can\'t contain \\ / : * ? " < > |.';
  if (/[\x00-\x1f]/.test(name)) return "Names can't contain control characters.";
  if (/[. ]$/.test(name)) return "Names can't end with a dot or a space.";
  if (name.length > 255) return "Names can't be longer than 255 characters.";
  if (RESERVED.test(name.split(".")[0].replace(/ +$/, ""))) return "Windows reserves this name.";
  return "";
}

// --- The plan --------------------------------------------------------------------

/** Compiles the search: {re} (null for an empty search), or {error}. */
export function compile(o) {
  if (!o.search) return { re: null, groups: 0 };
  const source = o.regex ? o.search : o.search.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  try {
    const re = new RegExp(source, (o.matchAll ? "g" : "") + (o.caseSensitive ? "" : "i"));
    const groups = new RegExp(source + "|").exec("").length - 1;
    return { re, groups };
  } catch (e) {
    return { error: e.message };
  }
}

/**
 * Computes the new name of every item (RN-2 to RN-7).
 * items: [{name, folder, dir, inner, created, modified, seed}]
 * Returns {rows: [{name, changed, problem}], changes, problems, error}:
 * name is the new name (the old one when unchanged), problem "" or why.
 */
export function plan(items, opts) {
  const o = { ...defaults, ...opts };
  const c = compile(o);
  if (c.error) {
    return { rows: items.map((it) => ({ name: it.name, changed: false, problem: "" })), changes: 0, problems: 0, error: c.error };
  }
  const parts = c.re ? parseTemplate(o.replace, o, c.groups) : [];
  let k = 0; // the counter: matching eligible items so far
  const rows = items.map((it) => {
    const same = { name: it.name, changed: false, problem: "" };
    if (!eligible(it, o)) return same;
    const [stem, ext] = split(it.name, it.dir);
    const part = o.applyTo === "name" ? stem : o.applyTo === "ext" ? ext : it.name;
    if (part === null) return same; // Extension only, but there is none
    let out = part;
    if (c.re) {
      c.re.lastIndex = 0;
      if (!c.re.test(part)) return same;
      c.re.lastIndex = 0;
      const ctx = {
        k, rand: rng(it.seed ?? 0),
        date: new Date((o.dateFrom === "modified" ? it.modified : it.created) || it.modified || 0),
      };
      out = part.replace(c.re, (...args) => {
        const named = typeof args[args.length - 1] === "object" ? args[args.length - 1] : undefined;
        return expand(parts, { ...ctx, match: args[0], groups: args.slice(1, 1 + c.groups), named });
      });
      k++;
    }
    out = capitalize(out, o.capitalization);
    let name;
    if (o.applyTo === "name") name = ext === null ? out : `${out}.${ext}`;
    else if (o.applyTo === "ext") name = out === "" ? stem : `${stem}.${out}`;
    else name = out;
    return { name, changed: name !== it.name, problem: name !== it.name ? nameProblem(name) : "" };
  });

  // The same name twice in one folder (case-insensitive) is a problem of
  // the items that change (RN-7).
  const byKey = new Map();
  rows.forEach((r, i) => {
    const key = `${items[i].folder}\\${r.name}`.toLowerCase();
    byKey.set(key, [...(byKey.get(key) || []), i]);
  });
  for (const idx of byKey.values()) {
    if (idx.length < 2) continue;
    for (const i of idx) if (rows[i].changed && !rows[i].problem) rows[i].problem = "Another item in this folder has or gets the same name.";
  }
  return {
    rows,
    changes: rows.filter((r) => r.changed).length,
    problems: rows.filter((r) => r.problem).length,
    error: "",
  };
}
