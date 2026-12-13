/**
 * Ayın tek çalışma alanı (#1167 UX): kayıt ve fişi aynı satırda. Eski
 * "Fişler" ve "Excel" görünümlerinin adresleri buraya yönlenir; düzenleme
 * modu aynı kayıtları elektronik tablo gibi gösterir (kayıt satırı, altında
 * fişin satırları). Saf mantık: ağ ve React yok.
 */
import type { PreviewEntry, PreviewLine } from "./luca-preview";
import { canApprove, codeEditable, type MonthRecord } from "./month-records";

/** Adres parametresi: düzenleme modu (`duzen=1`). */
export const EDIT_PARAM = "duzen";
/** Eski görünüm parametresi (`view=fis` / `view=excel`). */
export const LEGACY_VIEW_PARAM = "view";

/**
 * Eski adresin yeni karşılığı: `view=fis` tek listeye, `view=excel`
 * düzenleme moduna. Değişecek bir şey yoksa null (yönlendirme yok).
 */
export function legacyViewQuery(search: string): string | null {
  const p = new URLSearchParams(search);
  const view = p.get(LEGACY_VIEW_PARAM);
  if (view === null) return null;
  p.delete(LEGACY_VIEW_PARAM);
  if (view === "excel") p.set(EDIT_PARAM, "1");
  return p.toString();
}

/** Adres düzenleme modunu istiyor (eski Excel adresi de). */
export function editModeOf(search: string): boolean {
  const p = new URLSearchParams(search);
  return p.get(EDIT_PARAM) === "1" || p.get(LEGACY_VIEW_PARAM) === "excel";
}

/** Kaydın fişi: bu ayın önizlemesindeki fiş (yoksa null). */
export function entryMap(entries: readonly PreviewEntry[]) {
  const m = new Map(entries.map((e) => [e.uuid, e]));
  return (r: Pick<MonthRecord, "draft"> | null): PreviewEntry | null =>
    r?.draft ? (m.get(r.draft.uuid) ?? null) : null;
}

/**
 * Kaydın fişinin durumu: kurulmamış, taslak, onaylı, aktarıldı ya da fişi
 * var ama bu ayın listesinde değil (başka dönem).
 */
export type VoucherState = "none" | "draft" | "approved" | "exported" | "away";

export function voucherState(
  r: Pick<MonthRecord, "draft" | "status">,
  entry: PreviewEntry | null,
): VoucherState {
  if (entry) return entry.status;
  if (r.draft) return r.draft.status === "exported" ? "exported" : "away";
  return r.status === "transferred" ? "exported" : "none";
}

/**
 * Fişi kurulmamış kaydın fişini kuran eylem: faturada fiş taslağı
 * (onaylamadan), öbürlerinde onay (onay fişi kurar); onaylanamayan kayıtta
 * önce kod seçilir. Yapılacak bir şey yoksa null.
 */
export type BuildAction = "post_invoice" | "approve" | "pick_code";

export function buildAction(
  r: MonthRecord,
  perms: readonly string[],
): BuildAction | null {
  if (r.draft || r.status === "transferred") return null;
  if (r.source === "invoice") {
    if (!perms.includes("tenant.journals.write")) return null;
    return r.code
      ? "post_invoice"
      : codeEditable(r, perms)
        ? "pick_code"
        : null;
  }
  if (canApprove(r) && perms.includes("tenant.journals.approve"))
    return "approve";
  if (r.status === "needs_code" && codeEditable(r, perms)) return "pick_code";
  return null;
}

/** Bir uyarı hesap koduyla düzelir (satırda "Kodu değiştir"). */
const CODE_FIXES = new Set([
  "unknown_account",
  "parent_account",
  "NEEDS_SUB_ACCOUNT",
  "ACCOUNT_NOT_IN_TARGET_PLAN",
]);

export function fixedByCode(code: string) {
  return CODE_FIXES.has(code);
}

// --- Düzenleme modu ---------------------------------------------------------

