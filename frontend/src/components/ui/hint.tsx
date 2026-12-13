"use client";

import { CircleHelp } from "lucide-react";
import type { ReactNode } from "react";

import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

/**
 * Düğme ipucu (`title=` yerine): dokunmatikte ve klavyede de görünür.
 * `label` boşsa yalnızca çocuk çizilir. Devre dışı düğme fare olayı
 * almadığından `wrap` ile odaklanabilir bir sarmalayıcı tetikleyici olur
 * (ör. "neden basılamıyor" açıklaması).
 */
export function Hint({
  label,
  children,
  wrap = false,
  side = "top",
}: {
  label?: ReactNode;
  children: ReactNode;
  wrap?: boolean;
  side?: "top" | "bottom" | "left" | "right";
}) {
  if (!label) return <>{children}</>;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        {wrap ? (
          <span tabIndex={0} className="inline-flex rounded-md">
            {children}
          </span>
        ) : (
          children
        )}
      </TooltipTrigger>
      <TooltipContent side={side}>{label}</TooltipContent>
    </Tooltip>
  );
}

/**
 * Kısa açıklamanın yanındaki "?" ipucu: ayrıntı (kural, formül, uzun not)
 * sayfayı kaplamaz, odaklanınca ya da üzerine gelince görünür. Ekran
 * okuyucu için ayrıntı düğmenin adında da okunur.
 */
export function InfoHint({
  children,
  className,
  side = "top",
}: {
  children: ReactNode;
  className?: string;
  side?: "top" | "bottom" | "left" | "right";
}) {
  const { t } = useLocale();
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          aria-label={
            typeof children === "string"
              ? `${t("common.more_info")}: ${children}`
              : t("common.more_info")
          }
          className={cn(
            "text-text-3 hover:text-foreground focus-visible:ring-ring inline-flex size-5 shrink-0 items-center justify-center rounded-full align-middle focus-visible:ring-2 focus-visible:outline-none pointer-coarse:size-8",
            className,
          )}
          data-slot="info-hint"
        >
          <CircleHelp className="size-3.5" aria-hidden />
        </button>
      </TooltipTrigger>
      <TooltipContent side={side} className="max-w-sm text-left">
        {children}
      </TooltipContent>
    </Tooltip>
  );
}
