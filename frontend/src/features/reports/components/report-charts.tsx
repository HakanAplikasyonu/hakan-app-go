"use client";

import type { ReactNode } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  LabelList,
  Line,
  LineChart,
  XAxis,
  YAxis,
} from "recharts";

import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  ChartContainer,
  ChartLegend,
  ChartLegendContent,
  ChartTooltip,
  type ChartConfig,
} from "@/components/ui/chart";
import { useLocale } from "@/providers/locale-provider";

import { compact, money, percent } from "../lib/format";

export type ChartMonth = {
  label: string;
  revenue: number;
  expenses: number;
  net: number;
  vat_calculated: number;
  vat_deductible: number;
};

export type ChartCategory = { label: string; amount: number; share: string };

type TooltipRow = {
  dataKey?: string | number;
  name?: string | number;
  value?: number | string;
  color?: string;
  payload?: Record<string, unknown>;
};

/** Tutar ipucu: seri rengi kimliği taşır, metin token renginde. */
function MoneyTooltip({
  active,
  payload,
  label,
  config,
  locale,
}: {
  active?: boolean;
  payload?: TooltipRow[];
  label?: ReactNode;
  config: ChartConfig;
  locale: string;
}) {
  if (!active || !payload?.length) return null;
  return (
    <div className="border-line bg-surface grid min-w-40 gap-1.5 rounded-md border px-2.5 py-1.5 text-xs shadow-md">
      {label ? (
        <div className="text-foreground font-medium">{label}</div>
      ) : null}
      {payload.map((row) => {
        const key = String(row.dataKey ?? row.name ?? "");
        return (
          <div key={key} className="flex items-center gap-2">
            <span
              aria-hidden
              className="size-2.5 shrink-0 rounded-[2px]"
              style={{ background: row.color }}
            />
            <span className="text-text-2">{config[key]?.label ?? key}</span>
            <span className="text-foreground ml-auto font-mono tabular-nums">
              {money(String(row.value ?? 0), locale)}
            </span>
          </div>
        );
      })}
    </div>
  );
}

function ChartCard({
  title,
  description,
  children,
  empty,
  emptyText,
}: {
  title: string;
  description?: string;
  children: ReactNode;
  empty?: boolean;
  emptyText: string;
}) {
  return (
    <Card className="min-w-0">
      <CardHeader className="pb-2">
        <CardTitle className="text-base">{title}</CardTitle>
        {description ? (
          <p className="text-text-2 text-xs">{description}</p>
        ) : null}
      </CardHeader>
      <CardContent>
        {empty ? (
          <div className="text-text-2 flex h-56 items-center justify-center text-sm">
            {emptyText}
          </div>
        ) : (
          children
        )}
      </CardContent>
    </Card>
  );
}

/**
 * Raporun dörtlü grafiği (#386): gelir-gider trendi, aylık ciro, gider
 * kategorileri, KDV. report-view bunu next/dynamic ile ayrı parça yükler
 * (recharts ilk çizimi bekletmez).
 */
