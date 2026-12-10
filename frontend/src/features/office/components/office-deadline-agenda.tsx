"use client";

import { Download, Search } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Fragment, useMemo, useState } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/error-state";
import { StatusPill, type StatusTone } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { FilterChip } from "@/components/ui/filter-chip";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useAuth } from "@/providers/auth-provider";
import { useLocale } from "@/providers/locale-provider";

import { useOfficeDeadlines } from "../hooks/use-office-data";
import {
  ASSIGNEE_PARAM,
  assigneeNames,
  assigneeOptions,
  parseAssigneeFilter,
} from "../lib/assignee-filter";
import {
  agendaRange,
  agendaSheet,
  agendaStatusLabel,
  AGENDA_SORTS,
  AGENDA_STATUS_FILTERS,
  AGENDA_WINDOWS,
  deadlineItems,
  filterAgenda,
  groupAgenda,
  kindCounts,
  parseAgendaKind,
  parseAgendaSort,
  parseAgendaStatus,
  parseAgendaWindow,
  type AgendaItem,
  type AgendaSort,
  type AgendaStatusFilter,
  type AgendaWindow,
} from "../lib/deadline-agenda";
import { downloadSheet } from "../lib/download-sheet";
import { taxReturnHref } from "../lib/related-href";
import { dayLabel, todayInOffice, usePeriodText } from "../period";
import { FilterSelect, Money } from "./office-ui";

/** Takvimin adresteki süzgeçleri (geri / ileri tuşu korur). */
const SEARCH_PARAM = "q";
const KIND_PARAM = "ckind";
const STATUS_PARAM = "cstatus";
const SORT_PARAM = "csort";
const WINDOW_PARAM = "cdays";

/** Bir grupta ilk çizilen satır sayısı; "daha fazla" ile artar. */
const PAGE = 100;

const statusTone: Record<AgendaItem["status"], StatusTone> = {
  filed: "ok",
  prepared: "info",
  draft: "warn",
  not_started: "neutral",
  unknown: "neutral",
};

function DaysLeft({ item }: { item: AgendaItem }) {
  const { t } = useLocale();
  if (item.status === "filed") return null;
  const left = item.daysLeft;
  return (
    <span
      className={cn(
        "text-xs",
        item.group === "overdue"
          ? "text-status-blocking"
          : left <= 3
            ? "text-status-warning"
            : "text-muted-foreground",
      )}
    >
      {left < 0
        ? item.status === "unknown"
          ? ""
          : t("office.tax_returns.office.due_passed", { count: -left })
        : left === 0
          ? t("office.tax_returns.office.due_today")
          : t("office.tax_returns.office.due_left", { count: left })}
    </span>
  );
}

function AgendaRow({ item, showDue }: { item: AgendaItem; showDue: boolean }) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const periodText = usePeriodText();
  const late = item.group === "overdue";
  const staff = assigneeNames(item.assignees);
  return (
    <li>
      <Link
        href={taxReturnHref(slug, item.engagement, item.kind, item.period)}
        data-testid="deadline-agenda-item"
        data-kind={item.kind}
        data-status={item.status}
        className="hover:bg-surface-2 focus-visible:ring-ring grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 rounded-md px-3 py-2 text-sm focus-visible:ring-2 focus-visible:outline-none sm:grid-cols-[minmax(0,2fr)_7rem_8rem_minmax(0,1.4fr)_auto]"
      >
        <span className="flex min-w-0 flex-col">
          <span className="truncate font-medium">{item.taxpayer}</span>
          <span className="text-muted-foreground truncate text-xs tabular-nums">
            {item.taxId}
            {staff ? ` · ${staff}` : ""}
          </span>
        </span>
        <span>
          <span
            className="border-line bg-surface-2 inline-flex rounded-md border px-1.5 py-0.5 text-xs font-medium"
            data-testid="deadline-agenda-kind"
          >
            {t(`office.tax_returns.kind_${item.kind}`)}
          </span>
        </span>
        <span className="text-muted-foreground text-xs capitalize">
          {periodText(item.period)}
          {showDue ? (
            <>
              {" · "}
              {dayLabel(item.due, locale, { day: "numeric", month: "short" })}
            </>
          ) : null}
        </span>
        <span className="flex flex-wrap items-center gap-1.5">
          <StatusPill tone={late ? "danger" : statusTone[item.status]}>
            {item.status === "unknown"
              ? t("office.tax_returns.office.no_record")
              : item.status === "not_started"
                ? t("office.tax_returns.office.not_started")
                : t(`office.tax_returns.status_${item.status}`)}
          </StatusPill>
          {late ? (
            <span className="text-text-2 text-xs font-medium">
              {t("office.tax_returns.office.late")}
            </span>
          ) : null}
          {item.payable ? (
            <Money value={item.payable} className="text-xs" />
          ) : null}
        </span>
        <span className="text-end">
          <DaysLeft item={item} />
          <span className="sr-only">{agendaStatusLabel(item, t)}</span>
        </span>
      </Link>
    </li>
  );
}

