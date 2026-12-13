"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download } from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { StatusPill } from "@/components/tables";
import { Button } from "@/components/ui/button";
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
import { useOfficePeriod } from "../period";
import { Panel, StatTile } from "./office-ui";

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
 * Saatlik maliyetler tek tabloda; değişenler tek "Kaydet" ile kaydedilir.
 * Boş bırakılan tutar maliyeti kaldırır.
 */
function RatesTable({
  items,
  busy,
  onSave,
}: {
  items: EffortRate[];
  busy: boolean;
  onSave: (changes: { user: string; amount: string | null }[]) => void;
}) {
  const { t } = useLocale();
  const [draft, setDraft] = useState<Record<string, string>>(() =>
    Object.fromEntries(items.map((r) => [r.user_uuid, r.hourly_cost ?? ""])),
  );
  const changes = items
    .filter((r) => (draft[r.user_uuid] ?? "").trim() !== (r.hourly_cost ?? ""))
    .map((r) => {
      const v = (draft[r.user_uuid] ?? "").trim();
      return { user: r.user_uuid, amount: v === "" ? null : v };
    });
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (changes.length > 0) onSave(changes);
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
                <Input
                  id={`effort-rate-${r.user_uuid}`}
                  aria-label={t("office.effort.rate_label", { name: r.name })}
                  className="ms-auto h-8 w-32 text-end"
                  inputMode="decimal"
                  placeholder="0,00"
                  value={draft[r.user_uuid] ?? ""}
                  onChange={(e) =>
                    setDraft((d) => ({ ...d, [r.user_uuid]: e.target.value }))
                  }
                />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <div className="flex items-center justify-end gap-3 border-t px-4 py-3">
        {changes.length > 0 ? (
          <span className="text-muted-foreground text-xs">
            {t("office.effort.rates_changed", { count: changes.length })}
          </span>
        ) : null}
        <Button
          type="submit"
          size="sm"
          disabled={busy || changes.length === 0}
          data-testid="effort-rates-save"
        >
          {t("office.effort.save")}
        </Button>
      </div>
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
  // Ay, üst çubuktaki ofis dönemi (tek kaynak); "Tüm dönemler"de bu ay.
  const { period } = useOfficePeriod();
  const month = period ?? currentMonth();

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
  const setRates = useMutation({
    mutationFn: async (changes: { user: string; amount: string | null }[]) => {
      for (const c of changes) {
        await effortService.setRate(slug, c.user, c.amount);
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
  // Kâr = toplam ücret − toplam maliyet (ikisi de varsa).
  const margin = useMemo(() => {
    if (!data?.cost || !data.fee) return null;
    const v = Number(data.fee) - Number(data.cost);
    return Number.isFinite(v) ? Math.round(v * 100) / 100 : null;
  }, [data?.cost, data?.fee]);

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
          <Button
            size="sm"
            variant="outline"
            disabled={exportX.isPending}
            onClick={() => exportX.mutate()}
          >
            <Download className="size-4" aria-hidden />
            {t("office.effort.export")}
          </Button>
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
                      : `${moneyLabel(String(margin), locale)} TL`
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
