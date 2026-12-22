// List editing for the tables (SPEC-webui UI-4, as RestoreSafe-style
// view/lists.go). Every function returns [items, selection]; inputs are
// not modified. sel holds row indices in any order; bad indices are ignored.

function normalize(sel, n) {
  return [...new Set(sel.filter((i) => Number.isInteger(i) && i >= 0 && i < n))].sort((a, b) => a - b);
}

function move(items, sel, up) {
  const out = items.slice();
  const marked = new Array(out.length).fill(false);
  for (const i of normalize(sel, out.length)) marked[i] = true;
  if (up) {
    for (let i = 1; i < out.length; i++) {
      if (marked[i] && !marked[i - 1]) {
        [out[i], out[i - 1]] = [out[i - 1], out[i]];
        [marked[i], marked[i - 1]] = [false, true];
      }
    }
  } else {
    for (let i = out.length - 2; i >= 0; i--) {
      if (marked[i] && !marked[i + 1]) {
        [out[i], out[i + 1]] = [out[i + 1], out[i]];
        [marked[i], marked[i + 1]] = [false, true];
      }
    }
  }
  return [out, marked.flatMap((m, i) => (m ? [i] : []))];
}

/** Moves the selected items one row up; blocks move together. */
export const moveUp = (items, sel) => move(items, sel, true);
/** Moves the selected items one row down. */
export const moveDown = (items, sel) => move(items, sel, false);

/** Moves the selected items to the top, keeping their order. */
export function moveTop(items, sel) {
  const s = normalize(sel, items.length);
  return [[...s.map((i) => items[i]), ...remove(items, s)], s.map((_, k) => k)];
}

/** Moves the selected items to the bottom, keeping their order. */
export function moveBottom(items, sel) {
  const s = normalize(sel, items.length);
  const rest = remove(items, s);
  return [[...rest, ...s.map((i) => items[i])], s.map((_, k) => rest.length + k)];
}

/** Moves the selected items, as a block in their order, to before the item
 * that is at index now (SPEC-preview VU-7). */
export function moveTo(items, sel, index) {
  const s = normalize(sel, items.length);
  const at = index - s.filter((i) => i < index).length;
  const rest = remove(items, s);
  return [[...rest.slice(0, at), ...s.map((i) => items[i]), ...rest.slice(at)], s.map((_, k) => at + k)];
}

/** Returns items without the selected ones. */
export function remove(items, sel) {
  const drop = new Set(normalize(sel, items.length));
  return items.filter((_, i) => !drop.has(i));
}

/** Rows whose page differs from the remaining pages in ascending order
 * (SPEC-webui PG-2): deleting alone marks nothing as moved. Pages are
 * {page, rotate}. */
export function movedMarks(pages) {
  const sorted = pages.map((p) => p.page).sort((a, b) => a - b);
  return pages.map((p, i) => p.page !== sorted[i]);
}

/** Turns the selected pages by deg degrees clockwise (PE-6). */
export function turn(pages, sel, deg) {
  const s = new Set(normalize(sel, pages.length));
  return [pages.map((p, i) => (s.has(i) ? { ...p, rotate: (p.rotate + deg + 360) % 360 } : p)), [...s]];
}
