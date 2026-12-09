/**
 * Luca önizleme: a period's vouchers flattened into one spreadsheet-like
 * list (voucher header row, its lines, its total row), the totals, the
 * filters and the "same kind of lines" selection of the bulk account fix.
 * Pure helpers; the screen is luca-preview-page.tsx.
 */
import type { components } from "@/generated/api";
import { formatAmount, fromMinor, toMinor } from "@/lib/decimal";

export type JournalPreview = components["schemas"]["JournalPreview"];
export type PreviewEntry = components["schemas"]["JournalPreviewEntry"];
export type PreviewLine = components["schemas"]["JournalPreviewLine"];
export type PreviewIssue = components["schemas"]["JournalPreviewIssue"];
export type PreviewCari = components["schemas"]["JournalPreviewCari"];
export type PreviewKind = PreviewEntry["kind"];
export type PreviewIssueCode = PreviewIssue["code"];
export type LineRef = components["schemas"]["JournalLineRef"];

/** The screen's document filter, in its order. */
export const PREVIEW_KINDS: PreviewKind[] = [
  "purchase_invoice",
  "sales_invoice",
  "expense",
  "z_report",
  "bank",
  "other",
];

/** Codes a line carries (they name its line_no). */
const LINE_CODES = new Set<PreviewIssueCode>([
  "unknown_account",
  "parent_account",
  "cari_missing",
  "cari_conflict",
]);

export type IssueTone = "danger" | "warn" | "info";

/** How loud a badge is: what stops the transfer is red. */
export function issueTone(is: PreviewIssue): IssueTone {
  if (is.blocking) return "danger";
  switch (is.code) {
    case "unknown_account":
    case "parent_account":
    case "possible_duplicate":
    case "already_exported":
    case "vat_mismatch":
    case "cari_conflict":
      return "warn";
    case "cari_missing":
      return is.detail === "needs_code" ? "warn" : "info";
  }
  return "info";
}

/** Issues of one line. */
export function lineIssues(
  entry: PreviewEntry,
  lineNo: number,
): PreviewIssue[] {
  return entry.issues.filter(
    (is) => !!is.line_no && is.line_no === lineNo && LINE_CODES.has(is.code),
  );
}

/** Issues of the voucher as a whole (no line). */
export function entryIssues(entry: PreviewEntry): PreviewIssue[] {
  return entry.issues.filter((is) => !is.line_no || !LINE_CODES.has(is.code));
}

export type Totals = {
  debit: string;
  credit: string;
  /** debit minus credit */
  difference: string;
  balanced: boolean;
};

function totalsOf(debits: bigint, credits: bigint): Totals {
  return {
    debit: fromMinor(debits),
    credit: fromMinor(credits),
    difference: fromMinor(debits - credits),
    balanced: debits === credits,
  };
}

/** A voucher's totals from its lines (not trusted from the header). */
export function entryTotals(entry: PreviewEntry): Totals {
  let d = BigInt(0);
  let c = BigInt(0);
  for (const l of entry.lines) {
    d += toMinor(l.debit);
    c += toMinor(l.credit);
  }
  return totalsOf(d, c);
}

/** Grand total of the vouchers shown: borç = alacak check. */
export function grandTotals(entries: PreviewEntry[]): Totals {
  let d = BigInt(0);
  let c = BigInt(0);
  for (const e of entries)
    for (const l of e.lines) {
      d += toMinor(l.debit);
      c += toMinor(l.credit);
    }
  return totalsOf(d, c);
}

export type PreviewFilter = {
  kind: PreviewKind | "";
  problemsOnly: boolean;
  /** Free text: account code / name, description, evrak no, fiş no. */
  search: string;
};

const fold = (s: string) => s.toLocaleLowerCase("tr-TR").trim();

function matches(entry: PreviewEntry, q: string): boolean {
  if (String(entry.entry_no) === q) return true;
  if (fold(entry.description).includes(q)) return true;
  if (entry.counterparty && fold(entry.counterparty.name).includes(q))
    return true;
  return entry.lines.some(
    (l) =>
      l.account.startsWith(q) ||
      fold(l.account_name ?? "").includes(q) ||
      fold(l.description).includes(q) ||
      fold(l.document_no ?? "").includes(q) ||
      (l.tax_id ?? "").startsWith(q),
  );
}

export function filterEntries(
  entries: PreviewEntry[],
  f: PreviewFilter,
): PreviewEntry[] {
  const q = fold(f.search);
  return entries.filter(
    (e) =>
      (!f.kind || e.kind === f.kind) &&
      (!f.problemsOnly || e.issues.length > 0) &&
      (!q || matches(e, q)),
  );
}

export type Summary = {
  entries: number;
  lines: number;
  /** Vouchers with at least one issue. */
  problems: number;
  issues: number;
  /** Approved vouchers not exported yet: what the transfer would take. */
  approved: number;
  drafts: number;
  exported: number;
  totals: Totals;
};

