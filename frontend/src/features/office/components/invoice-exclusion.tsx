"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useId, useState } from "react";
import { toast } from "sonner";

import { formatCellDate } from "@/components/tables/cell-format";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import {
  NativeSelect,
  NativeSelectOption,
} from "@/components/ui/native-select";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Textarea } from "@/components/ui/textarea";
import { Permission } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { formatMoney } from "@/lib/decimal";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useEngagementInvoice } from "../hooks/use-office-invoices";
import { invalidateWarningCounts } from "../hooks/use-warnings";
import { periodText } from "../lib/change-request-text";
import {
  canSubmitExclusion,
  EXCLUSION_REASONS,
  type ExclusionDraft,
  type ExclusionReason,
} from "../lib/invoice-exclusion";
import {
  isExclusionHeld,
  officeInvoiceKeys,
  officeInvoiceService,
  type OfficeInvoiceDetail,
} from "../services/office-invoices.service";
import { Figure } from "./office-ui";

/**
 * Faturayı beyan dışı bırakma (#546): mükerrer, reddedilmiş ya da bu
 * mükellefe ait olmayan fatura silinmez; nedeniyle işaretlenir ve hiçbir
 * beyana, fişe, mutabakata, rapora girmez. Aynı kutudan geri alınır. Dönem
 * kilitliyse karar değişiklik talebi olarak bekler.
 */
