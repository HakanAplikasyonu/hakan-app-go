/** Kurumsal kimlik yardımcıları (#1167): renk, yazı tipi, paylaşım metni. */

export type BrandFont = "modern" | "klasik" | "yumusak" | "kurumsal";

export const BRAND_FONTS: BrandFont[] = [
  "modern",
  "klasik",
  "yumusak",
  "kurumsal",
];

/**
 * Seçilmiş yazı tipleri: uygulamanın yüklediği Inter / Inter Tight ve
 * sistem yazı tipleri (dışarıdan yazı tipi indirilmez).
 */
export const FONT_STACKS: Record<BrandFont, string> = {
  modern: 'var(--font-inter), "Inter", "Segoe UI", system-ui, sans-serif',
  klasik: 'Georgia, "Times New Roman", "Noto Serif", serif',
  yumusak:
    'ui-rounded, "SF Pro Rounded", "Trebuchet MS", "Segoe UI", system-ui, sans-serif',
  kurumsal:
    'var(--font-inter-tight), "Inter Tight", "Helvetica Neue", Arial, sans-serif',
};

/** Canvas yazı tipi (CSS değişkeni olmadan). */
export const CANVAS_FONTS: Record<BrandFont, string> = {
  modern: '"Inter", "Segoe UI", system-ui, sans-serif',
  klasik: 'Georgia, "Times New Roman", serif',
  yumusak: 'ui-rounded, "Trebuchet MS", "Segoe UI", sans-serif',
  kurumsal: '"Inter Tight", "Helvetica Neue", Arial, sans-serif',
};

export function fontStack(font: string | undefined): string {
  return FONT_STACKS[(font as BrandFont) ?? "modern"] ?? FONT_STACKS.modern;
}

export function canvasFont(font: string | undefined): string {
  return CANVAS_FONTS[(font as BrandFont) ?? "modern"] ?? CANVAS_FONTS.modern;
}

const HEX = /^#[0-9a-f]{6}$/i;

export function isHexColor(value: string): boolean {
  return HEX.test(value.trim());
}

function channels(hex: string): [number, number, number] {
  if (!isHexColor(hex)) return [0, 0, 0];
  const h = hex.trim().slice(1);
  return [
    parseInt(h.slice(0, 2), 16),
    parseInt(h.slice(2, 4), 16),
    parseInt(h.slice(4, 6), 16),
  ];
}

/**
 * Renk üstünde okunur yazı rengi: koyu ya da beyaz (backend
 * brandkit.Readable ile aynı eşik; PDF ve ekran aynı görünür).
 */
export function readableOn(hex: string): "#ffffff" | "#111827" {
  const [r, g, b] = channels(hex);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 150 ? "#111827" : "#ffffff";
}

/** #rrggbb + saydamlık → rgba(). */
export function withAlpha(hex: string, alpha: number): string {
  const [r, g, b] = channels(hex);
  return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

/** Hazır renk çiftleri: tek tıkla dene. */
export const PALETTES: { id: string; primary: string; secondary: string }[] = [
  { id: "lacivert", primary: "#1f4e79", secondary: "#e0a526" },
  { id: "zumrut", primary: "#0f766e", secondary: "#f59e0b" },
  { id: "bordo", primary: "#7f1d1d", secondary: "#d4a373" },
  { id: "gece", primary: "#111827", secondary: "#38bdf8" },
  { id: "mor", primary: "#4c1d95", secondary: "#f472b6" },
  { id: "zeytin", primary: "#3f6212", secondary: "#facc15" },
  { id: "okyanus", primary: "#0c4a6e", secondary: "#22d3ee" },
  { id: "antrasit", primary: "#334155", secondary: "#f97316" },
];

/** "www.ornek.com" → "https://www.ornek.com" (boş kalır boş). */
export function normalizeWebsite(s: string): string {
  const t = s.trim();
  if (!t) return "";
  return /^https?:\/\//i.test(t)
    ? t.replace(/^http:/i, "https:")
    : `https://${t}`;
}

/** "www.ornek.com" — https:// ve sondaki / olmadan. */
export function websiteLabel(url: string): string {
  return url.replace(/^https?:\/\//i, "").replace(/\/$/, "");
}

const MONTHS_TR = [
  "Ocak",
  "Şubat",
  "Mart",
  "Nisan",
  "Mayıs",
  "Haziran",
  "Temmuz",
  "Ağustos",
  "Eylül",
  "Ekim",
  "Kasım",
  "Aralık",
];

/** "2026-12-11" → "11 Aralık 2026". */
export function turkishDate(iso: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso);
  if (!m) return iso;
  const month = MONTHS_TR[Number(m[2]) - 1];
  if (!month) return iso;
  return `${Number(m[3])} ${month} ${m[1]}`;
}

/** "TEBLİĞLER" → "Tebliğler". */
export function kindTitle(kind: string): string {
  const k = kind.trim().toLocaleLowerCase("tr-TR");
  if (!k) return "Mevzuat";
  return k.charAt(0).toLocaleUpperCase("tr-TR") + k.slice(1);
}
