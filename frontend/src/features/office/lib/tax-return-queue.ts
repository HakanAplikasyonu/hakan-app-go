import { routes } from "@/config/routes";

import type { PeriodMatrixCell } from "../services/periods.service";
import {
  TAX_RETURN_KINDS,
  type TaxReturnKind,
} from "../services/tax-returns.service";
import { taxReturnHref } from "./related-href";

/**
 * Ofis beyan tablosu bir iş sırasıdır: önce belgeler tamamlanır, sonra
 * beyan hazırlanır, sonra verilir. Aşama, süzgeç, sıra ve "sonraki
 * mükellef" buradaki saf işlevlerden çıkar; tablo ve mükellefin beyan
 * ekranı aynı işlevleri kullanır, bu yüzden ikisi aynı sırayı görür.
 */

/** Ofis tablosunda izlenen aylık beyanlar (`TAX_RETURN_KINDS` alt kümesi). */
export type OfficeReturnKind = Extract<
  TaxReturnKind,
  "kdv1" | "muhsgk" | "babs"
>;
const OFFICE_KIND_NAMES: readonly string[] = ["kdv1", "muhsgk", "babs"];
export const OFFICE_RETURN_KINDS = TAX_RETURN_KINDS.filter(
  (k): k is OfficeReturnKind => OFFICE_KIND_NAMES.includes(k),
);

/** Ofis tablosunda izlenmeyen tür (KDV2, damga) için sıra KDV1'e göredir. */
export function officeReturnKind(
  kind: string | null | undefined,
): OfficeReturnKind {
  return OFFICE_RETURN_KINDS.find((k) => k === kind) ?? "kdv1";
}

export const QUEUE_STAGES = ["documents", "prepare", "file", "filed"] as const;
export type QueueStage = (typeof QUEUE_STAGES)[number];

export const QUEUE_FILTERS = ["all", "open", "documents", "blocked"] as const;
export type QueueFilter = (typeof QUEUE_FILTERS)[number];

export function parseStage(
  value: string | null | undefined,
): QueueStage | null {
  return QUEUE_STAGES.find((s) => s === value) ?? null;
}

export function parseFilter(value: string | null | undefined): QueueFilter {
  return QUEUE_FILTERS.find((f) => f === value) ?? "all";
}

type Cell = PeriodMatrixCell | undefined;

/**
 * Mükelleften bir şey bekleniyor: istenen ya da gelip işlenmeyen belge,
 * yüklenmemiş banka ekstresi (#568).
 */
export function waitsForDocuments(c: Cell): boolean {
  return !!(
    c &&
    (c.open_document_tasks ||
      c.submitted_documents ||
      c.missing_bank_statements.length)
  );
}

/** Açık engel ya da beyandan önce işlenmesi gereken kayıt (#575). */
export function hasBlockers(c: Cell): boolean {
  const p = c?.pending;
  return !!(
    c?.open_blockers ||
    p?.bank_transactions ||
    p?.expenses ||
    p?.retail_sales
  );
}

/** Dönemin henüz istenmemiş eksik belgeleri. */
export function unrequestedItems(c: Cell) {
  return (c?.missing_items ?? []).filter((i) => !i.requested);
}

function statusOf(c: Cell, kind: OfficeReturnKind) {
  return c?.returns.find((r) => r.kind === kind)?.status;
}

/**
 * Mükellefin bir beyan türünü verip vermediği (#1145). Yükümlülük verisi
 * yok; mükellefin beyan kayıtlarından çıkar:
 * - `yes`: bu dönemde kaydı var ya da bu türün ilk kaydı bu dönemden önce.
 * - `no`: mükellefin başka türlerde kaydı var, bu türde hiç yok: bu beyanı
 *   vermiyor sayılır, sırada ve takvimde görünmez.
 * - `unknown`: hiç kaydı yok ya da dönem bu türün ilk kaydından önce. Son
 *   gün geçse de "gecikti" denmez, nötr görünür.
 */
export type Obligation = "yes" | "no" | "unknown";

export type ReturnKindsRow = {
  return_kinds?: readonly { kind: string; first_period: string }[];
};

export function obligation(
  row: ReturnKindsRow,
  kind: string,
  cell: Cell,
): Obligation {
  if (cell?.returns.some((r) => r.kind === kind)) return "yes";
  const kinds = row.return_kinds ?? [];
  if (kinds.length === 0) return "unknown";
  const k = kinds.find((x) => x.kind === kind);
  if (!k) return "no";
  return cell && cell.period < k.first_period ? "unknown" : "yes";
}

/**
 * Satıra tıklayınca açılacak beyan: seçili tür mükellefin verdiği bir
 * türse o; değilse mükellefin verdiği, verilmemiş ilk tür; o da yoksa
 * verdiği ilk tür; hiç bilinmiyorsa seçili tür.
 */
export function rowReturnKind(
  row: ReturnKindsRow,
  cell: Cell,
  preferred: OfficeReturnKind,
): OfficeReturnKind {
  if (obligation(row, preferred, cell) !== "no") return preferred;
  const filed = OFFICE_RETURN_KINDS.filter(
    (k) => obligation(row, k, cell) === "yes",
  );
  return (
    filed.find((k) => statusOf(cell, k) !== "filed") ?? filed[0] ?? preferred
  );
}

/**
 * Mükellefin bu beyandaki aşaması:
 * - `filed`: verildi.
 * - `file`: hazırlandı, verilecek.
 * - `documents`: beyan taslak ya da başlanmamış ve belge / engel bekliyor.
 * - `prepare`: belgeler tamam, beyan hazırlanacak.
 */
