// Number and size formats, as RestoreSafe's view/format.go.

/** "820 B", "1.2 MB", "19 MB": binary units, one decimal below 10. */
export function size(bytes) {
  if (!(bytes >= 1024)) return `${Math.max(bytes | 0, 0)} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let v = bytes / 1024, i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
  return v < 9.95 ? `${v.toFixed(1)} ${units[i]}` : `${Math.round(v)} ${units[i]}`;
}

/** "1,240" */
export function count(n) { return Math.max(n | 0, 0).toLocaleString("en-US"); }

/** "1 page", "12 pages" */
export function plural(n, unit) { return n === 1 ? `1 ${unit}` : `${count(n)} ${unit}s`; }

/** "0.1 s", "2 min 5 s" */
export function duration(ms) {
  if (ms < 60000) return `${(ms / 1000).toFixed(1)} s`;
  const s = Math.round(ms / 1000);
  return `${Math.floor(s / 60)} min ${s % 60} s`;
}

/** "−98.8 %", "+0.1 %", "0.0 %" (real minus sign) */
export function change(before, after) {
  if (!(before > 0)) return "0.0 %";
  const p = (100 * (after - before)) / before;
  if (p <= -0.05) return `−${(-p).toFixed(1)} %`;
  if (p >= 0.05) return `+${p.toFixed(1)} %`;
  return "0.0 %";
}
