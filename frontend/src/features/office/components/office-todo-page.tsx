"use client";

import { ArrowRight, ClipboardCheck, ListChecks } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo } from "react";

import { EmptyState } from "@/components/common/empty-state";
import { PageHeader } from "@/components/layout/page-header";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { MonthPicker } from "@/components/ui/month-picker";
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
import { todoRows, todoTotals, type TodoRow } from "../lib/todo";
import { isPeriod, useOfficePeriod, usePeriodText } from "../period";
import { useReviewTaxpayers } from "./review-taxpayers";
import { Figure } from "./office-ui";

/** Satırın hedefi: ay ekranı "Sorunlu" süzgeciyle; işletme defterinde özet. */
function rowHref(slug: string, r: TodoRow, period: string) {
  return r.singleEntry
    ? `${routes.tenant.engagement(slug, r.engagement)}?period=${encodeURIComponent(period)}`
    : routes.tenant.engagementMonth(slug, r.engagement, {
        period,
        problems: true,
      });
}

/**
 * Yapılacaklar (#1167): İnceleme kuyruğu ve Uyarılar tek ekranda, mükellef
 * mükellef ve seçili ay için. Satır mükellefin ay ekranını sorunlu fişlerle
 * açar; sayılar kendi ekranına (kuyruk, uyarılar) gider. Eski ekranlar
 * yerinde: başlıktaki bağlantılar ofisin bütün kuyruğunu ve uyarılarını
 * açar.
 */
export function OfficeTodoPage() {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const router = useRouter();
  const periodText = usePeriodText();
  const { period: selected, focus, filterTo } = useOfficePeriod();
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

  const count = (
    n: number,
    href: string,
    testid: string,
    tone?: "warn" | "danger",
  ) =>
    n ? (
      <Link
        href={href}
        onClick={(e) => e.stopPropagation()}
        className={cn(
          "tabular-nums hover:underline",
          tone === "danger" && "text-status-blocking font-medium",
          tone === "warn" && "text-status-warning",
        )}
        data-testid={testid}
      >
        {n}
      </Link>
    ) : (
      <span className="text-muted-foreground">—</span>
    );

  return (
    <div className="space-y-4">
      <PageHeader
        title={t("office.todo.title")}
        description={t("office.todo.description")}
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
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <div className="flex items-center gap-2 text-xs">
          <Label
            htmlFor="todo-period"
            className="text-muted-foreground text-xs font-normal"
          >
            {t("office.api.col_period")}
          </Label>
          <MonthPicker
            id="todo-period"
            stepper
            className="h-8 w-40"
            value={period}
            onChange={(v) => (isPeriod(v) ? filterTo(v) : null)}
          />
        </div>
        <span className="text-muted-foreground" data-testid="todo-summary">
          {t("office.todo.summary", {
            period: periodText(period),
            taxpayers: totals.taxpayers,
            review: totals.review,
            warnings: totals.warnings,
            blockers: totals.blockers,
          })}
        </span>
      </div>
      {matrix.isLoading ? (
        <Skeleton className="h-64 w-full" />
      ) : matrix.isError ? (
        <EmptyState title={t("office.load_failed")} />
      ) : !rows.length ? (
        <EmptyState
          title={t("office.todo.empty")}
          description={t("office.todo.empty_hint")}
        />
      ) : (
        <div className="border-line overflow-x-auto rounded-lg border">
          <Table data-testid="todo-table">
            <TableHeader>
              <TableRow>
                <TableHead>{t("office.col_taxpayer")}</TableHead>
                <TableHead className="text-right">
                  {t("office.todo.col_review")}
                </TableHead>
                <TableHead className="text-right">
                  {t("office.todo.col_warnings")}
                </TableHead>
                <TableHead className="text-right">
                  {t("office.todo.col_blockers")}
                </TableHead>
                <TableHead className="text-right">
                  {t("office.todo.col_pending")}
                </TableHead>
                <TableHead className="text-right">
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
                  >
                    <TableCell className="font-medium">
                      {r.title || t("office.todo.unknown_taxpayer")}
                    </TableCell>
                    <TableCell className="text-right">
                      {count(
                        r.review,
                        `${routes.tenant.engagementReview(slug, r.engagement)}${q}`,
                        "todo-review",
                      )}
                    </TableCell>
                    <TableCell className="text-right">
                      {count(
                        r.warnings,
                        `${routes.tenant.engagementWarnings(slug, r.engagement)}${q}`,
                        "todo-warnings",
                        "warn",
                      )}
                    </TableCell>
                    <TableCell className="text-right">
                      {count(
                        r.blockers,
                        `${routes.tenant.engagementBlockers(slug, r.engagement)}&period=${encodeURIComponent(period)}`,
                        "todo-blockers",
                        "danger",
                      )}
                    </TableCell>
                    <TableCell className="text-right">
                      <Figure>{r.pending || "—"}</Figure>
                    </TableCell>
                    <TableCell className="text-right">
                      <Figure>{r.missing || "—"}</Figure>
                    </TableCell>
                    <TableCell className="text-right">
                      <Link
                        href={href}
                        onClick={(e) => e.stopPropagation()}
                        className="text-brand-text inline-flex items-center gap-1 text-xs hover:underline"
                        data-testid="todo-open-month"
                      >
                        {r.singleEntry
                          ? t("office.todo.open_overview")
                          : t("office.todo.open_month")}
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