export function InvoiceExclusion({
  engagement,
  invoice: d,
  start,
}: {
  engagement: string;
  invoice: OfficeInvoiceDetail;
  /** Uyarıdan gelindiyse form bu nedenle açık başlar. */
  start?: Partial<ExclusionDraft>;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const [editing, setEditing] = useState(start !== undefined);

  const save = useMutation({
    mutationFn: (draft: ExclusionDraft | null) =>
      officeInvoiceService.setExclusion(slug, engagement, d.uuid, draft),
    onSuccess: (res, draft) => {
      setEditing(false);
      if (isExclusionHeld(res)) {
        toast.info(
          t("office.exclusion.held", {
            month: periodText(res.period, locale),
          }),
        );
      } else {
        qc.setQueryData(
          officeInvoiceKeys.invoice(slug, engagement, d.uuid),
          res,
        );
        toast.success(
          t(draft ? "office.exclusion.saved" : "office.exclusion.cleared"),
        );
      }
      // Liste, beyan özetleri, KDV tahmini ve açık talepler.
      void qc.invalidateQueries({
        queryKey: [
          "tenant",
          slug.toLowerCase(),
          "engagements",
          engagement.toLowerCase(),
        ],
      });
      void qc.invalidateQueries({
        queryKey: ["tenant", slug.toLowerCase(), "change-requests"],
      });
      invalidateWarningCounts(qc, slug);
    },
    onError: (err) => toast.error(err.message || t("office.exclusion.error")),
  });

  const writable = can(Permission.TenantInvoicesWrite);
  const x = d.exclusion;
  if (!x && !writable) return null;

  return (
    <section
      aria-labelledby={`exclusion-${d.uuid}`}
      className="border-line space-y-2 rounded-lg border p-3 text-sm"
      data-testid="invoice-exclusion"
    >
      <h3 id={`exclusion-${d.uuid}`} className="font-semibold">
        {t(x ? "office.exclusion.title_excluded" : "office.exclusion.title")}
      </h3>
      {x ? (
        <>
          <p>
            {t(`office.exclusion.reason_${x.reason}`)}
            {x.duplicate_of ? (
              <>
                {" "}
                {t("office.exclusion.original")}{" "}
                <Link
                  href={routes.tenant.engagementInvoice(
                    slug,
                    engagement,
                    x.duplicate_of.uuid,
                  )}
                  className="text-brand-text underline-offset-4 hover:underline"
                >
                  <Figure>{x.duplicate_of.invoice_number}</Figure>
                </Link>
              </>
            ) : null}
          </p>
          {x.note ? <p className="text-text-2">“{x.note}”</p> : null}
          <p className="text-text-3 text-xs">
            {t("office.exclusion.by", {
              name: x.set_by_name || t("office.drawer.fx_entered_unknown"),
              date: formatCellDate(x.set_at, locale),
            })}
          </p>
          {writable ? (
            <Button
              size="sm"
              variant="outline"
              disabled={save.isPending}
              onClick={() => save.mutate(null)}
            >
              {t("office.exclusion.include")}
            </Button>
          ) : null}
        </>
      ) : editing ? (
        <ExclusionForm
          engagement={engagement}
          invoice={d}
          start={start}
          busy={save.isPending}
          onSave={(draft) => save.mutate(draft)}
          onCancel={() => setEditing(false)}
        />
      ) : (
        <>
          <p className="text-text-2 text-xs">{t("office.exclusion.hint")}</p>
          <Button size="sm" variant="outline" onClick={() => setEditing(true)}>
            {t("office.exclusion.exclude")}
          </Button>
        </>
      )}
    </section>
  );
}

function ExclusionForm({
  engagement,
  invoice: d,
  start,
  busy,
  onSave,
  onCancel,
}: {
  engagement: string;
  invoice: OfficeInvoiceDetail;
  start?: Partial<ExclusionDraft>;
  busy: boolean;
  onSave: (draft: ExclusionDraft) => void;
  onCancel: () => void;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const id = useId();
  const [reason, setReason] = useState<ExclusionReason | "">(
    start?.reason ?? "",
  );
  const [note, setNote] = useState("");
  const [picked, setPicked] = useState<string | null>(null);
  const candidates = useQuery({
    queryKey: [
      ...officeInvoiceKeys.invoice(slug, engagement, d.uuid),
      "duplicate-candidates",
    ],
    queryFn: () =>
      officeInvoiceService.duplicateCandidates(slug, engagement, d.uuid),
    enabled: reason === "duplicate",
  });
  const items = candidates.data?.items ?? [];
  // Uyarının gösterdiği fatura ya da tek aday seçili gelir.
  const original =
    picked ??
    items.find((c) => c.uuid === start?.duplicate_of)?.uuid ??
    (items.length === 1 ? items[0].uuid : null);
  const draft = {
    reason,
    note: note.trim(),
    duplicate_of: reason === "duplicate" ? original : null,
  };
  return (
    <form
      className="space-y-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (canSubmitExclusion(draft)) onSave(draft);
      }}
    >
      <div className="space-y-1">
        <Label htmlFor={`${id}-reason`}>{t("office.exclusion.reason")}</Label>
        <NativeSelect
          id={`${id}-reason`}
          wrapperClassName="w-full"
          autoFocus
          required
          value={reason}
          onChange={(e) => setReason(e.target.value as ExclusionReason)}
        >
          <NativeSelectOption value="" disabled>
            {t("office.exclusion.reason_pick")}
          </NativeSelectOption>
          {EXCLUSION_REASONS.map((r) => (
            <NativeSelectOption key={r} value={r}>
              {t(`office.exclusion.reason_${r}`)}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>
      {reason === "duplicate" ? (
        <div className="space-y-1">
          <p id={`${id}-original`} className="font-medium">
            {t("office.exclusion.pick_original")}
          </p>
          {candidates.isLoading ? (
            <p className="text-text-3">{t("common.loading")}</p>
          ) : candidates.isError ? (
            <p role="alert" className="text-danger">
              {candidates.error.message}
            </p>
          ) : items.length === 0 ? (
            <p className="text-text-2">{t("office.exclusion.no_original")}</p>
          ) : (
            <RadioGroup
              aria-labelledby={`${id}-original`}
              value={original ?? ""}
              onValueChange={setPicked}
              className="gap-1"
            >
              {items.map((c) => (
                <Label
                  key={c.uuid}
                  className="border-line has-data-[state=checked]:border-brand flex cursor-pointer items-start gap-2 rounded-md border p-2 font-normal"
                >
                  <RadioGroupItem value={c.uuid} className="mt-0.5" />
                  <span className="min-w-0 space-y-1">
                    <Figure className="font-medium">{c.invoice_number}</Figure>
                    <span className="text-text-2 block text-xs">
                      {[
                        formatCellDate(c.issue_date, locale),
                        c.customer_name,
                        formatMoney(c.payable_amount, c.currency),
                      ]
                        .filter(Boolean)
                        .join(", ")}
                    </span>
                  </span>
                </Label>
              ))}
            </RadioGroup>
          )}
        </div>
      ) : null}
      <div className="space-y-1">
        <Label htmlFor={`${id}-note`}>
          {t(
            reason === "other"
              ? "office.exclusion.note_required"
              : "office.exclusion.note",
          )}
        </Label>
        <Textarea
          id={`${id}-note`}
          rows={2}
          maxLength={400}
          required={reason === "other"}
          value={note}
          onChange={(e) => setNote(e.target.value)}
        />
      </div>
      {d.bank_match_count > 0 ? (
        <p role="status" className="text-warn">
          {t("office.exclusion.bank_matched", { count: d.bank_match_count })}
        </p>
      ) : null}
      <p className="text-text-2 text-xs">{t("office.exclusion.effect")}</p>
      <div className="flex flex-wrap gap-2">
        <Button
          type="submit"
          size="sm"
          disabled={busy || !canSubmitExclusion(draft)}
        >
          {t("office.exclusion.exclude")}
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          {t("common.cancel")}
        </Button>
      </div>
    </form>
  );
}

/** Uyarı panelinde (#546): fatura ve kalem uyarısında aynı kutu. */
export function WarningInvoiceExclusion({
  engagement,
  invoice,
  start,
}: {
  engagement: string;
  invoice: string;
  start?: Partial<ExclusionDraft>;
}) {
  const { slug } = useTenant();
  const detail = useEngagementInvoice(slug, engagement, invoice);
  if (!detail.data) return null;
  return (
    <InvoiceExclusion
      engagement={engagement}
      invoice={detail.data}
      start={start}
    />
  );
}
