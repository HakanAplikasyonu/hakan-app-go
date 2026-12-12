"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { StatusPill } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { DatePicker } from "@/components/ui/date-picker";
import { Input } from "@/components/ui/input";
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
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  dayLabel,
  daysBetween,
  missingParts,
  shortPeriod,
  statusTone,
  yearOptions,
} from "../lib/edefter";
import { periodLabel } from "../period/period";
import { edefterKeys, edefterService } from "../services/edefter.service";
import { Panel } from "./office-ui";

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
  const thisYear = new Date().getFullYear();
  const [year, setYear] = useState(0);
  const [onlyIncomplete, setOnlyIncomplete] = useState(false);
  const [ovPeriod, setOvPeriod] = useState("");
  const [ovDue, setOvDue] = useState("");
  const [ovNote, setOvNote] = useState("");

  const q = useQuery({
    queryKey: edefterKeys.office(slug, year, onlyIncomplete),
    queryFn: () => edefterService.office(slug, year, onlyIncomplete),
  });
  const data = q.data;
  const shownYear = year || data?.year || thisYear;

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
        actions={
          <div className="flex flex-wrap items-center gap-3">
            <SelectField
              id="edefter-office-year"
              size="sm"
              aria-label={t("office.edefter.year")}
              value={String(shownYear)}
              onValueChange={(v) => setYear(Number(v))}
              options={yearOptions(thisYear).map((y) => ({
                value: String(y),
                label: String(y),
              }))}
            />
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
          </div>
        }
      >
        <div className="space-y-2 p-4 text-sm">
          {data ? (
            <p data-testid="edefter-office-counts">
              {t("office.edefter.counts", {
                taxpayers: data.taxpayers,
                incomplete: data.incomplete,
                overdue: data.overdue,
              })}
            </p>
          ) : null}
          <p className="text-muted-foreground text-xs">
            {t("office.edefter.rule", {
              months: data?.rule.months_after ?? 4,
              individual: data?.rule.day_individual ?? 10,
              legal: data?.rule.day_legal ?? 14,
            })}{" "}
            {t("office.edefter.help_retention", {
              years: data?.retention_years ?? 10,
            })}
          </p>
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
                    <div className="flex flex-wrap gap-1">
                      {row.periods.map((p) => (
                        <span
                          key={p.period}
                          title={`${periodLabel(p.period, locale)}: ${t(`office.edefter.status_${p.status}`)}${
                            missingParts(p).length > 0 &&
                            p.status !== "open" &&
                            p.status !== "not_expected"
                              ? ` (${missingParts(p)
                                  .map((m) => t(`office.edefter.part_${m}`))
                                  .join(", ")})`
                              : ""
                          }`}
                        >
                          <StatusPill tone={statusTone(p.status)}>
                            {shortPeriod(
                              p.period,
                              row.period_kind === "quarterly",
                              locale,
                            )}
                          </StatusPill>
                        </span>
                      ))}
                    </div>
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

      <Panel
        title={t("office.edefter.overrides_title")}
        description={t("office.edefter.overrides_description")}
      >
        <div className="space-y-4 p-4">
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
      </Panel>
    </div>
  );
}