/** Tablonun sütunları, sırasıyla. */
export const EDIT_COLUMNS = [
  "select",
  "date",
  "record",
  "account",
  "account_name",
  "debit",
  "credit",
  "vat",
  "status",
] as const;

export type EditColumn = (typeof EDIT_COLUMNS)[number];

export type EditRow =
  | {
      type: "record";
      key: string;
      record: MonthRecord;
      entry: PreviewEntry | null;
    }
  | {
      type: "line";
      key: string;
      record: MonthRecord;
      entry: PreviewEntry;
      line: PreviewLine;
    };

/** Tablonun satırları: her kayıt, altında fişinin satırları. */
export function editRows(
  records: readonly MonthRecord[],
  entryOf: (r: MonthRecord) => PreviewEntry | null,
): EditRow[] {
  const out: EditRow[] = [];
  for (const record of records) {
    const entry = entryOf(record);
    out.push({ type: "record", key: record.key, record, entry });
    if (entry)
      for (const line of entry.lines)
        out.push({
          type: "line",
          key: `${record.key}#${line.line_no}`,
          record,
          entry,
          line,
        });
  }
  return out;
}

/** Hücrenin düzenlenme biçimi: hesap arama, metin ya da yok. */
export type CellEdit = "code" | "text";

/** Hücre neden kilitli (luca_sheet.lock.* metinleri). */
export type CellLock =
  "column" | "no_permission" | "approved" | "exported" | "locked";

/**
 * Hücrede ne düzenlenir, ya da neden düzenlenmez. Kayıt satırında hesap
 * kodu (kaydın kodu, Kayıtlar listesindeki kurallarla); fiş satırında hesap
 * kodu ve açıklama (taslak, düzenlenebilir fiş; Excel görünümüyle aynı).
 */
export function cellEdit(
  row: EditRow,
  col: EditColumn,
  perms: readonly string[],
): { edit: CellEdit } | { lock: CellLock } {
  if (row.type === "record") {
    if (col !== "account") return { lock: "column" };
    if (codeEditable(row.record, perms)) return { edit: "code" };
    if (row.record.status === "transferred") return { lock: "exported" };
    if (row.record.status === "approved") return { lock: "approved" };
    return { lock: "locked" };
  }
  if (col !== "account" && col !== "record") return { lock: "column" };
  if (!perms.includes("tenant.journals.write"))
    return { lock: "no_permission" };
  if (row.entry.status === "approved") return { lock: "approved" };
  if (row.entry.status === "exported") return { lock: "exported" };
  if (!row.entry.editable) return { lock: "locked" };
  return { edit: col === "account" ? "code" : "text" };
}

/** Satırın seçim kaydı (fiş satırı kaydının seçimine bağlı). */
export const recordKeyOf = (row: EditRow) => row.record.key;

/** Fişin bir satırı: kayıt kodunun hangi satırlarda durduğunu bulmak için. */
type CodeLine = { line_no: number; account: string; role?: string };

/**
 * Kayıt satırında kod değişince fişin değişecek satırları: kaydın kodunu
 * taşıyan gider / gelir satırları (KDV ve cari satırları hariç). Kayıt kodu
 * fişin ilk KDV / cari olmayan satırının hesabıdır; o hesaptaki bütün
 * satırlar birlikte değişir (fatura ve masraf kod değişikliği gibi), başka
 * hesaptaki satırlar (KDV, cari, bordro, stopaj, banka) olduğu gibi kalır.
 * Kayıt kodu hiçbir satırda yoksa ilk KDV / cari olmayan satır.
 */
export function recordCodeLines(
  lines: readonly CodeLine[],
  current: string,
): number[] {
  const posting = lines.filter((l) => l.role !== "vat" && l.role !== "cari");
  const code = current.trim();
  const same = posting.filter((l) => l.account.trim() === code);
  if (same.length) return same.map((l) => l.line_no);
  const first = posting[0] ?? lines[0];
  return first ? [first.line_no] : [];
}
