import type { LegislationItem } from "../services/legislation.service";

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
const MONTHS_EN = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];

/** "2026-12-11" → "11 Aralık 2026" (saat dilimine bakmadan, gün olduğu gibi). */
export function formatIssueDate(iso: string, locale: string = "tr"): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  if (!m) return iso;
  const months = locale === "en" ? MONTHS_EN : MONTHS_TR;
  const month = months[Number(m[2]) - 1];
  if (!month) return iso;
  const dayNum = Number(m[3]);
  return locale === "en"
    ? `${month} ${dayNum}, ${m[1]}`
    : `${dayNum} ${month} ${m[1]}`;
}

export type IssueGroup = {
  date: string;
  repeated: boolean;
  items: LegislationItem[];
};

/**
 * Maddeleri sayıya göre gruplar (gün, mükerrer ayrı); sunucunun sırası
 * korunur (yeniden eskiye, fihrist sırası).
 */
export function groupByIssue(items: LegislationItem[]): IssueGroup[] {
  const out: IssueGroup[] = [];
  for (const it of items) {
    const last = out[out.length - 1];
    if (last && last.date === it.issue_date && last.repeated === it.repeated) {
      last.items.push(it);
    } else {
      out.push({ date: it.issue_date, repeated: it.repeated, items: [it] });
    }
  }
  return out;
}

/** "TEBLİĞLER" → "Tebliğler" (Türkçe büyük/küçük harfle). */
export function kindLabel(kind: string): string {
  const k = kind.trim();
  if (!k) return "";
  const lower = k.toLocaleLowerCase("tr-TR");
  return lower.charAt(0).toLocaleUpperCase("tr-TR") + lower.slice(1);
}

/**
 * Etiketten "kimi ilgilendirir" anahtarı (`legislation.audience_<key>`).
 * Sunucudaki etiket adları (legislation.Tags) sabittir; genel "Vergi",
 * "Gelir" ve "Hazine ve Maliye" yalnız başkası yoksa kullanılır.
 */
const AUDIENCE: Record<string, string> = {
  KDV: "vat",
  "Gelir vergisi": "income_tax",
  "Kurumlar vergisi": "corporate",
  "Damga vergisi": "stamp",
  ÖTV: "sct",
  Stopaj: "withholding",
  Harçlar: "fees",
  SGK: "employers",
  "Asgari ücret": "payroll",
  Muhasebe: "accountants",
  "e-Fatura": "einvoice",
  "e-Defter": "eledger",
  Gümrük: "importers",
  "Yeniden değerleme": "revaluation",
  Teşvik: "incentives",
  İhracat: "exporters",
  Ticaret: "companies",
};
const GENERIC_AUDIENCE: Record<string, string> = {
  Vergi: "taxpayers",
  Gelir: "taxpayers",
  "Hazine ve Maliye": "taxpayers",
};

/** Maddenin kimi ilgilendirdiği (en çok `max` anahtar, sırayla, tekrarsız). */
export function audienceKeys(tags: string[], max = 3): string[] {
  const out: string[] = [];
  for (const tag of tags) {
    const k = AUDIENCE[tag];
    if (k && !out.includes(k)) out.push(k);
  }
  if (out.length === 0) {
    for (const tag of tags) {
      const k = GENERIC_AUDIENCE[tag];
      if (k && !out.includes(k)) out.push(k);
    }
  }
  return out.slice(0, max);
}

/** İstanbul saatine göre bugünün günü ("2026-12-13"). */
export function istanbulToday(now: Date = new Date()): string {
  // en-CA biçimi YYYY-MM-DD verir.
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Europe/Istanbul",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(now);
}

