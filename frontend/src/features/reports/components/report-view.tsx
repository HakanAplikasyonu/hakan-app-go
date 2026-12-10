"use client";

import { ChevronRight, Sparkles } from "lucide-react";
import dynamic from "next/dynamic";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import type {
  ReportCategory,
  TaxpayerReport,
} from "@/features/reports/services/reports.service";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { money, num, percent } from "../lib/format";
import type { ChartCategory, ChartMonth } from "./report-charts";

/**
 * Grafikler (recharts) ayrı parçada, sayfa kabuğu ve özet kutuları önce
 * çizilir. Charts load as their own chunk so the page shell paints first.
 */
const ReportCharts = dynamic(
  () => import("./report-charts").then((m) => m.ReportCharts),
  {
    ssr: false,
    loading: () => <ChartsSkeleton />,
  },
);

function ChartsSkeleton() {
  return (
    <div
      className="grid gap-4 lg:grid-cols-2"
      data-testid="report-charts-loading"
    >
      {Array.from({ length: 4 }, (_, i) => (
        <Skeleton key={i} className="h-80 rounded-xl" />
      ))}
    </div>
  );
}

/** Kategori grafiğinde gösterilen en çok kalem; kalanı "Diğer"e katlanır. */
const MAX_CATEGORIES = 6;

type Translate = ReturnType<typeof useLocale>["t"];

function Kpi({
  label,
  value,
  change,
  hint,
}: {
  label: string;
  value: string;
  change?: string | null;
  hint?: string;
}) {
  return (
    <Card className="min-w-0">
      <CardContent className="space-y-1 p-4">
        <div className="text-text-2 text-xs font-medium">{label}</div>
        <div className="font-display truncate text-xl font-bold tabular-nums">
          {value}
        </div>
        <div className="text-text-2 min-h-4 text-xs tabular-nums">
          {change ?? hint ?? ""}
        </div>
      </CardContent>
    </Card>
  );
}

function foldCategories(
  items: ReportCategory[],
  t: Translate,
): ChartCategory[] {
  const rows = items.map((c) => ({
    label: c.label,
    amount: num(c.amount),
    share: c.share,
  }));
  if (rows.length <= MAX_CATEGORIES) return rows;
  const head = rows.slice(0, MAX_CATEGORIES - 1);
  const rest = rows.slice(MAX_CATEGORIES - 1);
  return [
    ...head,
    {
      label: t("reports.category_other"),
      amount: rest.reduce((s, r) => s + r.amount, 0),
      share: rest.reduce((s, r) => s + num(r.share), 0).toFixed(1),
    },
  ];
}

/**
 * Mükellef raporunun gövdesi (#386): dört özet kutusu, dörtlü grafik
 * (gelir-gider trendi, aylık ciro, gider kategorileri, KDV), AI yorumu,
 * notlar ve tablo görünümü. Ofis ve mükellef paneli aynı bileşeni kullanır.
 */
