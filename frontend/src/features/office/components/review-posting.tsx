"use client";

import { AlertTriangle, CheckCircle2, Info } from "lucide-react";
import { useMemo } from "react";

import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { formatMoney, fromMinor } from "@/lib/decimal";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useEngagementInvoice } from "../hooks/use-office-invoices";
import { useReviewSuggestions } from "../hooks/use-review";
import { documentFilter, usePlanChecks } from "../hooks/use-review-queue";
import {
  buildPosting,
  isBlocking,
  type PlanCheck,
  type PostingLine,
  type ReviewWarning,
} from "../lib/review-queue";
import type { ReviewSuggestion } from "../services/review.service";
import { Figure } from "./office-ui";
import { InvoiceQuickView } from "./invoice-quick-view";
import { ReviewReceiptImage } from "./review-receipt-image";

/** Satır uyarıları: kod geçersiz, planda yok, grup hesabı, KDV oranı, mükerrer. */
export function WarningList({
  warnings,
  className,
}: {
  warnings: readonly ReviewWarning[];
  className?: string;
}) {
  const { t } = useLocale();
  if (!warnings.length) return null;
  return (
    <ul
      className={cn("space-y-1", className)}
      aria-label={t("office.review.warnings_label")}
      data-testid="review-warnings"
    >
      {warnings.map((w) => {
        const blocking = isBlocking(w);
        const Icon = blocking ? AlertTriangle : Info;
        return (
          <li
            key={`${w.code}-${"account" in w ? w.account : ""}`}
            className={cn(
              "flex items-start gap-2 rounded-md border px-2.5 py-1.5 text-xs",
              blocking
                ? "border-warn/30 bg-warn-tint text-warn"
                : "bg-surface-2 text-text-2",
            )}
          >
            <Icon className="mt-0.5 size-3.5 shrink-0" aria-hidden />
            <span>{warningText(w, t)}</span>
          </li>
        );
      })}
    </ul>
  );
}

function warningText(
  w: ReviewWarning,
  t: (k: string, v?: Record<string, string | number>) => string,
) {
  switch (w.code) {
    case "invalid_code":
      return t("office.review.warn_invalid_code", { code: w.account });
    case "not_in_plan":
      return t("office.review.warn_not_in_plan", { code: w.account });
    case "open_new":
      return t("office.review.warn_open_new", {
        code: w.account,
        name: w.name || "—",
      });
    case "group_account":
      return t("office.review.warn_group_account", { code: w.account });
    case "vat_rate_mismatch":
      return t("office.review.warn_vat_rate", {
        code: w.account,
        rate: w.rate,
        name_rate: w.nameRate,
      });
    case "possible_duplicate":
      return t("office.review.warn_duplicate", { number: w.number || "—" });
  }
}

function statusLabel(
  line: PostingLine,
  t: (k: string) => string,
): string | null {
  const st = line.suggestion?.status;
  if (!line.suggestion) return null;
  switch (st) {
    case "pending":
      return t("office.review.posting_status_pending");
    case "accepted":
      return t("office.review.posting_status_accepted");
    case "auto_accepted":
      return t("office.review.posting_status_auto");
    case "corrected":
      return t("office.review.posting_status_corrected");
    default:
      return null;
  }
}

/**
 * Önerilen kayıt (faturanın yevmiye görünümü): her satırın hesabı, planındaki
 * adı, borç ve alacak; incelenen satır vurgulu. Altında borç / alacak
 * toplamı ve dengesi, faturada KDV'si oranla uyuşmayan satırlar ve
 * faturanın açık mükerrer uyarısı.
 */
