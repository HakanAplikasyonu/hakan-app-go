"use client";

import type { ColumnDef } from "@tanstack/react-table";
import { Download, Link2, ListChecks, Square } from "lucide-react";
import Link from "next/link";
import { useMemo } from "react";
import { toast } from "sonner";

import { EntityTable } from "@/components/entity";
import {
  createColumn,
  createSelectColumnDef,
  createStatusColumn,
  type StatusVariant,
} from "@/components/tables";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

import { useLucaOnboarding } from "../hooks/use-agent-tasks";
import { chartCounts, firmsCsv, linkItems } from "../lib/luca-onboarding";
import type {
  LucaOnboardingFirm,
  LucaOnboardingTaxpayer,
} from "../services/agent-tasks.service";

const FIRM_STATUS: Record<string, StatusVariant> = {
  link: { labelKey: "office.luca_onboarding.firm_link", tone: "info" },
  add: { labelKey: "office.luca_onboarding.firm_add", tone: "warn" },
  manual: { labelKey: "office.luca_onboarding.firm_manual", tone: "neutral" },
};

const CHART_STATE: Record<string, StatusVariant> = {
  not_read: {
    labelKey: "office.luca_onboarding.chart_not_read",
    tone: "neutral",
  },
  queued: { labelKey: "office.luca_onboarding.chart_queued", tone: "info" },
  running: { labelKey: "office.luca_onboarding.chart_running", tone: "info" },
  done: { labelKey: "office.luca_onboarding.chart_done", tone: "ok" },
  incomplete: {
    labelKey: "office.luca_onboarding.chart_incomplete",
    tone: "warn",
  },
  failed: { labelKey: "office.luca_onboarding.chart_failed", tone: "danger" },
};

