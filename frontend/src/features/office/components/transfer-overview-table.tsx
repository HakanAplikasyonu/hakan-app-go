"use client";

import { ArrowRight, CircleCheck, Clock, Loader2 } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";

import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MonthPicker } from "@/components/ui/month-picker";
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
import { useLocale } from "@/providers/locale-provider";

import { useOfficeMonthTransfers } from "../hooks/use-agent-tasks";
import { useOfficeMatrix } from "../hooks/use-office-data";
import type { KindMonthState } from "../lib/luca-kinds";
import { OVERVIEW_KINDS, overviewRows } from "../lib/transfer-overview";
import { isPeriod, useOfficePeriod, usePeriodText } from "../period";
import { Panel } from "./office-ui";

/** Hücre: türün bu ayki Luca durumu, simgeyle ve sade metinle. */
function StateCell({ s }: { s: KindMonthState }) {
  const { t } = useLocale();
  if (s.state === "none")
    return (
      <span className="text-muted-foreground text-xs">
        {t("office.transfers.overview_none")}
      </span>
    );
  const [Icon, text, tone] =
    s.state === "sent"
      ? [CircleCheck, t("office.transfers.overview_sent"), "text-status-ok"]
      : s.state === "running"
        ? [Loader2, t("office.transfers.overview_running"), "text-brand-text"]
        : [Clock, t("office.transfers.overview_open"), "text-status-warning"];
  return (
    <span className={`inline-flex items-center gap-1 text-xs ${tone}`}>
      <Icon
        className={`size-3.5 ${s.state === "running" ? "animate-spin" : ""}`}
        aria-hidden
      />
      {text}
    </span>
  );
}

/**
 * Aktarımlar özeti (#1167): ofisin mükellefleri × seçili ay, her türün Luca
 * durumu. "Gönder" mükellefin ay ekranını açar; seçim ve aktarım orada
 * (türler ayrı gider). Veri iki istekten: dönem matrisi (mükellefler) ve
 * ayın "Luca'ya aktar" görevleri.
 */
export function TransferOverviewTable() {
  const { t } = useLocale();
  const { slug } = useTenant();
  const periodText = usePeriodText();
  const { period: selected, focus, filterTo } = useOfficePeriod();
  const period = selected ?? focus;
  const [query, setQuery] = useState("");
  const matrix = useOfficeMatrix();
  const tasks = useOfficeMonthTransfers(slug, period);
  const rows = useMemo(
    () =>
      overviewRows(
        matrix.data?.items ?? [],
        tasks.data?.items ?? [],
        period,
        query,
      ),
    [matrix.data, tasks.data, period, query],
  );

  return (
    <Panel
      title={t("office.transfers.overview_title", {
        period: periodText(period),
      })}
      description={t("office.transfers.overview_description")}
    >
      <div className="space-y-3 p-4" data-testid="transfer-overview">
        <div className="flex flex-wrap items-center gap-3">
          <div className="flex items-center gap-2 text-xs">
            <Label
              htmlFor="transfers-period"
              className="text-muted-foreground text-xs font-normal"
            >
              {t("office.api.col_period")}
            </Label>
            <MonthPicker
              id="transfers-period"
              stepper
              className="h-8 w-40"
              value={period}
              onChange={(v) => (isPeriod(v) ? filterTo(v) : null)}
            />
          </div>
          <Input
            className="h-8 w-56"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t("office.transfers.overview_search")}
            aria-label={t("office.transfers.overview_search")}
            data-testid="transfer-overview-search"
          />
        </div>
        {matrix.isLoading ? (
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
                      {t(`office.luca_helper.file_${k}`)}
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
                      >
                        <StateCell s={s} />
                      </TableCell>
                    ))}
                    <TableCell className="text-right">
                      <Button asChild size="sm" variant="outline">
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
