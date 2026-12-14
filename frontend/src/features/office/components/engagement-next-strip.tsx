"use client";

import { ArrowRight, CircleCheck } from "lucide-react";
import Link from "next/link";
import { useMemo } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { DOC_TASKS_ANCHOR, routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useOfficeDashboard } from "../hooks/use-office-data";
import {
  priorityHref,
  taxpayerPriorities,
  type Priority,
} from "../lib/today-priorities";
import { usePeriodText } from "../period";
import type { PeriodMatrixRow } from "../services/periods.service";
import { CHIP_DOT, periodCrown } from "./engagement-layout";
import { actionKey, usePriorityInput } from "./today-priorities";

type Cell = PeriodMatrixRow["cells"][number];

const toneDot: Record<Priority["tone"], string> = {
  danger: "bg-status-blocking",
  warn: "bg-status-warning",
  info: "bg-text-3",
};

/** Satırdan sonra en çok kaç iş "Sonra:" altında adıyla yazılır. */
const NEXT_SHOWN = 3;

/**
 * Mükellef Özeti'nin başlık şeridi (#1167 UX): solda bu mükellefin
 * "Sıradaki iş"i (ana sayfadaki "Bugün" ile aynı kurallar, yalnız bu
 * mükellef) ve tek düğme; sağda seçili ayın durumu. Sayılar Özet'te yalnız
 * burada yazar (dönem çipleri yalnız renk gösterir).
 */
export function EngagementNextStrip({
  engagement,
  row,
  cell,
  period,
  overdueRequests,
}: {
  engagement: string;
  row: PeriodMatrixRow;
  cell: Cell | undefined;
  period: string;
  /** Mükellefin son tarihi geçmiş açık belge isteği (yüklenmediyse null). */
  overdueRequests: number | null;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const periodText = usePeriodText();
  const dashboard = useOfficeDashboard();
  const rows = useMemo(() => [row], [row]);
  const { input } = usePriorityInput({
    dashboard: dashboard.data,
    rows,
    period,
  });
  const blockersAllowed = !!dashboard.data?.warnings;
  const list = useMemo(
    () =>
      taxpayerPriorities(input, engagement, {
        blockers: blockersAllowed ? (cell?.open_blockers ?? 0) : null,
        overdueRequests,
      }),
    [input, engagement, blockersAllowed, cell, overdueRequests],
  );
  // Geciken istekler bu sayfanın "Açık belge istekleri" bölümünde.
  const href = (p: Priority) =>
    p.kind === "overdue_requests"
      ? `#${DOC_TASKS_ANCHOR}`
      : priorityHref(p, slug, period);
  const [first, ...rest] = list;
  const state = cell ? periodCrown(cell).key : null;

  return (
    <section
      aria-labelledby="engagement-next-title"
      data-testid="engagement-next-strip"
      className="bg-card grid overflow-hidden rounded-xl border md:grid-cols-[minmax(0,1fr)_auto]"
    >
      <div className="min-w-0 px-4 py-3">
        <h2
          id="engagement-next-title"
          className="text-text-2 text-xs font-medium"
        >
          {t("office.engagement.next_title")}
        </h2>
        {dashboard.isLoading ? (
          <Skeleton className="mt-2 h-8 w-full max-w-md" />
        ) : first ? (
          <>
            <div
              className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-2"
              data-testid="engagement-next-first"
              data-kind={first.kind}
            >
              <p className="flex min-w-0 items-center gap-2 text-sm font-semibold">
                <span
                  aria-hidden
                  className={cn(
                    "size-2 shrink-0 rounded-full",
                    toneDot[first.tone],
                  )}
                />
                {first.tone === "danger" ? (
                  <span className="sr-only">{t("office.today.urgent")}: </span>
                ) : null}
                {t(`office.today.kind_${first.kind}`, { count: first.count })}
              </p>
              <Button
                asChild
                size="sm"
                variant={first.tone === "danger" ? "default" : "outline"}
                className="max-sm:min-h-11"
              >
                <Link href={href(first)} data-testid="engagement-next-action">
                  {t(actionKey(first))}
                  <ArrowRight className="size-3.5" aria-hidden />
                </Link>
              </Button>
            </div>
            {rest.length ? (
              <div className="text-text-2 mt-1.5 flex flex-col text-xs md:flex-row md:flex-wrap md:items-baseline md:gap-x-1">
                <span>{t("office.engagement.next_then")}</span>
                {rest.slice(0, NEXT_SHOWN).map((p, i) => (
                  <span key={p.kind} className="md:inline">
                    {i > 0 ? (
                      <span aria-hidden className="max-md:hidden">
                        {"· "}
                      </span>
                    ) : null}
                    <Link
                      href={href(p)}
                      className="hover:text-foreground underline-offset-2 hover:underline max-md:flex max-md:min-h-11 max-md:items-center"
                    >
                      {t(`office.today.kind_${p.kind}`, { count: p.count })}
                    </Link>
                  </span>
                ))}
                {rest.length > NEXT_SHOWN ? (
                  <span>
                    {t("office.engagement.next_more", {
                      count: rest.length - NEXT_SHOWN,
                    })}
                  </span>
                ) : null}
              </div>
            ) : null}
          </>
        ) : (
          <p
            className="text-text-2 mt-1 flex items-center gap-2 text-sm"
            data-testid="engagement-next-empty"
          >
            <CircleCheck className="text-ok size-4" aria-hidden />
            {t("office.engagement.next_empty")}
          </p>
        )}
      </div>
      {cell && state ? (
        <div
          className="border-t px-4 py-3 md:min-w-56 md:border-t-0 md:border-l"
          data-testid="engagement-month-status"
        >
          <p className="text-text-2 text-xs">{periodText(cell.period)}</p>
          <p className="mt-1 flex items-center gap-2 text-sm font-semibold">
            <span
              aria-hidden
              className={cn("size-2 shrink-0 rounded-full", CHIP_DOT[state])}
            />
            {t(`office.engagement.state_${state}`)}
          </p>
          {cell.open_warnings > 0 ? (
            <Link
              href={routes.tenant.engagementWarnings(slug, engagement)}
              className="text-brand-text mt-0.5 inline-flex text-xs hover:underline max-md:min-h-11 max-md:items-center"
            >
              {t("office.engagement.strip_open_warnings", {
                count: cell.open_warnings,
              })}
            </Link>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
