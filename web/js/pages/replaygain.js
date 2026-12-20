// ReplayGain (docs/SPEC-audio.md 5.0, 5.2): measure each file on its own
// (track gain and sample peak, no album gain) and write the values into its
// tags, or remove ReplayGain; Undo for the last run (AU-9).

import { Table } from "../table.js";
import { AudioPage } from "./audiobase.js";
import { S } from "../strings.js";
import { size, duration } from "../format.js";

const GAIN = 3, PEAK = 4; // sortable columns (RG-10)

export class ReplayGainPage extends AudioPage {
  constructor(app) {
    super(app, "replaygain");
    this.skip = this.el.querySelector("[data-opt=skipExisting]");
    this.sort = { k: -1, dir: 1 };
    this.removing = false; // the rows are from Remove ReplayGain

    this.table = new Table(this.el.querySelector("[data-table]"), {
      name: S.tableAudio,
      columns: [
        { title: S.colNumber, width: 48, num: true },
        { title: S.colFile, width: 220 },
        { title: S.colFormat, width: 56 },
        { title: S.colGain, width: 108, num: true, sort: true },
        { title: S.colPeak, width: 108, num: true, sort: true },
        { title: S.colSize, width: 72, num: true },
        { title: S.colResult, width: 170 },
        { title: S.colFolder, muted: true },
      ],
      cells: (f) => [String(this.files.indexOf(f) + 1), f.name, f.format || "", f.gain || "", f.peak || "",
        size(f.size), this.resultCell(f), { text: `\u200E${f.folder}\u200E`, cls: "rn-folder" }],
      tip: (f) => [`${f.folder}\\${f.name}`, f.error, ...(f.warnings || []), this.rows.get(f.handle)?.error]
        .filter(Boolean).join("\n"),
      onChange: () => { this.showChanges(); this.update(); },
      onSort: (k) => this.sortBy(k),
    });

    this.actions = { ...this.baseActions(), run: this.scan, removeGain: this.removeGain };
    this.loadOptions();
    this.update();
  }

  setOptions(o) { this.skip.checked = !!o?.skipExisting; }

  changesTitle(f) { return S.gainIn(f.name); }

  /** Sorts by gain or peak; a second click reverses (RG-10). */
  sortBy(k) {
    this.sort = { k, dir: this.sort.k === k ? -this.sort.dir : 1 };
    this.table.sorted(k, this.sort.dir > 0 ? "ascending" : "descending");
    this.show();
  }

  order(files) {
    const { k, dir } = this.sort;
    if (k !== GAIN && k !== PEAK) return files;
    const value = (f) => parseFloat(k === GAIN ? f.gain : f.peak);
    return files.sort((a, b) => {
      const x = value(a), y = value(b);
      if (Number.isNaN(x) || Number.isNaN(y)) return Number.isNaN(x) - Number.isNaN(y); // files without values last
      return (x - y) * dir;
    });
  }

  resultCell(f) {
    if (f.error) return { text: f.error, cls: "bad" };
    const r = this.rows.get(f.handle);
    if (!r) return "";
    if (r.error) return { text: r.error, cls: "bad" };
    if (r.changed) return this.removing ? S.gainRemoved : S.gainWritten;
    if (r.note) return { text: r.note, cls: "muted" };
    return { text: r.gain ? S.gainSame : S.unchanged, cls: "muted" };
  }

  update() {
    const ok = this.usable(), sel = this.table.selection().length > 0;
    this.updateCommon([this.skip]);
    const withGain = ok.filter((f) => f.gain).length;
    this.info.textContent = this.infoText(withGain ? S.infoWithGain(withGain) : "");
    this.enable({
      add: true, addFolder: true, remove: sel, clear: this.files.length > 0, undo: this.undoCount > 0,
      run: ok.length > 0, removeGain: ok.length > 0,
    });
  }

  async scan() {
    const files = this.usable();
    if (!files.length) return;
    const job = await this.runFiles("audio/replaygain", files, { options: { skipExisting: this.skip.checked } }, S.failGain);
    if (!job) return;
    this.removing = false;
    await this.finish(job, files, S.failGain, (res, j) => S.doneGain(res.changed || 0, duration(j.ms)));
  }

  async removeGain() {
    const files = this.usable();
    if (!files.length) return;
    const job = await this.runFiles("audio/replaygain/remove", files, {}, S.failGainRemove);
    if (!job) return;
    this.removing = true;
    await this.finish(job, files, S.failGainRemove, (res, j) => S.doneGainRemoved(res.changed || 0, duration(j.ms)));
  }
}
