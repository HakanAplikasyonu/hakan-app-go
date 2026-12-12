"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, CloudDownload, Download, Minus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { StatusPill } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { FileField } from "@/components/ui/file-field";
import { Label } from "@/components/ui/label";
import { MonthPicker } from "@/components/ui/month-picker";
import { SelectField } from "@/components/ui/select-field";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { ApiError } from "@/lib/api/errors";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  dayLabel,
  importCounts,
  statusTone,
  yearOptions,
  type EDefterImportFile,
} from "../lib/edefter";
import { periodLabel } from "../period/period";
import { edefterKeys, edefterService } from "../services/edefter.service";
import {
  ledgerKeys,
  ledgersService,
  type LedgerPeriodKind,
} from "../services/ledgers.service";
import { Panel } from "./office-ui";

function Mark({ on, label }: { on: boolean; label: string }) {
  return on ? (
    <Check className="text-status-success mx-auto size-4" aria-label={label} />
  ) : (
    <Minus className="text-muted-foreground mx-auto size-4" aria-hidden />
  );
}

/**
 * e-Defter beyan takibi ve saklama (#1167): ofis e-defteri entegratöründe
 * gönderir, sonra dökümü (ZIP, XML, PDF) buraya bırakır. Her dönem için
 * yevmiye, kebir, yevmiye beratı, kebir beratı ve durum; yılın dosyaları
 * tek ZIP olarak inilir.
 */
