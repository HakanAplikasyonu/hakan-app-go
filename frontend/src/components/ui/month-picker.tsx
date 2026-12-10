"use client";

import { format } from "date-fns";
import {
  CalendarIcon,
  ChevronLeft,
  ChevronRight,
  ChevronsLeft,
  ChevronsRight,
} from "lucide-react";
import * as React from "react";

import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { dateFnsLocale } from "@/lib/utils/format";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

export type MonthPickerProps = {
  id?: string;
  /** `yyyy-MM`; boşsa seçim yok. */
  value?: string;
  onChange?: (value: string) => void;
  /** Seçilebilecek en erken ve en geç ay (`yyyy-MM`, dâhil). */
  min?: string;
  max?: string;
  placeholder?: string;
  disabled?: boolean;
  /** Seçimi kaldırma düğmesi (boş değer geçerliyse). */
  clearable?: boolean;
  /**
   * Yanında « ve » düğmeleri: bir önceki / sonraki aya tek tıkla geçilir
   * (dönem seçicilerde, #1167 Faz 5). `min` / `max` dışına çıkmaz.
   */
  stepper?: boolean;
  className?: string;
  align?: React.ComponentProps<typeof PopoverContent>["align"];
  "aria-label"?: string;
  "data-testid"?: string;
  "aria-invalid"?: boolean;
};

const MONTHS = Array.from({ length: 12 }, (_, i) => i);

export function parseMonthValue(
  value: string | undefined,
): { year: number; month: number } | undefined {
  const m = /^(\d{4})-(\d{2})$/.exec(value ?? "");
  if (!m) return undefined;
  const month = Number(m[2]) - 1;
  if (month < 0 || month > 11) return undefined;
  return { year: Number(m[1]), month };
}

export function formatMonthValue(year: number, month: number): string {
  return `${String(year).padStart(4, "0")}-${String(month + 1).padStart(2, "0")}`;
}

/** `yyyy-MM` değerini `delta` ay kaydırır; değer geçersizse undefined. */
export function shiftMonthValue(
  value: string | undefined,
  delta: number,
): string | undefined {
  const p = parseMonthValue(value);
  if (!p) return undefined;
  const total = p.year * 12 + p.month + delta;
  return formatMonthValue(Math.floor(total / 12), ((total % 12) + 12) % 12);
}

/**
 * Bir önceki / sonraki ay: seçim yoksa ya da `min` / `max` dışına
 * düşüyorsa undefined (düğme pasif).
 */
export function monthStep(
  value: string | undefined,
  delta: -1 | 1,
  min?: string,
  max?: string,
): string | undefined {
  const next = shiftMonthValue(value, delta);
  if (!next) return undefined;
  if ((min != null && next < min) || (max != null && next > max))
    return undefined;
  return next;
}

/**
 * Ay seçici (Popover + ay ızgarası); native `type="month"` yerine kullanılır.
 * Değer her zaman `yyyy-MM` biçimindedir. Ay adları uygulama diline göre gelir.
 */
export function MonthPicker({
  id,
  value,
  onChange,
  min,
  max,
  placeholder,
  disabled,
  clearable = false,
  stepper = false,
  className,
  align = "start",
  "aria-label": ariaLabel,
  "data-testid": testId,
  "aria-invalid": ariaInvalid,
}: MonthPickerProps) {
  const { locale, t } = useLocale();
  const dfLocale = dateFnsLocale(locale);
  const selected = parseMonthValue(value);
  const [open, setOpen] = React.useState(false);
  const [year, setYear] = React.useState(
    () => selected?.year ?? new Date().getFullYear(),
  );

  const handleOpenChange = (next: boolean) => {
    if (next) setYear(selected?.year ?? new Date().getFullYear());
    setOpen(next);
  };

  const isDisabled = (month: number) => {
    const v = formatMonthValue(year, month);
    return (min != null && v < min) || (max != null && v > max);
  };
  const minYear = parseMonthValue(min)?.year;
  const maxYear = parseMonthValue(max)?.year;

  const text = selected
    ? format(new Date(selected.year, selected.month, 1), "LLLL yyyy", {
        locale: dfLocale,
      })
    : (placeholder ?? t("form.pick_month"));

  const picker = (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <PopoverTrigger asChild>
        <Button
          id={id}
          type="button"
          variant="outline"
          disabled={disabled}
          // Görünen yazı erişilebilir adın içinde kalır (WCAG 2.5.3).
          aria-label={ariaLabel ? `${ariaLabel}: ${text}` : undefined}
          data-testid={testId}
          data-value={value || undefined}
          aria-invalid={ariaInvalid}
          data-empty={!selected}
          className={cn(
            "data-[empty=true]:text-muted-foreground h-9 w-full justify-start gap-2 px-3 font-normal",
            className,
          )}
        >
          <CalendarIcon className="text-muted-foreground size-4" />
          {text}
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-64 p-3" align={align}>
        <div className="mb-2 flex items-center justify-between">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("form.prev_year")}
            disabled={minYear != null && year <= minYear}
            onClick={() => setYear((y) => y - 1)}
          >
            <ChevronLeft />
          </Button>
          <span className="text-sm font-medium tabular-nums" aria-live="polite">
            {year}
          </span>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("form.next_year")}
            disabled={maxYear != null && year >= maxYear}
            onClick={() => setYear((y) => y + 1)}
          >
            <ChevronRight />
          </Button>
        </div>
        <div className="grid grid-cols-3 gap-1">
          {MONTHS.map((month) => {
            const active = selected?.year === year && selected.month === month;
            return (
              <Button
                key={month}
                variant={active ? "default" : "ghost"}
                size="sm"
                aria-pressed={active}
                disabled={isDisabled(month)}
                onClick={() => {
                  onChange?.(formatMonthValue(year, month));
                  setOpen(false);
                }}
              >
                {format(new Date(year, month, 1), "LLL", { locale: dfLocale })}
              </Button>
            );
          })}
        </div>
        {clearable && selected ? (
          <Button
            variant="ghost"
            size="sm"
            className="mt-2 w-full"
            onClick={() => {
              onChange?.("");
              setOpen(false);
            }}
          >
            {t("form.clear_month")}
          </Button>
        ) : null}
      </PopoverContent>
    </Popover>
  );
  if (!stepper) return picker;
  const prev = monthStep(value, -1, min, max);
  const next = monthStep(value, 1, min, max);
  return (
    <span className="inline-flex items-center gap-1">
      <Button
        type="button"
        variant="outline"
        size="icon-sm"
        className="pointer-coarse:size-11"
        aria-label={t("form.prev_month")}
        disabled={disabled || !prev}
        onClick={() => prev && onChange?.(prev)}
        data-testid={testId ? `${testId}-prev` : "month-step-prev"}
      >
        <ChevronsLeft aria-hidden />
      </Button>
      {picker}
      <Button
        type="button"
        variant="outline"
        size="icon-sm"
        className="pointer-coarse:size-11"
        aria-label={t("form.next_month")}
        disabled={disabled || !next}
        onClick={() => next && onChange?.(next)}
        data-testid={testId ? `${testId}-next` : "month-step-next"}
      >
        <ChevronsRight aria-hidden />
      </Button>
    </span>
  );
}
