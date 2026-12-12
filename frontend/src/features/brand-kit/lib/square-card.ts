import { canvasFont, readableOn, withAlpha } from "./brand";

/**
 * Paylaşım görselleri (#1167): kare gönderi 1080×1080 ve hikâye
 * 1080×1920, ofisin renkleri ve logosuyla.
 */
export const CARD_SIZE = 1080;
export const STORY_HEIGHT = 1920;

export type CardFormat = "square" | "story";

type Layout = {
  h: number;
  mark: number;
  markTop: number;
  kindTop: number;
  kindSize: number;
  titleMax: number;
  titleMin: number;
  titleLines: number;
  dateSize: number;
  band: number;
  footerSize: number;
};

const LAYOUTS: Record<CardFormat, Layout> = {
  square: {
    h: CARD_SIZE,
    mark: 96,
    markTop: 88,
    kindTop: 330,
    kindSize: 28,
    titleMax: 68,
    titleMin: 48,
    titleLines: 4,
    dateSize: 32,
    band: 120,
    footerSize: 30,
  },
  story: {
    h: STORY_HEIGHT,
    mark: 120,
    markTop: 220,
    kindTop: 720,
    kindSize: 32,
    titleMax: 88,
    titleMin: 60,
    titleLines: 6,
    dateSize: 38,
    band: 240,
    footerSize: 32,
  },
};

export type CardInput = {
  primary: string;
  secondary: string;
  font: string;
  office: string;
  contact: string;
  kind: string;
  title: string;
  date: string;
  /** Koyu zemin logosu (yoksa açık logo, o da yoksa baş harfler). */
  logo?: HTMLImageElement | null;
};

type Measure = (text: string) => number;

/**
 * Metni genişliğe göre satırlara böler; sığmayan son satır "…" ile biter.
 */
export function wrapLines(
  measure: Measure,
  text: string,
  maxWidth: number,
  maxLines: number,
): string[] {
  const words = text.trim().split(/\s+/).filter(Boolean);
  const lines: string[] = [];
  let line = "";
  let i = 0;
  for (; i < words.length; i++) {
    const next = line ? `${line} ${words[i]}` : words[i];
    if (measure(next) <= maxWidth || !line) {
      line = next;
      continue;
    }
    lines.push(line);
    line = words[i];
    if (lines.length === maxLines) break;
  }
  if (lines.length < maxLines && line) {
    lines.push(line);
    i = words.length;
  }
  if (i < words.length && lines.length > 0) {
    let last = lines[lines.length - 1];
    while (last && measure(`${last}…`) > maxWidth) {
      last = last.split(" ").slice(0, -1).join(" ");
    }
    lines[lines.length - 1] = `${last}…`;
  }
  return lines;
}

export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w.charAt(0).toLocaleUpperCase("tr-TR"))
    .join("");
}

