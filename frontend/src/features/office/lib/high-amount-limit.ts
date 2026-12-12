/**
 * Mükellefe özel yüksek tutar sınırı (#1167). HIGH_AMOUNT.amount_limit'in
 * mükellef (engagement) katmanıdır; boşsa ofisin sınırı geçerli. Bu dosya
 * saf mantıktır.
 */
import { decimalParam } from "@/features/tenant/lib/document-review";

type Layer = {
  severity?: unknown;
  enabled?: unknown;
  params?: Record<string, unknown> | null;
} | null;

export type HighAmountRule = {
  default: Layer;
  office: Layer;
  engagement: Layer;
};

const KEY = "amount_limit";

function has(layer: Layer): boolean {
  return !!layer?.params && Object.hasOwn(layer.params, KEY);
}

/** Ofisin sınırı (ofis katmanı, yoksa varsayılan); yoksa null. */
export function officeLimit(rule: HighAmountRule): string | null {
  if (has(rule.office)) return decimalParam(rule.office?.params?.[KEY]);
  return decimalParam(rule.default?.params?.[KEY]);
}

/** Mükellefe özel sınır; girilmemişse null. */
export function ownLimit(rule: HighAmountRule): string | null {
  return has(rule.engagement)
    ? decimalParam(rule.engagement?.params?.[KEY])
    : null;
}

export type LimitSave =
  | { kind: "put"; params: Record<string, unknown> }
  | { kind: "delete" }
  | { kind: "none" };

/**
 * Kaydetme isteği: tutar verilirse mükellef katmanına yazılır; boşsa
 * (null) sınır mükellef katmanından çıkarılır. Katmanda başka ayar (önem,
 * aç / kapa, başka parametre) yoksa katman silinir, yoksa yalnız anahtar
 * çıkarılır (null yazmak kontrolü kapatırdı).
 */
export function limitSave(
  rule: HighAmountRule,
  value: string | null,
): LimitSave {
  const params = { ...(rule.engagement?.params ?? {}) };
  if (value !== null)
    return { kind: "put", params: { ...params, [KEY]: value } };
  if (!rule.engagement) return { kind: "none" };
  delete params[KEY];
  const other =
    rule.engagement.severity != null ||
    rule.engagement.enabled != null ||
    Object.keys(params).length > 0;
  return other ? { kind: "put", params } : { kind: "delete" };
}
