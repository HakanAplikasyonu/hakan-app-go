"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import { usePathname, useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo } from "react";

import { Button } from "@/components/ui/button";
import { Hint } from "@/components/ui/hint";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useEngagementOptions } from "../hooks/use-office-invoices";
import {
  engagementLabel,
  sortEngagementOptions,
} from "../lib/engagement-options";
import {
  engagementStepKey,
  isTypingTarget,
  positionText,
  stepPosition,
  switchEngagementHref,
} from "../lib/record-stepper";
import { EngagementPicker } from "./engagement-picker";

/**
 * Mükellef başlığında mükellefler arası geçiş (#1167 Faz 5): "‹" önceki,
 * liste, "›" sonraki ve "3 / 42" sırası. Geçişte aynı sekme ve aynı dönem
 * açık kalır (A'nın Kasım faturalarından B'nin Kasım faturalarına).
 * Sıra, ofisin mükellef seçicisindeki sıradır (unvana göre). Kısayol:
 * Alt+← / Alt+→.
 */
export function EngagementSwitcher({
  engagement,
  className,
}: {
  engagement: string;
  className?: string;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const router = useRouter();
  const pathname = usePathname();
  const { options } = useEngagementOptions(slug);
  const sorted = useMemo(() => sortEngagementOptions(options), [options]);
  const pos = useMemo(
    () =>
      stepPosition(
        sorted,
        (o) => o.engagement.toLowerCase() === engagement.toLowerCase(),
      ),
    [sorted, engagement],
  );
  const current = pos.index >= 0 ? sorted[pos.index] : null;

  const hrefFor = useCallback(
    (to: string) =>
      switchEngagementHref(
        pathname,
        typeof window === "undefined" ? "" : window.location.search,
        engagement,
        to,
      ),
    [pathname, engagement],
  );
  const go = useCallback(
    (to: string | undefined) => {
      if (to && to !== engagement) router.push(hrefFor(to));
    },
    [router, hrefFor, engagement],
  );

  const prev = pos.prev?.engagement;
  const next = pos.next?.engagement;

  // Komşu mükelleflerin aynı sekmesi önceden yüklenir: geçiş beklemez.
  useEffect(() => {
    if (prev) router.prefetch(hrefFor(prev));
    if (next) router.prefetch(hrefFor(next));
  }, [prev, next, router, hrefFor]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || isTypingTarget(e.target)) return;
      const step = engagementStepKey(e);
      const to = step < 0 ? prev : step > 0 ? next : undefined;
      if (!step) return;
      // Alt+← tarayıcının "geri"si olmasın; uçtaysa da sayfa kaçmaz.
      e.preventDefault();
      go(to);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [prev, next, go]);

  // Tek mükellefli ofiste geçecek yer yok.
  if (sorted.length < 2) return null;
  const position = positionText(pos);

  return (
    <div
      role="group"
      aria-label={t("office.switcher.label")}
      data-testid="engagement-switcher"
      className={cn(
        "flex w-full min-w-0 items-center gap-1 sm:w-auto",
        className,
      )}
    >
      <Hint label={`${t("office.switcher.prev")} (Alt + ←)`}>
        <Button
          type="button"
          variant="outline"
          size="icon"
          className="shrink-0 max-md:size-11"
          disabled={!prev}
          onClick={() => go(prev)}
          aria-label={t("office.switcher.prev")}
          data-testid="engagement-switcher-prev"
        >
          <ChevronLeft className="size-4" aria-hidden />
        </Button>
      </Hint>
      <EngagementPicker
        options={sorted}
        selected={current}
        onSelect={(to) => go(to)}
        ariaLabel={t("office.switcher.pick", {
          name: current ? engagementLabel(current) : "",
        })}
        className="min-w-0 flex-1 max-md:h-11 sm:w-64 sm:flex-none"
      />
      <Hint label={`${t("office.switcher.next")} (Alt + →)`}>
        <Button
          type="button"
          variant="outline"
          size="icon"
          className="shrink-0 max-md:size-11"
          disabled={!next}
          onClick={() => go(next)}
          aria-label={t("office.switcher.next")}
          data-testid="engagement-switcher-next"
        >
          <ChevronRight className="size-4" aria-hidden />
        </Button>
      </Hint>
      {position ? (
        <span
          className="text-text-2 shrink-0 ps-1 font-mono text-xs tabular-nums"
          data-testid="engagement-switcher-position"
        >
          <span aria-hidden>{position}</span>
          <span className="sr-only">
            {t("office.switcher.position", {
              index: pos.index + 1,
              total: pos.total,
            })}
          </span>
        </span>
      ) : null}
    </div>
  );
}