export function ReportView({
  report,
  showDraftCommentary = false,
}: {
  report: TaxpayerReport;
  showDraftCommentary?: boolean;
}) {
  const { t, locale } = useLocale();
  const tot = report.totals;
  const months: ChartMonth[] = report.months.map((m) => ({
    label: m.label,
    revenue: num(m.revenue),
    expenses: num(m.expenses),
    net: num(m.net),
    vat_calculated: num(m.vat_calculated),
    vat_deductible: num(m.vat_deductible),
  }));
  const categories = foldCategories(report.categories, t);
  const previousLabel =
    report.kind === "year"
      ? t("reports.vs_previous_year")
      : t("reports.vs_previous_month");
  const change = (v: string | null | undefined) => {
    const p = percent(v, locale);
    return p ? `${p} ${previousLabel}` : null;
  };
  const vatPayable = num(tot.vat_payable);

  const commentary =
    report.commentary &&
    (showDraftCommentary || report.commentary.status === "approved")
      ? report.commentary
      : null;

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Kpi
          label={t("reports.kpi_revenue")}
          value={money(tot.revenue, locale)}
          change={change(report.change.revenue)}
        />
        <Kpi
          label={t("reports.kpi_expenses")}
          value={money(tot.expenses, locale)}
          change={change(report.change.expenses)}
        />
        <Kpi
          label={t("reports.kpi_net")}
          value={money(tot.net, locale)}
          change={change(report.change.net)}
        />
        <Kpi
          label={
            vatPayable < 0
              ? t("reports.kpi_vat_carry")
              : t("reports.kpi_vat_payable")
          }
          value={money(String(Math.abs(vatPayable)), locale)}
          hint={t("reports.kpi_vat_hint")}
        />
      </div>

      <ReportCharts
        months={months}
        categories={categories}
        reportLabel={report.label}
      />

      {commentary ? (
        <Card>
          <CardHeader className="flex flex-row items-center gap-2 pb-2">
            <Sparkles aria-hidden className="text-brand-text size-4" />
            <CardTitle className="text-base">
              {t("reports.commentary_title")}
            </CardTitle>
            {commentary.status === "draft" ? (
              <Badge variant="warning">{t("reports.commentary_draft")}</Badge>
            ) : null}
          </CardHeader>
          <CardContent className="space-y-2 text-sm leading-relaxed">
            {commentary.body
              .split(/\n{2,}/)
              .filter((p) => p.trim())
              .map((p, i) => (
                <p key={i}>{p.trim()}</p>
              ))}
          </CardContent>
        </Card>
      ) : null}

      <Collapsible className="border-line rounded-lg border">
        <CollapsibleTrigger asChild>
          <Button
            variant="ghost"
            className="group text-text-2 hover:text-foreground h-auto w-full justify-start gap-1.5 rounded-lg px-4 py-3 text-sm font-medium hover:bg-transparent has-[>svg]:px-4"
          >
            <ChevronRight
              aria-hidden
              className="size-4 transition-transform group-data-[state=open]:rotate-90"
            />
            {t("reports.table_toggle")}
          </Button>
        </CollapsibleTrigger>
        <CollapsibleContent className="px-4 pb-4">
          <Table className="w-full text-sm">
            <TableCaption className="sr-only">
              {t("reports.table_caption")}
            </TableCaption>
            <TableHeader>
              <TableRow className="border-line text-xs hover:bg-transparent">
                <TableHead
                  scope="col"
                  className="text-text-2 h-auto py-2 pr-3 pl-0 font-medium"
                >
                  {t("reports.col_month")}
                </TableHead>
                {(
                  [
                    "series_revenue",
                    "series_expenses",
                    "series_net",
                    "series_vat_calculated",
                    "series_vat_deductible",
                  ] as const
                ).map((k) => (
                  <TableHead
                    key={k}
                    scope="col"
                    className="text-text-2 h-auto py-2 pr-0 pl-3 text-right font-medium"
                  >
                    {t(`reports.${k}`)}
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {report.months.map((m) => (
                <TableRow
                  key={m.period}
                  className="border-line hover:bg-transparent"
                >
                  <TableHead
                    scope="row"
                    className="text-foreground h-auto py-1.5 pr-3 pl-0 font-normal"
                  >
                    {m.label}
                  </TableHead>
                  {[
                    m.revenue,
                    m.expenses,
                    m.net,
                    m.vat_calculated,
                    m.vat_deductible,
                  ].map((v, i) => (
                    <TableCell
                      key={i}
                      className={cn(
                        "py-1.5 pr-0 pl-3 text-right font-mono tabular-nums",
                        num(v) < 0 && "text-danger",
                      )}
                    >
                      {money(v, locale)}
                    </TableCell>
                  ))}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </CollapsibleContent>
      </Collapsible>

      <ul className="text-text-2 list-disc space-y-0.5 pl-5 text-xs">
        {report.notes.map((n) => (
          <li key={n}>{n}</li>
        ))}
      </ul>
    </div>
  );
}

/** Rapor yüklenirken: özet kutuları ve dört grafik iskeleti. */
export function ReportSkeleton() {
  return (
    <div className="space-y-4" aria-busy>
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-24 rounded-xl" />
        ))}
      </div>
      <div className="grid gap-4 lg:grid-cols-2">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-80 rounded-xl" />
        ))}
      </div>
    </div>
  );
}
