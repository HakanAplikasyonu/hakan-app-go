"use client";

import {
  ArrowRight,
  CircleCheck,
  ClipboardCheck,
  ListChecks,
} from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo } from "react";

import { EmptyState } from "@/components/common/empty-state";
import { PageHeader } from "@/components/layout/page-header";
import { statusToneClass, type StatusTone } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useOfficeMatrix } from "../hooks/use-office-data";
import {
  todoRows,
  todoTotals,
  type TodoRow,
  type TodoSeverity,
} from "../lib/todo";
import { useOfficePeriod, usePeriodText } from "../period";
import { useReviewTaxpayers } from "./review-taxpayers";

/** Satırın hedefi: ay ekranı "Sorunlu" süzgeciyle; işletme defterinde özet. */
function rowHref(slug: string, r: TodoRow, period: string) {
  return r.singleEntry
    ? `${routes.tenant.engagement(slug, r.engagement)}?period=${encodeURIComponent(period)}`
    : routes.tenant.engagementMonth(slug, r.engagement, {
        period,
        problems: true,
      });
}

/** Önem rengi: engelleyici kırmızı, uyarı sarı, öneri mavi, kalan gri. */
const SEVERITY_TONE: Record<TodoSeverity, StatusTone> = {
  blocker: "danger",
  warning: "warn",
  review: "info",
  pending: "neutral",
};

const SEVERITY_BAR: Record<TodoSeverity, string> = {
  blocker: "bg-status-blocking",
  warning: "bg-status-warning",
  review: "bg-brand",
  pending: "bg-line",
};

/** Renkli sayı rozeti; sayı yoksa sade çizgi. */
function CountBadge({
  n,
  tone,
  href,
  testid,
  label,
}: {
  n: number;
  tone: StatusTone;
  href?: string;
  testid?: string;
  label: string;
}) {
  if (!n) return <span className="text-muted-foreground">—</span>;
  const cls = cn(
    "inline-flex min-w-7 items-center justify-center rounded-full px-2 py-0.5 text-xs font-semibold tabular-nums",
    statusToneClass[tone],
  );
  if (!href)
    return (
      <span className={cls} aria-label={`${label}: ${n}`}>
        {n}
      </span>
    );
  return (
    <Link
      href={href}
      onClick={(e) => e.stopPropagation()}
      className={cn(cls, "hover:underline")}
      aria-label={`${label}: ${n}`}
      data-testid={testid}
    >
      {n}
    </Link>
  );
}

/**
 * Yapılacaklar (#1167): İnceleme kuyruğu ve Uyarılar tek ekranda, mükellef
 * mükellef ve üst çubukta seçili ay için. Satırlar önem sırasında
 * (engelleyici, uyarı, öneri, işlenmemiş kayıt); her satır mükellefin ay
 * ekranını sorunlu fişlerle açar, sayılar kendi ekranına (kuyruk, uyarılar)
 * gider. Eski ekranlar yerinde: başlıktaki bağlantılar ofisin bütün
 * kuyruğunu ve uyarılarını açar.
 */
