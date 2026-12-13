"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft, ChevronRight, Download } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { StatusPill } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { MoneyInput } from "@/components/ui/number-input";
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
  amountChanges,
  amountDraft,
  currentMonth,
  difficultyTone,
  durationLabel,
  moneyLabel,
  monthTitle,
  shiftMonth,
} from "../lib/effort";
import {
  effortKeys,
  effortService,
  type EffortRate,
  type EffortReportRow,
} from "../services/effort.service";
import { Panel, StatTile } from "./office-ui";

/**
 * Tutar tablosunun altındaki tek "Kaydet": değişen satır sayısı yazılır,
 * okunamayan tutar varsa kaydedilmez.
 */
function SaveBar({
  changes,
  invalid,
  busy,
  testId,
}: {
  changes: number;
  invalid: number;
  busy: boolean;
  testId: string;
}) {
  const { t } = useLocale();
  return (
    <div className="flex items-center justify-end gap-3 border-t px-4 py-3">
      {invalid > 0 ? (
        <span className="text-danger text-xs" role="alert">
          {t("office.effort.amount_invalid")}
        </span>
      ) : changes > 0 ? (
        <span className="text-muted-foreground text-xs">
          {t("office.effort.rates_changed", { count: changes })}
        </span>
      ) : null}
      <Button
        type="submit"
        size="sm"
        disabled={busy || changes === 0 || invalid > 0}
        data-testid={testId}
      >
        {t("office.effort.save")}
      </Button>
    </div>
  );
}

/**
 * Saatlik maliyetler tek tabloda; değişenler tek "Kaydet" ile kaydedilir.
 * Tutar Türkçe yazılır ("15.000,00"); boş bırakılan tutar maliyeti kaldırır.
 */
function RatesTable({
  items,
  busy,
  onSave,
}: {
  items: EffortRate[];
  busy: boolean;
  onSave: (changes: { id: string; amount: string | null }[]) => void;
}) {
  const { t } = useLocale();
  const [draft, setDraft] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      items.map((r) => [r.user_uuid, amountDraft(r.hourly_cost)]),
    ),
  );
  const { changes, invalid } = amountChanges(
    Object.fromEntries(items.map((r) => [r.user_uuid, r.hourly_cost])),
    draft,
  );
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (changes.length > 0 && invalid.length === 0) onSave(changes);
      }}
    >
      <Table
        aria-label={t("office.effort.rates_title")}
        data-testid="effort-rates"
      >
        <TableHeader>
          <TableRow>
            <TableHead>{t("office.effort.col_person")}</TableHead>
            <TableHead className="w-48 text-end">
              {t("office.effort.col_rate")}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.map((r) => (
            <TableRow key={r.user_uuid}>
              <TableCell className="font-medium">{r.name}</TableCell>
              <TableCell className="text-end">
                <MoneyInput
                  id={`effort-rate-${r.user_uuid}`}
                  aria-label={t("office.effort.rate_label", { name: r.name })}
                  className="ms-auto h-8 w-32 text-end"
                  placeholder="0,00"
                  value={draft[r.user_uuid] ?? ""}
                  onValueChange={(v) =>
                    setDraft((d) => ({ ...d, [r.user_uuid]: v }))
                  }
                />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <SaveBar
        changes={changes.length}
        invalid={invalid.length}
        busy={busy}
        testId="effort-rates-save"
      />
    </form>
  );
}