/** Sona göre sıralıyken satırlar gün gün; mükellefe göreyse düz liste. */
function GroupBody({ items, sort }: { items: AgendaItem[]; sort: AgendaSort }) {
  const { t, locale } = useLocale();
  const [shown, setShown] = useState(PAGE);
  const visible = items.slice(0, shown);
  const rest = items.length - visible.length;
  let days: { due: string; rolled: boolean; items: AgendaItem[] }[] | null =
    null;
  if (sort === "due") {
    days = [];
    for (const i of visible) {
      const last = days[days.length - 1];
      if (last && last.due === i.due) last.items.push(i);
      else days.push({ due: i.due, rolled: i.rolled, items: [i] });
    }
  }
  return (
    <>
      {days ? (
        days.map((d) => (
          <Fragment key={d.due}>
            <h4 className="text-text-2 mt-2 flex flex-wrap items-baseline gap-x-2 px-3 text-xs font-semibold capitalize">
              {dayLabel(d.due, locale, {
                weekday: "long",
                day: "numeric",
                month: "long",
                year: "numeric",
              })}
              {d.rolled ? (
                <span className="text-muted-foreground font-normal normal-case">
                  {t("office.tax_returns.office.due_rolled")}
                </span>
              ) : null}
            </h4>
            <ul className="divide-line divide-y">
              {d.items.map((i) => (
                <AgendaRow key={i.id} item={i} showDue={false} />
              ))}
            </ul>
          </Fragment>
        ))
      ) : (
        <ul className="divide-line divide-y">
          {visible.map((i) => (
            <AgendaRow key={i.id} item={i} showDue />
          ))}
        </ul>
      )}
      {rest > 0 ? (
        <Button
          size="sm"
          variant="link"
          className="mt-1 px-3"
          onClick={() => setShown((n) => n + PAGE)}
        >
          {t("office.tax_returns.calendar.show_more", {
            count: Math.min(rest, PAGE),
          })}
        </Button>
      ) : null}
    </>
  );
}

/**
 * Beyan takvimi (#1145, denetim 48-49): ofisin bütün mükelleflerinin
 * önümüzdeki 30 / 60 / 90 gündeki (ve geçmiş, verilmemiş) beyan son günleri,
 * "Gecikmiş / Bugün / Bu hafta / Sonra / Verildi" gruplarında, gün gün.
 * Aylık beyanlar ve geçici vergi; son günleri sunucu hesaplar
 * (`GET /v1/tenant/deadlines`). Mükellef araması, beyan türü, durum ve
 * sorumlu süzgeci, sıralama ve Excel çıktısı; süzgeçler adreste.
 */
