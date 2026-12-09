"use client";

import { Download, Search } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Fragment, useMemo, useState } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/error-state";
import { StatusPill, type StatusTone } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useOfficeMatrix } from "../hooks/use-office-data";
import {
  agendaItems,
  agendaSheet,
  agendaStatusLabel,
  AGENDA_SORTS,
  AGENDA_STATUS_FILTERS,
  filterAgenda,
  groupAgenda,
  parseAgendaKind,
  parseAgendaSort,
  parseAgendaStatus,
  type AgendaItem,
  type AgendaKindFilter,
  type AgendaSort,
  type AgendaStatusFilter,
} from "../lib/deadline-agenda";
import { downloadSheet } from "../lib/download-sheet";
import { taxReturnHref } from "../lib/related-href";
import { OFFICE_RETURN_KINDS } from "../lib/tax-return-queue";
import { dayLabel, todayInOffice, usePeriodText } from "../period";
import { FilterSelect, Money } from "./office-ui";

/** Takvimin adresteki süzgeçleri (geri / ileri tuşu korur). */
const SEARCH_PARAM = "q";
const KIND_PARAM = "ckind";
const STATUS_PARAM = "cstatus";
const SORT_PARAM = "csort";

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
  return (
    <li>
      <Link
        href={taxReturnHref(slug, item.engagement, item.kind, item.period)}
        data-testid="deadline-agenda-item"
        data-kind={item.kind}
        data-status={item.status}
        className="hover:bg-surface-2 focus-visible:ring-ring grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 rounded-md px-3 py-2 text-sm focus-visible:ring-2 focus-visible:outline-none sm:grid-cols-[minmax(0,2fr)_6rem_8rem_minmax(0,1.4fr)_auto]"
      >
        <span className="flex min-w-0 flex-col">
          <span className="truncate font-medium">{item.taxpayer}</span>
          <span className="text-muted-foreground text-xs tabular-nums">
            {item.taxId}
          </span>
        </span>
        <span className="font-medium">
          {t(`office.tax_returns.kind_${item.kind}`)}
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
 * Beyan takvimi (#1145): ofisin bütün mükelleflerinin beyan son günleri,
 * "Gecikmiş / Bugün / Bu hafta / Sonra / Verildi" gruplarında. Mükellef
 * araması, beyan türü ve durum süzgeci, sıralama ve Excel çıktısı. Bugün ve
 * son günler ofis saatiyle (Europe/Istanbul), son günler sunucudan.
 */
export function OfficeDeadlineAgenda() {
  const { t, locale } = useLocale();
  const matrix = useOfficeMatrix();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const kind = parseAgendaKind(params.get(KIND_PARAM));
  const status = parseAgendaStatus(params.get(STATUS_PARAM));
  const sort = parseAgendaSort(params.get(SORT_PARAM));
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
  const all = useMemo(
    () => (matrix.data ? agendaItems(matrix.data, today) : []),
    [matrix.data, today],
  );
  const items = useMemo(
    () => filterAgenda(all, { search, kind, status, sort }),
    [all, search, kind, status, sort],
  );
  const groups = useMemo(() => groupAgenda(items), [items]);
  const lateCount = useMemo(
    () => all.filter((i) => i.group === "overdue").length,
    [all],
  );

  if (matrix.isError)
    return (
      <ErrorState
        title={t("office.load_failed")}
        onRetry={() => void matrix.refetch()}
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
          {matrix.data && lateCount > 0 ? (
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
        <FilterSelect<AgendaKindFilter>
          label={t("office.tax_returns.office.kind_filter")}
          value={kind}
          onChange={(v) => setQuery({ [KIND_PARAM]: v === "all" ? null : v })}
          options={[
            {
              value: "all",
              label: t("office.tax_returns.calendar.kind_all"),
            },
            ...OFFICE_RETURN_KINDS.map((k) => ({
              value: k,
              label: t(`office.tax_returns.kind_${k}`),
            })),
          ]}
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
          disabled={!matrix.data || items.length === 0}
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
        {matrix.data ? (
          <span className="text-muted-foreground text-xs" role="status">
            {t("office.tax_returns.calendar.count", { count: items.length })}
          </span>
        ) : null}
      </div>
      {matrix.isLoading ? (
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