export function OfficeTodoPage() {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const router = useRouter();
  const periodText = usePeriodText();
  const { period: selected, focus } = useOfficePeriod();
  const period = selected ?? focus;
  const canReview = can(permissions.tenant.review.read);
  const canWarnings = can(permissions.tenant.warnings.read);
  const matrix = useOfficeMatrix();
  const review = useReviewTaxpayers({ period });
  const rows = useMemo(
    () =>
      todoRows(
        matrix.data?.items ?? [],
        canReview ? (review.data?.items ?? []) : [],
        period,
      ),
    [matrix.data, review.data, canReview, period],
  );
  const totals = todoTotals(rows);
  const q = `?period=${encodeURIComponent(period)}`;

  return (
    <div className="space-y-4">
      <PageHeader
        title={t("office.todo.title")}
        description={t("office.todo.description")}
        details={t("office.todo.description_details")}
        icon={<ListChecks className="size-6" />}
        actions={
          <div className="flex flex-wrap gap-2">
            {canReview ? (
              <Button asChild size="sm" variant="outline">
                <Link
                  href={routes.tenant.review(slug)}
                  data-testid="todo-open-review"
                >
                  <ClipboardCheck className="size-4" aria-hidden />
                  {t("office.todo.open_review")}
                </Link>
              </Button>
            ) : null}
            {canWarnings ? (
              <Button asChild size="sm" variant="outline">
                <Link
                  href={routes.tenant.warnings(slug)}
                  data-testid="todo-open-warnings"
                >
                  {t("office.todo.open_warnings")}
                </Link>
              </Button>
            ) : null}
          </div>
        }
      />
      {rows.length ? (
        <p className="text-muted-foreground text-sm" data-testid="todo-summary">
          {t("office.todo.summary", {
            period: periodText(period),
            taxpayers: totals.taxpayers,
            review: totals.review,
            warnings: totals.warnings,
            blockers: totals.blockers,
          })}
        </p>
      ) : null}
      {matrix.isLoading ? (
        <Skeleton className="h-64 w-full" />
      ) : matrix.isError ? (
        <EmptyState title={t("office.load_failed")} />
      ) : !rows.length ? (
        <div
          className="bg-surface flex flex-col items-center gap-3 rounded-xl border px-6 py-12 text-center"
          data-testid="todo-empty"
        >
          <span className="bg-ok-tint text-ok flex size-12 items-center justify-center rounded-full">
            <CircleCheck className="size-6" aria-hidden />
          </span>
          <h2 className="font-display text-lg font-bold">
            {t("office.todo.empty")}
          </h2>
          <p className="text-text-2 max-w-md text-sm">
            {t("office.todo.empty_hint", { period: periodText(period) })}
          </p>
        </div>
      ) : (
        <div className="border-line overflow-x-auto rounded-lg border">
          <Table data-testid="todo-table">
            <TableHeader>
              <TableRow>
                <TableHead>{t("office.col_taxpayer")}</TableHead>
                <TableHead className="text-center">
                  {t("office.todo.col_blockers")}
                </TableHead>
                <TableHead className="text-center">
                  {t("office.todo.col_warnings")}
                </TableHead>
                <TableHead className="text-center">
                  {t("office.todo.col_review")}
                </TableHead>
                <TableHead className="text-center">
                  {t("office.todo.col_pending")}
                </TableHead>
                <TableHead className="text-center">
                  {t("office.todo.col_missing")}
                </TableHead>
                <TableHead />
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((r) => {
                const href = rowHref(slug, r, period);
                return (
                  <TableRow
                    key={r.engagement}
                    className="cursor-pointer"
                    onClick={() => router.push(href)}
                    data-testid="todo-row"
                    data-engagement={r.engagement}
                    data-severity={r.severity}
                  >
                    <TableCell className="font-medium">
                      <span className="flex items-center gap-2.5">
                        <span
                          className={cn(
                            "h-5 w-1 shrink-0 rounded-full",
                            SEVERITY_BAR[r.severity],
                          )}
                          aria-hidden
                        />
                        <span className="min-w-0 truncate">
                          {r.title || t("office.todo.unknown_taxpayer")}
                        </span>
                        <span className="sr-only">
                          {t(`office.todo.severity_${r.severity}`)}
                        </span>
                      </span>
                    </TableCell>
                    <TableCell className="text-center">
                      <CountBadge
                        n={r.blockers}
                        tone="danger"
                        href={`${routes.tenant.engagementBlockers(slug, r.engagement)}&period=${encodeURIComponent(period)}`}
                        testid="todo-blockers"
                        label={t("office.todo.col_blockers")}
                      />
                    </TableCell>
                    <TableCell className="text-center">
                      <CountBadge
                        n={r.warnings}
                        tone="warn"
                        href={`${routes.tenant.engagementWarnings(slug, r.engagement)}${q}`}
                        testid="todo-warnings"
                        label={t("office.todo.col_warnings")}
                      />
                    </TableCell>
                    <TableCell className="text-center">
                      <CountBadge
                        n={r.review}
                        tone="info"
                        href={`${routes.tenant.engagementReview(slug, r.engagement)}${q}`}
                        testid="todo-review"
                        label={t("office.todo.col_review")}
                      />
                    </TableCell>
                    <TableCell className="text-center">
                      <CountBadge
                        n={r.pending}
                        tone="neutral"
                        label={t("office.todo.col_pending")}
                      />
                    </TableCell>
                    <TableCell className="text-center">
                      <CountBadge
                        n={r.missing}
                        tone="neutral"
                        label={t("office.todo.col_missing")}
                      />
                    </TableCell>
                    <TableCell className="text-right">
                      <Link
                        href={href}
                        onClick={(e) => e.stopPropagation()}
                        className={cn(
                          "inline-flex items-center gap-1 rounded-md px-2 py-1 text-xs font-medium whitespace-nowrap hover:underline",
                          r.severity === "blocker" || r.severity === "warning"
                            ? statusToneClass[SEVERITY_TONE[r.severity]]
                            : "text-brand-text",
                        )}
                        data-testid="todo-open-month"
                      >
                        {t("office.todo.open_month")}
                        <ArrowRight className="size-3.5" aria-hidden />
                      </Link>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  );
}