function saveCsv(text: string, name: string) {
  // Excel Türkçe harfleri doğru açsın diye UTF-8 BOM ile.
  const blob = new Blob(["﻿", text], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  URL.revokeObjectURL(url);
}

/**
 * Luca'dan kurulum (göç 000283): ofis Luca'daki firmalarını HAKAN'a bağlar
 * ve her mükellefin hesap planını tek tıkla Luca'dan çeker. Yardımcı
 * okumaları birer birer yapar, Luca'ya hiçbir şey yazmaz. HAKAN'da olmayan
 * firma burada açılmaz: mükellef ekleme isteğiyle (onay e-postası) eklenir.
 */
export function LucaOnboardingCard({
  enabled,
  canAct,
}: {
  enabled: boolean;
  canAct: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { query, start, cancel, link } = useLucaOnboarding(slug, enabled);
  const data = query.data;
  const firms = useMemo(() => data?.firms ?? [], [data]);
  const taxpayers = useMemo(() => data?.taxpayers ?? [], [data]);
  const counts = data ? chartCounts(data.progress) : null;
  const linkable = linkItems(firms);
  const addable = firms.filter((f) => f.status === "add").length;
  const manual = firms.filter((f) => f.status === "manual").length;

  const onError = (fallback: string) => (err: unknown) => {
    const key = isApiError(err)
      ? `office.luca_onboarding.error_${err.code}`
      : "";
    const msg = key ? t(key) : "";
    toast.error(msg && msg !== key ? msg : t(fallback));
  };

  const doLink = (rows: LucaOnboardingFirm[]) => {
    const items = linkItems(rows);
    if (!items.length) return;
    link.mutate(
      { items },
      {
        onSuccess: () =>
          toast.success(
            t("office.luca_onboarding.linked", { count: items.length }),
          ),
        onError: onError("office.luca_onboarding.action_failed"),
      },
    );
  };

  const doStart = () =>
    start.mutate(
      {},
      {
        onSuccess: (r) =>
          toast.success(
            r.queued
              ? t("office.luca_onboarding.queued", { count: r.queued })
              : t("office.luca_onboarding.nothing_to_queue"),
          ),
        onError: onError("office.luca_onboarding.action_failed"),
      },
    );

  const doCancel = () =>
    cancel.mutate(undefined, {
      onSuccess: (r) =>
        toast.success(
          t("office.luca_onboarding.stopped", { count: r.cancelled }),
        ),
      onError: onError("office.luca_onboarding.action_failed"),
    });

  const downloadAdd = (rows: LucaOnboardingFirm[]) =>
    saveCsv(firmsCsv(rows), "luca-firmalari.csv");

  const firmColumns = useMemo<ColumnDef<LucaOnboardingFirm, unknown>[]>(
    () => [
      ...(canAct ? [createSelectColumnDef<LucaOnboardingFirm>()] : []),
      createColumn<LucaOnboardingFirm>({
        id: "label",
        labelKey: "office.luca_onboarding.col_firm",
        accessorFn: (r) => r.label,
        gridPrimary: true,
        cell: ({ row }) => (
          <span className="font-medium">{row.original.label}</span>
        ),
      }),
      createColumn<LucaOnboardingFirm>({
        id: "tax_id",
        labelKey: "office.luca_onboarding.col_tax_id",
        accessorFn: (r) => r.tax_id ?? "",
        cell: ({ row }) => (
          <span className="font-mono text-xs">
            {row.original.tax_id ?? "—"}
          </span>
        ),
      }),
      createStatusColumn<LucaOnboardingFirm>({
        id: "status",
        labelKey: "office.col_status",
        accessor: (r) => r.status,
        variants: FIRM_STATUS,
        gridSecondary: true,
      }),
      createColumn<LucaOnboardingFirm>({
        id: "taxpayer",
        labelKey: "office.luca_onboarding.col_taxpayer",
        enableSorting: false,
        accessorFn: (r) => r.taxpayer_title ?? "",
        cell: ({ row }) => (
          <span className="text-muted-foreground text-xs">
            {row.original.taxpayer_title ?? ""}
          </span>
        ),
      }),
    ],
    [canAct],
  );

  const chartColumns = useMemo<ColumnDef<LucaOnboardingTaxpayer, unknown>[]>(
    () => [
      createColumn<LucaOnboardingTaxpayer>({
        id: "taxpayer",
        labelKey: "office.col_taxpayer",
        accessorFn: (r) => r.taxpayer_title,
        gridPrimary: true,
        cell: ({ row }) => (
          <span className="flex flex-col">
            <span className="font-medium">{row.original.taxpayer_title}</span>
            <span className="text-muted-foreground text-xs">
              {row.original.luca_company_label}
            </span>
          </span>
        ),
      }),
      createStatusColumn<LucaOnboardingTaxpayer>({
        id: "state",
        labelKey: "office.col_status",
        accessor: (r) => r.state,
        variants: CHART_STATE,
        gridSecondary: true,
      }),
      createColumn<LucaOnboardingTaxpayer>({
        id: "accounts",
        labelKey: "office.luca_onboarding.col_accounts",
        accessorFn: (r) => r.chart_accounts,
        cell: ({ row }) => (
          <span className="text-xs">
            {row.original.chart_accounts
              ? t("office.luca_onboarding.accounts", {
                  count: row.original.chart_accounts,
                })
              : "—"}
          </span>
        ),
      }),
      createColumn<LucaOnboardingTaxpayer>({
        id: "plan",
        labelKey: "office.luca_onboarding.col_plan",
        accessorFn: (r) => r.plan_accounts,
        cell: ({ row }) => (
          <span className="text-xs">
            {row.original.plan_accounts
              ? t("office.luca_onboarding.accounts", {
                  count: row.original.plan_accounts,
                })
              : t("office.luca_onboarding.no_plan")}
          </span>
        ),
      }),
      createColumn<LucaOnboardingTaxpayer>({
        id: "reason",
        labelKey: "office.luca_onboarding.col_reason",
        enableSorting: false,
        accessorFn: (r) => r.reason ?? "",
        cell: ({ row }) => (
          <span className="text-muted-foreground text-xs">
            {row.original.state === "incomplete"
              ? t("office.luca_onboarding.incomplete_hint", {
                  count: row.original.incomplete_classes,
                })
              : (row.original.reason ?? "")}
          </span>
        ),
      }),
    ],
    [t],
  );

  if (!enabled) return null;

  return (
    <section
      className="space-y-4 rounded-lg border p-3"
      data-testid="luca-onboarding"
    >
      <div className="space-y-1">
        <h3 className="text-sm font-semibold">
          {t("office.luca_onboarding.title")}
        </h3>
        <p className="text-muted-foreground text-xs">
          {t("office.luca_onboarding.hint")}
        </p>
      </div>

      <div className="space-y-2" data-testid="luca-onboarding-firms">
        <h4 className="text-xs font-semibold">
          {t("office.luca_onboarding.step_firms")}
        </h4>
        {query.isLoading ? (
          <p className="text-muted-foreground text-xs">{t("common.loading")}</p>
        ) : !data?.companies_at ? (
          <p
            className="text-muted-foreground text-xs"
            data-testid="luca-onboarding-no-list"
          >
            {t("office.luca_onboarding.no_list")}
          </p>
        ) : (
          <>
            <p className="text-xs" data-testid="luca-onboarding-firm-summary">
              {t("office.luca_onboarding.firm_summary", {
                companies: data.company_count,
                unlinked: firms.length,
              })}
            </p>
            <div className="flex flex-wrap items-center gap-2">
              {canAct && linkable.length ? (
                <Button
                  size="sm"
                  disabled={link.isPending}
                  onClick={() => doLink(firms)}
                  data-testid="luca-onboarding-link-all"
                >
                  <Link2 className="size-4" aria-hidden />
                  {t("office.luca_onboarding.link_all", {
                    count: linkable.length,
                  })}
                </Button>
              ) : null}
              {addable ? (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => downloadAdd(firms)}
                  data-testid="luca-onboarding-download-add"
                >
                  <Download className="size-4" aria-hidden />
                  {t("office.luca_onboarding.download_add", { count: addable })}
                </Button>
              ) : null}
              {addable ? (
                <Button size="sm" variant="link" asChild>
                  <Link href={routes.tenant.setup(slug)}>
                    {t("office.luca_onboarding.open_setup")}
                  </Link>
                </Button>
              ) : null}
            </div>
            {addable || manual ? (
              <p className="text-muted-foreground text-xs">
                {t("office.luca_onboarding.add_hint", { add: addable, manual })}
              </p>
            ) : null}
            {firms.length ? (
              <EntityTable<LucaOnboardingFirm>
                columns={firmColumns}
                data={firms}
                getRowId={(r) => r.label}
                isLoading={false}
                isError={query.isError}
                errorTitle={t("office.load_failed")}
                onRetry={() => void query.refetch()}
                emptyTitle={t("office.luca_onboarding.firms_empty")}
                emptyDescription=""
                manual={{ sorting: false, filtering: false, pagination: false }}
                initialState={{ pagination: { pageIndex: 0, pageSize: 25 } }}
                pageSizeOptions={[25, 50, 100]}
                bulkActions={
                  canAct
                    ? [
                        {
                          id: "link",
                          label: t("office.luca_onboarding.link_selected"),
                          icon: Link2,
                          disabled: (rows) =>
                            !linkItems(rows).length || link.isPending,
                          onClick: (rows) => doLink(rows),
                        },
                        {
                          id: "download",
                          label: t("office.luca_onboarding.download_selected"),
                          icon: Download,
                          disabled: (rows) =>
                            !rows.some((r) => r.status === "add"),
                          onClick: (rows) => downloadAdd(rows),
                        },
                      ]
                    : undefined
                }
                features={{
                  globalFilter: true,
                  columnFilters: false,
                  facetedFilters: false,
                  rowSelection: canAct,
                  viewMode: false,
                  persistKey: "office.transfers.luca_onboarding_firms",
                }}
              />
            ) : null}
          </>
        )}
        {data && data.unlinked_taxpayers > 0 ? (
          <p className="text-muted-foreground text-xs">
            {t("office.luca_onboarding.unlinked_taxpayers", {
              count: data.unlinked_taxpayers,
            })}
          </p>
        ) : null}
      </div>

      <div className="space-y-2" data-testid="luca-onboarding-charts">
        <h4 className="text-xs font-semibold">
          {t("office.luca_onboarding.step_charts")}
        </h4>
        {counts ? (
          <div className="space-y-1">
            <Progress
              value={counts.percent}
              aria-label={t("office.luca_onboarding.step_charts")}
            />
            <p className="text-xs" data-testid="luca-onboarding-progress">
              {t("office.luca_onboarding.progress", {
                read: counts.read,
                total: counts.total,
              })}
              {data && data.progress.queued + data.progress.running > 0
                ? ` · ${t("office.luca_onboarding.progress_queue", {
                    count: data.progress.queued + data.progress.running,
                  })}`
                : ""}
              {data && data.progress.failed > 0
                ? ` · ${t("office.luca_onboarding.progress_failed", {
                    count: data.progress.failed,
                  })}`
                : ""}
            </p>
          </div>
        ) : null}
        {canAct ? (
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              disabled={start.isPending || !taxpayers.length}
              onClick={doStart}
              data-testid="luca-onboarding-start"
            >
              <ListChecks className="size-4" aria-hidden />
              {t("office.luca_onboarding.start")}
            </Button>
            {counts?.queued ? (
              <Button
                size="sm"
                variant="outline"
                disabled={cancel.isPending}
                onClick={doCancel}
                data-testid="luca-onboarding-stop"
              >
                <Square className="size-4" aria-hidden />
                {t("office.luca_onboarding.stop")}
              </Button>
            ) : null}
          </div>
        ) : null}
        {counts?.running ? (
          <p
            className="text-muted-foreground text-xs"
            data-testid="luca-onboarding-running-hint"
          >
            {t("office.luca_onboarding.running_hint")}
          </p>
        ) : null}
        <p className="text-muted-foreground text-xs">
          {t("office.luca_onboarding.start_hint")}
        </p>
        {taxpayers.length ? (
          <EntityTable<LucaOnboardingTaxpayer>
            columns={chartColumns}
            data={taxpayers}
            getRowId={(r) => r.engagement_uuid}
            isLoading={false}
            isError={query.isError}
            errorTitle={t("office.load_failed")}
            onRetry={() => void query.refetch()}
            emptyTitle={t("office.luca_onboarding.charts_empty")}
            emptyDescription=""
            manual={{ sorting: false, filtering: false, pagination: false }}
            initialState={{ pagination: { pageIndex: 0, pageSize: 25 } }}
            pageSizeOptions={[25, 50, 100]}
            features={{
              globalFilter: true,
              columnFilters: false,
              facetedFilters: false,
              rowSelection: false,
              viewMode: false,
              persistKey: "office.transfers.luca_onboarding_charts",
            }}
          />
        ) : (
          <p className="text-muted-foreground text-xs">
            {t("office.luca_onboarding.charts_empty")}
          </p>
        )}
      </div>
    </section>
  );
}
