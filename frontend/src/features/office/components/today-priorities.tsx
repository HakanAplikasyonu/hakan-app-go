"use client";

import { useQuery } from "@tanstack/react-query";
import { ArrowRight, CircleCheck } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useOfficeDeadlines } from "../hooks/use-office-data";
import { cellAt } from "../lib/command";
import { agendaRange, deadlineItems } from "../lib/deadline-agenda";
import {
  priorityHref,
  taxpayerHref,
  urgentCount,
  type Priority,
  type PriorityInput,
} from "../lib/today-priorities";
import { todayInOffice } from "../period";
import {
  bankCoverageKeys,
  bankCoverageService,
  type BankStatementGap,
} from "../services/bank-coverage.service";
import type { OfficeDashboard } from "../services/dashboard.service";
import type { PeriodMatrixRow } from "../services/periods.service";
import { BulkStatementRequestDialog } from "./bulk-statement-request";
import { useReviewTaxpayers } from "./review-taxpayers";

const toneDot: Record<Priority["tone"], string> = {
  danger: "bg-status-blocking",
  warn: "bg-status-warning",
  info: "bg-text-3",
};

/** Ofisin eksik ekstre sayfası; "Bugün" için bir seferde (en çok 200). */
const GAPS_LIMIT = 200;

/**
 * Ofisin bütün eksik banka ekstreleri (hesap + ay). Takip kapalıysa ya da
 * banka okuma izni yoksa boş.
 */
export function useStatementGaps(): {
  items: readonly BankStatementGap[];
  loading: boolean;
} {
  const { slug } = useTenant();
  const { can } = usePermission();
  const enabled = can(permissions.tenant.bank.read);
  const q = useQuery({
    queryKey: [...bankCoverageKeys.gaps(slug), "all"],
    queryFn: () => bankCoverageService.gaps(slug, GAPS_LIMIT, 0),
    enabled,
    staleTime: 60_000,
  });
  return useMemo(
    () => ({
      items: q.data?.enabled ? q.data.items : [],
      loading: enabled && q.isLoading,
    }),
    [q.data, q.isLoading, enabled],
  );
}

/**
 * "Bugün" ve mükellef sayfasının "Sıradaki iş" şeridi için ortak girdi:
 * pano sayıları, dönem matrisi, beyan takvimi, dikkat listesi, onay
 * bekleyenler ve eksik ekstreler. Sorgular önbellekte paylaşılır.
 */
export function usePriorityInput({
  dashboard,
  rows,
  period,
}: {
  dashboard: OfficeDashboard | undefined;
  rows: readonly PeriodMatrixRow[];
  period: string;
}): { input: PriorityInput; gaps: readonly BankStatementGap[] } {
  const today = todayInOffice();
  const range = useMemo(() => agendaRange(today, 30), [today]);
  const deadlines = useOfficeDeadlines(range);
  // Onay bekleyenlerin adları; kuyruğu okuyamayan kullanıcıda istenmez.
  const review = useReviewTaxpayers({}, !!dashboard?.review?.pending);
  const gaps = useStatementGaps();
  const input = useMemo<PriorityInput>(
    () => ({
      review: dashboard?.review ? dashboard.review.pending : null,
      blockers: dashboard?.warnings ? dashboard.warnings.blocker : null,
      overdueRequests: dashboard?.doc_tasks
        ? dashboard.doc_tasks.overdue
        : null,
      rows: rows.map((r) => ({
        engagement_uuid: r.engagement_uuid,
        taxpayer_title: r.taxpayer_title,
        cell: cellAt(r, period),
      })),
      deadlines: deadlines.data
        ? deadlineItems(deadlines.data.items, today)
        : [],
      attention: dashboard?.attention ?? [],
      reviewTaxpayers: review.data?.items ?? [],
      statementGaps: gaps.items,
    }),
    [dashboard, rows, period, deadlines.data, today, review.data, gaps.items],
  );
  return { input, gaps: gaps.items };
}

/** Satırın düğmesi: iş tek mükellefteyse onun yeri, değilse ofis listesi. */
export function actionKey(p: Priority): string {
  const single = p.taxpayerCount === 1;
  switch (p.kind) {
    case "deadline_overdue":
    case "deadline_soon":
      return single ? "office.today.go_return" : "office.today.go_calendar";
    case "blockers":
      return single ? "office.today.go_month" : "office.today.go_blockers";
    case "failed_transfer":
      return single ? "office.today.go_month" : "office.today.go_transfers";
    case "review":
      return "office.today.go_review";
    case "missing_docs":
      return "office.today.go_request";
    case "missing_statements":
      return "office.today.go_bank";
    case "overdue_requests":
      return "office.today.go_late";
    case "unreadable_receipt":
      return "office.today.go_photos";
  }
}

