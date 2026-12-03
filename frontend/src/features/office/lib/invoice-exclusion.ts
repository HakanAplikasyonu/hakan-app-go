import type { components } from "@/generated/api";

/** Faturanın beyan dışı bırakılma nedeni (#546). */
export type ExclusionReason = components["schemas"]["InvoiceExclusionReason"];

export type ExclusionDraft = {
  reason: ExclusionReason;
  note: string;
  /** Beyanda kalan asıl fatura; yalnız mükerrerde. */
  duplicate_of: string | null;
};

export const EXCLUSION_REASONS: readonly ExclusionReason[] = [
  "duplicate",
  "cancelled_rejected_returned",
  "not_this_taxpayer",
  "delivery_error",
  "other",
];

/** Mükerrerde asıl fatura, "diğer"de açıklama zorunlu. */
export function canSubmitExclusion(d: {
  reason: ExclusionReason | "";
  note: string;
  duplicate_of: string | null;
}): d is ExclusionDraft {
  if (!d.reason) return false;
  if (d.reason === "duplicate") return d.duplicate_of !== null;
  return d.reason !== "other" || d.note.trim() !== "";
}

/**
 * İki düğmeyle kapanan fatura uyarıları (#546): biri faturayı beyanda
 * bırakır (`keep` gerekçesiyle kapanır), öteki beyan dışı bırakma formunu bu
 * nedenle açar.
 */
export const EXCLUSION_WARNINGS: Record<
  string,
  { keep: "not_duplicate" | "valid"; reason: ExclusionReason } | undefined
> = {
  POSSIBLE_DUPLICATE: { keep: "not_duplicate", reason: "duplicate" },
  REJECTED: { keep: "valid", reason: "cancelled_rejected_returned" },
  RETURNED: { keep: "valid", reason: "cancelled_rejected_returned" },
  DELIVERY_ERROR: { keep: "valid", reason: "delivery_error" },
};
