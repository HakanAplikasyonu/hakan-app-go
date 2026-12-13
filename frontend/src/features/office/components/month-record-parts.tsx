"use client";

import { ArrowDownLeft, ArrowUpRight } from "lucide-react";

import { type StatusTone } from "@/components/tables";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { formatAmount } from "../lib/decimal";
import { issueLong } from "../lib/luca-preview";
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
};

/** Uyarının metni: veri uyarısı, kaydın kontrolü ya da fişin sorunu. */
export function warningLabel(t: T, w: RecordWarning, locale: string) {
  if (w.kind === "issue") return issueLong(t, w.issue, locale);
  const params = w.kind === "warning" ? w.params : {};
  const text = resolveWarningMessage(t, w.code, params);
  if (text) return text;
  const zKey = (READ_CHECK_KEYS as Record<string, string>)[w.code];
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
