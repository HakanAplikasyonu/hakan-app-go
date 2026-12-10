/**
 * Ofis geneli hazır kurallar (#1167). Kategori adları yalnız öneridir; VKN
 * listeleri ofis tarafından ekranda girilir (depoda kurum VKN'si tutulmaz).
 */
export const OFFICE_RULE_CATEGORIES = [
  "Elektrik",
  "Su",
  "Doğalgaz",
  "Telefon",
  "İnternet",
  "Yemek kartı",
  "Kargo",
  "Ulaşım",
  "Pazaryeri komisyonu",
] as const;

/** Backend `engine.MaxTaxIDs`. */
export const MAX_TAX_IDS = 500;

export type ParsedTaxIds = {
  /** Geçerli, tekrarsız VKN / TCKN'ler (giriş sırasıyla). */
  ids: string[];
  /** 10-11 hane olmayan parçalar. */
  invalid: string[];
  /** Atılan tekrar sayısı. */
  duplicates: number;
};

/**
 * Yapıştırılan VKN listesi: virgül, noktalı virgül, boşluk ya da satır
 * sonuyla ayrılmış; parçadaki rakam dışı karakterler (tire, nokta) atılır.
 */
export function parseTaxIds(text: string): ParsedTaxIds {
  const ids: string[] = [];
  const invalid: string[] = [];
  const seen = new Set<string>();
  let duplicates = 0;
  for (const raw of text.split(/[\s,;]+/)) {
    const part = raw.trim();
    if (!part) continue;
    const digits = part.replace(/[-./]/g, "");
    if (!/^[0-9]{10,11}$/.test(digits)) {
      invalid.push(part);
      continue;
    }
    if (seen.has(digits)) {
      duplicates++;
      continue;
    }
    seen.add(digits);
    ids.push(digits);
  }
  return { ids, invalid, duplicates };
}