export function stageOf(c: Cell, kind: OfficeReturnKind): QueueStage {
  const status = statusOf(c, kind);
  if (status === "filed") return "filed";
  if (status === "prepared") return "file";
  if (waitsForDocuments(c) || hasBlockers(c) || (c?.missing_documents ?? 0) > 0)
    return "documents";
  return "prepare";
}

export function stageCounts(
  cells: Cell[],
  kind: OfficeReturnKind,
): Record<QueueStage, number> {
  const out: Record<QueueStage, number> = {
    documents: 0,
    prepare: 0,
    file: 0,
    filed: 0,
  };
  for (const c of cells) out[stageOf(c, kind)]++;
  return out;
}

/**
 * Verilmemiş beyanı, engeli olanı ve belge bekleyeni öne alır. Mükellefin
 * vermediği tür (`no`) sayılmaz.
 */
export function urgency(c: Cell, row: ReturnKindsRow = {}): number {
  let n = 0;
  for (const k of OFFICE_RETURN_KINDS)
    if (obligation(row, k, c) !== "no" && statusOf(c, k) !== "filed") n += 4;
  if (hasBlockers(c)) n += 2;
  if (waitsForDocuments(c)) n += 1;
  return n;
}

export type QueueQuery = {
  kind: OfficeReturnKind;
  stage: QueueStage | null;
  filter: QueueFilter;
};

/** Sıranın satırları: aşama ve süzgece uyanlar, tablodaki sırayla. */
export function queueRows<
  T extends ReturnKindsRow & {
    taxpayer_title: string;
    cell?: PeriodMatrixCell;
  },
>(rows: T[], q: QueueQuery): T[] {
  return rows
    .filter((r) => {
      const c = r.cell;
      // Mükellefin vermediği beyanın sırasında yer almaz (#1145).
      if (obligation(r, q.kind, c) === "no") return false;
      if (q.stage && stageOf(c, q.kind) !== q.stage) return false;
      switch (q.filter) {
        case "open":
          return OFFICE_RETURN_KINDS.some(
            (k) => obligation(r, k, c) !== "no" && statusOf(c, k) !== "filed",
          );
        case "documents":
          return waitsForDocuments(c);
        case "blocked":
          return hasBlockers(c);
        default:
          return true;
      }
    })
    .sort(
      (a, b) =>
        urgency(b.cell, b) - urgency(a.cell, a) ||
        a.taxpayer_title.localeCompare(b.taxpayer_title, "tr"),
    );
}

/**
 * Sıradaki komşular. Mükellef sıradan çıktıysa (ör. "Verilecek" aşamasında
 * beyanı verildi) son bilinen yeri (`last`) kullanılır: o yere gelen satır
 * sonraki mükelleftir, böylece "ver → sonraki" kesilmez.
 */
export function queueNeighbors(
  ids: string[],
  current: string,
  last = -1,
): { index: number; total: number; prev: string | null; next: string | null } {
  const total = ids.length;
  const at = ids.indexOf(current);
  if (at >= 0)
    return {
      index: at,
      total,
      prev: ids[at - 1] ?? null,
      next: ids[at + 1] ?? null,
    };
  const slot = Math.max(0, Math.min(last, total));
  return {
    index: -1,
    total,
    prev: ids[slot - 1] ?? null,
    next: ids[slot] ?? null,
  };
}

/** Sıradan gelindiğini taşıyan parametreler (mükellefin beyan ekranında). */
export const QUEUE_PARAM = "queue";
export const QUEUE_FILTER_PARAM = "queue_filter";
/** Ofis tablosunun kendi parametreleri. */
export const STAGE_PARAM = "stage";
export const SHOW_PARAM = "show";
export const QUEUE_KIND_PARAM = "kind";

export type QueueOrigin = { stage: QueueStage | null; filter: QueueFilter };

/** `?queue=` yoksa null: ekran sıradan açılmamış. */
export function parseQueue(params: {
  get(key: string): string | null;
}): QueueOrigin | null {
  const raw = params.get(QUEUE_PARAM);
  if (!raw) return null;
  return {
    stage: parseStage(raw),
    filter: parseFilter(params.get(QUEUE_FILTER_PARAM)),
  };
}

function append(href: string, extra: [string, string | null][]): string {
  const [path, qs = ""] = href.split("?");
  const q = new URLSearchParams(qs);
  for (const [k, v] of extra) if (v) q.set(k, v);
  const out = q.toString();
  return out ? `${path}?${out}` : (path ?? href);
}

/** Sıradan açılan mükellef beyan ekranı: tür, dönem ve sıranın süzgeci. */
export function queueHref(
  slug: string,
  engagement: string,
  kind: string | null | undefined,
  period: string | null | undefined,
  origin: QueueOrigin,
): string {
  return append(taxReturnHref(slug, engagement, kind, period), [
    [QUEUE_PARAM, origin.stage ?? "all"],
    [QUEUE_FILTER_PARAM, origin.filter === "all" ? null : origin.filter],
  ]);
}

/** Ofis beyan tablosu, sıranın aşaması ve süzgeciyle ("Sıraya dön"). */
export function queuePageHref(
  slug: string,
  kind: string | null | undefined,
  period: string | null | undefined,
  origin: QueueOrigin,
): string {
  const k = officeReturnKind(kind);
  return append(routes.tenant.taxReturns(slug), [
    ["period", period ?? null],
    [QUEUE_KIND_PARAM, k === "kdv1" ? null : k],
    [STAGE_PARAM, origin.stage],
    [SHOW_PARAM, origin.filter === "all" ? null : origin.filter],
  ]);
}
