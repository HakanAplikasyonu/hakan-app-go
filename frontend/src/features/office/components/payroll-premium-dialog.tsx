"use client";

import { useMutation } from "@tanstack/react-query";
import { useId, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { formatAmount, parseAmountInput, sub, toMinor } from "@/lib/decimal";
import { useLocale } from "@/providers/locale-provider";

import { payrollService, type SgkPremium } from "../services/payroll.service";

/**
 * Tutarları denetler: ikisi de sayı, teşvik prim tutarını geçmez. Geçerliyse
 * API biçimindeki tutarları, değilse null döner.
 */
export function premiumAmounts(
  accrual: string,
  incentive: string,
): { accrual: string; incentive: string } | null {
  const a = parseAmountInput(accrual);
  const i = parseAmountInput(incentive || "0");
  if (!a || i === null) return null;
  const inc = i || "0.00";
  if (toMinor(inc) > toMinor(a)) return null;
  return { accrual: a, incentive: inc };
}

/**
 * SGK tahakkukunu tahakkuk fişinden düzeltme penceresi (denetim-sgk K1).
 * Bordrodan hesaplanan tutar tahmindir; burada girilen tutar bordro yeniden
 * yüklense de değişmez ve MUHSGK önizlemesi bordroyu bununla karşılaştırır.
 */
export function PayrollPremiumDialog({
  engagement,
  premium,
  periodLabel,
  onClose,
  onSaved,
}: {
  engagement: string;
  premium: SgkPremium;
  periodLabel: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const id = useId();
  const [accrual, setAccrual] = useState(() =>
    formatAmount(premium.accrual_amount),
  );
  const [incentive, setIncentive] = useState(() =>
    formatAmount(premium.incentive_amount),
  );
  const [error, setError] = useState<string | null>(null);
  const amounts = premiumAmounts(accrual, incentive);

  const save = useMutation({
    mutationFn: (v: { accrual: string; incentive: string }) =>
      payrollService.updatePremium(slug, engagement, premium.uuid, {
        accrual_amount: v.accrual,
        incentive_amount: v.incentive,
      }),
    onSuccess: () => {
      toast.success(t("office.payroll.sgk_edit_saved"));
      onSaved();
      onClose();
    },
    onError: (e) =>
      setError(
        isApiError(e) && e.message
          ? e.message
          : t("office.payroll.action_failed"),
      ),
  });

  return (
    <Dialog open onOpenChange={(v) => (!v ? onClose() : undefined)}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>
            {t("office.payroll.sgk_edit_title", { period: periodLabel })}
          </DialogTitle>
          <DialogDescription>
            {t("office.payroll.sgk_edit_hint")}
          </DialogDescription>
        </DialogHeader>
        <form
          id={`${id}-form`}
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            setError(null);
            if (!amounts) {
              setError(t("office.payroll.sgk_edit_invalid"));
              return;
            }
            save.mutate(amounts);
          }}
        >
          <div className="flex flex-col gap-1 text-sm">
            <Label
              htmlFor={`${id}-accrual`}
              className="leading-normal font-normal"
            >
              {t("office.payroll.sgk_edit_accrual")}
            </Label>
            <Input
              id={`${id}-accrual`}
              inputMode="decimal"
              required
              className="font-mono"
              value={accrual}
              onChange={(e) => {
                setAccrual(e.target.value);
                setError(null);
              }}
            />
          </div>
          <div className="flex flex-col gap-1 text-sm">
            <Label
              htmlFor={`${id}-incentive`}
              className="leading-normal font-normal"
            >
              {t("office.payroll.sgk_edit_incentive")}
            </Label>
            <Input
              id={`${id}-incentive`}
              inputMode="decimal"
              className="font-mono"
              value={incentive}
              onChange={(e) => {
                setIncentive(e.target.value);
                setError(null);
              }}
            />
          </div>
          {amounts ? (
            <p className="text-text-2 text-sm">
              {t("office.payroll.sgk_edit_payable", {
                amount: formatAmount(sub(amounts.accrual, amounts.incentive)),
              })}
            </p>
          ) : null}
        </form>
        {error ? (
          <p
            role="alert"
            className="border-danger/40 bg-danger-tint text-danger rounded-lg border p-3 text-sm"
          >
            {error}
          </p>
        ) : null}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {t("office.payroll.sgk_edit_cancel")}
          </Button>
          <Button
            type="submit"
            form={`${id}-form`}
            disabled={save.isPending || !amounts}
          >
            {t("office.payroll.sgk_edit_save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
