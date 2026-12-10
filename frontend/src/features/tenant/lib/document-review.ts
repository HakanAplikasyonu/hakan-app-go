/**
 * Belge kontrolleri (#1167): ofisin yüksek tutar sınırı, kara listesi ve
 * kuruş farkı eşiği. Üçü de uyarı kurallarında (warning-rules) tutulur:
 * HIGH_AMOUNT.amount_limit, BLACKLISTED_PARTY.parties,
 * ROUNDING_DIFFERENCE.tolerance. Bu dosya saf mantıktır.
 */

export const HIGH_AMOUNT = "HIGH_AMOUNT";
export const BLACKLISTED_PARTY = "BLACKLISTED_PARTY";
export const ROUNDING_DIFFERENCE = "ROUNDING_DIFFERENCE";

/** Sunucunun varsayılan kuruş farkı eşiği (TL). */
export const DEFAULT_TOLERANCE = "0.10";
/** Sunucunun kabul ettiği en büyük eşik (TL). */
export const MAX_TOLERANCE = "5.00";
/** Gerekçe en çok bu kadar karakter. */
export const MAX_REASON = 200;

export type BlacklistEntry = { tax_id: string; reason?: string };

/** VKN 10, TCKN 11 hane. */
export function validTaxId(s: string): boolean {
  return /^\d{10,11}$/.test(s);
}

/** Parametredeki kara liste (bozuk girdi atlanır). */
export function partiesOf(params: unknown): BlacklistEntry[] {
  if (!Array.isArray(params)) return [];
  const out: BlacklistEntry[] = [];
  for (const x of params) {
    if (typeof x === "string" && x.trim()) out.push({ tax_id: x.trim() });
    else if (x && typeof x === "object" && "tax_id" in x) {
      const id = String((x as { tax_id: unknown }).tax_id ?? "").trim();
      const r = (x as { reason?: unknown }).reason;
      if (id)
        out.push(
          typeof r === "string" && r.trim()
            ? { tax_id: id, reason: r.trim() }
            : { tax_id: id },
        );
    }
  }
  return out;
}

export type AddResult =
  | { ok: true; list: BlacklistEntry[] }
  | { ok: false; error: "invalid" | "duplicate" | "reason_long" };

/** Listeye bir VKN / TCKN ekler (boşluklar atılır). */
export function addParty(
  list: BlacklistEntry[],
  taxId: string,
  reason: string,
): AddResult {
  const id = taxId.replace(/\s+/g, "");
  if (!validTaxId(id)) return { ok: false, error: "invalid" };
  if (list.some((p) => p.tax_id === id))
    return { ok: false, error: "duplicate" };
  const r = reason.trim();
  if ([...r].length > MAX_REASON) return { ok: false, error: "reason_long" };
  return {
    ok: true,
    list: [...list, r ? { tax_id: id, reason: r } : { tax_id: id }],
  };
}

/** Parametredeki ondalık değer ("0.10", 0.1) metin olarak; yoksa null. */
export function decimalParam(v: unknown): string | null {
  if (typeof v === "number" && Number.isFinite(v)) return v.toFixed(2);
  if (typeof v === "string" && v.trim() !== "") return v.trim();
  return null;
}

/** "0.10" ≤ eşik ≤ "5.00" mi (iki haneli ondalık metin). */
export function toleranceInRange(v: string): boolean {
  const n = Number(v);
  return Number.isFinite(n) && n >= 0 && n <= Number(MAX_TOLERANCE);
}
