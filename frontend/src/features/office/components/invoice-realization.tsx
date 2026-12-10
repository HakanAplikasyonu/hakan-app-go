"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { DatePicker } from "@/components/ui/date-picker";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  officeInvoiceKeys,
  officeInvoiceService,
  type OfficeInvoiceDetail,
} from "../services/office-invoices.service";

const INVOICES_WRITE = "tenant.invoices.write";

/**
 * Gerçekleşme tarihi girilebilen fatura (#1167): dövizli, ihracat profilli
 * ya da istisnalı / ihraç kayıtlı satış.
 */
export function realizationApplies(d: {
  currency: string;
  profile?: string;
  direction: string;
  type: string;
}) {
  return (
    (d.currency !== "" && d.currency !== "TRY") ||
    d.profile === "IHRACAT" ||
    (d.direction === "outgoing" &&
      (d.type === "ISTISNA" || d.type === "IHRACKAYITLI"))
  );
}

/**
 * İhracat gerçekleşme (intaç) tarihi ve kuru (#1167): girildiğinde faturanın
 * fişi o tarihe ve kura göre kesilir; gerçekleşme ayı sonraki bir ay ise
 * fatura "sonraki aya devreden" listesinde görünür. Fişi kesilmiş faturada
 * sunucu reddeder (önce fiş silinir).
 */
export function InvoiceRealization({
  engagement,
  invoice: d,
}: {
  engagement: string;
  invoice: OfficeInvoiceDetail;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const id = useId();
  const current = d.realization ?? null;
  const [date, setDate] = useState(current?.date ?? "");
  const [rate, setRate] = useState(current?.rate ?? "");
  const foreign = d.currency !== "" && d.currency !== "TRY";

  const save = useMutation({
    mutationFn: (body: { date: string | null; rate: string | null }) =>
      officeInvoiceService.setRealization(slug, engagement, d.uuid, body),
    onSuccess: (next, body) => {
      qc.setQueryData(
        officeInvoiceKeys.invoice(slug, engagement, d.uuid),
        next,
      );
      void qc.invalidateQueries({
        queryKey: [
          "tenant",
          slug.toLowerCase(),
          "engagements",
          engagement.toLowerCase(),
        ],
      });
      setDate(next.realization?.date ?? "");
      setRate(next.realization?.rate ?? "");
      toast.success(
        body.date
          ? t("office.realization.saved")
          : t("office.realization.cleared"),
      );
    },
    onError: (err) => toast.error(err.message || t("office.realization.error")),
  });

  if (!realizationApplies(d)) return null;
  const writable = can(INVOICES_WRITE);
  if (!current && !writable) return null;

  return (
    <section
      aria-labelledby={`${id}-title`}
      data-testid="invoice-realization"
      className="border-line space-y-2 rounded-lg border p-3 text-sm"
    >
      <h3 id={`${id}-title`} className="font-semibold">
        {t("office.realization.title")}
      </h3>
      <p className="text-text-2 text-xs">
        {current?.carried_over
          ? t("office.realization.carried_over_note")
          : t("office.realization.hint")}
      </p>
      <div className="flex flex-wrap items-end gap-3">
        <div className="space-y-1">
          <Label htmlFor={`${id}-date`}>{t("office.realization.date")}</Label>
          <DatePicker
            id={`${id}-date`}
            value={date}
            disabled={!writable || save.isPending}
            onChange={setDate}
            className="w-44"
          />
        </div>
        {foreign ? (
          <div className="space-y-1">
            <Label htmlFor={`${id}-rate`}>
              {t("office.realization.rate", { currency: d.currency })}
            </Label>
            <Input
              id={`${id}-rate`}
              inputMode="decimal"
              value={rate}
              placeholder={d.exchange_rate ?? ""}
              disabled={!writable || save.isPending}
              onChange={(e) => setRate(e.target.value)}
              className="w-36"
            />
          </div>
        ) : null}
        {writable ? (
          <div className="flex gap-2">
            <Button
              type="button"
              size="sm"
              disabled={!date || save.isPending}
              onClick={() =>
                save.mutate({
                  date,
                  rate: foreign && rate.trim() ? rate.trim() : null,
                })
              }
            >
              {t("office.realization.save")}
            </Button>
            {current ? (
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={save.isPending}
                onClick={() => save.mutate({ date: null, rate: null })}
              >
                {t("office.realization.clear")}
              </Button>
            ) : null}
          </div>
        ) : null}
      </div>
    </section>
  );
}
