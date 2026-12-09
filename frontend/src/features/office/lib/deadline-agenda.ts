import type { PeriodMatrix } from "../services/periods.service";
import {
  OFFICE_RETURN_KINDS,
  obligation,
  type OfficeReturnKind,
} from "./tax-return-queue";

/**
 * Ofisin beyan takvimi (#1145): bütün mükelleflerin beyan son günleri tek
 * listede. Kaynak ofis matrisi (son altı dönem, sunucunun hesapladığı son
 * günler); burada tarih hesaplanmaz, yalnız gruplanır ve süzülür. Yalnız
 * mükellefin verdiği beyan türleri (`obligation`) izlenir: kaydı olmayan
 * tür için gecikme gösterilmez.
 */

export type AgendaStatus =
  "filed" | "prepared" | "draft" | "not_started" | "unknown";

export const AGENDA_GROUPS = [
  "overdue",
  "today",
  "week",
  "later",
  "filed",
] as const;
export type AgendaGroup = (typeof AGENDA_GROUPS)[number];

export type AgendaItem = {
  id: string;
  engagement: string;
  taxpayer: string;
  taxId: string;
  kind: OfficeReturnKind;
  period: string;
  /** Son gün (YYYY-MM-DD), sunucudan. */
  due: string;
  rolled: boolean;
  status: AgendaStatus;
  payable: string | null;
  /** Son güne kalan gün (bugün 0, geçtiyse eksi), ofis saatiyle. */
  daysLeft: number;
  group: AgendaGroup;
};

function dayNumber(date: string): number {
  return Math.round(Date.parse(`${date}T00:00:00Z`) / 86_400_000);
}

/** `a`dan `b`ye gün (iki takvim günü, YYYY-MM-DD). */
export function daysBetween(a: string, b: string): number {
  return dayNumber(b) - dayNumber(a);
}

/** Bugünden haftanın son gününe (Pazar) kalan gün; Pazar'sa 0. */
export function daysToWeekEnd(today: string): number {
  const dow = new Date(`${today}T00:00:00Z`).getUTCDay(); // 0 = Pazar
  return (7 - dow) % 7;
}

function groupOf(
  status: AgendaStatus,
  left: number,
  weekEnd: number,
): AgendaGroup {
  if (status === "filed") return "filed";
  if (left < 0) return "overdue";
  if (left === 0) return "today";
  if (left <= weekEnd) return "week";
  return "later";
}

/** Hücresi olmayan dönem için boş hücre (yalnız `obligation` okur). */
const EMPTY_CELL = {
  period: "",
  returns: [],
} as unknown as PeriodMatrix["items"][number]["cells"][number];

/**
 * Matrisin bütün (mükellef × dönem × beyan) son günleri. Mükellefin
 * vermediği tür (`no`) yer almaz; yükümlülüğü bilinmeyen tür (`unknown`)
 * yalnız son günü gelmemişse, nötr durumla yer alır (geçmişi için bir şey
 * söylenemez).
 */
export function agendaItems(matrix: PeriodMatrix, today: string): AgendaItem[] {
  const weekEnd = daysToWeekEnd(today);
  const due = new Map<string, { date: string; rolled: boolean }>();
  for (const d of matrix.deadlines)
    due.set(`${d.period}:${d.kind}`, {
      date: d.due_date,
      rolled: d.rolled_forward,
    });
  const out: AgendaItem[] = [];
  for (const row of matrix.items) {
    for (const period of matrix.periods) {
      const cell = row.cells.find((c) => c.period === period);
      for (const kind of OFFICE_RETURN_KINDS) {
        const d = due.get(`${period}:${kind}`);
        if (!d) continue;
        const ob = obligation(
          row,
          kind,
          cell ?? {
            ...EMPTY_CELL,
            period,
          },
        );
        if (ob === "no") continue;
        const left = daysBetween(today, d.date);
        const ret = cell?.returns.find((r) => r.kind === kind);
        let status: AgendaStatus = ret
          ? (ret.status as AgendaStatus)
          : "not_started";
        if (ob === "unknown") {
          if (left < 0) continue;
          status = "unknown";
        }
        out.push({
          id: `${row.engagement_uuid}:${kind}:${period}`,
          engagement: row.engagement_uuid,
          taxpayer: row.taxpayer_title,
          taxId: row.taxpayer_tax_id,
          kind,
          period,
          due: d.date,
          rolled: d.rolled,
          status,
          payable:
            ret?.payable_amount && ret.status !== "draft"
              ? ret.payable_amount
              : null,
          daysLeft: left,
          group: groupOf(status, left, weekEnd),
        });
      }
    }
  }
  return out;
}

