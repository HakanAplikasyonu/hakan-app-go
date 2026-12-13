"use client";

import { ArrowDownLeft, ArrowUpRight } from "lucide-react";

import { statusToneClass, type StatusTone } from "@/components/tables";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { formatAmount } from "../lib/decimal";
import { issueLong, type PreviewKind } from "../lib/luca-preview";
import {
  lowConfidence,
  type MonthRecord,
  type RecordStatus,
  type RecordWarning,
} from "../lib/month-records";
import { READ_CHECK_KEYS } from "./engagement-zreports-page";
import { resolveWarningMessage } from "./office-ui";

/**
 * Ay ekranının kayıt parçaları (#1167): uyarı ve gerekçe metni, durum rengi,
 * kod rozeti, tutar. Kayıt listesi, yan panel ve çoklu kayıt editörü aynı
 * parçaları kullanır.
 */

type T = (key: string, params?: Record<string, string | number>) => string;

export const STATUS_TONE: Record<RecordStatus, StatusTone> = {
  needs_code: "warn",
  suggested: "info",
  approved: "ok",
  transferred: "neutral",
  unreadable: "danger",
};

/**
 * Kaydın durumu (#1167 UX): tek renk dili; Kod bekliyor sarı, Öneri mavi,
 * Onaylı yeşil, Aktarıldı soluk.
 */
export function RecordStatusBadge({
  status,
  className,
}: {
  status: RecordStatus;
  className?: string;
}) {
  const { t } = useLocale();
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-md px-2 py-0.5 text-[11px] font-medium whitespace-nowrap",
        statusToneClass[STATUS_TONE[status]],
        className,
      )}
      data-testid="month-record-status"
      data-tone={STATUS_TONE[status]}
    >
      {t(`office.month_records.status.${status}`)}
    </span>
  );
}

/**
 * Uyarının metni: veri uyarısı, kaydın kontrolü ya da fişin sorunu. Okuma
 * kontrollerinin (READ_*) Z raporu metni yalnız Z raporu kaydında; masraf
 * fişinde fişin kendi metni (#1167 UX: masrafta Z raporu yazmaz).
 */
export function warningLabel(
  t: T,
  w: RecordWarning,
  locale: string,
  kind: PreviewKind,
) {
  if (w.kind === "issue") return issueLong(t, w.issue, locale);
  const params = w.kind === "warning" ? w.params : {};
  const text = resolveWarningMessage(t, w.code, params);
  if (text) return text;
  const zKey =
    kind === "z_report"
      ? (READ_CHECK_KEYS as Record<string, string>)[w.code]
      : undefined;
  for (const key of [
    ...(zKey ? [zKey] : []),
    `office.receipts.read_check.${w.code}`,
    `office.month_records.check.${w.code}`,
  ]) {
    const v = t(key);
    if (v !== key) return v;
  }
  return w.code;
}

/**
 * Uyarının satırdaki kısa adı (#1167 UX): koddan (veri uyarısı, fişin
 * sorunu, kaydın kontrolü) çevrilir; tam metin ipucunda ve yan panelde.
 * Kısa adı olmayan kod genel "Uyarı" olur.
 */
export function warningShort(t: T, w: RecordWarning) {
  const code = w.kind === "issue" ? w.issue.code : w.code;
  for (const key of [
    `office.month_records.short.${code}`,
    `office.warning_group.${code}`,
  ]) {
    const v = t(key);
    if (v !== key) return v;
  }
  return t("office.month_records.short_other");
}

export function severityClass(w: RecordWarning | undefined) {
  if (!w) return "";
  return w.severity === "blocker"
    ? "text-status-blocking"
    : w.severity === "warning"
      ? "text-status-warning"
      : "text-muted-foreground";
}

/** Önerinin gerekçesi: kod ekranda çevrilir, yoksa saklanan metin. */
export function reasonLabel(t: T, r: MonthRecord) {
  if (r.reasonCode) {
    const key =
      r.source === "expense"
        ? `office.expenses.source_${r.reasonCode}`
        : r.source === "bank_transaction"
          ? `office.bank.posting.reason_${r.reasonCode}`
          : "";
    const v = key ? t(key, { code: r.code, name: r.codeName }) : key;
    if (v && v !== key) return v;
  }
  return r.reason;
}

/** Kodun yanındaki rozet: güven yüzdesi ya da "öneri". */
export function CodeBadge({ r }: { r: MonthRecord }) {
  const { t } = useLocale();
  if (r.codeOrigin === "suggested") {
    const low = lowConfidence(r);
    return (
      <span
        className={cn(
          "rounded px-1 py-px text-[10px] font-medium",
          low
            ? "bg-warn-tint text-status-warning"
            : "bg-brand-tint text-brand-text",
        )}
        data-testid="month-record-confidence"
        title={reasonLabel(t, r) || undefined}
      >
        {r.confidence !== null
          ? t("office.month_records.confidence", {
              percent: Math.round(r.confidence * 100),
            })
          : t("office.month_records.suggestion")}
      </span>
    );
  }
  if (r.codeOrigin === "setting")
    return (
      <span className="text-muted-foreground text-[10px]">
        {t("office.month_records.from_settings")}
      </span>
    );
  return null;
}

export function Amount({ r }: { r: MonthRecord }) {
  if (!r.amount) return null;
  return (
    <span className="inline-flex items-center gap-1 tabular-nums">
      {r.direction === "in" ? (
        <ArrowDownLeft className="text-status-approved size-3" aria-hidden />
      ) : r.direction === "out" ? (
        <ArrowUpRight className="text-muted-foreground size-3" aria-hidden />
      ) : null}
      {formatAmount(r.amount)}
      {r.currency && r.currency !== "TRY" ? (
        <span className="text-muted-foreground text-[10px]">{r.currency}</span>
      ) : null}
    </span>
  );
}