export function EngagementEDefterPanel({
  engagement,
  periodKind,
}: {
  engagement: string;
  periodKind: LedgerPeriodKind;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const canWrite = can(permissions.tenant.documents.write);
  const thisYear = new Date().getFullYear();
  const [year, setYear] = useState<number | null>(null);
  const [fallback, setFallback] = useState("");
  const [result, setResult] = useState<EDefterImportFile[] | null>(null);

  const view = useQuery({
    queryKey: edefterKeys.view(slug, engagement, year ?? 0),
    queryFn: () => edefterService.view(slug, engagement, year ?? 0),
  });
  const data = view.data;
  const shownYear = year ?? data?.year ?? thisYear;
  const quarterly = (data?.period_kind ?? periodKind) === "quarterly";

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ledgerKeys.all(slug, engagement) });
    void qc.invalidateQueries({ queryKey: edefterKeys.officeAll(slug) });
  };

  const importFiles = useMutation({
    mutationFn: (files: File[]) =>
      edefterService.import(slug, engagement, files, fallback || undefined),
    onSuccess: (out) => {
      refresh();
      setResult(out.files);
      const c = importCounts(out.files);
      if (c.created > 0) {
        toast.success(t("office.edefter.imported", { count: c.created }));
      } else if (c.rejected > 0) {
        toast.error(t("office.edefter.import_none"));
      } else {
        toast.info(t("office.edefter.import_all_known"));
      }
    },
    onError: (err) => {
      const e = err as ApiError;
      toast.error(
        e?.code === "STORAGE_UNAVAILABLE"
          ? t("office.ledgers.storage_error")
          : t("office.edefter.import_error"),
      );
    },
  });

  const toggle = useMutation({
    mutationFn: (on: boolean) =>
      ledgersService.saveSettings(slug, engagement, periodKind, on),
    onSuccess: () => {
      refresh();
      toast.success(t("office.ledgers.settings_saved"));
    },
    onError: () => toast.error(t("office.ledgers.error")),
  });

  const download = useMutation({
    mutationFn: () => edefterService.downloadYear(slug, engagement, shownYear),
    onError: (err) => {
      const e = err as ApiError;
      toast.error(
        e?.status === 404
          ? t("office.edefter.archive_empty")
          : t("office.ledgers.error"),
      );
    },
  });

  const periodName = (p: string) => {
    if (!quarterly) return periodLabel(p, locale);
    const [y, m] = p.split("-").map(Number);
    return t("office.ledgers.quarter", { year: y, q: Math.ceil(m / 3) });
  };

  return (
    <Panel
      id="e-defter"
      title={t("office.edefter.panel_title")}
      description={t("office.edefter.panel_description")}
      actions={
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex items-center gap-2">
            <Switch
              id="edefter-flag"
              checked={data?.e_defter ?? false}
              disabled={!canWrite || !data || toggle.isPending}
              onCheckedChange={(v) => toggle.mutate(v)}
            />
            <Label htmlFor="edefter-flag" className="text-sm">
              {t("office.edefter.flag")}
            </Label>
          </div>
          <SelectField
            id="edefter-year"
            size="sm"
            aria-label={t("office.edefter.year")}
            value={String(shownYear)}
            onValueChange={(v) => setYear(Number(v))}
            options={yearOptions(thisYear).map((y) => ({
              value: String(y),
              label: String(y),
            }))}
          />
          <Button
            variant="outline"
            size="sm"
            disabled={download.isPending}
            onClick={() => download.mutate()}
          >
            <Download className="size-4" aria-hidden />
            {t("office.edefter.download_year", { year: shownYear })}
          </Button>
          {data?.fetch_available && canWrite ? (
            <Button
              variant="outline"
              size="sm"
              onClick={() => toast.info(t("office.edefter.fetch_soon"))}
            >
              <CloudDownload className="size-4" aria-hidden />
              {t("office.edefter.fetch")}
            </Button>
          ) : null}
        </div>
      }
    >
      <div className="space-y-4 p-4">
        {canWrite ? (
          <div className="flex flex-wrap items-end gap-3">
            <div className="min-w-64 flex-1 space-y-1">
              <Label htmlFor="edefter-files">
                {t("office.edefter.drop_label")}
              </Label>
              <FileField
                id="edefter-files"
                multiple
                accept=".zip,.xml,.pdf"
                disabled={importFiles.isPending}
                data-testid="edefter-files"
                onFiles={(files) => {
                  if (files.length > 0) importFiles.mutate(files);
                }}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="edefter-fallback">
                {t("office.edefter.fallback_period")}
              </Label>
              <MonthPicker
                id="edefter-fallback"
                aria-label={t("office.edefter.fallback_period")}
                value={fallback}
                onChange={(v) => setFallback(v)}
              />
            </div>
          </div>
        ) : null}

        {result && result.length > 0 ? (
          <ul
            className="space-y-1 text-sm"
            data-testid="edefter-import-result"
            aria-label={t("office.edefter.import_result")}
          >
            {result.map((f, i) => (
              <li key={`${f.file_name}-${i}`} className="flex gap-2">
                <StatusPill
                  tone={
                    f.status === "created"
                      ? "ok"
                      : f.status === "replayed"
                        ? "neutral"
                        : "danger"
                  }
                >
                  {t(`office.edefter.import_${f.status}`)}
                </StatusPill>
                <span className="break-all">{f.file_name}</span>
                <span className="text-muted-foreground">
                  {f.status === "rejected"
                    ? t(`office.edefter.reason_${f.reason ?? "unsupported"}`)
                    : [
                        f.kind
                          ? f.kind === "berat" && f.berat_of
                            ? t(`office.edefter.berat_${f.berat_of}`)
                            : t(`office.ledgers.kind_${f.kind}`)
                          : "",
                        f.period ? periodLabel(f.period, locale) : "",
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                </span>
              </li>
            ))}
          </ul>
        ) : null}

        {view.isLoading ? (
          <Skeleton className="h-48 w-full" />
        ) : view.isError || !data ? (
          <p className="text-danger text-sm">{t("office.api.load_error")}</p>
        ) : (
          <Table
            aria-label={t("office.edefter.grid_title")}
            data-testid="edefter-grid"
          >
            <TableHeader>
              <TableRow>
                <TableHead>{t("office.ledgers.col_period")}</TableHead>
                <TableHead className="text-center">
                  {t("office.edefter.col_yevmiye")}
                </TableHead>
                <TableHead className="text-center">
                  {t("office.edefter.col_kebir")}
                </TableHead>
                <TableHead className="text-center">
                  {t("office.edefter.col_yevmiye_berat")}
                </TableHead>
                <TableHead className="text-center">
                  {t("office.edefter.col_kebir_berat")}
                </TableHead>
                <TableHead>{t("office.ledgers.col_status")}</TableHead>
                <TableHead>{t("office.edefter.col_due")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.periods.map((p) => (
                <TableRow key={p.period} data-status={p.status}>
                  <TableCell className="font-medium">
                    {periodName(p.period)}
                  </TableCell>
                  <TableCell>
                    <Mark
                      on={p.yevmiye}
                      label={t("office.edefter.col_yevmiye")}
                    />
                  </TableCell>
                  <TableCell>
                    <Mark on={p.kebir} label={t("office.edefter.col_kebir")} />
                  </TableCell>
                  <TableCell>
                    <Mark
                      on={p.yevmiye_berat}
                      label={t("office.edefter.col_yevmiye_berat")}
                    />
                  </TableCell>
                  <TableCell>
                    <Mark
                      on={p.kebir_berat}
                      label={t("office.edefter.col_kebir_berat")}
                    />
                  </TableCell>
                  <TableCell>
                    <StatusPill tone={statusTone(p.status)}>
                      {t(`office.edefter.status_${p.status}`)}
                    </StatusPill>
                  </TableCell>
                  <TableCell className="text-sm tabular-nums">
                    {dayLabel(p.due_date)}
                    {p.due_overridden ? (
                      <span className="text-muted-foreground ms-1 text-xs">
                        {t("office.edefter.due_office")}
                      </span>
                    ) : null}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}

        <ul className="text-muted-foreground list-disc space-y-1 ps-5 text-xs">
          <li>{t("office.edefter.help_complete")}</li>
          <li>
            {t("office.edefter.help_deadline", {
              kind:
                data?.taxpayer_kind === "legal"
                  ? t("office.edefter.kind_legal")
                  : t("office.edefter.kind_individual"),
            })}
          </li>
          <li>
            {t("office.edefter.help_retention", {
              years: data?.retention_years ?? 10,
            })}
          </li>
          <li>{t("office.edefter.help_no_submit")}</li>
        </ul>
      </div>
    </Panel>
  );
}