export function summarize(entries: PreviewEntry[]): Summary {
  const s: Summary = {
    entries: entries.length,
    lines: 0,
    problems: 0,
    issues: 0,
    approved: 0,
    drafts: 0,
    exported: 0,
    totals: grandTotals(entries),
  };
  for (const e of entries) {
    s.lines += e.lines.length;
    s.issues += e.issues.length;
    if (e.issues.length) s.problems++;
    if (e.status === "approved") s.approved++;
    else if (e.status === "draft") s.drafts++;
    else s.exported++;
  }
  return s;
}

export type GridRow =
  | { type: "entry"; key: string; entry: PreviewEntry }
  | {
      type: "line";
      key: string;
      entry: PreviewEntry;
      line: PreviewLine;
      issues: PreviewIssue[];
    }
  | { type: "total"; key: string; entry: PreviewEntry; totals: Totals };

/**
 * The grid's rows: per voucher a header row (fiş no, tarih, belge türü,
 * açıklama, voucher issues), its lines and a total row.
 */
export function buildRows(entries: PreviewEntry[]): GridRow[] {
  const rows: GridRow[] = [];
  for (const entry of entries) {
    rows.push({ type: "entry", key: `${entry.uuid}`, entry });
    for (const line of entry.lines)
      rows.push({
        type: "line",
        key: `${entry.uuid}:${line.line_no}`,
        entry,
        line,
        issues: lineIssues(entry, line.line_no),
      });
    rows.push({
      type: "total",
      key: `${entry.uuid}:total`,
      entry,
      totals: entryTotals(entry),
    });
  }
  return rows;
}

/**
 * "The same kind of line" for the bulk fix: in vouchers that may still
 * change (editable), of the same document kind, the lines posting to the
 * same account in the same role (cari, KDV or other).
 */
export function sameKindLines(
  entries: PreviewEntry[],
  entry: PreviewEntry,
  line: PreviewLine,
): LineRef[] {
  const out: LineRef[] = [];
  for (const e of entries) {
    if (!e.editable || e.kind !== entry.kind) continue;
    for (const l of e.lines)
      if (l.account === line.account && (l.role ?? "") === (line.role ?? ""))
        out.push({ draft: e.uuid, line_no: l.line_no });
  }
  return out;
}

/** A dotted account code (the backend's rule: 770, 770.01, 320.01.A5). */
export const ACCOUNT_CODE = /^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$/;

export type NavKey =
  "ArrowDown" | "ArrowUp" | "PageDown" | "PageUp" | "Home" | "End";

/** The active row after a navigation key; stays inside the list. */
export function moveActive(
  active: number,
  key: NavKey,
  count: number,
  page: number,
): number {
  if (count <= 0) return -1;
  const step = Math.max(1, page);
  const next =
    key === "ArrowDown"
      ? active + 1
      : key === "ArrowUp"
        ? active - 1
        : key === "PageDown"
          ? active + step
          : key === "PageUp"
            ? active - step
            : key === "Home"
              ? 0
              : count - 1;
  return Math.min(count - 1, Math.max(0, next));
}

/** Rows to render for a scroll position (fixed row height), with overscan. */
export function visibleRange(
  scrollTop: number,
  viewport: number,
  rowHeight: number,
  count: number,
  overscan = 10,
): { start: number; end: number } {
  if (count <= 0 || rowHeight <= 0) return { start: 0, end: 0 };
  const first = Math.floor(Math.max(0, scrollTop) / rowHeight);
  const shown = Math.ceil(Math.max(0, viewport) / rowHeight);
  return {
    start: Math.max(0, first - overscan),
    end: Math.min(count, first + shown + overscan),
  };
}

/** The scrollTop that brings row index into view (unchanged if visible). */
export function scrollToRow(
  index: number,
  scrollTop: number,
  viewport: number,
  rowHeight: number,
): number {
  const top = index * rowHeight;
  if (top < scrollTop) return top;
  if (top + rowHeight > scrollTop + viewport) return top + rowHeight - viewport;
  return scrollTop;
}

export type CariCounts = { known: number; will_open: number; conflict: number };

export function cariCounts(cari: PreviewCari[]): CariCounts {
  const out: CariCounts = { known: 0, will_open: 0, conflict: 0 };
  for (const c of cari) out[c.status]++;
  return out;
}

export type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

/** A date-time as the screen's day (UTC: vouchers carry days). */
export function dateText(value: string | undefined, locale: string) {
  if (!value) return "";
  return new Date(value).toLocaleDateString(
    locale === "tr" ? "tr-TR" : "en-GB",
    { timeZone: "UTC" },
  );
}

/** The long text of an issue (title, tooltip, screen reader). */
export function issueLong(t: Translate, is: PreviewIssue, locale: string) {
  return t(`office.luca_preview.issue_long.${is.code}`, {
    line: is.line_no ?? "",
    account: is.account ?? "",
    expected_account: is.expected_account ?? "",
    difference: formatAmount(is.difference ?? "0"),
    expected: formatAmount(is.expected ?? "0"),
    actual: formatAmount(is.actual ?? "0"),
    rate: is.rate ? ` (%${Number(is.rate)})` : "",
    previous: is.previous ?? "",
    previous_at: dateText(is.previous_at, locale),
    detail: is.detail ? t(`office.luca_preview.issue_detail.${is.detail}`) : "",
  });
}
