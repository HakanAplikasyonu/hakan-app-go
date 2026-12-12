/**
 * Yapılacaklar (#1167): İnceleme kuyruğu ve Uyarılar tek listede, mükellef
 * mükellef. Her satır seçili ayda onay bekleyen öneri, açık uyarı (kaçı
 * engelleyici), işlenmemiş kayıt ve eksik belge sayısıdır; satır mükellefin
 * ay ekranını "Sorunlu" süzgeciyle açar. Saf mantık; ekran
 * office-todo-page.tsx.
 */
import type { PeriodMatrixRow } from "../services/periods.service";
import { isSingleEntry } from "./ledger-type";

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
};

type Cell = PeriodMatrixRow["cells"][number];

function pendingOf(cell: Cell | undefined): number {
  const p = cell?.pending;
  return p ? p.bank_transactions + p.expenses + p.retail_sales : 0;
}

/**
 * Satırlar: dönem matrisinin o ayki hücresi ve kuyruğun mükellef sayıları.
 * Hiç işi olmayan mükellef listelenmez. Engelleyici uyarısı olan önce, sonra
 * işi çok olan; eşitlikte unvan sırası.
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
    };
    row.total = row.review + row.warnings + row.pending + row.missing;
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
    });
  }
  return rows.sort(
    (a, b) =>
      Number(b.blockers > 0) - Number(a.blockers > 0) ||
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