export function ReviewPosting({
  suggestion,
  engagement,
  invoice,
  check,
}: {
  suggestion: ReviewSuggestion;
  engagement: string;
  invoice: string;
  check?: PlanCheck;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const detail = useEngagementInvoice(slug, engagement, invoice);
  const doc = useReviewSuggestions(documentFilter(engagement, invoice));
  const posting = useMemo(() => {
    const d = detail.data;
    if (!d) return null;
    return buildPosting(
      {
        direction: d.direction,
        type: d.type,
        currency: d.currency,
        payable_amount: d.payable_amount,
        withholding_amount: d.withholding_amount,
        items: d.items,
      },
      doc.data?.items ?? [suggestion],
    );
  }, [detail.data, doc.data, suggestion]);

  // Belgenin karara bağlanmış satırlarının kodları kuyrukta yok: adları
  // belgenin kendi denetiminden.
  const docCheck = usePlanChecks(doc.data?.items ?? []).get(engagement);
  const nameOf = (code: string) => docCheck?.names[code] ?? check?.names[code];
  const planLoaded = !!(docCheck?.planLoaded || check?.planLoaded);

  const duplicate = detail.data?.warnings.some(
    (w) => w.code === "POSSIBLE_DUPLICATE" && w.status === "open",
  );

  return (
    <section
      aria-labelledby="review-posting-title"
      className="bg-card rounded-lg border"
      data-testid="review-posting"
    >
      <div className="flex flex-wrap items-baseline gap-2 border-b px-4 py-2">
        <h3 id="review-posting-title" className="text-sm font-semibold">
          {t("office.review.posting_title")}
        </h3>
        {posting && posting.currency !== "TRY" ? (
          <span className="text-muted-foreground text-xs">
            {t("office.review.posting_currency", {
              currency: posting.currency,
            })}
          </span>
        ) : null}
      </div>
      {detail.isLoading ? (
        <div className="space-y-2 p-4" aria-busy="true">
          <Skeleton className="h-5 w-full" />
          <Skeleton className="h-5 w-full" />
          <Skeleton className="h-5 w-2/3" />
        </div>
      ) : detail.isError || !posting ? (
        <p className="text-muted-foreground px-4 py-3 text-sm">
          {t("office.review.posting_unavailable")}
        </p>
      ) : (
        <>
          <div className="overflow-x-auto">
            <Table className="text-xs">
              <TableHeader className="text-muted-foreground border-b text-start">
                <TableRow className="hover:bg-transparent">
                  <TableHead
                    scope="col"
                    className="h-auto px-4 py-1.5 text-start font-medium"
                  >
                    {t("office.review.posting_col_account")}
                  </TableHead>
                  <TableHead
                    scope="col"
                    className="h-auto px-2 py-1.5 text-start font-medium"
                  >
                    {t("office.review.posting_col_line")}
                  </TableHead>
                  <TableHead
                    scope="col"
                    className="h-auto px-2 py-1.5 text-end font-medium"
                  >
                    {t("office.review.posting_col_debit")}
                  </TableHead>
                  <TableHead
                    scope="col"
                    className="h-auto px-4 py-1.5 text-end font-medium"
                  >
                    {t("office.review.posting_col_credit")}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {posting.lines.map((l) => {
                  const on = l.suggestion?.uuid === suggestion.uuid;
                  const name = l.code ? nameOf(l.code) : undefined;
                  const status = statusLabel(l, t);
                  const amount = formatMoney(l.amount, posting.currency);
                  return (
                    <TableRow
                      key={l.key}
                      data-current={on || undefined}
                      className={cn(
                        "border-b last:border-0",
                        on &&
                          "bg-brand-tint shadow-[inset_3px_0_0_var(--color-brand)]",
                      )}
                    >
                      <TableCell className="px-4 py-1.5 align-top">
                        <Figure className="font-semibold">
                          {l.code ||
                            (l.role === "withholding"
                              ? "—"
                              : t("office.review.posting_no_code"))}
                        </Figure>
                        <span className="text-text-2 block max-w-56 truncate">
                          {name ??
                            (l.code && planLoaded
                              ? t("office.review.posting_not_in_plan")
                              : "")}
                        </span>
                      </TableCell>
                      <TableCell className="text-text-2 px-2 py-1.5 align-top">
                        <span className="text-foreground block max-w-72 truncate">
                          {l.role === "counterparty"
                            ? t("office.review.posting_role_counterparty")
                            : l.role === "withholding"
                              ? t("office.review.posting_role_withholding")
                              : l.role === "vat"
                                ? t("office.review.posting_role_vat", {
                                    rate: l.rate ?? "",
                                  })
                                : (l.itemName ?? "")}
                        </span>
                        {status ? (
                          <span className="text-muted-foreground">
                            {status}
                          </span>
                        ) : null}
                      </TableCell>
                      <TableCell className="px-2 py-1.5 text-end align-top">
                        {l.side === "debit" ? (
                          <Figure className="whitespace-nowrap">
                            {amount}
                          </Figure>
                        ) : null}
                      </TableCell>
                      <TableCell className="px-4 py-1.5 text-end align-top">
                        {l.side === "credit" ? (
                          <Figure className="whitespace-nowrap">
                            {amount}
                          </Figure>
                        ) : null}
                      </TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
              <TableFooter className="border-t font-semibold">
                <TableRow className="hover:bg-transparent">
                  <TableCell className="px-4 py-1.5" colSpan={2}>
                    {t("office.review.posting_total")}
                  </TableCell>
                  <TableCell className="px-2 py-1.5 text-end">
                    <Figure className="whitespace-nowrap">
                      {formatMoney(posting.debit, posting.currency)}
                    </Figure>
                  </TableCell>
                  <TableCell className="px-4 py-1.5 text-end">
                    <Figure className="whitespace-nowrap">
                      {formatMoney(posting.credit, posting.currency)}
                    </Figure>
                  </TableCell>
                </TableRow>
              </TableFooter>
            </Table>
          </div>
          <div className="space-y-1 border-t px-4 py-2 text-xs">
            {posting.diffMinor > BigInt(1) ? (
              <p className="text-warn flex items-start gap-2">
                <AlertTriangle
                  className="mt-0.5 size-3.5 shrink-0"
                  aria-hidden
                />
                {t("office.review.posting_unbalanced", {
                  amount: formatMoney(
                    fromMinor(posting.diffMinor),
                    posting.currency,
                  ),
                })}
              </p>
            ) : (
              <p className="text-ok flex items-center gap-2">
                <CheckCircle2 className="size-3.5 shrink-0" aria-hidden />
                {t("office.review.posting_balanced")}
              </p>
            )}
            {posting.vatMismatchLines.map((n) => (
              <p key={n} className="text-warn flex items-start gap-2">
                <AlertTriangle
                  className="mt-0.5 size-3.5 shrink-0"
                  aria-hidden
                />
                {t("office.review.posting_vat_mismatch", { line: n })}
              </p>
            ))}
            {duplicate ? (
              <p className="text-warn flex items-start gap-2">
                <AlertTriangle
                  className="mt-0.5 size-3.5 shrink-0"
                  aria-hidden
                />
                {t("office.review.posting_duplicate")}
              </p>
            ) : null}
          </div>
        </>
      )}
    </section>
  );
}

/** Önerinin belgesi: fatura görüntüsü ya da fiş fotoğrafı; yoksa null. */
export function hasDocument(s: ReviewSuggestion | undefined) {
  const inputs = s?.provenance.inputs ?? {};
  return (
    !!s?.engagement_uuid &&
    (typeof inputs.invoice_uuid === "string" ||
      typeof inputs.receipt_uuid === "string")
  );
}

export function ReviewDocument({
  suggestion,
}: {
  suggestion: ReviewSuggestion;
}) {
  const { t } = useLocale();
  const engagement = suggestion.engagement_uuid;
  const inputs = suggestion.provenance.inputs ?? {};
  const invoice =
    typeof inputs.invoice_uuid === "string" ? inputs.invoice_uuid : undefined;
  const receipt =
    typeof inputs.receipt_uuid === "string" ? inputs.receipt_uuid : undefined;
  if (!engagement) return null;
  if (invoice) {
    return <InvoiceQuickView engagement={engagement} invoice={invoice} />;
  }
  if (receipt) {
    return (
      <section className="space-y-2">
        <h4 className="text-sm font-semibold">
          {t("office.review.receipt_image_title")}
        </h4>
        <ReviewReceiptImage engagement={engagement} receipt={receipt} />
      </section>
    );
  }
  return null;
}