/** Ay seçici: önceki / sonraki takvim ayı; gelecek ay seçilmez. */
function MonthStepper({
  month,
  onChange,
}: {
  month: string;
  onChange: (m: string) => void;
}) {
  const { t, locale } = useLocale();
  const now = currentMonth();
  return (
    <div
      className="flex items-center gap-1"
      role="group"
      aria-label={t("office.effort.month_label")}
    >
      <Button
        size="icon"
        variant="ghost"
        className="size-8"
        aria-label={t("office.effort.month_prev")}
        onClick={() => onChange(shiftMonth(month, -1))}
      >
        <ChevronLeft className="size-4" aria-hidden />
      </Button>
      <span
        className="min-w-28 text-center text-sm font-medium"
        data-testid="effort-month"
      >
        {monthTitle(month, locale)}
      </span>
      <Button
        size="icon"
        variant="ghost"
        className="size-8"
        aria-label={t("office.effort.month_next")}
        disabled={month >= now}
        onClick={() => onChange(shiftMonth(month, 1))}
      >
        <ChevronRight className="size-4" aria-hidden />
      </Button>
    </div>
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
  // Ay, işin yapıldığı takvim ayıdır (İstanbul), ofis dönemi (beyan
  // dönemi) değil: Aralık'ta yapılan Kasım işi Aralık'ın eforudur. Üst
  // çubuktaki dönem seçici bu sayfada yok; "Tüm dönemler" ayları
  // karıştırmaz. Açılışta bu ay.
  const [month, setMonth] = useState(currentMonth);
  const [feeDraft, setFeeDraft] = useState<Record<string, string>>({});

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
  const setFees = useMutation({
    mutationFn: async (changes: { id: string; amount: string | null }[]) => {
      for (const c of changes) {
        await effortService.setFee(slug, c.id, c.amount);
      }
    },
    onSuccess: () => {
      setFeeDraft({});
      refresh();
      toast.success(t("office.effort.fee_saved"));
    },
    onError: () => {
      refresh();
      toast.error(t("office.effort.amount_error"));
    },
  });
  const setRates = useMutation({
    mutationFn: async (changes: { id: string; amount: string | null }[]) => {
      for (const c of changes) {
        await effortService.setRate(slug, c.id, c.amount);
      }
    },
    onSuccess: () => {
      refresh();
      toast.success(t("office.effort.rate_saved"));
    },
    onError: () => {
      refresh();
      toast.error(t("office.effort.amount_error"));
    },
  });
  const exportX = useMutation({
    mutationFn: () => effortService.exportExcel(slug, month),
    onError: () => toast.error(t("office.effort.export_error")),
  });

  const numberLocale = locale === "tr" ? "tr-TR" : "en-GB";
  // Kâr = ücreti girilmiş mükelleflerin ücreti − maliyeti (sunucu, kuruşa
  // yalnız sonda yuvarlar).
  const margin = data?.margin ? Number(data.margin) : null;
  const feeOriginal = Object.fromEntries(
    (data?.rows ?? []).map((r) => [r.engagement_uuid, r.fee]),
  );
  const fees = amountChanges(feeOriginal, feeDraft);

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
        details={t("office.effort.difficulty_help")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <MonthStepper
              month={month}
              onChange={(m) => {
                setFeeDraft({});
                setMonth(m);
              }}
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
        {data ? (
          <div
            className={`grid grid-cols-2 gap-3 p-4 sm:grid-cols-3 ${
              manager && data.cost ? "xl:grid-cols-6" : ""
            }`}
            data-testid="effort-totals"
          >
            <StatTile
              label={t("office.effort.stat_total")}
              value={durationLabel(data.seconds, locale)}
            />
            <StatTile
              label={t("office.effort.stat_taxpayers")}
              value={data.rows.length.toLocaleString(numberLocale)}
            />
            <StatTile
              label={t("office.effort.stat_average")}
              value={durationLabel(data.average_seconds, locale)}
              hint={t("office.effort.stat_average_hint")}
            />
            {manager && data.cost ? (
              <>
                <StatTile
                  label={t("office.effort.stat_cost")}
                  value={`${moneyLabel(data.cost, locale)} TL`}
                />
                <StatTile
                  label={t("office.effort.stat_fee")}
                  value={`${moneyLabel(data.fee, locale)} TL`}
                />
                <StatTile
                  label={t("office.effort.stat_margin")}
                  value={
                    margin === null
                      ? "—"
                      : `${moneyLabel(data.margin, locale)} TL`
                  }
                  tone={
                    margin === null ? undefined : margin < 0 ? "danger" : "ok"
                  }
                  testId="effort-stat-margin"
                />
              </>
            ) : null}
          </div>
        ) : (
          <Skeleton className="m-4 h-20" />
        )}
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
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (fees.changes.length > 0 && fees.invalid.length === 0)
                  setFees.mutate(fees.changes);
              }}
            >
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
                          href={routes.tenant.engagement(
                            slug,
                            r.engagement_uuid,
                          )}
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
                      <TableCell className="text-end align-top whitespace-nowrap tabular-nums">
                        {durationLabel(r.seconds, locale)}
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
                            <MoneyInput
                              id={`effort-fee-${r.engagement_uuid}`}
                              aria-label={t("office.effort.fee_label", {
                                title: r.taxpayer_title,
                              })}
                              className="h-8 w-32 text-end"
                              placeholder="0,00"
                              value={
                                feeDraft[r.engagement_uuid] ??
                                amountDraft(r.fee)
                              }
                              onValueChange={(v) =>
                                setFeeDraft((d) => ({
                                  ...d,
                                  [r.engagement_uuid]: v,
                                }))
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
              {manager ? (
                <SaveBar
                  changes={fees.changes.length}
                  invalid={fees.invalid.length}
                  busy={setFees.isPending}
                  testId="effort-fees-save"
                />
              ) : null}
            </form>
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
                        className="px-1 text-center text-xs leading-tight tabular-nums"
                      >
                        {v > 0 ? durationLabel(v, locale) : ""}
                      </TableCell>
                    ))}
                    <TableCell className="text-end whitespace-nowrap tabular-nums">
                      {durationLabel(s.seconds, locale)}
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
          {rates.isLoading ? (
            <Skeleton className="m-4 h-24" />
          ) : (
            <RatesTable
              key={(rates.data?.items ?? [])
                .map((r) => `${r.user_uuid}:${r.hourly_cost ?? ""}`)
                .join("|")}
              items={rates.data?.items ?? []}
              busy={setRates.isPending}
              onSave={(changes) => setRates.mutate(changes)}
            />
          )}
        </Panel>
      ) : null}
    </div>
  );
}
