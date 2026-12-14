"use client";

import { ArrowRight, ChevronDown } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";
import { useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Permission } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useAuth } from "@/providers/auth-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  useOfficeDashboard,
  useOfficeVATForecast,
  usePeriodMatrixAt,
  useReviewPeriodTotals,
} from "../hooks/use-office-data";
import { cellAt } from "../lib/command";
import { formatMoney } from "../lib/decimal";
import { feedHref } from "../lib/feed-href";
import { groupFeed, type FeedGroup } from "../lib/feed-groups";
import { greetingKey } from "../lib/greeting";
import { todayPriorities } from "../lib/today-priorities";
import {
  dayLabel,
  daysUntil,
  dueDateOf,
  monthName,
  useOfficePeriod,
  usePeriodText,
} from "../period";
import type { OfficeDashboardUpload } from "../services/dashboard.service";
import { OfflineAgentsCard } from "./agents-page";
import { BankCoverageGrid } from "./bank-coverage-grid";
import { Money } from "./office-ui";
import { TodayPriorities, usePriorityInput } from "./today-priorities";

/** "Bugün olanlar"da en çok satır (toplanmış). */
const FEED_ROWS = 6;

const feedKey: Record<OfficeDashboardUpload["kind"], string> = {
  receipt: "office.home.feed_receipt",
  invoice: "office.home.feed_invoice",
  document: "office.home.feed_document",
};

/** Mükellefler listesinin "Dikkat ister" süzgeci (taxpayers-page). */
const ATTENTION_QUERY = "dikkat=1";

function FeedRow({
  g,
  slug,
}: {
  g: FeedGroup<OfficeDashboardUpload>;
  slug: string;
}) {
  const { t, locale } = useLocale();
  const u = g.latest;
  const time = new Intl.DateTimeFormat(locale === "tr" ? "tr-TR" : "en-GB", {
    timeZone: "Europe/Istanbul",
    hour: "2-digit",
    minute: "2-digit",
  }).format(new Date(u.created_at));
  const href = feedHref(slug, u);
  const text =
    g.count > 1
      ? t(`${feedKey[u.kind]}_many`, { name: u.taxpayer_title, count: g.count })
      : t(feedKey[u.kind], { name: u.taxpayer_title });
  const body = (
    <>
      <span
        aria-hidden
        className={cn(
          "size-2 shrink-0 rounded-full",
          g.failed ? "bg-status-blocking" : "bg-text-3",
        )}
      />
      <span className="line-clamp-2 min-w-0 flex-1 md:truncate">
        {text}
        {g.failed ? (
          <span className="text-danger">
            {" · "}
            {t("office.home.feed_failed")}
          </span>
        ) : null}
      </span>
      <time
        className="text-text-3 shrink-0 font-mono text-xs tabular-nums"
        dateTime={u.created_at}
      >
        {time}
      </time>
    </>
  );
  const row =
    "flex min-h-9 items-center gap-3 px-4 py-1.5 text-sm max-md:min-h-11";
  return (
    <li>
      {href ? (
        <Link
          href={href}
          data-testid="office-feed-item"
          data-count={g.count}
          className={cn(
            row,
            "hover:bg-muted/50 focus-visible:ring-ring transition-colors focus-visible:ring-2 focus-visible:outline-none focus-visible:ring-inset",
          )}
        >
          {body}
        </Link>
      ) : (
        <div className={row} data-testid="office-feed-item">
          {body}
        </div>
      )}
    </li>
  );
}

/** Dönem satırının bir hücresi: küçük etiket, sayı, ayrıntıya bağlantı. */
function PeriodFigure({
  label,
  href,
  testId,
  children,
  sub,
}: {
  label: string;
  href?: string;
  testId?: string;
  children: ReactNode;
  sub?: ReactNode;
}) {
  const body = (
    <>
      <span className="text-text-2 block text-xs">{label}</span>
      <span className="mt-0.5 flex items-baseline gap-1.5 text-base font-semibold tabular-nums">
        {children}
        {href ? (
          <ArrowRight
            className="text-text-3 size-3.5 self-center opacity-0 transition-opacity group-hover:opacity-100"
            aria-hidden
          />
        ) : null}
      </span>
      {sub ? (
        <span className="text-text-2 mt-0.5 block truncate text-xs">{sub}</span>
      ) : null}
    </>
  );
  const box = "bg-card block min-w-0 px-4 py-3";
  return (
    <li className="min-w-0">
      {href ? (
        <Link
          href={href}
          data-testid={testId}
          className={cn(
            box,
            "group hover:bg-muted/50 focus-visible:ring-ring h-full transition-colors focus-visible:ring-2 focus-visible:outline-none focus-visible:ring-inset",
          )}
        >
          {body}
        </Link>
      ) : (
        <div className={box} data-testid={testId}>
          {body}
        </div>
      )}
    </li>
  );
}

