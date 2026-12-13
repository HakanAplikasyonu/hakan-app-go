/**
 * Yapılacaklar (#1167): İnceleme kuyruğu ve Uyarılar tek listede, mükellef
 * mükellef. Her satır seçili ayda onay bekleyen öneri, açık uyarı (kaçı
 * engelleyici), işlenmemiş kayıt ve eksik belge sayısıdır; satır mükellefin
 * ay ekranını "Sorunlu" süzgeciyle açar. Saf mantık; ekran
 * office-todo-page.tsx.
 */
import type { PeriodMatrixRow } from "../services/periods.service";
import { isSingleEntry } from "./ledger-type";

/**
 * Satırın en ağır işi: engelleyici uyarı > uyarı > onay bekleyen öneri >
 * işlenmemiş kayıt / eksik belge.
 */
export type TodoSeverity = "blocker" | "warning" | "review" | "pending";

const SEVERITY_RANK: Record<TodoSeverity, number> = {
  blocker: 0,
  warning: 1,
  review: 2,
  pending: 3,
};

export function todoSeverity(
  r: Pick<TodoRow, "blockers" | "warnings" | "review">,
): TodoSeverity {
  if (r.blockers > 0) return "blocker";
  if (r.warnings > 0) return "warning";
  if (r.review > 0) return "review";
  return "pending";
}

export type TodoRow = {
  engagement: string;
  title: string;
  taxId: string;
  review: number;
  warnings: number;
  blockers: number;
  /** İşlenmemiş banka hareketi, masraf ve Z raporu. */
  pending: number;
  missing: number;
  total: number;
  /** İşletme defteri / serbest meslek: fiş yok, ay ekranı yerine özet. */
  singleEntry: boolean;
  severity: TodoSeverity;
};

type Cell = PeriodMatrixRow["cells"][number];

function pendingOf(cell: Cell | undefined): number {
  const p = cell?.pending;
  return p ? p.bank_transactions + p.expenses + p.retail_sales : 0;
}

/**
 * Satırlar: dönem matrisinin o ayki hücresi ve kuyruğun mükellef sayıları.
 * Hiç işi olmayan mükellef listelenmez. Önem sırası: engelleyici, uyarı,
 * öneri, işlenmemiş kayıt; aynı önemde o işi çok olan; eşitlikte unvan.
 */
export function todoRows(
  matrix: readonly PeriodMatrixRow[],
  review: readonly { engagement_uuid: string; total: number }[],
  period: string,
): TodoRow[] {
  const byEngagement = new Map(review.map((r) => [r.engagement_uuid, r.total]));
  const rows: TodoRow[] = [];
  const seen = new Set<string>();
  for (const m of matrix) {
    seen.add(m.engagement_uuid);
    const cell = m.cells.find((c) => c.period === period);
    const row: TodoRow = {
      engagement: m.engagement_uuid,
      title: m.taxpayer_title,
      taxId: m.taxpayer_tax_id,
      review: byEngagement.get(m.engagement_uuid) ?? 0,
      warnings: Number(cell?.open_warnings ?? 0),
      blockers: Number(cell?.open_blockers ?? 0),
      pending: pendingOf(cell),
      missing: cell?.missing_documents ?? 0,
      total: 0,
      singleEntry: isSingleEntry(m.ledger_type),
      severity: "pending",
    };
    row.total = row.review + row.warnings + row.pending + row.missing;
    row.severity = todoSeverity(row);
    if (row.total > 0) rows.push(row);
  }
  // Matriste olmayan (ör. yeni) mükellefin önerileri de kaybolmasın.
  for (const r of review) {
    if (seen.has(r.engagement_uuid) || r.total <= 0) continue;
    rows.push({
      engagement: r.engagement_uuid,
      title: "",
      taxId: "",
      review: r.total,
      warnings: 0,
      blockers: 0,
      pending: 0,
      missing: 0,
      total: r.total,
      singleEntry: false,
      severity: "review",
    });
  }
  // Önem sırası; aynı önemde o işin sayısı, sonra toplam iş, sonra unvan.
  const weight = (r: TodoRow) =>
    r.severity === "blocker"
      ? r.blockers
      : r.severity === "warning"
        ? r.warnings
        : r.severity === "review"
          ? r.review
          : r.pending + r.missing;
  return rows.sort(
    (a, b) =>
      SEVERITY_RANK[a.severity] - SEVERITY_RANK[b.severity] ||
      weight(b) - weight(a) ||
      b.total - a.total ||
      a.title.localeCompare(b.title, "tr"),
  );
}

/** Listenin toplamları (başlıktaki özet). */
export function todoTotals(rows: readonly TodoRow[]) {
  return rows.reduce(
    (s, r) => ({
      taxpayers: s.taxpayers + 1,
      review: s.review + r.review,
      warnings: s.warnings + r.warnings,
      blockers: s.blockers + r.blockers,
    }),
    { taxpayers: 0, review: 0, warnings: 0, blockers: 0 },
  );
}
