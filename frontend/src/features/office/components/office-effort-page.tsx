"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { StatusPill } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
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

import {
  currentMonth,
  difficultyTone,
  durationLabel,
  hours,
  moneyLabel,
} from "../lib/effort";
import {
  effortKeys,
  effortService,
  type EffortRate,
  type EffortReportRow,
} from "../services/effort.service";
import { Panel } from "./office-ui";

function AmountCell({
  id,
  label,
  value,
  onSave,
  busy,
  saveLabel,
}: {
  saveLabel: string;
  id: string;
  label: string;
  value: string | null | undefined;
  onSave: (v: string | null) => void;
  busy: boolean;
}) {
  const [text, setText] = useState(value ?? "");
  return (
    <form
      className="flex items-center gap-1"
      onSubmit={(e) => {
        e.preventDefault();
        onSave(text.trim() === "" ? null : text.trim());
      }}
    >
      <Input
        id={id}
        aria-label={label}
        className="h-8 w-28 text-end"
        inputMode="decimal"
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      <Button
        type="submit"
        size="sm"
        variant="ghost"
        disabled={busy || text === (value ?? "")}
      >
        {saveLabel}
      </Button>
    </form>
  );
}

/**
 * Efor raporu (#1167): seçili ayda mükellef başına harcanan süre, çalışan
 * dağılımı, zorluk puanı; sahip / yönetici için maliyet, aylık ücret, kâr
 * ve çalışanların saatlik maliyeti. Puantaj: çalışan × gün. Excel indirilir.
 * Çalışan yalnız kendi süresini görür.
 */
