// The image pages Convert, Resize and Compress (docs/SPEC-images.md section
// 5): each adds its options to the shared page (batch.js).

import * as api from "../api.js";
import { BatchPage } from "./batch.js";
import { folderOf } from "./base.js";
import { S } from "../strings.js";
import { size } from "../format.js";

const pictures = {
  noun: "pictures", unit: S.unitPicture, table: S.tableImages,
  accept: /\.(heic|heif|webp|jpe?g|png|gif|bmp|tiff?)$/i, // IU-1
  dropText: S.dropImages, failDropText: S.failDropImages, droppedNeedFolder: S.droppedNeedFolder,
  open: () => api.openImages(S.titleAddImages),
  upload: (f) => api.upload(f, "image"),
  columns: [
    { title: S.colNumber, width: 40, num: true },
    { title: S.colFile, width: 160 },
    { title: S.colFormat, width: 58 },
    { title: S.colPixels, width: 96, num: true },
    { title: S.colFileSize, width: 76, num: true },
    { title: S.colResult, width: 120 },
    { title: S.colFolder, muted: true },
  ],
  cells: (f, i, result) => [String(i + 1), f.name, f.format || "", f.width ? `${f.width}×${f.height}` : "",
    size(f.size), result, folderOf(f)],
  grid: true,
  tile: (f) => ({ w: f.width, h: f.height, sub: [f.format, f.width && `${f.width}×${f.height}`].filter(Boolean).join(" · ") }),
};

class ImagePage extends BatchPage {
  constructor(app, id) {
    super(app, id, pictures);
    this.gps = this.el.querySelector("[data-gps]");
    this.rememberInputs();
  }

  /** The tool's own options; Remove location isn't remembered (AR-9). */
  toolOptions() { return {}; }

  options() { return { ...this.toolOptions(), stripGPS: this.gps.checked }; }

  update() {
    super.update();
    if (this.gps) this.gps.disabled = this.app.busy;
  }
}

const checked = (el, name) => el.querySelector(`input[data-opt="${name}"]:checked`)?.value;

export class ConvertPage extends ImagePage {
  constructor(app) { super(app, "convert"); }

  toolOptions() {
    return { format: checked(this.el, "format"), quality: Number(checked(this.el, "quality")) };
  }

  update() {
    super.update();
    // CV-2: quality only for JPEG.
    const png = checked(this.el, "format") === "png";
    for (const q of this.el.querySelectorAll('input[data-opt="quality"]')) q.disabled ||= png;
    this.el.querySelector("[data-quality-label]").classList.toggle("muted", png);
  }
}

export class ResizePage extends ImagePage {
  constructor(app) { super(app, "resize"); }

  percent() { return Number(this.el.querySelector('input[data-opt="percent"]').value); }

  optionsValid() {
    const p = this.percent();
    return Number.isInteger(p) && p >= 1 && p <= 99; // RS-1
  }

  toolOptions() { return { percent: this.percent() }; }

  update() {
    super.update();
    // RS-2: preview of the first readable row.
    const f = this.usable()[0], pv = this.el.querySelector("[data-preview]");
    if (f && this.optionsValid()) {
      const k = (100 - this.percent()) / 100;
      pv.textContent = S.preview(f.width, f.height,
        Math.max(1, Math.round(f.width * k)), Math.max(1, Math.round(f.height * k)));
    } else pv.textContent = "";
  }
}

export class ImageCompressPage extends ImagePage {
  constructor(app) { super(app, "imgcompress"); }

  toolOptions() { return { level: checked(this.el, "level") }; }
}
