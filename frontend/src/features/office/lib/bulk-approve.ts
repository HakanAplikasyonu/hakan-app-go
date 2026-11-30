/**
 * "Temiz olanları toplu onayla" (#780) yardımcıları: önizlemenin dışarıda
 * kalma nedenleri, eşik seçenekleri ve geri alma gerekçesi.
 */

/** Sunucunun dışarıda bırakma nedenleri, önizlemede gösterilme sırasıyla. */
export const BULK_SKIP_REASONS = [
  "period_locked",
  "open_warning",
  "possible_duplicate",
  "needs_review",
  "low_confidence",
  "account_unclear",
  "future_date",
  "incomplete",
] as const;

export type BulkSkipReason = (typeof BULK_SKIP_REASONS)[number];

/** Bilinen nedeni çeviri anahtarına çevirir; bilinmeyen "other" olur. */
export function skipReasonKey(reason: string): string {
  return (BULK_SKIP_REASONS as readonly string[]).includes(reason)
    ? `office.bulk.reason_${reason}`
    : "office.bulk.reason_other";
}

type Group = { reason: string; count: number };

/** Grupları bilinen sıraya dizer (bilinmeyenler sona). */
export function sortGroups<T extends Group>(groups: readonly T[]): T[] {
  const rank = (r: string) => {
    const i = (BULK_SKIP_REASONS as readonly string[]).indexOf(r);
    return i < 0 ? BULK_SKIP_REASONS.length : i;
  };
  return [...groups].sort((a, b) => rank(a.reason) - rank(b.reason));
}

/** Ofis eşiği seçenekleri: 0,80 – 0,99 (bugünkü sınır 0,80). */
export const BULK_THRESHOLDS = [
  "0.80",
  "0.85",
  "0.90",
  "0.95",
  "0.99",
] as const;

/** "0.8" / "0.80" / 0.8 → "0.80"; aralık dışı ya da bozuk değer → null. */
export function normalizeThreshold(v: string | number | undefined | null) {
  if (v === undefined || v === null || v === "") return null;
  const n = typeof v === "number" ? v : Number(String(v).replace(",", "."));
  if (!Number.isFinite(n)) return null;
  const fixed = Math.round(n * 100) / 100;
  if (fixed < 0.8 || fixed > 0.99) return null;
  return fixed.toFixed(2);
}

/** Eşiği yüzde olarak yazar: "0.85" → "%85". */
export function thresholdPercent(v: string | number | undefined | null) {
  const t = normalizeThreshold(v) ?? "0.80";
  return `%${Math.round(Number(t) * 100)}`;
}

export const MAX_UNDO_REASON = 500;

/** Geri alma gerekçesi: boş olamaz, en çok 500 karakter. */
export function undoReason(text: string): string | null {
  const t = text.trim();
  if (!t || t.length > MAX_UNDO_REASON) return null;
  return t;
}