/** "2026-12-13" günü n gün kaydırılmış (saat diliminden bağımsız). */
export function shiftDay(iso: string, days: number): string {
  const d = new Date(`${iso}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** Sayının bugüne göre adı: "today" / "yesterday" / null (tarihiyle yazılır). */
export function relativeDay(
  iso: string,
  today: string,
): "today" | "yesterday" | null {
  if (iso === today) return "today";
  if (iso === shiftDay(today, -1)) return "yesterday";
  return null;
}

/** Süzgeç çipleri (sunucudaki legislation.Categories anahtarları). */
export const CATEGORIES = [
  "vergi",
  "kdv",
  "sgk",
  "ebelge",
  "ticaret",
  "muhasebe",
] as const;
export type Category = (typeof CATEGORIES)[number];

export const STATUSES = ["new", "pending", "approved", "published"] as const;
export type Status = (typeof STATUSES)[number];

export const DATE_RANGES = ["7", "30", "90"] as const;
export type DateRange = (typeof DATE_RANGES)[number];

/** "Son n gün" süzgecinin başlangıcı (bugün dahil n gün); boşsa sınırsız. */
export function rangeFrom(range: DateRange | "", today: string): string {
  if (!range) return "";
  return shiftDay(today, -(Number(range) - 1));
}

/**
 * Önem: doğrudan beyan, bordro ya da e-belge yükü getiren konular
 * "high"; başka bir ilgili etiket "medium"; etiketsiz "low". Kanun ya da
 * Cumhurbaşkanı kararı olan ilgili madde de "high" olur.
 */
const HIGH_TAGS = new Set([
  "KDV",
  "Gelir vergisi",
  "Kurumlar vergisi",
  "Stopaj",
  "SGK",
  "Asgari ücret",
  "e-Fatura",
  "e-Defter",
  "Yeniden değerleme",
]);
export type Importance = "high" | "medium" | "low";
export function importance(tags: string[], kind = ""): Importance {
  if (tags.length === 0) return "low";
  if (tags.some((t) => HIGH_TAGS.has(t))) return "high";
  const k = kind.toLocaleLowerCase("tr-TR");
  if (k.includes("kanun") || k.includes("cumhurbaşkanı")) return "high";
  return "medium";
}

/**
 * Kısa notun bölümleri. Sunucu yeni notları "Kimi ilgilendirir: …",
 * "Ne değişti: …", "Ne yapmalı: …" satırlarıyla yazar; eski notlar tek
 * paragraftır (`plain`).
 */
export type SummaryKey = "who" | "what" | "todo";
export type ParsedSummary = {
  sections: { key: SummaryKey; text: string }[];
  plain: string | null;
};
const SUMMARY_LABELS: [SummaryKey, string][] = [
  ["who", "kimi ilgilendirir"],
  ["what", "ne değişti"],
  ["todo", "ne yapmalı"],
];
export function parseSummary(
  summary: string | null | undefined,
): ParsedSummary {
  const text = (summary ?? "").trim();
  if (!text) return { sections: [], plain: null };
  const found = new Map<SummaryKey, string>();
  for (const line of text.split("\n")) {
    const i = line.indexOf(":");
    if (i < 0) continue;
    const label = line.slice(0, i).trim().toLocaleLowerCase("tr-TR");
    const body = line.slice(i + 1).trim();
    const hit = SUMMARY_LABELS.find(([, l]) => l === label);
    if (hit && body && !found.has(hit[0])) found.set(hit[0], body);
  }
  if (found.size < 2) {
    return { sections: [], plain: text.replace(/\s+/g, " ") };
  }
  return {
    sections: SUMMARY_LABELS.filter(([key]) => found.has(key)).map(([key]) => ({
      key,
      text: found.get(key) ?? "",
    })),
    plain: null,
  };
}

/** Listedeki tek satırlık özet: "Ne değişti", yoksa ilk bölüm ya da düz not. */
export function summaryLead(summary: string | null | undefined): string {
  const p = parseSummary(summary);
  if (p.plain) return p.plain;
  return (
    p.sections.find((s) => s.key === "what")?.text ?? p.sections[0]?.text ?? ""
  );
}

/**
 * Notu ofisin paylaşım metnine çevirir: bölümler düz cümleler olarak
 * (ne değişti, kimi ilgilendirir, ne yapmalı sırasıyla).
 */
export function summaryAsNote(summary: string | null | undefined): string {
  const p = parseSummary(summary);
  if (p.plain) return p.plain;
  const order: SummaryKey[] = ["what", "who", "todo"];
  return order
    .map((key) => p.sections.find((s) => s.key === key)?.text ?? "")
    .filter(Boolean)
    .map((s) => (/[.!?…]$/.test(s) ? s : `${s}.`))
    .join(" ");
}
