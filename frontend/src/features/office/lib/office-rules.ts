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

/** Kural anahtar kelimesinin arandığı alan (#1167; backend engine.Keyword*). */
export const KEYWORD_FIELDS = [
  "item_name",
  "description",
  "note",
  "counterparty_name",
] as const;
export type KeywordField = (typeof KEYWORD_FIELDS)[number];

/** Backend en çok 20 anahtar kelime kabul eder. */
export const MAX_KEYWORDS = 20;

/** Virgül ya da satır sonuyla ayrılmış anahtar kelimeler (boşlar atılır). */
export function parseKeywords(text: string): string[] {
  return text
    .split(/[,\n]/)
    .map((x) => x.trim())
    .filter(Boolean);
}

/** API'deki alan; yoksa (eski kurallar) kalem adı. */
export function keywordFieldOf(v: string | undefined): KeywordField {
  return (KEYWORD_FIELDS as readonly string[]).includes(v ?? "")
    ? (v as KeywordField)
    : "item_name";
}
