"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { statusToneClass } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { DatePicker } from "@/components/ui/date-picker";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MonthPicker } from "@/components/ui/month-picker";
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
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  chipTone,
  dayLabel,
  daysBetween,
  LEGEND_STATUSES,
  missingParts,
  shortPeriod,
  type EDefterPeriod,
} from "../lib/edefter";
import { useOfficePeriod } from "../period";
import { periodLabel } from "../period/period";
import { edefterKeys, edefterService } from "../services/edefter.service";
import { Panel } from "./office-ui";
import { SetupSection } from "./setup-section";

/** Lejant: dört durumun renkli örneği ve adı. */
function Legend() {
  const { t } = useLocale();
  return (
    <ul
      className="text-text-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs"
      aria-label={t("office.edefter.legend")}
      data-testid="edefter-legend"
    >
      {LEGEND_STATUSES.map((s) => (
        <li key={s} className="flex items-center gap-1.5">
          <span
            className={cn(
              "inline-block size-3 rounded-sm border border-current/20",
              statusToneClass[chipTone(s)],
            )}
            aria-hidden
          />
          {t(`office.edefter.status_${s}`)}
        </li>
      ))}
    </ul>
  );
}

/**
 * Ofis geneli e-Defter takibi (#1167): e-defter tutan mükellefler × yılın
 * dönemleri; tamam / eksik / berat bekleniyor, eksik sayısı ve en yakın
 * berat son günü. GİB süre uzatınca ofis dönemin son gününü buradan girer.
 */
