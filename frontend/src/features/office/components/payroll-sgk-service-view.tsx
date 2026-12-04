"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import {
  NativeSelect,
  NativeSelectOption,
} from "@/components/ui/native-select";
import { SelectField } from "@/components/ui/select-field";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Permission } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  entryPatch,
  issueKey,
  lineEditable,
  lineState,
  pickServicePeriod,
  reasonRequired,
  servicePeriods,
  type ServiceField,
} from "../lib/sgk-service";
import { useOfficePeriod } from "../period";
import {
  payrollKeys,
  payrollService,
  type SgkServiceLine,
} from "../services/payroll.service";
import { Money } from "./office-ui";

/**
 * SGK hizmet listesi (APHB / MUHSGK hizmet bildirimi): dönem bordrosundan
 * her personelin hizmet satırı. Eksik gün nedeni ve belge türü burada
 * seçilir; dosya (tam TCKN) yalnızca indirilir, e-Bildirge'ye gönderilmez.
 */
export function PayrollSgkServiceView({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { focus } = useOfficePeriod();
  const { can } = usePermission();
  const canWrite = can(Permission.TenantPayrollWrite);
  const canExport = can(Permission.TenantPayrollSGKExport);
  const qc = useQueryClient();
  const keyBase = payrollKeys.all(slug, engagement);

  const runs = useQuery({
    queryKey: [...keyBase, "runs"],
    queryFn: () => payrollService.runs(slug, engagement),
  });
  const periods = servicePeriods(runs.data?.items ?? []);
  const [picked, setPicked] = useState<string | null>(null);
  const period = pickServicePeriod(periods, picked, focus);

  const listKey = [...keyBase, "sgk-service", period];
  const list = useQuery({
    queryKey: listKey,
    queryFn: () => payrollService.serviceList(slug, engagement, period!),
    enabled: !!period,
  });

  const save = useMutation({
    mutationFn: (v: {
      line: SgkServiceLine;
      field: ServiceField;
      value: string;
    }) =>
      payrollService.updateServiceEntry(
        slug,
        engagement,
        period!,
        v.line.employee_uuid!,
        entryPatch(v.field, v.value),
      ),
    onSuccess: () => {
      toast.success(t("office.payroll.service_saved"));
      void qc.invalidateQueries({ queryKey: listKey });
    },
    onError: (e) =>
      toast.error(
        isApiError(e) && e.message
          ? e.message
          : t("office.payroll.action_failed"),
      ),
  });

  const download = (format: "xlsx" | "csv") =>
    void payrollService
      .exportServiceList(slug, engagement, period!, format)
      .catch((e: unknown) =>
        toast.error(
          (e as { status?: number })?.status === 422
            ? t("office.payroll.service_incomplete")
            : t("office.payroll.export_failed"),
        ),
      );

  if (!runs.isLoading && periods.length === 0) {
    return (
      <div className="border-border rounded-lg border p-6 text-center">
        <p className="font-semibold">
          {t("office.payroll.service_no_runs_title")}
        </p>
        <p className="text-text-2 text-sm">
          {t("office.payroll.service_no_runs")}
        </p>
      </div>
    );
  }

  const data = list.data;
  const catalog = data?.catalog;
  const label = (code: string, items?: { code: string; label: string }[]) =>
    `${code} ${items?.find((c) => c.code === code)?.label ?? ""}`.trim();

  return (
    <div className="space-y-4">
      <p className="text-text-2 text-sm">{t("office.payroll.service_intro")}</p>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div className="space-y-1">
          <Label htmlFor="sgk-service-period" className="font-normal">
            {t("office.payroll.service_period")}
          </Label>
          <SelectField
            id="sgk-service-period"
            value={period ?? ""}
            onValueChange={setPicked}
            className="w-40"
            options={periods.map((p) => ({ value: p, label: p }))}
          />
        </div>
        {canExport ? (
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              variant="outline"
              className="max-md:min-h-11"
              disabled={!data?.ready}
              onClick={() => download("xlsx")}
            >
              <Download aria-hidden className="size-4" />
              {t("office.payroll.service_download_xlsx")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              className="max-md:min-h-11"
              disabled={!data?.ready}
              onClick={() => download("csv")}
            >
              <Download aria-hidden className="size-4" />
              {t("office.payroll.service_download_csv")}
            </Button>
          </div>
        ) : (
          <p className="text-text-3 text-xs">
            {t("office.payroll.service_no_export_permission")}
          </p>
        )}
      </div>

      {data ? (
        <div
          role="status"
          className={cn(
            "rounded-md border px-3 py-2 text-sm",
            data.ready
              ? "border-border text-text-2"
              : "border-destructive/40 text-destructive",
          )}
        >
          {data.ready
            ? t("office.payroll.service_ready")
            : t("office.payroll.service_blocked", { count: data.errors })}
          {data.warnings > 0
            ? ` · ${t("office.payroll.service_warnings", { count: data.warnings })}`
            : ""}
          {" · "}
          {t("office.payroll.service_totals", {
            employees: data.totals.employees,
            days: data.totals.premium_days,
          })}
        </div>
      ) : null}
      <p className="text-text-3 text-xs">
        {t("office.payroll.service_format_note")}
      </p>

      {list.isError ? (
        <p className="text-destructive text-sm">{t("office.api.load_error")}</p>
      ) : null}

      <Table className="min-w-[900px]">
        <TableHeader>
          <TableRow className="text-text-2 border-border border-b text-left">
            <TableHead className="p-2 font-medium">
              {t("office.payroll.service_col_employee")}
            </TableHead>
            <TableHead className="p-2 text-right font-medium">
              {t("office.payroll.service_col_days")}
            </TableHead>
            <TableHead className="p-2 text-right font-medium">
              {t("office.payroll.service_col_pek")}
            </TableHead>
            <TableHead className="p-2 text-right font-medium">
              {t("office.payroll.service_col_bonus")}
            </TableHead>
            <TableHead className="p-2 font-medium">
              {t("office.payroll.service_col_reason")}
            </TableHead>
            <TableHead className="p-2 font-medium">
              {t("office.payroll.service_col_document")}
            </TableHead>
            <TableHead className="p-2 font-medium">
              {t("office.payroll.service_col_entry_exit")}
            </TableHead>
            <TableHead className="p-2 font-medium">
              {t("office.payroll.service_col_check")}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {(data?.lines ?? []).map((l) => {
            const editable = lineEditable(l, canWrite) && !save.isPending;
            const state = lineState(l);
            const needReason = reasonRequired(l);
            return (
              <TableRow
                key={l.row}
                className="border-border border-b align-top"
              >
                <TableCell className="p-2">
                  <div className="font-medium">{l.full_name}</div>
                  <div className="text-text-3 text-xs tabular-nums">
                    {l.national_id_masked ?? "—"}
                  </div>
                </TableCell>
                <TableCell className="p-2 text-right tabular-nums">
                  {l.premium_days}
                  {l.missing_days > 0 ? (
                    <div className="text-text-3 text-xs">
                      {t("office.payroll.service_missing_days", {
                        count: l.missing_days,
                      })}
                    </div>
                  ) : null}
                </TableCell>
                <TableCell className="p-2 text-right">
                  <Money value={l.pek} />
                </TableCell>
                <TableCell className="p-2 text-right">
                  <Money value={l.bonus} />
                </TableCell>
                <TableCell className="p-2">
                  {l.missing_days > 0 || l.missing_day_reason ? (
                    // eslint-disable-next-line no-restricted-syntax -- her personel satırında iki liste çizilir (#928)
                    <NativeSelect
                      size="sm"
                      aria-label={t("office.payroll.service_col_reason")}
                      aria-invalid={needReason || undefined}
                      disabled={!editable}
                      value={l.missing_day_reason ?? ""}
                      onChange={(e) =>
                        save.mutate({
                          line: l,
                          field: "missing_day_reason",
                          value: e.target.value,
                        })
                      }
                      wrapperClassName="w-56"
                    >
                      <NativeSelectOption value="">
                        {t("office.payroll.service_reason_pick")}
                      </NativeSelectOption>
                      {(catalog?.missing_day_reasons ?? []).map((c) => (
                        <NativeSelectOption key={c.code} value={c.code}>
                          {label(c.code, catalog?.missing_day_reasons)}
                        </NativeSelectOption>
                      ))}
                    </NativeSelect>
                  ) : (
                    <span className="text-text-3">—</span>
                  )}
                </TableCell>
                <TableCell className="p-2">
                  {/* eslint-disable-next-line no-restricted-syntax -- her personel satırında iki liste çizilir (#928) */}
                  <NativeSelect
                    size="sm"
                    aria-label={t("office.payroll.service_col_document")}
                    disabled={!editable}
                    value={l.document_type}
                    onChange={(e) =>
                      save.mutate({
                        line: l,
                        field: "document_type",
                        value: e.target.value,
                      })
                    }
                    wrapperClassName="w-56"
                  >
                    {(catalog?.document_types ?? []).map((c) => (
                      <NativeSelectOption key={c.code} value={c.code}>
                        {label(c.code, catalog?.document_types)}
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                </TableCell>
                <TableCell className="text-text-2 p-2 text-xs">
                  {l.hire_day !== null ? (
                    <div>
                      {t("office.payroll.service_entry_day", {
                        day: l.hire_day,
                      })}
                    </div>
                  ) : null}
                  {l.exit_day !== null ? (
                    <div>
                      {t("office.payroll.service_exit_day", {
                        day: l.exit_day,
                      })}
                      {l.exit_code ? ` (${l.exit_code})` : ""}
                    </div>
                  ) : null}
                </TableCell>
                <TableCell className="p-2">
                  {state === "ok" ? (
                    <span className="text-text-3 text-xs">
                      {t("office.payroll.service_line_ok")}
                    </span>
                  ) : (
                    <ul className="space-y-1 text-xs">
                      {l.issues.map((i) => (
                        <li
                          key={i.code}
                          className={
                            i.severity === "error"
                              ? "text-destructive"
                              : "text-text-2"
                          }
                        >
                          {t(issueKey(i.code))}
                        </li>
                      ))}
                    </ul>
                  )}
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </div>
  );
}
