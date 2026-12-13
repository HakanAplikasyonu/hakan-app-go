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
