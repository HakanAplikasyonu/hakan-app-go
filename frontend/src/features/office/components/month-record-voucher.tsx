"use client";

import {
  Check,
  CircleAlert,
  ExternalLink,
  FileText,
  Flag,
  Hammer,
  Loader2,
  PanelRightOpen,
  Replace,
} from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { actionErrorText, PostingRefusedError } from "../lib/action-errors";
import { formatAmount } from "../lib/decimal";
import { entryTotals, type PreviewEntry } from "../lib/luca-preview";
import { canApprove, type MonthRecord } from "../lib/month-records";
import { buildAction, fixedByCode, voucherState } from "../lib/month-unified";
import { relatedHref } from "../lib/related-href";
import { officeInvoiceService } from "../services/office-invoices.service";
import { DocumentThumb, recordDocument } from "./month-record-document";
import { severityClass, warningLabel } from "./month-record-parts";
import { UnreadableActions } from "./month-record-unreadable";
import { CodePicker } from "./review-code-picker";

const amount = (v: string | undefined) =>
  v && v !== "0" && Number(v) !== 0 ? formatAmount(v) : "";

/** Fişin satırları: hesap, adı, borç, alacak; KDV satırı oranıyla. */
export function VoucherLines({ entry }: { entry: PreviewEntry }) {
  const { t } = useLocale();
  const totals = entryTotals(entry);
  return (
    <div
      role="table"
      aria-label={t("office.month_unified.lines_label", { no: entry.entry_no })}
      className="border-line bg-background overflow-hidden rounded-md border text-xs"
      data-testid="month-record-voucher-lines"
    >
      <div
        role="row"
        className="bg-surface-2 text-muted-foreground grid grid-cols-[minmax(0,1fr)_5.5rem_5.5rem] gap-2 px-2.5 py-1.5 font-medium sm:grid-cols-[6.5rem_minmax(0,1fr)_6.5rem_6.5rem]"
      >
        <span role="columnheader" className="max-sm:hidden">
          {t("office.month_unified.col_account")}
        </span>
        <span role="columnheader">
          <span className="sm:hidden">
            {t("office.month_unified.col_account")} ·{" "}
          </span>
          {t("office.month_unified.col_account_name")}
        </span>
        <span role="columnheader" className="text-right">
          {t("office.month_unified.col_debit")}
        </span>
        <span role="columnheader" className="text-right">
          {t("office.month_unified.col_credit")}
        </span>
      </div>
      {entry.lines.map((l) => (
        <div
          key={l.line_no}
          role="row"
          className={cn(
            "border-line grid grid-cols-[minmax(0,1fr)_5.5rem_5.5rem] items-baseline gap-2 border-t px-2.5 py-1.5 sm:grid-cols-[6.5rem_minmax(0,1fr)_6.5rem_6.5rem]",
            l.role === "vat" && "text-muted-foreground",
          )}
          data-testid="month-record-voucher-line"
          data-account={l.account}
          data-role={l.role ?? "main"}
        >
          <span role="cell" className="font-mono max-sm:hidden">
            {l.account || "—"}
          </span>
          <span role="cell" className="min-w-0">
            <span className="font-mono sm:hidden">{l.account || "—"} </span>
            <span className="truncate" title={l.account_name ?? l.description}>
              {l.account_name || l.description || "—"}
            </span>
            {l.role === "vat" && l.vat_rate ? (
              <span className="ml-1">
                {t("office.month_records.vat_rate", {
                  rate: Number(l.vat_rate),
                })}
              </span>
            ) : null}
          </span>
          <span role="cell" className="text-right tabular-nums">
            {amount(l.debit)}
          </span>
          <span role="cell" className="text-right tabular-nums">
            {amount(l.credit)}
          </span>
        </div>
      ))}
      <div
        role="row"
        className={cn(
          "border-line bg-surface-2/60 grid grid-cols-[minmax(0,1fr)_5.5rem_5.5rem] gap-2 border-t px-2.5 py-1.5 font-medium sm:grid-cols-[6.5rem_minmax(0,1fr)_6.5rem_6.5rem]",
          !totals.balanced && "text-status-blocking",
        )}
      >
        <span role="cell" className="max-sm:hidden" />
        <span role="cell">
          {totals.balanced
            ? t("office.month_unified.total")
            : t("office.month_unified.total_off")}
        </span>
        <span role="cell" className="text-right tabular-nums">
          {formatAmount(totals.debit)}
        </span>
        <span role="cell" className="text-right tabular-nums">
          {formatAmount(totals.credit)}
        </span>
      </div>
    </div>
  );
}

