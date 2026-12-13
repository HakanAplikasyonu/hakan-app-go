"use client";

import { ListChecks } from "lucide-react";
import { useMemo } from "react";

import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { useMonthRecords } from "../hooks/use-month-records";
import type { PreviewEntry, PreviewKind } from "../lib/luca-preview";
import { InvoicePostings } from "./invoice-postings";
import { LoadErrorState } from "./load-error-state";
import { LucaSheetView } from "./luca-sheet-view";

/**
 * Ay ekranının Excel görünümü (#1167). Tablo yalnız fişleri gösterir; ay
 * ise "Kayıtlar" ile açılır ve kayıtların bir kısmının henüz fişi olmayabilir.
 * Boş sayfa yerine: fişi olmayan kayıtlar sayılır; faturaların fişi
 * Faturalar ekranındaki "faturalarından fiş oluştur" ile aynı çağrıyla
 * taslak kurulur (fişler tazelenince tablo görünür); masraf, Z raporu ve
 * banka kayıtlarının fişi Kayıtlar görünümünde onayla oluşur. Fişler
 * görünümü gibi ay açılırken kendiliğinden fiş kurulmaz.
 */
export function MonthSheetView({
  engagement,
  period,
  kind,
  entries,
  canEdit,
  onRecords,
}: {
  engagement: string;
  period: string;
  kind: PreviewKind | "";
  entries: readonly PreviewEntry[];
  canEdit: boolean;
  onRecords: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const monthRecords = useMonthRecords(engagement, period, entries);
  const pending = useMemo(
    () =>
      monthRecords.records.filter(
        (r) =>
          r.source !== "journal_draft" &&
          !r.draft &&
          (!kind || r.kind === kind),
      ),
    [monthRecords.records, kind],
  );
  const invoices = pending.filter((r) => r.source === "invoice").length;
  const shown = kind ? entries.filter((e) => e.kind === kind) : entries;

  if (!shown.length && monthRecords.isLoading)
    return (
      <Skeleton
        className="h-96 w-full"
        role="status"
        aria-label={t("office.month_sheet.loading")}
        data-testid="month-sheet-loading"
      />
    );
  if (!entries.length && !pending.length)
    return monthRecords.isError ? (
      <LoadErrorState
        error={monthRecords.error}
        onRetry={monthRecords.refetch}
        testId="month-sheet-error"
      />
    ) : (
      <EmptyState
        title={t("office.month.empty", { count: 0 })}
        description={t("office.month.empty_hint")}
      />
    );

  return (
    <div className="space-y-3">
      {pending.length ? (
        <section
          role="status"
          className="border-warn bg-warn-tint space-y-2 rounded-lg border px-3 py-2 text-sm"
          data-testid="month-sheet-pending"
          data-count={pending.length}
        >
          <p className="font-medium">
            {t("office.month_sheet.pending_title", { count: pending.length })}
          </p>
          <p className="text-text-2 text-xs">
            {invoices && canEdit
              ? t("office.month_sheet.pending_hint")
              : t("office.month_sheet.pending_hint_other")}
          </p>
          <div className="flex flex-wrap items-start gap-2">
            {invoices && canEdit ? (
              <InvoicePostings
                slug={slug}
                engagement={engagement}
                period={period}
              />
            ) : null}
            <Button
              type="button"
              variant="ghost"
              onClick={onRecords}
              data-testid="month-sheet-to-records"
            >
              <ListChecks className="size-4" aria-hidden />
              {t("office.month_sheet.to_records")}
            </Button>
          </div>
        </section>
      ) : null}
      {shown.length || !pending.length ? (
        <LucaSheetView
          engagement={engagement}
          period={period}
          kind={kind}
          canEdit={canEdit}
        />
      ) : null}
    </div>
  );
}