export function OfficeEDefterPage() {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const canSettings = can(permissions.tenant.settings.write);
  // Yıl üst çubuktaki ofis döneminden gelir (tek kaynak); "Tüm dönemler"de
  // beyan döneminin yılı.
  const { focus } = useOfficePeriod();
  const year = Number(focus.slice(0, 4));
  const [onlyIncomplete, setOnlyIncomplete] = useState(false);
  const [ovPeriod, setOvPeriod] = useState("");
  const [ovDue, setOvDue] = useState("");
  const [ovNote, setOvNote] = useState("");

  const q = useQuery({
    queryKey: edefterKeys.office(slug, year, onlyIncomplete),
    queryFn: () => edefterService.office(slug, year, onlyIncomplete),
  });
  const data = q.data;
  const chipTitle = (p: EDefterPeriod) => {
    const parts =
      p.status !== "open" && p.status !== "not_expected" ? missingParts(p) : [];
    return `${periodLabel(p.period, locale)}: ${t(`office.edefter.status_${p.status}`)}${
      parts.length > 0
        ? ` (${parts.map((m) => t(`office.edefter.part_${m}`)).join(", ")})`
        : ""
    }`;
  };

  const setDeadline = useMutation({
    mutationFn: (v: { period: string; due: string | null; note?: string }) =>
      edefterService.setDeadline(slug, v.period, v.due, v.note),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: edefterKeys.officeAll(slug) });
      setOvDue("");
      setOvNote("");
      toast.success(t("office.edefter.deadline_saved"));
    },
    onError: () => toast.error(t("office.edefter.deadline_error")),
  });

  return (
    <div className="space-y-4">
      <Panel
        title={t("office.edefter.title")}
        description={t("office.edefter.description")}
        details={`${t("office.edefter.rule", {
          months: data?.rule.months_after ?? 4,
          individual: data?.rule.day_individual ?? 10,
          legal: data?.rule.day_legal ?? 14,
        })} ${t("office.edefter.help_retention", {
          years: data?.retention_years ?? 10,
        })}`}
        actions={
          <div className="flex items-center gap-2">
            <Switch
              id="edefter-only-incomplete"
              checked={onlyIncomplete}
              onCheckedChange={(v) => setOnlyIncomplete(v)}
            />
            <Label htmlFor="edefter-only-incomplete" className="text-sm">
              {t("office.edefter.only_incomplete")}
            </Label>
          </div>
        }
      >
        <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3 text-sm">
          {data ? (
            <p data-testid="edefter-office-counts">
              <span className="font-semibold tabular-nums">{year}</span>
              {" · "}
              {t("office.edefter.counts", {
                taxpayers: data.taxpayers,
                incomplete: data.incomplete,
                overdue: data.overdue,
              })}
            </p>
          ) : (
            <span />
          )}
          <Legend />
        </div>
      </Panel>

      {q.isLoading ? (
        <Skeleton className="h-64 w-full" />
      ) : q.isError || !data ? (
        <p className="text-danger text-sm">{t("office.api.load_error")}</p>
      ) : data.items.length === 0 ? (
        <EmptyState
          title={
            onlyIncomplete
              ? t("office.edefter.empty_incomplete_title")
              : t("office.edefter.empty_title")
          }
          description={t("office.edefter.empty_body")}
        />
      ) : (
        <Panel>
          <Table
            aria-label={t("office.edefter.table")}
            data-testid="edefter-office-table"
          >
            <TableHeader>
              <TableRow>
                <TableHead>{t("office.edefter.col_taxpayer")}</TableHead>
                <TableHead>{t("office.edefter.col_periods")}</TableHead>
                <TableHead className="text-end">
                  {t("office.edefter.col_incomplete")}
                </TableHead>
                <TableHead>{t("office.edefter.col_next_due")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.items.map((row) => (
                <TableRow key={row.engagement_uuid}>
                  <TableCell className="align-top">
                    <Link
                      className="font-medium hover:underline"
                      href={`${routes.tenant.engagementLedgers(slug, row.engagement_uuid)}#e-defter`}
                    >
                      {row.taxpayer_title}
                    </Link>
                    <span className="text-muted-foreground block text-xs">
                      {row.taxpayer_tax_id} ·{" "}
                      {row.taxpayer_kind === "legal"
                        ? t("office.edefter.kind_legal")
                        : t("office.edefter.kind_individual")}
                    </span>
                  </TableCell>
                  <TableCell>
                    <ul
                      className="flex min-w-60 flex-wrap gap-1"
                      aria-label={t("office.edefter.col_periods")}
                    >
                      {row.periods.map((p) => (
                        <li
                          key={p.period}
                          title={chipTitle(p)}
                          aria-label={chipTitle(p)}
                          aria-current={p.period === focus ? "date" : undefined}
                          data-status={p.status}
                          className={cn(
                            "inline-flex min-w-10 justify-center rounded-md border border-current/15 px-1.5 py-0.5 text-xs font-medium whitespace-nowrap",
                            statusToneClass[chipTone(p.status)],
                            p.status === "open" &&
                              "border-line bg-surface border-dashed",
                            p.status === "not_expected" && "opacity-60",
                            p.period === focus &&
                              "ring-ring ring-2 ring-offset-1",
                          )}
                        >
                          {shortPeriod(
                            p.period,
                            row.period_kind === "quarterly",
                            locale,
                          )}
                        </li>
                      ))}
                    </ul>
                  </TableCell>
                  <TableCell className="text-end align-top tabular-nums">
                    {row.incomplete}
                    {row.overdue > 0 ? (
                      <span className="text-danger block text-xs">
                        {t("office.edefter.overdue_count", {
                          count: row.overdue,
                        })}
                      </span>
                    ) : null}
                  </TableCell>
                  <TableCell className="align-top text-sm tabular-nums">
                    {row.next_due ? (
                      <>
                        {dayLabel(row.next_due)}
                        <span className="text-muted-foreground block text-xs">
                          {t("office.edefter.days_left", {
                            days: daysBetween(data.today, row.next_due),
                          })}
                        </span>
                      </>
                    ) : (
                      "—"
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Panel>
      )}

      <SetupSection
        className="bg-card"
        testId="edefter-settings"
        title={t("office.edefter.settings")}
        hint={
          data && data.overrides.length > 0
            ? t("office.edefter.settings_hint_overrides", {
                count: data.overrides.length,
              })
            : t("office.edefter.settings_hint")
        }
      >
        <div className="space-y-4">
          <div>
            <h3 className="text-sm font-semibold">
              {t("office.edefter.overrides_title")}
            </h3>
            <p className="text-muted-foreground text-xs">
              {t("office.edefter.overrides_description")}
            </p>
          </div>
          {canSettings ? (
            <form
              className="flex flex-wrap items-end gap-3"
              onSubmit={(e) => {
                e.preventDefault();
                if (ovPeriod && ovDue)
                  setDeadline.mutate({
                    period: ovPeriod,
                    due: ovDue,
                    note: ovNote,
                  });
              }}
            >
              <div className="space-y-1">
                <Label htmlFor="edefter-ov-period">
                  {t("office.edefter.ov_period")}
                </Label>
                <MonthPicker
                  id="edefter-ov-period"
                  aria-label={t("office.edefter.ov_period")}
                  value={ovPeriod}
                  onChange={(v) => setOvPeriod(v)}
                />
              </div>
              <div className="space-y-1">
                <Label htmlFor="edefter-ov-due">
                  {t("office.edefter.ov_due")}
                </Label>
                <DatePicker
                  id="edefter-ov-due"
                  value={ovDue}
                  onChange={(v) => setOvDue(v)}
                />
              </div>
              <div className="min-w-48 flex-1 space-y-1">
                <Label htmlFor="edefter-ov-note">
                  {t("office.edefter.ov_note")}
                </Label>
                <Input
                  id="edefter-ov-note"
                  value={ovNote}
                  maxLength={300}
                  onChange={(e) => setOvNote(e.target.value)}
                />
              </div>
              <Button
                type="submit"
                size="sm"
                disabled={!ovPeriod || !ovDue || setDeadline.isPending}
              >
                {t("office.edefter.ov_save")}
              </Button>
            </form>
          ) : null}
          {data && data.overrides.length > 0 ? (
            <ul className="space-y-1 text-sm" data-testid="edefter-overrides">
              {data.overrides.map((o) => (
                <li key={o.period} className="flex items-center gap-2">
                  <span className="font-medium">
                    {periodLabel(o.period, locale)}
                  </span>
                  <span className="tabular-nums">{dayLabel(o.due_date)}</span>
                  {o.note ? (
                    <span className="text-muted-foreground">{o.note}</span>
                  ) : null}
                  {canSettings ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() =>
                        setDeadline.mutate({ period: o.period, due: null })
                      }
                    >
                      {t("office.edefter.ov_remove")}
                    </Button>
                  ) : null}
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-muted-foreground text-sm">
              {t("office.edefter.ov_none")}
            </p>
          )}
        </div>
      </SetupSection>
    </div>
  );
}