/** Kartı verilen tuvale çizer (önizleme ve indirme aynı çizimi kullanır). */
export function drawSquareCard(
  ctx: CanvasRenderingContext2D,
  input: CardInput,
  format: CardFormat = "square",
): void {
  const L = LAYOUTS[format];
  const S = CARD_SIZE;
  const H = L.h;
  const pad = 88;
  const font = canvasFont(input.font);
  const ink = readableOn(input.primary);
  const accentInk = readableOn(input.secondary);

  // Zemin: ana renk, sağ üstte ikinci renkten yumuşak bir daire.
  ctx.fillStyle = input.primary;
  ctx.fillRect(0, 0, S, H);
  const glow = ctx.createRadialGradient(S, 0, 40, S, 0, S * 0.75);
  glow.addColorStop(0, withAlpha(input.secondary, 0.45));
  glow.addColorStop(1, withAlpha(input.secondary, 0));
  ctx.fillStyle = glow;
  ctx.fillRect(0, 0, S, H);

  // Üst: logo ya da baş harfler, ofis adı.
  const mark = L.mark;
  const markTop = L.markTop;
  if (input.logo && input.logo.naturalWidth > 0) {
    const r = input.logo.naturalWidth / input.logo.naturalHeight;
    const h = mark;
    const w = Math.min(h * r, 360);
    ctx.drawImage(input.logo, pad, markTop, w, w / r);
  } else {
    ctx.fillStyle = input.secondary;
    roundRect(ctx, pad, markTop, mark, mark, 22);
    ctx.fill();
    ctx.fillStyle = accentInk;
    ctx.font = `700 ${Math.round(mark * 0.42)}px ${font}`;
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.fillText(
      initials(input.office),
      pad + mark / 2,
      markTop + mark / 2 + 2,
    );
    ctx.textAlign = "left";
    ctx.fillStyle = ink;
    ctx.font = `600 34px ${font}`;
    ctx.fillText(
      wrapLines(
        (t) => ctx.measureText(t).width,
        input.office,
        S - pad * 2 - mark - 28,
        1,
      )[0] ?? "",
      pad + mark + 28,
      markTop + mark / 2 + 2,
    );
  }

  // Tür etiketi.
  ctx.textBaseline = "alphabetic";
  ctx.textAlign = "left";
  ctx.font = `700 ${L.kindSize}px ${font}`;
  const label = input.kind.toLocaleUpperCase("tr-TR");
  const lw = ctx.measureText(label).width + 48;
  const top = L.kindTop;
  const pill = L.kindSize * 2;
  ctx.fillStyle = input.secondary;
  roundRect(ctx, pad, top, lw, pill, pill / 2);
  ctx.fill();
  ctx.fillStyle = accentInk;
  ctx.fillText(label, pad + 24, top + pill * 0.68);

  // Başlık.
  ctx.fillStyle = ink;
  let size = L.titleMax;
  let lines: string[] = [];
  for (; size >= L.titleMin; size -= 4) {
    ctx.font = `700 ${size}px ${font}`;
    lines = wrapLines(
      (t) => ctx.measureText(t).width,
      input.title,
      S - pad * 2,
      L.titleLines + 1,
    );
    if (lines.length <= L.titleLines) break;
  }
  lines = lines.slice(0, L.titleLines);
  const lh = size * 1.18;
  const titleTop = top + pill + size * 1.25;
  lines.forEach((l, i) => ctx.fillText(l, pad, titleTop + i * lh));

  // Tarih.
  ctx.font = `500 ${L.dateSize}px ${font}`;
  ctx.fillStyle = withAlpha(ink, 0.8);
  ctx.fillText(
    input.date,
    pad,
    titleTop + (lines.length - 1) * lh + L.dateSize * 2,
  );

  // Alt bant: iletişim.
  const band = L.band;
  ctx.fillStyle = withAlpha("#000000", 0.18);
  ctx.fillRect(0, H - band, S, band);
  ctx.fillStyle = input.secondary;
  ctx.fillRect(0, H - band, 16, band);
  ctx.fillStyle = ink;
  ctx.font = `600 ${L.footerSize}px ${font}`;
  const footer = input.contact || input.office;
  ctx.fillText(
    wrapLines((t) => ctx.measureText(t).width, footer, S - pad * 2, 1)[0] ?? "",
    pad,
    H - band / 2 + 10,
  );
}

function roundRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

/** Logoyu çizim için yükler (aynı köken; hata: null). */
export function loadImage(
  src: string | undefined,
): Promise<HTMLImageElement | null> {
  if (!src) return Promise.resolve(null);
  return new Promise((resolve) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => resolve(null);
    img.src = src;
  });
}

/** 1080×1080 (kare) ya da 1080×1920 (hikâye) PNG. */
export async function squareCardBlob(
  input: CardInput,
  format: CardFormat = "square",
): Promise<Blob> {
  const canvas = document.createElement("canvas");
  canvas.width = CARD_SIZE;
  canvas.height = LAYOUTS[format].h;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("canvas");
  if (document.fonts?.ready) await document.fonts.ready;
  drawSquareCard(ctx, input, format);
  return new Promise((resolve, reject) =>
    canvas.toBlob(
      (b) => (b ? resolve(b) : reject(new Error("png"))),
      "image/png",
    ),
  );
}

/** Tarayıcıda dosya indirir. */
export function saveBlob(blob: Blob, fileName: string): void {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = fileName;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}
