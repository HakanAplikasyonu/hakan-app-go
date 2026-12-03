import type {
  BlockKind,
  OfficeSiteBlock,
} from "../services/office-site.service";

/** Blok türleri, sitedeki varsayılan sırayla (backend officesite.Kinds). */
export const BLOCK_KINDS: BlockKind[] = [
  "banner",
  "about",
  "services",
  "team",
  "announcements",
  "contact",
];

/** Bölümün sayfa içi bağlantısı (#iletisim …): üst banttaki düğme buraya gider. */
export const SECTION_ANCHOR: Record<BlockKind, string> = {
  banner: "giris",
  about: "hakkimizda",
  services: "hizmetler",
  team: "ekip",
  announcements: "duyurular",
  contact: "iletisim",
};

/** Listeli bloklar (hizmet, ekip, duyuru). */
export function hasItems(kind: BlockKind) {
  return kind === "services" || kind === "team" || kind === "announcements";
}

/** Yeni blok: türün boş alanları ve listede olmayan bir kimlik. */
export function newBlock(
  kind: BlockKind,
  title: string,
  blocks: OfficeSiteBlock[],
): OfficeSiteBlock {
  const ids = new Set(blocks.map((b) => b.id));
  let id: string = kind;
  for (let n = 2; ids.has(id); n++) id = `${kind}-${n}`;
  const block: OfficeSiteBlock = { id, kind, hidden: false, title };
  if (kind === "contact") block.contact = {};
  if (hasItems(kind)) block.items = [];
  return block;
}

/** i'deki öğeyi bir yukarı (-1) ya da aşağı (+1) taşır; sınırda aynısı. */
export function move<T>(list: T[], i: number, dir: -1 | 1): T[] {
  const j = i + dir;
  if (i < 0 || i >= list.length || j < 0 || j >= list.length) return list;
  const out = list.slice();
  [out[i], out[j]] = [out[j], out[i]];
  return out;
}

/** Düz metni boş satırlardan paragraflara böler. */
export function paragraphs(text: string | undefined): string[] {
  return (text ?? "")
    .split(/\n\s*\n/)
    .map((p) => p.trim())
    .filter(Boolean);
}

/** WhatsApp sohbet bağlantısı (ülke kodlu rakamlar). */
export function whatsappLink(number: string): string {
  return `https://wa.me/${number.replace(/[^0-9]/g, "")}`;
}

/** Telefon bağlantısı: yalnız + ve rakamlar. */
export function telLink(phone: string): string {
  return `tel:${phone.replace(/[^0-9+]/g, "")}`;
}

/**
 * Renkli zeminde okunur yazı rengi: açık zeminde koyu, koyu zeminde beyaz
 * (WCAG bağıl parlaklık).
 */
export function textOn(hex: string): "#ffffff" | "#111827" {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m) return "#ffffff";
  const n = parseInt(m[1], 16);
  const lin = (c: number) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  const l =
    0.2126 * lin((n >> 16) & 255) +
    0.7152 * lin((n >> 8) & 255) +
    0.0722 * lin(n & 255);
  // Beyazla karşıtlık (1.05 / (l + 0.05)) koyuyla karşıtlıktan büyükse beyaz.
  return 1.05 / (l + 0.05) >= (l + 0.05) / 0.05 ? "#ffffff" : "#111827";
}

/**
 * Bağlantı yalnız https, tel:, mailto: ya da sayfa içi olabilir (backend
 * de denetler; burada eski ya da bozuk içerik yine de etkisiz kalır).
 */
export function safeHref(href: string | undefined): string | undefined {
  if (!href) return undefined;
  if (/^#[a-z0-9-]{1,40}$/.test(href)) return href;
  if (/^(https:\/\/|tel:|mailto:)/i.test(href)) return href;
  return undefined;
}
