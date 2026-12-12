/**
 * Mükellefin fatura vergi hesapları (#1167) için form mantığı: ÖTV / ÖİV
 * gibi özel vergilerin yön ve vergi koduna göre hesabı ("incoming:4080" →
 * "689.01"; "item" maliyete), alış tevkifatı (360), yurt dışı satışlar
 * (601) ve satıştan iadeler (610). Boş alan hesap planından bulunur.
 */

export type TaxDirection = "incoming" | "outgoing";

/** Yaygın özel vergiler (UBL vergi tür kodu). */
export const SPECIAL_TAX_CODES = ["0071", "4080", "4081", "0059", "9077"];

/** Özel vergi hesabı "maliyete" (satırın kendi hesabına). */
export const TO_ITEM = "item";

export type SpecialRow = {
  direction: TaxDirection;
  code: string;
  account: string;
};

/** e-Müstahsil makbuzu hesapları (#1167); boş = hesap planından. */
export const PRODUCER_FIELDS = [
  "producer_withholding",
  "producer_social_security",
  "producer_other_deductions",
  "producer_payment",
] as const;

export type ProducerField = (typeof PRODUCER_FIELDS)[number];

export type TaxAccountsForm = {
  special: SpecialRow[];
  purchase_withholding: string;
  export_sales: string;
  sales_return: string;
} & Record<ProducerField, string>;

export type TaxAccountsInput = {
  special?: Record<string, string>;
  purchase_withholding?: string;
  export_sales?: string;
  sales_return?: string;
} & Partial<Record<ProducerField, string>>;

/** "incoming:4080" → yön ve kod; tanınmayan anahtar null. */
export function parseSpecialKey(
  key: string,
): { direction: TaxDirection; code: string } | null {
  const [direction, code, ...rest] = key.split(":");
  if (rest.length > 0 || !code?.trim()) return null;
  if (direction !== "incoming" && direction !== "outgoing") return null;
  return { direction, code: code.trim() };
}

/** Sunucudaki ayarlar → form satırları (yön, sonra kod sırasıyla). */
export function toTaxAccountsForm(v: TaxAccountsInput): TaxAccountsForm {
  const special: SpecialRow[] = [];
  for (const [key, account] of Object.entries(v.special ?? {})) {
    const k = parseSpecialKey(key);
    if (k) special.push({ ...k, account });
  }
  special.sort((a, b) =>
    a.direction === b.direction
      ? a.code.localeCompare(b.code)
      : a.direction === "incoming"
        ? -1
        : 1,
  );
  return {
    special,
    purchase_withholding: v.purchase_withholding ?? "",
    export_sales: v.export_sales ?? "",
    sales_return: v.sales_return ?? "",
    producer_withholding: v.producer_withholding ?? "",
    producer_social_security: v.producer_social_security ?? "",
    producer_other_deductions: v.producer_other_deductions ?? "",
    producer_payment: v.producer_payment ?? "",
  };
}

/**
 * Form → kaydedilecek nesne: boş hesaplı satır düşer (temizlenir), aynı yön
 * ve kodun son satırı geçerli; "item" yalnız alışta.
 */
export function toTaxAccountsInput(f: TaxAccountsForm): TaxAccountsInput {
  const special: Record<string, string> = {};
  for (const r of f.special) {
    const code = r.code.trim();
    const account = r.account.trim();
    if (!code || !account) continue;
    if (account === TO_ITEM && r.direction !== "incoming") continue;
    special[`${r.direction}:${code}`] = account;
  }
  return {
    special,
    purchase_withholding: f.purchase_withholding.trim(),
    export_sales: f.export_sales.trim(),
    sales_return: f.sales_return.trim(),
    producer_withholding: f.producer_withholding.trim(),
    producer_social_security: f.producer_social_security.trim(),
    producer_other_deductions: f.producer_other_deductions.trim(),
    producer_payment: f.producer_payment.trim(),
  };
}

/** Özel verginin kısa adı: ÖTV, ÖİV, Konaklama vergisi; yoksa kod. */
export function specialTaxLabel(code: string): string {
  if (code === "4080" || code === "4081") return "ÖİV";
  if (code.startsWith("007") || code === "9077") return "ÖTV";
  if (code === "0059") return "Konaklama vergisi";
  return code;
}
