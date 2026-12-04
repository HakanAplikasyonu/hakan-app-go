"use client";

import * as React from "react";

import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { cn } from "@/lib/utils";

export type SelectFieldOption = {
  /** Boş metin de olabilir ("Tümü" gibi). */
  value: string;
  label: React.ReactNode;
  disabled?: boolean;
};

export type SelectFieldProps = {
  id?: string;
  value: string;
  onValueChange: (value: string) => void;
  options: SelectFieldOption[];
  /** Seçim yokken görünen yazı (değer seçeneklerde yoksa). */
  placeholder?: string;
  disabled?: boolean;
  required?: boolean;
  size?: "default" | "sm";
  className?: string;
  autoFocus?: boolean;
  /** İçerik arayüz dilinden farklıysa. */
  lang?: string;
  "aria-label"?: string;
  "aria-describedby"?: string;
  "aria-invalid"?: boolean;
  "data-testid"?: string;
};

// Radix boş değerli seçenek kabul etmez.
const EMPTY = "__empty__";

/**
 * Seçenek listesi olan seçim alanı. Form, diyalog ve ayar ekranlarında
 * tarayıcının kutusunu açan `NativeSelect` yerine kullanılır.
 */
export function SelectField({
  value,
  onValueChange,
  options,
  placeholder,
  disabled,
  required,
  className,
  ...trigger
}: SelectFieldProps) {
  const known = options.some((o) => o.value === value);
  return (
    <Select
      value={known ? value || EMPTY : ""}
      onValueChange={(v) => onValueChange(v === EMPTY ? "" : v)}
      disabled={disabled}
      required={required}
    >
      <SelectTrigger
        data-value={value}
        // Genişlik içeriğe göre; tam genişlik isteyen ekran `w-full` verir.
        className={cn("w-auto max-w-full min-w-32 gap-2", className)}
        {...trigger}
      >
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent>
        {options.map((o) => (
          <SelectItem
            key={o.value}
            value={o.value || EMPTY}
            disabled={o.disabled}
            data-option={o.value}
          >
            {o.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
