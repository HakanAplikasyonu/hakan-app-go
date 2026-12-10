import type { components } from "@/generated/api";

export type BankCoverage = components["schemas"]["BankStatementCoverage"];
export type BankCoverageRow = components["schemas"]["BankStatementCoverageRow"];
export type BankCoverageMonth =
  components["schemas"]["BankStatementCoverageMonth"];
export type BankCoverageStatus = BankCoverageMonth["status"];

/**
 * The row's month for each period of the window (null when the server sent
 * none for it), so the cells line up under the period headers.
 */
export function cellsFor(
  row: BankCoverageRow,
  periods: string[],
): (BankCoverageMonth | null)[] {
  const byPeriod = new Map(row.months.map((m) => [m.period, m]));
  return periods.map((p) => byPeriod.get(p) ?? null);
}

/** Cell counts of one page, for the legend line. */
export function coverageCounts(
  rows: BankCoverageRow[],
): Record<BankCoverageStatus, number> {
  const out: Record<BankCoverageStatus, number> = {
    received: 0,
    missing: 0,
    no_account: 0,
  };
  for (const row of rows) for (const m of row.months) out[m.status] += 1;
  return out;
}

/** "Eki 26" / "Oct 26": short month of a YYYY-MM period. */
export function shortMonth(period: string, locale: string): string {
  const [y, m] = period.split("-").map(Number);
  if (!y || !m) return period;
  return new Intl.DateTimeFormat(locale === "tr" ? "tr-TR" : "en-GB", {
    month: "short",
    year: "2-digit",
    timeZone: "UTC",
  }).format(new Date(Date.UTC(y, m - 1, 1)));
}
