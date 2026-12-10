"use client";

import { CalendarRange, ChevronsLeft, ChevronsRight } from "lucide-react";
import { useMemo } from "react";

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
} from "@/components/ui/select";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { ALL_PERIODS, periodLabel, periodStep, recentPeriods } from "./period";
import { useOfficePeriod } from "./use-office-period";

/**
 * Dönemi bir gezinme değiştirdiyse (komuta merkezi hücresi, bağlantı) üst
 * çubukta görünür not: "Ekim 2026 dönemine süzüldü · temizle". Dönem
 * sessizce değişmez; tek tıkla tüm dönemlere dönülür.
 */
export function PeriodFilterNote({ className }: { className?: string }) {
  const { t, locale } = useLocale();
  const { choice, navigated, setPeriod } = useOfficePeriod();
  if (!navigated || choice === ALL_PERIODS) return null;
  return (
    <span
      role="status"
      data-testid="period-filter-note"
      className={cn(
        "bg-brand-tint text-brand-text items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium whitespace-nowrap",
        className,
      )}
    >
      {t("office.period.navigated", { month: periodLabel(choice, locale) })}
      <span aria-hidden>·</span>
      <Button
        type="button"
        variant="link"
        onClick={() => setPeriod(ALL_PERIODS)}
        aria-label={t("office.period.clear_label")}
        className="text-brand-text h-auto p-0 text-xs font-medium underline pointer-coarse:min-h-11"
      >
        {t("office.period.clear")}
      </Button>
    </span>
  );
}

/**
 * Üst çubuktaki global dönem seçici (#326). Değer bütün listelere `period`
 * olarak gider; "Tüm dönemler" süzmez. Yanındaki « » düğmeleri bir önceki /
 * sonraki aya geçer (#1167 Faz 5); `className` seçicinin kendisine,
 * `wrapperClassName` düğmelerle birlikte bütününe gider.
 */
export function PeriodPicker({
  className,
  wrapperClassName,
}: {
  className?: string;
  wrapperClassName?: string;
}) {
  const { t, locale } = useLocale();
  const { choice, setPeriod } = useOfficePeriod();
  const options = useMemo(() => {
    const list = recentPeriods(18);
    return choice !== ALL_PERIODS && !list.includes(choice)
      ? [choice, ...list]
      : list;
  }, [choice]);

  const prev = periodStep(choice, -1);
  const next = periodStep(choice, 1);
  const stepClass =
    "text-muted-foreground shrink-0 max-md:size-11 pointer-coarse:size-11";

  return (
    <div
      className={cn("flex min-w-0 items-center gap-0.5", wrapperClassName)}
      data-testid="period-picker"
    >
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        className={stepClass}
        disabled={!prev}
        onClick={() => prev && setPeriod(prev)}
        aria-label={t("form.prev_month")}
        data-testid="period-step-prev"
      >
        <ChevronsLeft aria-hidden />
      </Button>
      <Select value={choice} onValueChange={setPeriod}>
        <SelectTrigger
          aria-label={t("office.period.label")}
          className={cn(
            "bg-card w-auto gap-2 px-3 max-md:h-11 pointer-coarse:h-11",
            className,
          )}
        >
          <CalendarRange className="text-muted-foreground size-4" aria-hidden />
          <span className="text-muted-foreground text-xs">
            {t("office.period.label")}
          </span>
          {/* "2026-10" değil, ay adıyla: "Ekim 2026" (dile göre). */}
          <span
            className="me-auto text-[13px] font-semibold capitalize tabular-nums"
            data-period={choice === ALL_PERIODS ? undefined : choice}
          >
            {choice === ALL_PERIODS
              ? t("office.period.all_short")
              : periodLabel(choice, locale)}
          </span>
        </SelectTrigger>
        <SelectContent className="max-h-80">
          <SelectItem value={ALL_PERIODS}>{t("office.period.all")}</SelectItem>
          {options.map((p) => (
            <SelectItem key={p} value={p}>
              <span className="capitalize">{periodLabel(p, locale)}</span>
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        className={stepClass}
        disabled={!next}
        onClick={() => next && setPeriod(next)}
        aria-label={t("form.next_month")}
        data-testid="period-step-next"
      >
        <ChevronsRight aria-hidden />
      </Button>
    </div>
  );
}