/**
 * Satırın açılan kısmı (#1167 UX): kaydın fişi (satırlar, borç / alacak,
 * KDV), belgesi ve uyarıları düzeltme eylemleriyle. Fişi kurulmamış kayıtta
 * "Fiş henüz kurulmadı" ve fişi kuran eylem. Ayrıntı yan panelde.
 */
export function RecordVoucher({
  engagement,
  record: r,
  entry,
  canEditCode,
  canApproveAny,
  busy,
  onApprove,
  onCode,
  onOpen,
  onChanged,
}: {
  engagement: string;
  record: MonthRecord;
  entry: PreviewEntry | null;
  canEditCode: boolean;
  canApproveAny: boolean;
  busy: boolean;
  onApprove: (r: MonthRecord) => void;
  onCode: (r: MonthRecord, code: string, name?: string) => void;
  onOpen: (r: MonthRecord) => void;
  onChanged: () => void;
}) {
  const { t, locale } = useLocale();
  const { slug, permissions: perms } = useTenant();
  const [picking, setPicking] = useState(false);
  const [building, setBuilding] = useState(false);
  const state = voucherState(r, entry);
  const action = buildAction(r, perms);
  const doc = recordDocument(r);
  const draftHref =
    r.draft &&
    relatedHref(slug, engagement, {
      kind: "journal_draft",
      uuid: r.draft.uuid,
      label: "",
    });

  const build = async () => {
    if (action === "approve") {
      onApprove(r);
      return;
    }
    if (action !== "post_invoice") return;
    setBuilding(true);
    try {
      const res = await officeInvoiceService.postInvoice(
        slug,
        engagement,
        r.uuid,
        { rebuild: true },
      );
      if (res.outcome === "refused") throw new PostingRefusedError(res);
      toast.success(t("office.month_unified.built"));
      onChanged();
    } catch (err) {
      toast.error(actionErrorText(t, err));
    } finally {
      setBuilding(false);
    }
  };

  const codeButton = (label: string, testId: string) => (
    <CodePicker
      engagement={engagement}
      current={r.code}
      open={picking}
      onOpenChange={setPicking}
      onPick={(code, name) => {
        setPicking(false);
        onCode(r, code, name);
      }}
    >
      <Button
        type="button"
        size="sm"
        variant="outline"
        className="h-7 text-xs"
        disabled={busy}
        onClick={() => setPicking(true)}
        data-testid={testId}
      >
        <Replace className="size-3.5" aria-hidden />
        {label}
      </Button>
    </CodePicker>
  );

  const codeFix =
    canEditCode &&
    r.warnings.some((w) =>
      fixedByCode(w.kind === "issue" ? w.issue.code : w.code),
    );

  return (
    <div
      className="grid gap-3 px-3 py-3 md:grid-cols-[minmax(0,1fr)_16rem] md:px-4"
      data-testid="month-record-voucher"
      data-state={state}
    >
      <div className="min-w-0 space-y-2">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
          <span className="text-foreground font-medium">
            {entry
              ? t("office.month_unified.voucher_title", { no: entry.entry_no })
              : t("office.month_unified.voucher")}
          </span>
          <span
            className={cn(
              "text-muted-foreground",
              state === "none" && "text-status-warning",
            )}
            data-testid="month-record-voucher-state"
          >
            {t(`office.month_unified.state.${state}`)}
          </span>
          {draftHref ? (
            <Link
              href={draftHref}
              className="text-brand-text ml-auto inline-flex items-center gap-1 hover:underline"
            >
              {t("office.month.open_in_journals")}
              <ExternalLink className="size-3" aria-hidden />
            </Link>
          ) : null}
        </div>
        {entry ? (
          <VoucherLines entry={entry} />
        ) : r.source === "receipt_capture" ? (
          <UnreadableActions engagement={engagement} record={r} />
        ) : (
          <div
            className="border-line text-muted-foreground flex flex-wrap items-center gap-2 rounded-md border border-dashed px-3 py-2.5 text-xs"
            data-testid="month-record-voucher-none"
          >
            <span className="min-w-0 flex-1">
              {state === "away"
                ? t("office.month_unified.away_hint")
                : state === "exported"
                  ? t("office.month_unified.exported_hint")
                  : action
                    ? t(`office.month_unified.build_hint.${action}`)
                    : t("office.month_unified.none_hint")}
            </span>
            {action === "pick_code" ? (
              codeButton(
                t("office.month_unified.pick_code"),
                "month-record-voucher-code",
              )
            ) : action ? (
              <Button
                type="button"
                size="sm"
                className="h-7 text-xs"
                disabled={busy || building}
                onClick={() => void build()}
                data-testid="month-record-voucher-build"
                data-action={action}
              >
                {busy || building ? (
                  <Loader2 className="size-3.5 animate-spin" aria-hidden />
                ) : (
                  <Hammer className="size-3.5" aria-hidden />
                )}
                {t(`office.month_unified.build.${action}`)}
              </Button>
            ) : null}
          </div>
        )}
      </div>

      <div className="min-w-0 space-y-2">
        <div className="flex items-center gap-2">
          {doc ? (
            <DocumentThumb engagement={engagement} doc={doc} />
          ) : (
            <span className="border-line bg-surface-2 flex size-9 shrink-0 items-center justify-center rounded border">
              <FileText className="text-muted-foreground size-4" aria-hidden />
            </span>
          )}
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-7 px-2 text-xs"
            onClick={() => onOpen(r)}
            data-testid="month-record-voucher-open"
          >
            <PanelRightOpen className="size-3.5" aria-hidden />
            {doc
              ? t("office.month_unified.open_document")
              : t("office.month_unified.open_detail")}
          </Button>
        </div>
        {r.warnings.length || r.flag ? (
          <ul
            className="space-y-1 text-xs"
            data-testid="month-record-voucher-warnings"
          >
            {r.flag ? (
              <li className="text-status-warning flex gap-1.5">
                <Flag className="mt-0.5 size-3.5 shrink-0" aria-hidden />
                {t("office.month_records.flagged")}
              </li>
            ) : null}
            {r.warnings.map((w) => (
              <li key={w.key} className={cn("flex gap-1.5", severityClass(w))}>
                <CircleAlert className="mt-0.5 size-3.5 shrink-0" aria-hidden />
                <span className="min-w-0">{warningLabel(t, w, locale, r.kind)}</span>
              </li>
            ))}
          </ul>
        ) : (
          <p className="text-status-approved flex items-center gap-1.5 text-xs">
            <Check className="size-3.5" aria-hidden />
            {t("office.month_unified.no_warnings")}
          </p>
        )}
        <div className="flex flex-wrap gap-1.5">
          {codeFix && action !== "pick_code"
            ? codeButton(
                t("office.month_records.change_code"),
                "month-record-voucher-fix-code",
              )
            : null}
          {canApproveAny && canApprove(r) && action !== "approve" ? (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-7 text-xs"
              disabled={busy}
              onClick={() => onApprove(r)}
              data-testid="month-record-voucher-approve"
            >
              <Check className="size-3.5" aria-hidden />
              {t("office.month_records.approve_one")}
            </Button>
          ) : null}
        </div>
      </div>
    </div>
  );
}