function PriorityRow({
  p,
  period,
  onRequestStatements,
}: {
  p: Priority;
  period: string;
  /** Eksik ekstre satırında "Hepsini iste" (izin yoksa yok). */
  onRequestStatements?: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const more = p.taxpayerCount - p.taxpayers.length;
  const bulk = p.kind === "missing_statements" && onRequestStatements;
  const label = (
    <>
      {t(bulk ? "office.today.go_request_all" : actionKey(p))}
      <ArrowRight className="size-3.5" aria-hidden />
    </>
  );
  return (
    <li
      data-testid="today-priority"
      data-kind={p.kind}
      data-tone={p.tone}
      className="grid grid-cols-[auto_minmax(0,1fr)] items-start gap-x-3 gap-y-2 px-4 py-3 sm:grid-cols-[auto_minmax(0,1fr)_auto] sm:items-center"
    >
      <span
        aria-hidden
        className={cn("mt-1.5 size-2 rounded-full sm:mt-0", toneDot[p.tone])}
      />
      <div className="min-w-0">
        <p className="text-sm font-medium">
          {p.tone === "danger" ? (
            <span className="sr-only">{t("office.today.urgent")}: </span>
          ) : null}
          {t(`office.today.kind_${p.kind}`, { count: p.count })}
        </p>
        {p.taxpayers.length ? (
          <p className="text-text-2 mt-0.5 truncate text-xs">
            {p.taxpayers.map((x, i) => (
              <span key={x.engagement}>
                {i > 0 ? ", " : null}
                <Link
                  href={taxpayerHref(p.kind, x.engagement, slug, period)}
                  className="hover:text-foreground underline-offset-2 hover:underline"
                >
                  {x.title}
                </Link>
              </span>
            ))}
            {more > 0 ? (
              <span> {t("office.today.more_taxpayers", { count: more })}</span>
            ) : null}
          </p>
        ) : null}
      </div>
      {bulk ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          data-testid="today-priority-action"
          onClick={onRequestStatements}
          className="col-start-2 justify-self-start max-sm:min-h-11 sm:col-start-3 sm:justify-self-end"
        >
          {label}
        </Button>
      ) : (
        <Button
          asChild
          size="sm"
          variant={p.tone === "danger" ? "default" : "outline"}
          className="col-start-2 justify-self-start max-sm:min-h-11 sm:col-start-3 sm:justify-self-end"
        >
          <Link
            href={priorityHref(p, slug, period)}
            data-testid="today-priority-action"
          >
            {label}
          </Link>
        </Button>
      )}
    </li>
  );
}

/**
 * Ana sayfanın "Bugün" listesi (#1167 UX): müşavirin bugün yapacağı işler
 * tek sıralı listede (son günü geçen / yaklaşan beyan, engelleyici uyarı,
 * başarısız aktarım, onay, eksik belge, eksik ekstre, geciken istek,
 * okunamayan fiş). Her satır: ne, hangi mükellef, tek düğme. Sayılar ana
 * sayfada yalnız burada yazar.
 */
export function TodayPriorities({
  list,
  gaps,
  loading,
  period,
}: {
  list: readonly Priority[];
  /** Eksik ekstreler ("Hepsini iste" penceresi için). */
  gaps: readonly BankStatementGap[];
  loading: boolean;
  period: string;
}) {
  const { t } = useLocale();
  const { can } = usePermission();
  const canRequest = can(permissions.tenant.docTasks.write);
  const [asking, setAsking] = useState(false);
  const urgent = urgentCount(list);

  return (
    <section
      aria-labelledby="today-priorities-title"
      data-testid="today-priorities"
      className="bg-card rounded-xl border"
    >
      <header className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 border-b px-4 py-3">
        <h2 id="today-priorities-title" className="text-base font-semibold">
          {t("office.today.title")}
        </h2>
        {!loading && list.length ? (
          <p className="text-text-2 text-sm" data-visual-mask>
            {urgent
              ? t("office.today.summary", { count: list.length, urgent })
              : t("office.today.summary_calm", { count: list.length })}
          </p>
        ) : null}
      </header>
      {loading ? (
        <div className="space-y-2 p-4">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : list.length === 0 ? (
        <p
          className="text-text-2 flex items-center gap-2 px-4 py-5 text-sm"
          data-testid="today-priorities-empty"
        >
          <CircleCheck className="text-ok size-4" aria-hidden />
          {t("office.today.empty")}
        </p>
      ) : (
        <ol className="divide-y" data-visual-mask>
          {list.map((p) => (
            <PriorityRow
              key={p.kind}
              p={p}
              period={period}
              onRequestStatements={
                canRequest ? () => setAsking(true) : undefined
              }
            />
          ))}
        </ol>
      )}
      {asking ? (
        <BulkStatementRequestDialog
          gaps={gaps}
          open
          onOpenChange={(o) => setAsking(o)}
        />
      ) : null}
    </section>
  );
}