export function OfficeEffortPage() {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const qc = useQueryClient();
  const [month, setMonth] = useState(currentMonth());

  const q = useQuery({
    queryKey: effortKeys.report(slug, month),
    queryFn: () => effortService.report(slug, month),
  });
  const data = q.data;
  const manager = data?.manager ?? false;
  const rates = useQuery({
    queryKey: effortKeys.rates(slug),
    queryFn: () => effortService.rates(slug),
    enabled: manager,
  });

  const refresh = () =>
    void qc.invalidateQueries({ queryKey: effortKeys.all(slug) });
  const setFee = useMutation({
    mutationFn: (v: { engagement: string; amount: string | null }) =>
      effortService.setFee(slug, v.engagement, v.amount),
    onSuccess: () => {
      refresh();
      toast.success(t("office.effort.fee_saved"));
    },
    onError: () => toast.error(t("office.effort.amount_error")),
  });
  const setRate = useMutation({
    mutationFn: (v: { user: string; amount: string | null }) =>
      effortService.setRate(slug, v.user, v.amount),
    onSuccess: () => {
      refresh();
      toast.success(t("office.effort.rate_saved"));
    },
    onError: () => toast.error(t("office.effort.amount_error")),
  });
  const exportX = useMutation({
    mutationFn: () => effortService.exportExcel(slug, month),
    onError: () => toast.error(t("office.effort.export_error")),
  });

  const staffLine = (r: EffortReportRow) =>
    (r.by_staff ?? [])
      .map((s) => `${s.name} ${durationLabel(s.seconds, locale)}`)
      .join(", ");

  return (
    <div className="space-y-4">
      <Panel
        title={t("office.effort.title")}
        description={
          manager
            ? t("office.effort.description_manager")
            : t("office.effort.description_staff")
        }
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <MonthPicker
              id="effort-month"
              aria-label={t("office.effort.month")}
              value={month}
              onChange={(v) => v && setMonth(v)}
            />
            <Button
              size="sm"
              variant="outline"
              disabled={exportX.isPending}
              onClick={() => exportX.mutate()}
            >
              <Download className="size-4" aria-hidden />
              {t("office.effort.export")}
            </Button>
          </div>
        }
      >
        <div className="space-y-1 p-4 text-sm">
          {data ? (
            <p data-testid="effort-totals">
              {t("office.effort.totals", {
                time: durationLabel(data.seconds, locale),
                taxpayers: data.rows.length,
                average: durationLabel(data.average_seconds, locale),
              })}
              {manager && data.cost
                ? ` · ${t("office.effort.totals_money", {
                    cost: moneyLabel(data.cost, locale),
                    fee: moneyLabel(data.fee, locale),
                  })}`
                : ""}
            </p>
          ) : null}
          <p className="text-muted-foreground text-xs">
            {t("office.effort.difficulty_help")}
          </p>
        </div>
      </Panel>

      {q.isLoading ? (
        <Skeleton className="h-64 w-full" />
      ) : q.isError || !data ? (
        <p className="text-danger text-sm">{t("office.api.load_error")}</p>
      ) : data.rows.length === 0 ? (
        <EmptyState
          title={t("office.effort.empty_title")}
          description={t("office.effort.empty_body")}
        />
      ) : (
        <>
          <Panel title={t("office.effort.by_taxpayer")}>
            <Table
              aria-label={t("office.effort.by_taxpayer")}
              data-testid="effort-table"
            >
              <TableHeader>
                <TableRow>
                  <TableHead>{t("office.effort.col_taxpayer")}</TableHead>
                  <TableHead className="text-end">
                    {t("office.effort.col_hours")}
                  </TableHead>
                  <TableHead>{t("office.effort.col_staff")}</TableHead>
                  <TableHead className="text-end">
                    {t("office.effort.col_difficulty")}
                  </TableHead>
                  {manager ? (
                    <>
                      <TableHead className="text-end">
                        {t("office.effort.col_cost")}
                      </TableHead>
                      <TableHead>{t("office.effort.col_fee")}</TableHead>
                      <TableHead className="text-end">
                        {t("office.effort.col_margin")}
                      </TableHead>
                    </>
                  ) : null}
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.rows.map((r) => (
                  <TableRow key={r.engagement_uuid}>
                    <TableCell className="align-top">
                      <Link
                        className="font-medium hover:underline"
                        href={routes.tenant.engagement(slug, r.engagement_uuid)}
                      >
                        {r.taxpayer_title}
                      </Link>
                      <span className="text-muted-foreground block text-xs">
                        {t("office.effort.split", {
                          auto: durationLabel(r.auto_seconds, locale),
                          manual: durationLabel(r.manual_seconds, locale),
                        })}
                      </span>
                    </TableCell>
                    <TableCell className="text-end align-top tabular-nums">
                      {hours(r.seconds).toLocaleString(
                        locale === "tr" ? "tr-TR" : "en-GB",
                      )}
                    </TableCell>
                    <TableCell className="align-top text-sm">
                      {staffLine(r)}
                    </TableCell>
                    <TableCell className="text-end align-top">
                      <StatusPill tone={difficultyTone(r.difficulty)}>
                        {r.difficulty.toLocaleString(
                          locale === "tr" ? "tr-TR" : "en-GB",
                        )}
                      </StatusPill>
                    </TableCell>
                    {manager ? (
                      <>
                        <TableCell className="text-end align-top tabular-nums">
                          {moneyLabel(r.cost, locale)}
                          {r.cost_missing ? (
                            <span className="text-muted-foreground block text-xs">
                              {t("office.effort.cost_missing")}
                            </span>
                          ) : null}
                        </TableCell>
                        <TableCell className="align-top">
                          <AmountCell
                            key={`${r.engagement_uuid}-${r.fee ?? ""}`}
                            saveLabel={t("office.effort.save")}
                            id={`effort-fee-${r.engagement_uuid}`}
                            label={t("office.effort.fee_label", {
                              title: r.taxpayer_title,
                            })}
                            value={r.fee}
                            busy={setFee.isPending}
                            onSave={(amount) =>
                              setFee.mutate({
                                engagement: r.engagement_uuid,
                                amount,
                              })
                            }
                          />
                        </TableCell>
                        <TableCell
                          className={`text-end align-top tabular-nums ${
                            r.margin && Number(r.margin) < 0
                              ? "text-danger"
                              : ""
                          }`}
                        >
                          {moneyLabel(r.margin, locale)}
                        </TableCell>
                      </>
                    ) : null}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Panel>

          <Panel
            title={t("office.effort.timesheet")}
            description={t("office.effort.timesheet_description")}
          >
            <Table
              aria-label={t("office.effort.timesheet")}
              data-testid="effort-timesheet"
            >
              <TableHeader>
                <TableRow>
                  <TableHead>{t("office.effort.col_person")}</TableHead>
                  {(data.staff[0]?.days ?? []).map((_, i) => (
                    <TableHead key={i} className="px-1 text-center text-xs">
                      {i + 1}
                    </TableHead>
                  ))}
                  <TableHead className="text-end">
                    {t("office.effort.col_hours")}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.staff.map((s) => (
                  <TableRow key={s.user_uuid}>
                    <TableCell className="font-medium whitespace-nowrap">
                      {s.name}
                    </TableCell>
                    {s.days.map((v, i) => (
                      <TableCell
                        key={i}
                        className="px-1 text-center text-xs tabular-nums"
                      >
                        {v > 0 ? hours(v).toFixed(1) : ""}
                      </TableCell>
                    ))}
                    <TableCell className="text-end tabular-nums">
                      {hours(s.seconds)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Panel>
        </>
      )}

      {manager ? (
        <Panel
          title={t("office.effort.rates_title")}
          description={t("office.effort.rates_description")}
        >
          <div className="p-4">
            {rates.isLoading ? (
              <Skeleton className="h-24 w-full" />
            ) : (
              <ul className="space-y-2 text-sm" data-testid="effort-rates">
                {(rates.data?.items ?? []).map((r: EffortRate) => (
                  <li key={r.user_uuid} className="flex items-center gap-3">
                    <span className="min-w-40 font-medium">{r.name}</span>
                    <AmountCell
                      key={`${r.user_uuid}-${r.hourly_cost ?? ""}`}
                      saveLabel={t("office.effort.save")}
                      id={`effort-rate-${r.user_uuid}`}
                      label={t("office.effort.rate_label", { name: r.name })}
                      value={r.hourly_cost}
                      busy={setRate.isPending}
                      onSave={(amount) =>
                        setRate.mutate({ user: r.user_uuid, amount })
                      }
                    />
                    <span className="text-muted-foreground">
                      {t("office.effort.per_hour")}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </Panel>
      ) : null}
    </div>
  );
}
