"use client";

import { ArrowLeft, ArrowRight } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { usePeriodMatrixAt } from "../hooks/use-office-data";
import {
  officeReturnKind,
  parseQueue,
  queueHref,
  queueNeighbors,
  queuePageHref,
  queueRows,
  type QueueStage,
} from "../lib/tax-return-queue";

export type TaxReturnQueue = {
  stage: QueueStage | null;
  /** Sıradaki yeri (0'dan); sıradan çıktıysa -1. */
  index: number;
  total: number;
  prevHref: string | null;
  nextHref: string | null;
  backHref: string;
};

/**
 * Mükellefin beyan ekranı ofis beyan sırasından açıldıysa (`?queue=`) sıranın
 * önceki / sonraki mükellefi. Sıra, tablonun aynı süzgeci ve sırasıyla dönem
 * matrisinden yeniden kurulur (önbellekteki aynı sorgu); beyan türü korunur.
 * Sıradan açılmadıysa null ve matris istenmez.
 *
 * `useSearchParams` kullandığı için çağıran bileşen Suspense içinde olmalı.
 */
export function useTaxReturnQueue(
  engagement: string,
  kind: string,
  period: string,
): TaxReturnQueue | null {
  const { slug } = useTenant();
  const origin = parseQueue(useSearchParams());
  const active = origin !== null;
  const stage = origin?.stage ?? null;
  const filter = origin?.filter ?? "all";
  const matrix = usePeriodMatrixAt(period, active);
  const ids = useMemo(
    () =>
      active
        ? queueRows(
            (matrix.data?.items ?? []).map((r) => ({
              ...r,
              cell: r.cells.find((c) => c.period === period),
            })),
            { kind: officeReturnKind(kind), stage, filter },
          ).map((r) => r.engagement_uuid)
        : [],
    [active, matrix.data, period, kind, stage, filter],
  );
  // Son bilinen yer: beyanı verilen mükellef sıradan çıkınca "sonraki"
  // onun yerine gelen satırdır.
  const at = ids.indexOf(engagement);
  const [last, setLast] = useState(at);
  if (at >= 0 && at !== last) setLast(at);

  if (!active) return null;
  const n = queueNeighbors(ids, engagement, last);
  const to = (id: string | null) =>
    id ? queueHref(slug, id, kind, period, { stage, filter }) : null;
  return {
    stage,
    index: n.index,
    total: n.total,
    prevHref: to(n.prev),
    nextHref: to(n.next),
    backHref: queuePageHref(slug, kind, period, { stage, filter }),
  };
}

/**
 * Sıra çubuğu: sıraya dönüş, sıradaki yer ve önceki / sonraki mükellef.
 * Beyan verildiyse "Sonraki mükellef" öne çıkar (ver → sonraki → ver).
 */
export function TaxReturnQueueNav({
  queue,
  filed,
}: {
  queue: TaxReturnQueue;
  filed: boolean;
}) {
  const { t } = useLocale();
  return (
    <nav
      aria-label={t("office.tax_returns.queue.nav")}
      data-testid="tax-return-queue-nav"
      className="border-line bg-surface flex flex-wrap items-center gap-x-3 gap-y-2 rounded-xl border px-3 py-2 text-sm"
    >
      <Link
        href={queue.backHref}
        className="text-brand-text flex min-h-11 items-center hover:underline md:min-h-0"
      >
        {t("office.tax_returns.queue.back")}
      </Link>
      <span className="text-text-2">
        {queue.stage
          ? t(`office.tax_returns.office.stage_${queue.stage}`)
          : t("office.tax_returns.office.filter_all")}
        {queue.index >= 0 ? (
          <span className="tabular-nums" data-testid="tax-return-queue-position">
            {" · "}
            {t("office.warning_sheet.position", {
              index: queue.index + 1,
              total: queue.total,
            })}
          </span>
        ) : null}
      </span>
      <span className="ms-auto flex flex-wrap gap-2">
        {queue.prevHref ? (
          <Button
            asChild
            variant="outline"
            size="sm"
            className="max-md:min-h-11"
          >
            <Link href={queue.prevHref} data-testid="tax-return-queue-prev">
              <ArrowLeft className="size-4" aria-hidden />
              {t("office.tax_returns.queue.prev")}
            </Link>
          </Button>
        ) : (
          <Button variant="outline" size="sm" className="max-md:min-h-11" disabled>
            <ArrowLeft className="size-4" aria-hidden />
            {t("office.tax_returns.queue.prev")}
          </Button>
        )}
        {queue.nextHref ? (
          <Button
            asChild
            variant={filed ? "default" : "outline"}
            size="sm"
            className="max-md:min-h-11"
          >
            <Link href={queue.nextHref} data-testid="tax-return-queue-next">
              {t("office.tax_returns.queue.next")}
              <ArrowRight className="size-4" aria-hidden />
            </Link>
          </Button>
        ) : (
          <Button variant="outline" size="sm" className="max-md:min-h-11" disabled>
            {t("office.tax_returns.queue.next")}
            <ArrowRight className="size-4" aria-hidden />
          </Button>
        )}
      </span>
    </nav>
  );
}