/**
 * Genel bakış (#326, OfisPano; #1167 UX ikinci geçiş): tek satır selamlama,
 * "Bugün" listesi (günün işleri; sayılar yalnız orada), kısa "Dönem durumu"
 * satırı (beyana hazır, onay, KDV1, KDV tahmini; her biri ayrıntısına
 * gider) ve toplanmış "Bugün olanlar". Ekstre kapsaması "Ayrıntılar"
 * altında; işi geride olan mükellefler Mükellefler listesinin "Dikkat
 * ister" süzgecinde. `notices` (kurulum hatırlatması) dönem satırının
 * altında (#710).
 */
export function OfficeHome({ notices }: { notices?: ReactNode } = {}) {
  const { t, locale } = useLocale();
  const periodText = usePeriodText();
  const { slug } = useTenant();
  const { user } = useAuth();
  const { focus } = useOfficePeriod();
  const matrix = usePeriodMatrixAt(focus);
  const dashboard = useOfficeDashboard();
  const totals = useReviewPeriodTotals(focus);
  const vat = useOfficeVATForecast(focus);
  const { can } = usePermission();
  const canReturns = can(Permission.TenantTaxReturnsRead);
  const [details, setDetails] = useState(false);

  const rows = useMemo(() => matrix.data?.items ?? [], [matrix.data]);
  const { input, gaps } = usePriorityInput({
    dashboard: dashboard.data,
    rows,
    period: focus,
  });
  const list = useMemo(() => todayPriorities(input), [input]);

  const cells = rows.map((r) => cellAt(r, focus));
  const ready = cells.filter((c) => c && (c.ready || c.locked)).length;
  const kdv1Filed = cells.filter((c) =>
    c?.returns.some((r) => r.kind === "kdv1" && r.status === "filed"),
  ).length;
  const vatSum = useMemo(() => {
    const items = vat.data?.items ?? [];
    let payable = 0;
    let carry = 0;
    for (const f of items) {
      payable += Number(f.totals.payable) || 0;
      carry += Number(f.totals.carry_out) || 0;
    }
    return { payable, carry, count: items.length };
  }, [vat.data]);

  const d = dashboard.data;
  const approval =
    totals.data && totals.data.all > 0
      ? (totals.data.all - totals.data.pending) / totals.data.all
      : null;

  // KDV1 son günü sunucudan (hafta sonu / resmi tatil kayması dahil).
  const due =
    dueDateOf(matrix.data?.deadlines, focus, "kdv1") ??
    vat.data?.items[0]?.calendar.due_date ??
    null;
  const left = due ? daysUntil(due) : null;
  const today = new Intl.DateTimeFormat(locale === "tr" ? "tr-TR" : "en-GB", {
    weekday: "long",
    day: "numeric",
    month: "long",
    timeZone: "Europe/Istanbul",
  }).format(new Date());
  const firstName = user?.name?.trim().split(/\s+/)[0] ?? "";
  // Son gün "Bugün" listesinde yazıyorsa selamlamada tekrar yazılmaz.
  const deadlineListed = list.some(
    (p) => p.kind === "deadline_overdue" || p.kind === "deadline_soon",
  );
  const deadlineLine =
    deadlineListed || left === null
      ? null
      : left >= 0
        ? t("office.home.days_to_declaration", {
            month: monthName(focus, locale),
            count: left,
          })
        : t("office.home.declaration_passed", {
            month: monthName(focus, locale),
          });
  const feed = useMemo(
    () => groupFeed(d?.uploads.recent ?? []).slice(0, FEED_ROWS),
    [d],
  );

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h1
          className="font-display text-xl font-semibold tracking-tight sm:text-2xl"
          data-visual-mask
        >
          {t(greetingKey(), { name: firstName })}
          {deadlineLine ? (
            <span className="text-text-2 font-sans text-base font-normal tracking-normal">
              {" "}
              {deadlineLine}
            </span>
          ) : null}
        </h1>
        <p className="text-text-2 text-sm capitalize" data-visual-mask>
          {today}
        </p>
      </div>

      {/* Bugün (#1167 UX): günün işleri tek sıralı listede; sayılar
          ana sayfada yalnız burada yazar. */}
      <TodayPriorities
        list={list}
        gaps={gaps}
        loading={dashboard.isLoading}
        period={focus}
      />

      <OfflineAgentsCard />

      {/* Dönem durumu: dört küçük sayı, her biri ayrıntısına gider. */}
      <section
        aria-labelledby="home-period-title"
        data-testid="home-period"
        className="bg-card overflow-hidden rounded-xl border"
      >
        <h2
          id="home-period-title"
          className="border-b px-4 py-3 text-base font-semibold"
        >
          {t("office.home.crown_title", { period: periodText(focus) })}
        </h2>
        {matrix.isLoading ? (
          <div className="p-4">
            <Skeleton className="h-12 w-full" />
          </div>
        ) : (
          <ul
            className="bg-border grid grid-cols-2 gap-px lg:auto-cols-fr lg:grid-flow-col lg:grid-cols-none"
            data-visual-mask
          >
            <PeriodFigure
              label={t("office.home.crown_ready")}
              href={`${routes.tenant.taxpayers(slug)}?${ATTENTION_QUERY}`}
              testId="home-period-ready"
            >
              {ready}
              <span className="text-text-2 text-sm font-normal">
                / {rows.length}
              </span>
            </PeriodFigure>
            <PeriodFigure
              label={t("office.home.crown_approval")}
              href={routes.tenant.review(slug)}
              testId="home-period-approval"
            >
              {approval === null ? "—" : `%${Math.round(approval * 100)}`}
            </PeriodFigure>
            {canReturns ? (
              <PeriodFigure
                label={t("office.home.period_kdv1")}
                href={`${routes.tenant.taxReturns(slug)}?period=${focus}`}
                testId="home-tax-returns-link"
                sub={
                  due
                    ? t("office.home.period_due", {
                        date: dayLabel(due, locale),
                      })
                    : undefined
                }
              >
                {kdv1Filed}
                <span className="text-text-2 text-sm font-normal">
                  / {rows.length}
                </span>
              </PeriodFigure>
            ) : null}
            <PeriodFigure
              label={t("office.home.period_vat")}
              href={vatSum.count > 0 ? routes.tenant.reports(slug) : undefined}
              testId="home-period-vat"
              sub={
                vat.isError
                  ? t("office.home_vat_unavailable")
                  : vatSum.count === 0
                    ? t("office.home_vat_empty")
                    : vat.data?.complete === false
                      ? t("office.home.vat_basis_partial", {
                          count: vatSum.count,
                          total: vat.data.total,
                        })
                      : t("office.home.period_vat_carry", {
                          amount: formatMoney(String(vatSum.carry), "TRY"),
                        })
              }
            >
              {vat.isLoading ? (
                <Skeleton className="h-5 w-24" />
              ) : vatSum.count > 0 && !vat.isError ? (
                <Money value={String(vatSum.payable)} />
              ) : (
                "—"
              )}
            </PeriodFigure>
          </ul>
        )}
      </section>

      {notices}

      {/* Bugün olanlar: art arda aynı olaylar tek satırda. */}
      <section
        aria-labelledby="home-feed-title"
        className="bg-card rounded-xl border"
      >
        <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 border-b px-4 py-3">
          <h2 id="home-feed-title" className="text-base font-semibold">
            {t("office.home.feed_title")}
          </h2>
          {d ? (
            <Link
              href={routes.tenant.upload(slug)}
              data-testid="home-today-uploads"
              data-visual-mask
              className="text-text-2 hover:text-foreground text-xs hover:underline max-md:flex max-md:min-h-11 max-md:items-center"
            >
              {t("office.home.feed_total", {
                total: d.uploads.total,
                invoices: d.uploads.invoices,
                receipts: d.uploads.receipts,
                documents: d.uploads.documents,
              })}
            </Link>
          ) : null}
        </div>
        {dashboard.isLoading ? (
          <div className="p-4">
            <Skeleton className="h-16 w-full" />
          </div>
        ) : feed.length ? (
          <ul className="py-1" data-visual-mask>
            {feed.map((g) => (
              <FeedRow
                key={`${g.latest.kind}-${g.latest.uuid}`}
                g={g}
                slug={slug}
              />
            ))}
          </ul>
        ) : (
          <p className="text-text-2 px-4 py-4 text-sm">
            {t("office.home.feed_empty")}
          </p>
        )}
      </section>

      {/* Ayrıntılar: seyrek bakılan tablolar kapalı durur; açılınca
          yüklenir. */}
      <div className="space-y-3">
        <Button
          id="home-details-toggle"
          type="button"
          variant="ghost"
          size="sm"
          aria-expanded={details}
          aria-controls={details ? "home-details" : undefined}
          data-testid="home-details-toggle"
          onClick={() => setDetails((v) => !v)}
          className="text-text-2 hover:text-foreground -ms-2 gap-1.5 max-md:min-h-11"
        >
          <ChevronDown
            aria-hidden
            className={cn(
              "size-4 transition-transform",
              details ? "rotate-0" : "-rotate-90",
            )}
          />
          {t("office.home.details")}
        </Button>
        {details ? (
          <div id="home-details" className="space-y-4">
            <p className="text-text-2 text-sm">
              <Link
                href={`${routes.tenant.taxpayers(slug)}?${ATTENTION_QUERY}`}
                className="text-brand-text font-medium hover:underline"
              >
                {t("office.home.details_behind")}
              </Link>
            </p>
            <BankCoverageGrid />
          </div>
        ) : null}
      </div>
    </div>
  );
}