export function ReportCharts({
  months,
  categories,
  reportLabel,
}: {
  months: ChartMonth[];
  categories: ChartCategory[];
  reportLabel: string;
}) {
  const { t, locale } = useLocale();
  const hasTrend = months.some((m) => m.revenue || m.expenses);
  const hasVat = months.some((m) => m.vat_calculated || m.vat_deductible);
  const trendConfig = {
    revenue: {
      label: t("reports.series_revenue"),
      color: "var(--viz-revenue)",
    },
    expenses: {
      label: t("reports.series_expenses"),
      color: "var(--viz-expense)",
    },
    net: { label: t("reports.series_net"), color: "var(--viz-net)" },
  } satisfies ChartConfig;
  const revenueConfig = {
    revenue: {
      label: t("reports.series_revenue"),
      color: "var(--viz-revenue)",
    },
  } satisfies ChartConfig;
  const categoryConfig = {
    amount: { label: t("reports.series_amount"), color: "var(--viz-expense)" },
  } satisfies ChartConfig;
  const vatConfig = {
    vat_calculated: {
      label: t("reports.series_vat_calculated"),
      color: "var(--viz-revenue)",
    },
    vat_deductible: {
      label: t("reports.series_vat_deductible"),
      color: "var(--viz-expense)",
    },
  } satisfies ChartConfig;
  const yTick = (v: number) => compact(v, locale);

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <ChartCard
        title={t("reports.chart_trend")}
        description={t("reports.chart_trend_hint")}
        empty={!hasTrend}
        emptyText={t("reports.empty_chart")}
      >
        <ChartContainer
          config={trendConfig}
          className="aspect-auto h-64 w-full"
        >
          <LineChart data={months} margin={{ left: 4, right: 12, top: 8 }}>
            <CartesianGrid vertical={false} strokeOpacity={0.5} />
            <XAxis
              dataKey="label"
              tickLine={false}
              axisLine={false}
              tickMargin={8}
              minTickGap={12}
            />
            <YAxis
              tickLine={false}
              axisLine={false}
              width={52}
              tickFormatter={yTick}
            />
            <ChartTooltip
              content={<MoneyTooltip config={trendConfig} locale={locale} />}
            />
            <ChartLegend itemSorter={null} content={<ChartLegendContent />} />
            {(["revenue", "expenses", "net"] as const).map((key) => (
              <Line
                key={key}
                dataKey={key}
                type="monotone"
                stroke={`var(--color-${key})`}
                strokeWidth={2}
                strokeDasharray={key === "net" ? "5 4" : undefined}
                dot={false}
                activeDot={{ r: 4 }}
                isAnimationActive={false}
              />
            ))}
          </LineChart>
        </ChartContainer>
      </ChartCard>

      <ChartCard
        title={t("reports.chart_revenue")}
        description={t("reports.chart_revenue_hint")}
        empty={!months.some((m) => m.revenue)}
        emptyText={t("reports.empty_chart")}
      >
        <ChartContainer
          config={revenueConfig}
          className="aspect-auto h-64 w-full"
        >
          <BarChart data={months} margin={{ left: 4, right: 12, top: 8 }}>
            <CartesianGrid vertical={false} strokeOpacity={0.5} />
            <XAxis
              dataKey="label"
              tickLine={false}
              axisLine={false}
              tickMargin={8}
              minTickGap={12}
            />
            <YAxis
              tickLine={false}
              axisLine={false}
              width={52}
              tickFormatter={yTick}
            />
            <ChartTooltip
              cursor={{ fillOpacity: 0.4 }}
              content={<MoneyTooltip config={revenueConfig} locale={locale} />}
            />
            <Bar
              dataKey="revenue"
              fill="var(--color-revenue)"
              radius={[4, 4, 0, 0]}
              maxBarSize={28}
              isAnimationActive={false}
            />
          </BarChart>
        </ChartContainer>
      </ChartCard>

      <ChartCard
        title={t("reports.chart_categories")}
        description={t("reports.chart_categories_hint", {
          period: reportLabel,
        })}
        empty={categories.length === 0}
        emptyText={t("reports.empty_categories")}
      >
        <ChartContainer
          config={categoryConfig}
          className="aspect-auto h-64 w-full"
        >
          <BarChart
            data={categories}
            layout="vertical"
            margin={{ left: 4, right: 48, top: 4 }}
          >
            <XAxis type="number" hide />
            <YAxis
              type="category"
              dataKey="label"
              tickLine={false}
              axisLine={false}
              width={132}
            />
            <ChartTooltip
              cursor={{ fillOpacity: 0.4 }}
              content={<MoneyTooltip config={categoryConfig} locale={locale} />}
            />
            <Bar
              dataKey="amount"
              fill="var(--color-amount)"
              radius={[0, 4, 4, 0]}
              maxBarSize={22}
              isAnimationActive={false}
            >
              <LabelList
                dataKey="share"
                position="right"
                className="fill-text-2"
                fontSize={11}
                formatter={(v: unknown) =>
                  percent(String(v), locale)?.replace("+", "") ?? ""
                }
              />
            </Bar>
          </BarChart>
        </ChartContainer>
      </ChartCard>

      <ChartCard
        title={t("reports.chart_vat")}
        description={t("reports.chart_vat_hint")}
        empty={!hasVat}
        emptyText={t("reports.empty_chart")}
      >
        <ChartContainer config={vatConfig} className="aspect-auto h-64 w-full">
          <BarChart
            data={months}
            margin={{ left: 4, right: 12, top: 8 }}
            barGap={2}
          >
            <CartesianGrid vertical={false} strokeOpacity={0.5} />
            <XAxis
              dataKey="label"
              tickLine={false}
              axisLine={false}
              tickMargin={8}
              minTickGap={12}
            />
            <YAxis
              tickLine={false}
              axisLine={false}
              width={52}
              tickFormatter={yTick}
            />
            <ChartTooltip
              cursor={{ fillOpacity: 0.4 }}
              content={<MoneyTooltip config={vatConfig} locale={locale} />}
            />
            <ChartLegend itemSorter={null} content={<ChartLegendContent />} />
            <Bar
              dataKey="vat_calculated"
              fill="var(--color-vat_calculated)"
              radius={[4, 4, 0, 0]}
              maxBarSize={16}
              isAnimationActive={false}
            />
            <Bar
              dataKey="vat_deductible"
              fill="var(--color-vat_deductible)"
              radius={[4, 4, 0, 0]}
              maxBarSize={16}
              isAnimationActive={false}
            />
          </BarChart>
        </ChartContainer>
      </ChartCard>
    </div>
  );
}
