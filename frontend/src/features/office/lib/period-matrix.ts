import type {
  PeriodMatrix,
  PeriodMatrixRow,
} from "../services/periods.service";

/**
 * Ofisin tek dönem matrisi: komuta merkezi, mükellefler,
 * genel bakış ve mükellef dizini aynı 6 aylık matrisi paylaşır; her ekran
 * kendi dilimini buradaki saf işlevlerle türetir.
 */
export const OFFICE_MATRIX_PERIODS = 6;

/** İlk sayfadan sonra istenecek sayfaların başlangıçları. */
export function matrixPageOffsets(total: number, pageSize: number): number[] {
  if (!(pageSize > 0)) return [];
  const out: number[] = [];
  for (let offset = pageSize; offset < total; offset += pageSize) {
    out.push(offset);
  }
  return out;
}

/** Matrisin yalnız verilen dönemleri (sıra matristeki gibi kalır). */
export function sliceMatrix(
  matrix: PeriodMatrix,
  periods: readonly string[],
): PeriodMatrix {
  const keep = new Set(periods);
  return {
    ...matrix,
    periods: matrix.periods.filter((p) => keep.has(p)),
    deadlines: matrix.deadlines.filter((d) => keep.has(d.period)),
    items: matrix.items.map((row) => ({
      ...row,
      cells: row.cells.filter((c) => keep.has(c.period)),
    })),
  };
}

/** Matrisin son `n` dönemi (dönemler eskiden yeniye sıralı gelir). */
export function lastPeriods(matrix: PeriodMatrix, n: number): PeriodMatrix {
  const periods = [...matrix.periods].sort();
  return n >= periods.length ? matrix : sliceMatrix(matrix, periods.slice(-n));
}

export type EngagementEntry = {
  engagementUuid: string;
  taxpayerUuid: string;
  title: string;
  taxId: string;
};

export type EngagementDirectory = {
  entries: Map<string, EngagementEntry>;
  /** Unvana göre (Türkçe) sıralı. */
  list: EngagementEntry[];
};

/** Mükellef dizini: ilişki uuid'si → mükellef unvanı ve VKN. */
export function directoryFromRows(
  rows: readonly PeriodMatrixRow[],
): EngagementDirectory {
  const entries = new Map<string, EngagementEntry>();
  for (const row of rows) {
    entries.set(row.engagement_uuid, {
      engagementUuid: row.engagement_uuid,
      taxpayerUuid: row.taxpayer_uuid,
      title: row.taxpayer_title,
      taxId: row.taxpayer_tax_id,
    });
  }
  const list = [...entries.values()].sort((a, b) =>
    a.title.localeCompare(b.title, "tr"),
  );
  return { entries, list };
}
