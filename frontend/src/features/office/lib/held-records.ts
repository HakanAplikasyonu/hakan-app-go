/**
 * Kilitli dönem nedeniyle yazılmayıp değişiklik talebine düşen kayıtların
 * sade cümlesi (#1130): kaynak senkronu (Paraşüt, KolayBi, Easytrade) ve
 * Excel içe aktarma sonucu "2 masraf, 1 Z raporu kilitli dönem nedeniyle
 * onaya düştü" der. Saf modül.
 */

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

/** Türlere göre bekleyen kayıt sayıları. */
export type HeldCounts = {
  invoices?: number | null;
  expenses?: number | null;
  z_reports?: number | null;
  financial?: number | null;
};

const ORDER = ["invoices", "expenses", "z_reports", "financial"] as const;

function count(v: unknown): number {
  const n = typeof v === "number" ? v : Number(v ?? 0);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
}

/**
 * Senkron raporundan (ParasutReport) ya da Easytrade çalışmasının
 * sayaçlarından bekleyen sayılar: `invoices_held`, `expenses_held`,
 * `z_reports_held`, `financial_held`.
 */
export function heldFromReport(
  r: Record<string, unknown> | null | undefined,
): HeldCounts {
  return {
    invoices: count(r?.invoices_held),
    expenses: count(r?.expenses_held),
    z_reports: count(r?.z_reports_held),
    financial: count(r?.financial_held),
  };
}

/**
 * Excel içe aktarmasının bekleyen satırları (`summary.held`): özet türe
 * göre ayrılmaz; dosyanın veri türü hangi kayıt olduğunu söyler.
 */
export function heldFromExcel(
  dataType: string | null | undefined,
  held: number | null | undefined,
): HeldCounts {
  const n = count(held);
  if (dataType === "expenses") return { expenses: n };
  if (dataType === "retail_sales") return { z_reports: n };
  return { invoices: n };
}

/** Toplam bekleyen kayıt. */
export function heldTotal(c: HeldCounts): number {
  return ORDER.reduce((a, k) => a + count(c[k]), 0);
}

/**
 * "3 fatura, 2 masraf kilitli dönem nedeniyle onaya düştü." Bekleyen yoksa
 * null.
 */
export function heldText(c: HeldCounts, t: Translate): string | null {
  const parts = ORDER.filter((k) => count(c[k]) > 0).map((k) =>
    t(`office.held.${k}`, { n: count(c[k]) }),
  );
  if (parts.length === 0) return null;
  return t("office.held.sentence", { list: parts.join(", ") });
}
