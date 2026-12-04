"use client";

import * as React from "react";

import { Input } from "@/components/ui/input";
import { formatAmount, parseSignedAmountInput } from "@/lib/decimal";
import { cn } from "@/lib/utils";

/**
 * Yazılan metinden sayı dışındaki karakterleri atar. Tam sayı alanında yalnız
 * rakam kalır; ondalık alanda virgül ve nokta da kalır (Türkçe yazım).
 */
export function cleanNumberText(
  text: string,
  { decimal = false, negative = false } = {},
): string {
  const body = text.replace(decimal ? /[^\d.,]/g : /\D/g, "");
  return negative && text.trim().startsWith("-") ? `-${body}` : body;
}

export type NumberInputProps = Omit<
  React.InputHTMLAttributes<HTMLInputElement>,
  "type" | "inputMode" | "min" | "max" | "step"
> & {
  /** Virgüllü değer (oran, kur). Varsayılan: tam sayı. */
  decimal?: boolean;
};

/**
 * Sayı alanı; native `type="number"` yerine kullanılır. Fare tekerleğiyle
 * değişmez, ok düğmesi çizmez, telefonda sayı klavyesi açar. Değer metindir.
 * Tutar için `MoneyInput`.
 */
export const NumberInput = React.forwardRef<HTMLInputElement, NumberInputProps>(
  ({ decimal = false, className, onChange, ...props }, ref) => (
    <Input
      ref={ref}
      type="text"
      inputMode={decimal ? "decimal" : "numeric"}
      autoComplete="off"
      className={cn("tabular-nums", className)}
      onChange={(e) => {
        const el = e.currentTarget;
        const next = cleanNumberText(el.value, { decimal });
        if (next !== el.value) el.value = next;
        onChange?.(e);
      }}
      {...props}
    />
  ),
);
NumberInput.displayName = "NumberInput";

export type MoneyInputProps = Omit<
  React.InputHTMLAttributes<HTMLInputElement>,
  "type" | "inputMode" | "min" | "max" | "step" | "value" | "onChange"
> & {
  /** Alandaki metin ("1.250,50"). API'ye `parseAmountInput` ile çevrilir. */
  value: string;
  onValueChange: (text: string) => void;
  /** Eksi tutar da yazılabilir (düzeltme fişi gibi). */
  negative?: boolean;
};

/**
 * Tutar alanı. Türkçe yazılır; odak çıkınca okunan tutar "1.250,50" olarak
 * gösterilir, böylece "1.250" ile "1,25" karışmaz. Okunamayan metin olduğu
 * gibi kalır ve alan hatalı işaretlenir.
 */
export const MoneyInput = React.forwardRef<HTMLInputElement, MoneyInputProps>(
  (
    { value, onValueChange, negative = false, className, onBlur, ...props },
    ref,
  ) => (
    <Input
      ref={ref}
      type="text"
      inputMode={negative ? undefined : "decimal"}
      autoComplete="off"
      aria-invalid={
        (value !== "-" && parseSignedAmountInput(value) === null) || undefined
      }
      className={cn("tabular-nums", className)}
      value={value}
      onChange={(e) =>
        onValueChange(
          cleanNumberText(e.target.value, { decimal: true, negative }),
        )
      }
      onBlur={(e) => {
        const parsed = parseSignedAmountInput(value);
        if (parsed) {
          const text = formatAmount(parsed);
          if (text !== value) onValueChange(text);
        }
        onBlur?.(e);
      }}
      {...props}
    />
  ),
);
MoneyInput.displayName = "MoneyInput";
