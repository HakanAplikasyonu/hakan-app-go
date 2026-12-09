"use client";

import type { ReactNode } from "react";

import { formatCellDate } from "@/components/tables/cell-format";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { accountsOf, maskIban, noticeText } from "../lib/bank-statement";
import type { BankStatementReport } from "../services/bank-posting.service";
import { Money } from "./office-ui";

const num = (v: unknown) => (Number.isFinite(Number(v)) ? Number(v) : 0);

/**
 * Ekstre özeti (#31 denetim): deneme okumasının her hesabı için dönem,
 * hareket sayısı, açılış / kapanış bakiyesi, giriş / çıkış ve uyarılar
 * (bakiye kopukluğu, olası mükerrer, kilitli dönem). Önizlemede ve MT940
 * onayında aynı görünüm.
 */
export function BankStatementSummary({
  report,
  className,
}: {
  report: BankStatementReport;
  className?: string;
}) {
  const { t, locale } = useLocale();
  const accounts = accountsOf(report);
  if (accounts.length === 0) return null;
  return (
    <div
      className={cn("space-y-2", className)}
      data-testid="bank-statement-summary-accounts"
    >
      {accounts.map((a, i) => {
        const currency = a.currency || undefined;
        const already = num(a.merged) + num(a.skipped);
        const warnings: string[] = [
          ...(Array.isArray(a.gap_notices) ? a.gap_notices : []).map((g) =>
            noticeText(
              t,
              "office.bank.notice.",
              g,
              "office.bank.notice.generic",
            ),
          ),
          ...(num(a.possible_duplicates) > 0
            ? [
                t("office.bank.preview.possible_duplicates", {
                  count: num(a.possible_duplicates),
                }),
              ]
            : []),
          ...(num(a.held) > 0
            ? [t("office.bank.summary.held", { count: num(a.held) })]
            : []),
          ...(Array.isArray(a.errors) && a.errors.length > 0
            ? [t("office.bank.summary.errors", { count: a.errors.length })]
            : []),
        ];
        return (
          <section
            key={`${a.cash_box_uuid}-${i}`}
            className="bg-surface-2 border-line rounded-lg border p-3 text-sm"
            data-testid="bank-statement-summary-account"
          >
            <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
              <span className="font-medium">
                {a.cash_box_name || t("office.bank.summary.account")}
                <span className="text-text-3 figure ms-2 text-xs">
                  {maskIban(a.account)}
                  {currency ? ` · ${currency}` : ""}
                </span>
              </span>
              <span className="text-text-2 text-xs">
                {a.from && a.to
                  ? `${formatCellDate(a.from, locale)} – ${formatCellDate(a.to, locale)}`
                  : "—"}
              </span>
            </div>
            <dl className="mt-2 grid grid-cols-2 gap-x-4 gap-y-1 sm:grid-cols-3">
              <Item label={t("office.bank.summary.lines")}>
                <span className="figure">{num(a.lines)}</span>
                <span className="text-text-3 ms-1 text-xs">
                  {t("office.bank.summary.new_already", {
                    inserted: num(a.inserted),
                    already,
                  })}
                </span>
              </Item>
              <Item label={t("office.bank.summary.opening")}>
                {a.opening_balance ? (
                  <Money value={a.opening_balance} currency={currency} />
                ) : (
                  "—"
                )}
              </Item>
              <Item label={t("office.bank.summary.closing")}>
                {a.closing_balance ? (
                  <Money value={a.closing_balance} currency={currency} />
                ) : (
                  "—"
                )}
              </Item>
              <Item label={t("office.bank.in_total")}>
                <Money
                  value={a.total_credit || "0"}
                  currency={currency}
                  className="text-ok"
                />
              </Item>
              <Item label={t("office.bank.out_total")}>
                <Money value={a.total_debit || "0"} currency={currency} />
              </Item>
            </dl>
            {warnings.length > 0 ? (
              <ul className="text-warn mt-2 space-y-0.5 text-xs" role="list">
                {warnings.map((w, j) => (
                  <li key={`${j}-${w}`}>{w}</li>
                ))}
              </ul>
            ) : null}
          </section>
        );
      })}
    </div>
  );
}

function Item({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-text-3 text-xs">{label}</dt>
      <dd className="truncate">{children}</dd>
    </div>
  );
}
