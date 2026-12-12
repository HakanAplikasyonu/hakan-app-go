"use client";

import { useMutation } from "@tanstack/react-query";
import { BookOpenCheck, X } from "lucide-react";
import Link from "next/link";
import { useId, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { permissions } from "@/config/permissions";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { usePostInvoices } from "../hooks/use-office-invoices";
import { relatedHref } from "../lib/related-href";
import {
  officeInvoiceService,
  type InvoiceFilter,
  type InvoicePostingBatch,
  type InvoicePostingResult,
} from "../services/office-invoices.service";
import { monthText } from "./vat-deduction-period";

/**
 * Faturadan fiş (#669): dönemin fişi olmayan alış / satış faturaları taslak
 * fişe; satış belge ayında, alış KDV indirim ayında. Fişler normal kontrol →
 * onay → aktarım akışına girer. Fişlenemeyen fatura nedeniyle listelenir.
 */
export function InvoicePostings({
  slug,
  engagement,
  period,
  documentClass,
  runKey = "office.invoice_posting.run",
}: {
  slug: string;
  engagement: string;
  period: string;
  /** Yalnız bu sınıf fişe işlenir (e-Müstahsil sayfası: "mustahsil"). */
  documentClass?: InvoiceFilter["document_class"];
  /** Düğme metni ({{month}} ile). */
  runKey?: string;
}) {
  const { t, locale } = useLocale();
  const { can } = usePermission();
  const post = usePostInvoices(slug, engagement, documentClass);
  const [result, setResult] = useState<InvoicePostingBatch | null>(null);
  if (!engagement || !can(permissions.tenant.journals.write)) return null;
  const month = monthText(period, locale);

  return (
    <div className="space-y-2">
      <Button
        type="button"
        variant="outline"
        disabled={post.isPending}
        onClick={() => {
          setResult(null);
          post.mutate(period, { onSuccess: setResult });
        }}
      >
        <BookOpenCheck className="size-4" aria-hidden />
        {post.isPending
          ? t("office.invoice_posting.running")
          : t(runKey, { month })}
      </Button>
      {post.isError ? (
        <p role="alert" className="text-danger text-sm">
          {post.error.message || t("office.invoice_posting.error")}
        </p>
      ) : null}
      {result ? (
        <PostingSummary
          slug={slug}
          engagement={engagement}
          month={month}
          result={result}
          onClose={() => setResult(null)}
        />
      ) : null}
    </div>
  );
}

function PostingSummary({
  slug,
  engagement,
  month,
  result,
  onClose,
}: {
  slug: string;
  engagement: string;
  month: string;
  result: InvoicePostingBatch;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const created = result.items.filter((i) => i.outcome === "created");
  const refused = result.items.filter((i) => i.outcome === "refused");
  return (
    <section
      data-testid="invoice-posting-result"
      aria-label={t("office.invoice_posting.result_title")}
      className="border-border bg-surface-2 space-y-2 rounded-md border p-3 text-sm"
    >
      <div className="flex items-start justify-between gap-2">
        <p role="status">
          {result.items.length === 0
            ? t("office.invoice_posting.nothing", { month })
            : t("office.invoice_posting.summary", {
                created: created.length,
                refused: refused.length,
              })}
        </p>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          className="size-8"
          aria-label={t("office.invoice_posting.close")}
          onClick={onClose}
        >
          <X className="size-4" aria-hidden />
        </Button>
      </div>
      {created.length > 0 ? (
        <ul className="space-y-1">
          {created.map((i) => (
            <PostingRow
              key={i.invoice_uuid}
              slug={slug}
              engagement={engagement}
              item={i}
            />
          ))}
        </ul>
      ) : null}
      {(result.groups ?? []).length > 1 ? (
        <>
          <p className="text-text-2">
            {t("office.invoice_posting.groups_title")}
          </p>
          <ul className="space-y-1" data-testid="invoice-posting-groups">
            {result.groups.map((g) => (
              <li key={g.key}>
                {t("office.invoice_posting.group_row", {
                  label: g.label,
                  created: g.created + g.existing,
                  refused: g.refused,
                })}
              </li>
            ))}
          </ul>
        </>
      ) : null}
      {refused.length > 0 ? (
        <>
          <p className="text-text-2">
            {t("office.invoice_posting.refused_title")}
          </p>
          <ul className="space-y-1">
            {refused.map((i) => (
              <PostingRow
                key={i.invoice_uuid}
                slug={slug}
                engagement={engagement}
                item={i}
              />
            ))}
          </ul>
        </>
      ) : null}
    </section>
  );
}

function PostingRow({
  slug,
  engagement,
  item,
}: {
  slug: string;
  engagement: string;
  item: InvoicePostingResult;
}) {
  const { t } = useLocale();
  if (item.outcome !== "refused" && item.draft) {
    const href = relatedHref(slug, engagement, {
      kind: "journal_draft",
      uuid: item.draft.uuid,
      label: "",
    });
    const text = t("office.invoice_posting.created_row", {
      number: item.invoice_number,
      entry: item.draft.entry_no,
    });
    return (
      <li data-testid="invoice-posting-created">
        {href ? (
          <Link href={href} className="underline">
            {text}
          </Link>
        ) : (
          text
        )}
      </li>
    );
  }
  const tax = specialTaxName(item.detail ?? "");
  return (
    <li data-testid="invoice-posting-refused">
      <span className="font-medium">{item.invoice_number}</span>
      {": "}
      {t(`office.invoice_posting.reason_${item.reason ?? "UNSUPPORTED_TYPE"}`, {
        line: item.line_no ?? 0,
        tax,
      })}
      {item.reason === "SPECIAL_TAX_ACCOUNT_MISSING" && item.detail ? (
        <SpecialTaxAccount
          slug={slug}
          engagement={engagement}
          direction={
            item.group?.key.startsWith("incoming") ? "incoming" : "outgoing"
          }
          code={item.detail}
          tax={tax}
        />
      ) : null}
    </li>
  );
}

/** ÖTV / ÖİV gibi vergi türü kodunun kısa adı (posting.SpecialTaxName). */
export function specialTaxName(code: string) {
  if (code === "4080" || code === "4081") return "ÖİV";
  if (code.startsWith("007") || code === "9077") return "ÖTV";
  if (code === "0059") return "Konaklama vergisi";
  return code ? `Vergi ${code}` : "";
}

/**
 * "Hesap seçilmeli" (#1167): özel verginin hesabı bir kez seçilir, mükellefin
 * fatura vergi hesaplarına yazılır ve sonraki fişlerde hatırlanır.
 */
function SpecialTaxAccount({
  slug,
  engagement,
  direction,
  code,
  tax,
}: {
  slug: string;
  engagement: string;
  direction: "incoming" | "outgoing";
  code: string;
  tax: string;
}) {
  const { t } = useLocale();
  const id = useId();
  const [account, setAccount] = useState("");
  const save = useMutation({
    mutationFn: async (value: string) => {
      const cur = await officeInvoiceService.taxAccounts(slug, engagement);
      return officeInvoiceService.saveTaxAccounts(slug, engagement, {
        ...cur,
        special: { ...(cur.special ?? {}), [`${direction}:${code}`]: value },
      });
    },
    onSuccess: () =>
      toast.success(t("office.invoice_posting.special_account_saved", { tax })),
    onError: (err) =>
      toast.error(
        err.message || t("office.invoice_posting.special_account_error"),
      ),
  });
  return (
    <span className="mt-1 flex flex-wrap items-center gap-2">
      <Label htmlFor={id} className="sr-only">
        {t("office.invoice_posting.special_account_label", { tax })}
      </Label>
      <Input
        id={id}
        value={account}
        placeholder={direction === "incoming" ? "689.01" : "360.01"}
        onChange={(e) => setAccount(e.target.value)}
        className="h-8 w-32"
      />
      <Button
        type="button"
        size="sm"
        disabled={!account.trim() || save.isPending || save.isSuccess}
        onClick={() => save.mutate(account.trim())}
      >
        {t("office.invoice_posting.special_account_save")}
      </Button>
      {direction === "incoming" ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={save.isPending || save.isSuccess}
          onClick={() => save.mutate("item")}
        >
          {t("office.invoice_posting.special_account_item")}
        </Button>
      ) : null}
    </span>
  );
}
