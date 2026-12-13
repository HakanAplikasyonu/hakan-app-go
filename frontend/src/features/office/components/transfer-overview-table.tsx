"use client";

import { ArrowRight, CircleCheck, Clock, Loader2 } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";

import { EmptyState } from "@/components/common/empty-state";
import { statusToneClass, type StatusTone } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { Hint } from "@/components/ui/hint";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useOfficeMonthTransfers } from "../hooks/use-agent-tasks";
import { useOfficeMonthKinds } from "../hooks/use-journals";
import { useOfficeMatrix } from "../hooks/use-office-data";
import type { LucaKind } from "../lib/luca-kinds";
import type { PreviewKind } from "../lib/luca-preview";
import {
  OVERVIEW_KINDS,
  overviewRows,
  type OverviewCell,
  type OverviewState,
} from "../lib/transfer-overview";
import { useOfficePeriod, usePeriodText } from "../period";
import { Panel } from "./office-ui";

/** Sütun başlıkları ay ekranının tür kartlarıyla aynı adla. */
const HEADER_KIND: Record<LucaKind, PreviewKind> = {
  incoming_invoices: "purchase_invoice",
  outgoing_invoices: "sales_invoice",
  expenses: "expense",
  z: "z_report",
  bank: "bank",
  journals: "other",
};

const TONE: Record<OverviewState, StatusTone> = {
  none: "neutral",
  waiting: "warn",
  partial: "warn",
  sent: "ok",
  open: "info",
  running: "info",
};

type T = (key: string, params?: Record<string, string | number>) => string;

/** Hücrenin kısa metni: "3 fiş · bekliyor", "5 fiş · aktarıldı". */
export function cellText(t: T, c: OverviewCell): string {
  const count = c.total;
  switch (c.state) {
    case "none":
      return t("office.transfers.overview_none");
    case "waiting":
      return t("office.transfers.overview_waiting", { count });
    case "partial":
      return t("office.transfers.overview_partial", {
        count,
        waiting: c.waiting,
      });
    case "sent":
      return count
        ? t("office.transfers.overview_sent_count", { count })
        : t("office.transfers.overview_sent");
    case "open":
      return count
        ? t("office.transfers.overview_open_count", { count })
        : t("office.transfers.overview_open");
    case "running":
      return count
        ? t("office.transfers.overview_running_count", { count })
        : t("office.transfers.overview_running");
  }
}

/** Hücre: türün bu ayki durumu, renkli rozet ve fiş sayısıyla. */
function StateCell({ c }: { c: OverviewCell }) {
  const { t } = useLocale();
  const text = cellText(t, c);
  if (c.state === "none")
    return <span className="text-muted-foreground text-xs">{text}</span>;
  const Icon =
    c.state === "sent"
      ? CircleCheck
      : c.state === "running"
        ? Loader2
        : c.state === "open"
          ? Clock
          : null;
  const detail =
    c.total && c.state !== "waiting"
      ? t("office.transfers.overview_detail", {
          count: c.total,
          exported: c.exported,
          waiting: c.waiting,
        })
      : undefined;
  const badge = (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium whitespace-nowrap tabular-nums",
        statusToneClass[TONE[c.state]],
      )}
      tabIndex={detail ? 0 : undefined}
    >
      {Icon ? (
        <Icon
          className={cn("size-3.5", c.state === "running" && "animate-spin")}
          aria-hidden
        />
      ) : null}
      {text}
    </span>
  );
  return <Hint label={detail}>{badge}</Hint>;
}

/**
 * Aktarımlar özeti (#1167): ofisin mükellefleri × üst çubukta seçili ay,
 * her türün gerçek durumu (kaç fiş, kaçı aktarıldı, yardımcının aktarımı).
 * "Gönder" mükellefin ay ekranını açar; seçim ve aktarım orada. Veri üç
 * istekten: dönem matrisi (mükellefler), ayın fiş sayıları ve ayın
 * "Luca'ya aktar" görevleri.
 */
export function TransferOverviewTable() {
  const { t } = useLocale();
  const { slug } = useTenant();
  const periodText = usePeriodText();
  const { period: selected, focus } = useOfficePeriod();
  const period = selected ?? focus;
  const [query, setQuery] = useState("");
  const matrix = useOfficeMatrix();
  const tasks = useOfficeMonthTransfers(slug, period);
  const counts = useOfficeMonthKinds(slug, period);
  const rows = useMemo(
    () =>
      overviewRows(
        matrix.data?.items ?? [],
        tasks.data?.items ?? [],
        period,
        query,
        counts.data?.items ?? [],
      ),
    [matrix.data, tasks.data, counts.data, period, query],
  );

  return (
    <Panel
      title={t("office.transfers.overview_title", {
        period: periodText(period),
      })}
      description={t("office.transfers.overview_description")}
      details={t("office.transfers.overview_details")}
      actions={
        <Input
          type="search"
          className="h-8 w-56"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={t("office.transfers.overview_search")}
          aria-label={t("office.transfers.overview_search")}
          data-testid="transfer-overview-search"
        />
      }
    >
      <div className="p-4" data-testid="transfer-overview">
        {matrix.isLoading || counts.isLoading ? (
          <Skeleton className="h-48 w-full" />
        ) : matrix.isError ? (
          <EmptyState title={t("office.load_failed")} />
        ) : !rows.length ? (
          <EmptyState title={t("office.transfers.overview_empty")} />
        ) : (
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("office.col_taxpayer")}</TableHead>
                  {OVERVIEW_KINDS.map((k) => (
                    <TableHead key={k}>
                      {t(`office.month.kind_short.${HEADER_KIND[k]}`)}
                    </TableHead>
                  ))}
                  <TableHead />
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((r) => (
                  <TableRow
                    key={r.engagement}
                    data-testid="transfer-overview-row"
                    data-engagement={r.engagement}
                  >
                    <TableCell className="font-medium">{r.title}</TableCell>
                    {r.states.map((s) => (
                      <TableCell
                        key={s.kind}
                        data-kind={s.kind}
                        data-state={s.state}
                        data-total={s.total}
                      >
                        <StateCell c={s} />
                      </TableCell>
                    ))}
                    <TableCell className="text-right">
                      <Button
                        asChild
                        size="sm"
                        variant={r.waiting ? "default" : "outline"}
                      >
                        <Link
                          href={routes.tenant.engagementMonth(
                            slug,
                            r.engagement,
                            { period },
                          )}
                          data-testid="transfer-overview-send"
                        >
                          {t("office.transfers.overview_send")}
                          <ArrowRight className="size-3.5" aria-hidden />
                        </Link>
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </div>
    </Panel>
  );
}