export function OfficeDeadlineAgenda() {
  const { t, locale } = useLocale();
  const { user } = useAuth();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const kind = parseAgendaKind(params.get(KIND_PARAM));
  const status = parseAgendaStatus(params.get(STATUS_PARAM));
  const sort = parseAgendaSort(params.get(SORT_PARAM));
  const days = parseAgendaWindow(params.get(WINDOW_PARAM));
  const assignee = parseAssigneeFilter(params.get(ASSIGNEE_PARAM));
  // Arama yazarken adres her tuşta değişmesin: yerel durum, adrese de yazılır.
  const [search, setSearch] = useState(params.get(SEARCH_PARAM) ?? "");
  const setQuery = (patch: Record<string, string | null>) => {
    const next = new URLSearchParams(params.toString());
    for (const [k, v] of Object.entries(patch)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    const qs = next.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };

  const today = todayInOffice();
  const range = useMemo(() => agendaRange(today, days), [today, days]);
  const deadlines = useOfficeDeadlines(range);
  const all = useMemo(
    () => (deadlines.data ? deadlineItems(deadlines.data.items, today) : []),
    [deadlines.data, today],
  );
  const members = useMemo(
    () => assigneeOptions(deadlines.data?.items ?? []),
    [deadlines.data],
  );
  const self = user?.uuid ?? null;
  // Tür çipleri: tür dışındaki süzgeçlerle kalan satırlar, türe göre.
  const beforeKind = useMemo(
    () =>
      filterAgenda(all, { search, kind: "all", status, sort, assignee, self }),
    [all, search, status, sort, assignee, self],
  );
  const items = useMemo(
    () =>
      kind === "all" ? beforeKind : beforeKind.filter((i) => i.kind === kind),
    [beforeKind, kind],
  );
  const kinds = useMemo(() => kindCounts(beforeKind), [beforeKind]);
  const groups = useMemo(() => groupAgenda(items), [items]);
  const lateCount = useMemo(
    () => all.filter((i) => i.group === "overdue").length,
    [all],
  );

  if (deadlines.isError)
    return (
      <ErrorState
        title={t("office.load_failed")}
        onRetry={() => void deadlines.refetch()}
      />
    );

  return (
    <section
      aria-labelledby="deadline-agenda-title"
      className="space-y-3"
      data-testid="deadline-agenda"
    >
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2
          id="deadline-agenda-title"
          className="font-display text-lg font-bold"
        >
          {t("office.tax_returns.calendar.title")}
        </h2>
        <p className="text-text-2 text-xs capitalize">
          {t("office.tax_returns.calendar.today", {
            date: dayLabel(today, locale, {
              weekday: "long",
              day: "numeric",
              month: "long",
            }),
          })}
          {deadlines.data && lateCount > 0 ? (
            <span className="text-status-blocking ms-2 normal-case">
              {t("office.tax_returns.calendar.late_count", {
                count: lateCount,
              })}
            </span>
          ) : null}
        </p>
      </div>
      <p className="text-muted-foreground text-xs">
        {t("office.tax_returns.calendar.description")}
      </p>
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <div className="relative flex items-center">
          <Search
            className="text-muted-foreground pointer-events-none absolute start-2.5 size-4"
            aria-hidden
          />
          <Input
            type="search"
            aria-label={t("office.tax_returns.calendar.search")}
            value={search}
            data-testid="deadline-agenda-search"
            placeholder={t("office.tax_returns.calendar.search")}
            className="h-9 w-56 ps-8"
            onChange={(e) => setSearch(e.target.value)}
            onBlur={() => setQuery({ [SEARCH_PARAM]: search.trim() || null })}
          />
        </div>
        <FilterSelect<`${AgendaWindow}`>
          label={t("office.tax_returns.calendar.window")}
          value={`${days}`}
          onChange={(v) => setQuery({ [WINDOW_PARAM]: v === "30" ? null : v })}
          options={AGENDA_WINDOWS.map((w) => ({
            value: `${w}` as const,
            label: t("office.tax_returns.calendar.window_days", { count: w }),
          }))}
        />
        <FilterSelect<AgendaStatusFilter>
          label={t("office.tax_returns.calendar.status")}
          value={status}
          onChange={(v) =>
            setQuery({ [STATUS_PARAM]: v === "open" ? null : v })
          }
          options={AGENDA_STATUS_FILTERS.map((s) => ({
            value: s,
            label: t(`office.tax_returns.calendar.status_${s}`),
          }))}
        />
        <FilterSelect<string>
          label={t("office.assignee_filter")}
          value={assignee}
          onChange={(v) =>
            setQuery({ [ASSIGNEE_PARAM]: v === "all" ? null : v })
          }
          options={[
            { value: "all", label: t("office.assignee_all") },
            { value: "me", label: t("office.assignee_me") },
            { value: "none", label: t("office.unassigned") },
            ...members.map((m) => ({ value: m.user_uuid, label: m.name })),
            // Adresteki üye bu pencerede yoksa da seçili görünsün.
            ...(assignee !== "all" &&
            assignee !== "me" &&
            assignee !== "none" &&
            !members.some((m) => m.user_uuid === assignee)
              ? [{ value: assignee, label: t("office.assignee_other") }]
              : []),
          ]}
        />
        <FilterSelect<AgendaSort>
          label={t("office.tax_returns.calendar.sort")}
          value={sort}
          onChange={(v) => setQuery({ [SORT_PARAM]: v === "due" ? null : v })}
          options={AGENDA_SORTS.map((s) => ({
            value: s,
            label: t(`office.tax_returns.calendar.sort_${s}`),
          }))}
        />
        <Button
          size="sm"
          variant="outline"
          disabled={!deadlines.data || items.length === 0}
          data-testid="deadline-agenda-export"
          onClick={() =>
            void downloadSheet(
              agendaSheet(items, t),
              `beyan-takvimi_${today}.xlsx`,
              t("office.tax_returns.calendar.title"),
            ).catch(() => toast.error(t("office.tax_returns.export_failed")))
          }
        >
          <Download className="size-4" aria-hidden />
          {t("office.tax_returns.export")}
        </Button>
        {deadlines.data ? (
          <span
            className="text-muted-foreground text-xs"
            role="status"
            data-testid="deadline-agenda-count"
          >
            {t("office.tax_returns.calendar.count", { count: items.length })}
          </span>
        ) : null}
      </div>
      {/* Tür çipleri: Türkçe adlar ve satır sayısı; biri seçiliyken yalnız o tür. */}
      <div
        role="group"
        aria-label={t("office.tax_returns.office.kind_filter")}
        className="flex flex-wrap items-center gap-2"
        data-testid="deadline-agenda-kinds"
      >
        <FilterChip
          pressed={kind === "all"}
          data-testid="deadline-agenda-kind-all"
          onPressedChange={() => setQuery({ [KIND_PARAM]: null })}
        >
          {t("office.tax_returns.calendar.kind_all")}
          <span className="tabular-nums"> · {beforeKind.length}</span>
        </FilterChip>
        {kinds.map(({ kind: k, count }) => (
          <FilterChip
            key={k}
            pressed={kind === k}
            data-testid={`deadline-agenda-kind-${k}`}
            onPressedChange={() =>
              setQuery({ [KIND_PARAM]: kind === k ? null : k })
            }
          >
            {t(`office.tax_returns.kind_${k}`)}
            <span className="tabular-nums"> · {count}</span>
          </FilterChip>
        ))}
      </div>
      {deadlines.data?.truncated ? (
        <p className="text-status-warning text-xs" role="note">
          {t("office.tax_returns.calendar.truncated")}
        </p>
      ) : null}
      {deadlines.isLoading ? (
        <Skeleton className="h-64 w-full rounded-lg" />
      ) : groups.length === 0 ? (
        <p className="text-muted-foreground border-line rounded-xl border border-dashed px-6 py-10 text-center text-sm">
          {t("office.tax_returns.calendar.empty")}
        </p>
      ) : (
        groups.map((g) => (
          <section
            key={g.group}
            aria-labelledby={`deadline-agenda-${g.group}`}
            data-testid={`deadline-agenda-group-${g.group}`}
            className="bg-surface border-line rounded-xl border p-2 md:p-3"
          >
            <h3
              id={`deadline-agenda-${g.group}`}
              className={cn(
                "flex items-baseline gap-2 px-3 pt-1 text-sm font-bold",
                g.group === "overdue" && "text-status-blocking",
              )}
            >
              {t(`office.tax_returns.calendar.group_${g.group}`)}
              <span className="text-muted-foreground text-xs font-normal tabular-nums">
                {g.items.length}
              </span>
            </h3>
            <GroupBody items={g.items} sort={sort} />
          </section>
        ))
      )}
    </section>
  );
}
