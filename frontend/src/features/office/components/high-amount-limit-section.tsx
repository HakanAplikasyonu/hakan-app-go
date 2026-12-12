"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { HIGH_AMOUNT } from "@/features/tenant/lib/document-review";
import { isApiError } from "@/lib/api";
import { formatAmount, parseAmountInput } from "@/lib/decimal";
import { useLocale } from "@/providers/locale-provider";
import { appToast } from "@/providers/toast-provider";

import { limitSave, officeLimit, ownLimit } from "../lib/high-amount-limit";
import { warningKeys, warningService } from "../services/warnings.service";

/**
 * Ayarlar sekmesi → Yüksek tutar sınırı (#1167): bu mükellefin fatura,
 * masraf ve Z raporları için ofisin sınırı yerine geçen sınır (uyarı
 * kuralının mükellef katmanı). Boş bırakılırsa ofisin sınırı geçerli.
 * Yazma yetkisi olmayan değeri görür, Kaydet düğmesi görmez.
 */
export function HighAmountLimitSection({
  engagement,
  canEdit,
}: {
  engagement: string;
  canEdit: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const qc = useQueryClient();
  const key = warningKeys.engagementRules(slug, engagement);
  const q = useQuery({
    queryKey: key,
    queryFn: () => warningService.engagementRules(slug, engagement),
  });
  const rule = q.data?.items.find((r) => r.code === HIGH_AMOUNT);
  const [draft, setDraft] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const save = useMutation({
    mutationFn: async (value: string | null) => {
      if (!rule) return;
      const action = limitSave(rule, value);
      if (action.kind === "put")
        await warningService.setEngagementRuleParams(
          slug,
          engagement,
          rule,
          action.params,
        );
      else if (action.kind === "delete")
        await warningService.resetEngagementRule(slug, engagement, rule.code);
    },
    onSuccess: () => {
      setDraft(null);
      appToast.success(t("office.taxpayer_settings.high_amount.saved"));
    },
    onError: (e) =>
      appToast.error(
        isApiError(e)
          ? e.message
          : t("office.taxpayer_settings.high_amount.save_failed"),
      ),
    onSettled: () => qc.invalidateQueries({ queryKey: key }),
  });

  if (q.isLoading) return <Skeleton className="h-20 w-full" />;
  if (q.isError || !rule)
    return (
      <p className="text-text-3 text-sm">
        {t("office.taxpayer_settings.high_amount.load_failed")}
      </p>
    );

  const office = officeLimit(rule);
  const own = ownLimit(rule);
  const value = draft ?? (own ? formatAmount(own) : "");

  const submit = () => {
    if (value.trim() === "") {
      setError(null);
      save.mutate(null);
      return;
    }
    const v = parseAmountInput(value);
    if (!v || Number(v) <= 0) {
      setError(t("office.taxpayer_settings.high_amount.invalid"));
      return;
    }
    setError(null);
    save.mutate(v);
  };

  return (
    <div className="space-y-2" data-testid="taxpayer-high-amount">
      <Label htmlFor="taxpayer-high-amount-input">
        {t("office.taxpayer_settings.high_amount.label")}
      </Label>
      <form
        className="flex max-w-md gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (canEdit) submit();
        }}
      >
        <Input
          id="taxpayer-high-amount-input"
          data-testid="taxpayer-high-amount-input"
          inputMode="decimal"
          value={value}
          placeholder={t("office.taxpayer_settings.high_amount.placeholder")}
          disabled={!canEdit || save.isPending}
          onChange={(e) => setDraft(e.target.value)}
        />
        {canEdit ? (
          <Button
            type="submit"
            variant="outline"
            disabled={save.isPending || draft === null}
          >
            {t("common.save")}
          </Button>
        ) : null}
      </form>
      <p className="text-text-3 text-xs">
        {own
          ? t("office.taxpayer_settings.high_amount.own", {
              amount: formatAmount(own),
            })
          : t("office.taxpayer_settings.high_amount.inherit")}{" "}
        {office
          ? t("office.taxpayer_settings.high_amount.office", {
              amount: formatAmount(office),
            })
          : t("office.taxpayer_settings.high_amount.office_off")}
      </p>
      {error ? (
        <p role="alert" className="text-destructive text-sm">
          {error}
        </p>
      ) : null}
    </div>
  );
}
