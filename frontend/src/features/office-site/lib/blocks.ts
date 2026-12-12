import type { Brand } from "@/features/brand-kit/services/brand-kit.service";
import {
  fontStack,
  isHexColor,
  withAlpha,
} from "@/features/brand-kit/lib/brand";

import type {
  BlockKind,
  OfficeSite,
  OfficeSiteBlock,
  SiteTemplate,
} from "../services/office-site.service";

/** Blok türleri, sitedeki varsayılan sırayla (backend officesite.Kinds). */
export const BLOCK_KINDS: BlockKind[] = [
  "banner",
  "about",
  "services",
  "team",
  "announcements",
  "legislation",
  "articles",
  "signup",
  "contact",
];

/** Site şablonları (backend officesite.Templates); hepsi markanın renkleriyle. */
export const SITE_TEMPLATES: SiteTemplate[] = ["klasik", "modern", "sade"];

/** Görsel alabilen bloklar. */
export function hasImage(kind: BlockKind) {
  return kind === "banner" || kind === "about";
}

/** Bölümün sayfa içi bağlantısı (#iletisim …): üst banttaki düğme buraya gider. */
export const SECTION_ANCHOR: Record<BlockKind, string> = {
  banner: "giris",
  about: "hakkimizda",
  services: "hizmetler",
  team: "ekip",
  announcements: "duyurular",
  legislation: "mevzuat",
  articles: "yazilar",
  signup: "basvuru",
  contact: "iletisim",
};

/** Listeli bloklar (hizmet, ekip, duyuru). */
export function hasItems(kind: BlockKind) {
  return (
    kind === "services" ||
    kind === "team" ||
    kind === "announcements" ||
    kind === "articles"
  );
}

/** Tarihli öğeler (duyuru, yazı). */
export function hasDate(kind: BlockKind) {
  return kind === "announcements" || kind === "articles";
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
  if (kind === "signup") block.text = defaultConsent;
  return block;
}

/** "Mükellefimiz olun" bloğunun varsayılan aydınlatma notu (backend DefaultConsent). */
export const defaultConsent =
  "Bilgileriniz yalnız sizinle iletişime geçmek için kullanılır ve üçüncü kişilerle paylaşılmaz. " +
  "Ayrıntılı bilgi için bize ulaşabilirsiniz.";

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

/** Sitenin görünümü: kurumsal kimlik kayıtlıysa onun renkleri ve yazı tipi. */
export type SiteTheme = {
  template: SiteTemplate;
  primary: string;
  onPrimary: string;
  secondary: string;
  /** Açık zemin tonu (bölüm arka planları). */
  tint: string;
  font: string;
  slogan?: string;
};

export function siteTheme(site: OfficeSite, brand?: Brand | null): SiteTheme {
  const primary =
    brand && isHexColor(brand.primary_color)
      ? brand.primary_color
      : isHexColor(site.color)
        ? site.color
        : "#1f6f5c";
  const secondary =
    brand && isHexColor(brand.secondary_color)
      ? brand.secondary_color
      : withAlpha(primary, 0.08);
  return {
    template: site.template ?? "klasik",
    primary,
    onPrimary: textOn(primary),
    secondary,
    tint: withAlpha(primary, 0.06),
    font: fontStack(brand?.font ?? "modern"),
    slogan: brand?.slogan || undefined,
  };
}

/** Tarih (YYYY-AA-GG) → "3 Aralık 2026". */
export function longDate(iso: string, locale: string): string {
  const d = new Date(`${iso.slice(0, 10)}T00:00:00`);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleDateString(locale === "en" ? "en-GB" : "tr-TR", {
    day: "numeric",
    month: "long",
    year: "numeric",
  });
}