export const AGENDA_STATUS_FILTERS = [
  "open",
  "late",
  "filed",
  "unknown",
  "all",
] as const;
export type AgendaStatusFilter = (typeof AGENDA_STATUS_FILTERS)[number];
export type AgendaKindFilter = "all" | OfficeReturnKind;
export const AGENDA_SORTS = ["due", "taxpayer"] as const;
export type AgendaSort = (typeof AGENDA_SORTS)[number];

export type AgendaQuery = {
  search: string;
  kind: AgendaKindFilter;
  status: AgendaStatusFilter;
  sort: AgendaSort;
};

export function parseAgendaStatus(v: string | null): AgendaStatusFilter {
  return AGENDA_STATUS_FILTERS.find((s) => s === v) ?? "open";
}

export function parseAgendaKind(v: string | null): AgendaKindFilter {
  return OFFICE_RETURN_KINDS.find((k) => k === v) ?? "all";
}

export function parseAgendaSort(v: string | null): AgendaSort {
  return AGENDA_SORTS.find((s) => s === v) ?? "due";
}

/** Türkçe büyük/küçük harf ve aksan farkını yok sayan arama metni. */
function fold(s: string): string {
  return s
    .toLocaleLowerCase("tr-TR")
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/ı/g, "i");
}

function matchesStatus(i: AgendaItem, f: AgendaStatusFilter): boolean {
  switch (f) {
    case "open":
      return i.status !== "filed";
    case "late":
      return i.group === "overdue";
    case "filed":
      return i.status === "filed";
    case "unknown":
      return i.status === "unknown";
    default:
      return true;
  }
}

/** Süzülmüş ve sıralanmış takvim satırları. */
export function filterAgenda(
  items: AgendaItem[],
  q: AgendaQuery,
): AgendaItem[] {
  const needle = fold(q.search.trim());
  const byDue = (a: AgendaItem, b: AgendaItem) =>
    a.due.localeCompare(b.due) ||
    a.taxpayer.localeCompare(b.taxpayer, "tr") ||
    OFFICE_RETURN_KINDS.indexOf(a.kind) - OFFICE_RETURN_KINDS.indexOf(b.kind);
  const byTaxpayer = (a: AgendaItem, b: AgendaItem) =>
    a.taxpayer.localeCompare(b.taxpayer, "tr") || byDue(a, b);
  return items
    .filter(
      (i) =>
        (q.kind === "all" || i.kind === q.kind) &&
        matchesStatus(i, q.status) &&
        (!needle ||
          fold(i.taxpayer).includes(needle) ||
          i.taxId.includes(needle)),
    )
    .sort(q.sort === "taxpayer" ? byTaxpayer : byDue);
}

/** Gruplar ekrandaki sırayla; boş grup yer almaz. Sıra korunur. */
export function groupAgenda(
  items: AgendaItem[],
): { group: AgendaGroup; items: AgendaItem[] }[] {
  const by = new Map<AgendaGroup, AgendaItem[]>();
  for (const i of items) {
    const list = by.get(i.group);
    if (list) list.push(i);
    else by.set(i.group, [i]);
  }
  return AGENDA_GROUPS.flatMap((group) => {
    const list = by.get(group);
    return list ? [{ group, items: list }] : [];
  });
}

type T = (key: string, vars?: Record<string, string | number>) => string;

/**
 * Takvimin Excel'i: ekrandaki (süzülmüş, sıralı) satırlar. Son gün ve
 * ödenecek tutar hücrede sayı / tarih metni olarak kalır.
 */
export function agendaSheet(items: AgendaItem[], t: T): (string | number)[][] {
  const head = [
    t("office.col_taxpayer"),
    t("office.tax_returns.office.col_tax_id"),
    t("office.tax_returns.calendar.col_kind"),
    t("office.tax_returns.calendar.col_period"),
    t("office.tax_returns.calendar.col_due"),
    t("office.tax_returns.calendar.col_days"),
    t("office.tax_returns.calendar.col_status"),
    t("office.tax_returns.office.col_payable"),
  ];
  return [
    head,
    ...items.map((i) => [
      i.taxpayer,
      i.taxId,
      t(`office.tax_returns.kind_${i.kind}`),
      i.period,
      i.due,
      i.status === "filed" ? "" : i.daysLeft,
      agendaStatusLabel(i, t),
      i.payable ? Number(i.payable) : "",
    ]),
  ];
}

export function agendaStatusLabel(i: AgendaItem, t: T): string {
  if (i.status === "unknown") return t("office.tax_returns.office.no_record");
  const base =
    i.status === "not_started"
      ? t("office.tax_returns.office.not_started")
      : t(`office.tax_returns.status_${i.status}`);
  return i.group === "overdue"
    ? `${base} (${t("office.tax_returns.office.late")})`
    : base;
}
