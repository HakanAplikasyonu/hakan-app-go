import type {
  DeadlineKind,
  OfficeDeadline,
} from "../services/deadlines.service";
import {
  assigneeNames,
  matchesAssignee,
  type AssigneeFilter,
  type AssigneeRef,
} from "./assignee-filter";

/**
 * Ofisin beyan takvimi (#1145, denetim 48-49): bütün mükelleflerin beyan
 * son günleri tek listede. Kaynak `GET /v1/tenant/deadlines`: son günü,
 * durumu ve yükümlülüğü sunucu hesaplar (aylık beyanlar ve geçici vergi);
 * burada tarih hesaplanmaz, yalnız gruplanır ve süzülür. Mükellefin
 * vermediği tür sunucudan gelmez; yükümlülüğü bilinmeyen tür için gecikme
 * gösterilmez.
 */

/** Takvimdeki beyan türleri, ekrandaki sırayla. */
export const DEADLINE_KINDS = [
  "kdv1",
  "kdv2",
  "muhsgk",
  "damga",
  "babs",
  "gecici",
] as const satisfies readonly DeadlineKind[];

/** İleriye bakan pencere (gün). */
export const AGENDA_WINDOWS = [30, 60, 90] as const;
export type AgendaWindow = (typeof AGENDA_WINDOWS)[number];
/** Gecikmiş beyanlar için geriye bakılan gün (pencere en çok 200 gün). */
export const OVERDUE_LOOKBACK_DAYS = 90;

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
  kind: DeadlineKind;
  period: string;
  /** Son gün (YYYY-MM-DD), sunucudan. */
  due: string;
  rolled: boolean;
  status: AgendaStatus;
  payable: string | null;
  /** Son güne kalan gün (bugün 0, geçtiyse eksi), ofis saatiyle. */
  daysLeft: number;
  group: AgendaGroup;
  assignees: AssigneeRef[];
};

function dayNumber(date: string): number {
  return Math.round(Date.parse(`${date}T00:00:00Z`) / 86_400_000);
}

/** `a`dan `b`ye gün (iki takvim günü, YYYY-MM-DD). */
export function daysBetween(a: string, b: string): number {
  return dayNumber(b) - dayNumber(a);
}

/** `date` (YYYY-MM-DD) gününe `n` gün ekler. */
export function addDays(date: string, n: number): string {
  return new Date((dayNumber(date) + n) * 86_400_000)
    .toISOString()
    .slice(0, 10);
}

/** Bugünden haftanın son gününe (Pazar) kalan gün; Pazar'sa 0. */
export function daysToWeekEnd(today: string): number {
  const dow = new Date(`${today}T00:00:00Z`).getUTCDay(); // 0 = Pazar
  return (7 - dow) % 7;
}

export function parseAgendaWindow(v: string | null): AgendaWindow {
  return AGENDA_WINDOWS.find((w) => String(w) === v) ?? 30;
}

/**
 * Sunucudan istenen pencere: geriye `OVERDUE_LOOKBACK_DAYS` (gecikmiş,
 * verilmemiş beyanlar), ileriye `days` gün.
 */
export function agendaRange(
  today: string,
  days: AgendaWindow,
): { from: string; to: string } {
  return {
    from: addDays(today, -OVERDUE_LOOKBACK_DAYS),
    to: addDays(today, days),
  };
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

function statusOf(d: OfficeDeadline): AgendaStatus {
  if (d.status === "filed") return "filed";
  if (d.status === "unknown") return "unknown";
  if (d.return_status === "prepared" || d.return_status === "draft")
    return d.return_status;
  return "not_started";
}

/**
 * Sunucunun satırları takvim satırına: durum, kalan gün ve grup ofis
 * saatindeki bugüne göre. Yükümlülüğü bilinmeyen, son günü geçmiş satır
 * (sunucu zaten vermez) yer almaz.
 */
export function deadlineItems(
  rows: readonly OfficeDeadline[],
  today: string,
): AgendaItem[] {
  const weekEnd = daysToWeekEnd(today);
  const out: AgendaItem[] = [];
  for (const d of rows) {
    const status = statusOf(d);
    const left = daysBetween(today, d.due_date);
    if (status === "unknown" && left < 0) continue;
    out.push({
      id: `${d.engagement_uuid}:${d.kind}:${d.period}`,
      engagement: d.engagement_uuid,
      taxpayer: d.taxpayer_title,
      taxId: d.taxpayer_tax_id,
      kind: d.kind,
      period: d.period,
      due: d.due_date,
      rolled: d.rolled_forward,
      status,
      payable: d.payable_amount ?? null,
      daysLeft: left,
      group: groupOf(status, left, weekEnd),
      assignees: d.assignees ?? [],
    });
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
export type AgendaKindFilter = "all" | DeadlineKind;
export const AGENDA_SORTS = ["due", "taxpayer"] as const;
export type AgendaSort = (typeof AGENDA_SORTS)[number];

export type AgendaQuery = {
  search: string;
  kind: AgendaKindFilter;
  status: AgendaStatusFilter;
  sort: AgendaSort;
  assignee?: AssigneeFilter;
  /** Oturumdaki kullanıcının uuid'si ("bana atanmış" için). */
  self?: string | null;
};

export function parseAgendaStatus(v: string | null): AgendaStatusFilter {
  return AGENDA_STATUS_FILTERS.find((s) => s === v) ?? "open";
}

export function parseAgendaKind(v: string | null): AgendaKindFilter {
  return DEADLINE_KINDS.find((k) => k === v) ?? "all";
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

const kindOrder = (k: DeadlineKind) =>
  (DEADLINE_KINDS as readonly string[]).indexOf(k);

/** Süzülmüş ve sıralanmış takvim satırları. */
export function filterAgenda(
  items: AgendaItem[],
  q: AgendaQuery,
): AgendaItem[] {
  const needle = fold(q.search.trim());
  const assignee = q.assignee ?? "all";
  const byDue = (a: AgendaItem, b: AgendaItem) =>
    a.due.localeCompare(b.due) ||
    a.taxpayer.localeCompare(b.taxpayer, "tr") ||
    kindOrder(a.kind) - kindOrder(b.kind);
  const byTaxpayer = (a: AgendaItem, b: AgendaItem) =>
    a.taxpayer.localeCompare(b.taxpayer, "tr") || byDue(a, b);
  return items
    .filter(
      (i) =>
        (q.kind === "all" || i.kind === q.kind) &&
        matchesStatus(i, q.status) &&
        matchesAssignee(i.assignees, assignee, q.self) &&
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

/** Türlerin satır sayısı (tür çipleri için), ekrandaki sırayla. */
export function kindCounts(
  items: AgendaItem[],
): { kind: DeadlineKind; count: number }[] {
  const n = new Map<DeadlineKind, number>();
  for (const i of items) n.set(i.kind, (n.get(i.kind) ?? 0) + 1);
  return DEADLINE_KINDS.flatMap((kind) => {
    const count = n.get(kind);
    return count ? [{ kind, count }] : [];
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
    t("office.tax_returns.calendar.col_assignees"),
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
      assigneeNames(i.assignees),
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
