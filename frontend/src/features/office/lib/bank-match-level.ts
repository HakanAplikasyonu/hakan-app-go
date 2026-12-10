/**
 * Banka eşleştirme ekranının yardımcıları (#1167): aday faturanın puanı
 * yerine düzeyi (Güçlü / Olası / Zayıf), puan parçalarından kanıt
 * etiketleri, yalnız tutarı tutan aday uyarısı ve sınıflandırmanın
 * anahtar kelimesi.
 */

export type MatchLevel = "strong" | "likely" | "weak";

/**
 * Eşikler eşleştiricinin kararıyla aynı (backend matching/score.go):
 * AutoScore 80 (tek başına otomatik eşleşir), SuggestScore 50 (öneri).
 */
export const STRONG_SCORE = 80;
export const LIKELY_SCORE = 50;

export function matchLevel(score: number): MatchLevel {
  if (score >= STRONG_SCORE) return "strong";
  if (score >= LIKELY_SCORE) return "likely";
  return "weak";
}

/** Kanıtlar ağırlık sırasıyla: karşı taraf, fatura, tutar, vade. */
export const EVIDENCE = [
  "tax_id",
  "iban",
  "alias",
  "invoice_number",
  "name",
  "amount_exact",
  "amount_less_fee",
  "date",
] as const;
export type Evidence = (typeof EVIDENCE)[number];

/** Karşı tarafı ya da faturayı gösteren kanıtlar (backend Related). */
export const RELATED: readonly Evidence[] = [
  "tax_id",
  "iban",
  "alias",
  "invoice_number",
  "name",
];

/** Puan parçalarından gösterilecek kanıtlar, sırasıyla. */
export function evidenceOf(parts: Record<string, number>): Evidence[] {
  return EVIDENCE.filter((k) => k in parts);
}

/**
 * Yalnız tutar (ve tarih) tutuyor: karşı taraf hiçbir yerde geçmiyor.
 * Böyle aday artık listelenmez; eski bir öneri ya da eşleşmede görünürse
 * belirgin uyarı çizilir.
 */
export function amountOnly(parts: Record<string, number>): boolean {
  const keys = evidenceOf(parts);
  if (keys.length === 0) return false;
  return !keys.some((k) => RELATED.includes(k));
}

/**
 * Sınıflandırmanın anahtar kelimesi: kelime adımı nedeni "kelime MASRAF"
 * diye saklar. Başka kaynakta ya da biçimde null.
 */
export function kindKeyword(
  source: string | null | undefined,
  reason: string | null | undefined,
): string | null {
  if (source !== "keyword" || !reason) return null;
  const m = /^kelime\s+(.+)$/.exec(reason.trim());
  return m ? m[1].trim() : null;
}

/** Güven 0,70'in altındaysa uyarı rengi. */
export const LOW_CONFIDENCE = 0.7;

export function lowConfidence(c: string | null | undefined): boolean {
  if (c == null || c === "") return false;
  const n = Number(c);
  return Number.isFinite(n) && n < LOW_CONFIDENCE;
}
