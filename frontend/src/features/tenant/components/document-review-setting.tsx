"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { EntitySectionCard } from "@/components/entity";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useWarningRules } from "@/features/office/hooks/use-warnings";
import {
  type ApiWarningRule,
  warningKeys,
  warningService,
} from "@/features/office/services/warnings.service";
import {
  addParty,
  BLACKLISTED_PARTY,
  type BlacklistEntry,
  decimalParam,
  DEFAULT_TOLERANCE,
  HIGH_AMOUNT,
  MAX_REASON,
  partiesOf,
  ROUNDING_DIFFERENCE,
  toleranceInRange,
} from "@/features/tenant/lib/document-review";
import { isApiError } from "@/lib/api";
import { formatAmount, parseAmountInput } from "@/lib/decimal";
import { permissions } from "@/config/permissions";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";
import { appToast } from "@/providers/toast-provider";

/**
 * Ayarlar → Belgeler: belge kontrolleri (#1167, muhasebe ofisi talebi).
 * - Yüksek tutar sınırı: üstündeki fatura / masraf "Yüksek tutar" uyarısı
 *   alır (boş: kapalı).
 * - Kuruş farkı eşiği: fiş oluşturulurken en büyük matraha eklenen en büyük
 *   fark (varsayılan 0,10 TL); daha büyüğü fişi durdurur ve uyarı verir.
 * - Kara liste: bu VKN / TCKN'lerden gelen belge "Kara listedeki firma"
 *   uyarısı alır, toplu onaya ve toplu fişleştirmeye girmez.
 * Üçü de ofisin uyarı kurallarında saklanır.
 */
export function DocumentReviewSetting({
  slug,
  canWrite,
}: {
  slug: string;
  canWrite: boolean;
}) {
  const { t } = useLocale();
  const qc = useQueryClient();
  const { can } = usePermission();
  // Kaydetme ayar yetkisi ve uyarı kuralı yazma yetkisi ister (sunucu
  // PUT warning-rules'u tenant.warning_rules.write ile korur); yetkisi
  // olmayan kartı yalnız okur, düğme görmez.
  const editable = canWrite && can(permissions.tenant.warnings.rulesWrite);
  const rules = useWarningRules(slug);
  const byCode = (code: string): ApiWarningRule | undefined =>
    rules.data?.items.find((r) => r.code === code);
  const high = byCode(HIGH_AMOUNT);
  const black = byCode(BLACKLISTED_PARTY);
  const rounding = byCode(ROUNDING_DIFFERENCE);

  const save = useMutation({
    mutationFn: (v: {
      rule: ApiWarningRule;
      params: Record<string, unknown>;
    }) => warningService.setRuleParams(slug, v.rule, v.params),
    onSuccess: () => appToast.success(t("tenant.doc_review_saved")),
    onError: (e) =>
      appToast.error(
        isApiError(e) ? e.message : t("tenant.doc_review_save_failed"),
      ),
    onSettled: () =>
      qc.invalidateQueries({ queryKey: warningKeys.rules(slug) }),
  });
  const busy = !editable || save.isPending;

  const savedLimit = decimalParam(high?.effective.params.amount_limit);
  const savedTolerance =
    decimalParam(rounding?.effective.params.tolerance) ?? DEFAULT_TOLERANCE;
  const parties = partiesOf(black?.effective.params.parties);

  // Taslak null iken alan kayıtlı değeri gösterir; kaydedince taslak atılır.
  const [limitDraft, setLimit] = useState<string | null>(null);
  const [toleranceDraft, setTolerance] = useState<string | null>(null);
  const limit = limitDraft ?? (savedLimit ? formatAmount(savedLimit) : "");
  const tolerance = toleranceDraft ?? formatAmount(savedTolerance);
  const [taxId, setTaxId] = useState("");
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);

  const saveLimit = () => {
    if (!high) return;
    if (limit.trim() === "") {
      setError(null);
      save.mutate(
        { rule: high, params: { amount_limit: null } },
        { onSuccess: () => setLimit(null) },
      );
      return;
    }
    const v = parseAmountInput(limit);
    if (!v || Number(v) <= 0) {
      setError(t("tenant.doc_review_limit_invalid"));
      return;
    }
    setError(null);
    save.mutate(
      { rule: high, params: { amount_limit: v } },
      { onSuccess: () => setLimit(null) },
    );
  };

  const saveTolerance = () => {
    if (!rounding) return;
    const v = parseAmountInput(tolerance.trim() === "" ? "0" : tolerance);
    if (v === null || !toleranceInRange(v)) {
      setError(t("tenant.doc_review_tolerance_invalid"));
      return;
    }
    setError(null);
    save.mutate(
      { rule: rounding, params: { tolerance: v } },
      { onSuccess: () => setTolerance(null) },
    );
  };

  const saveParties = (list: BlacklistEntry[]) => {
    if (!black) return;
    save.mutate({ rule: black, params: { parties: list } });
  };

  const add = () => {
    const r = addParty(parties, taxId, reason);
    if (!r.ok) {
      setError(t(`tenant.doc_review_party_${r.error}`, { max: MAX_REASON }));
      return;
    }
    setError(null);
    setTaxId("");
    setReason("");
    saveParties(r.list);
  };

  const ready = Boolean(high && black && rounding);
  return (
    <EntitySectionCard title={t("tenant.doc_review_title")}>
      <div className="space-y-6" data-testid="document-review-setting">
        <p className="text-text-2 text-sm">
          {t("tenant.doc_review_description")}
        </p>

        <div className="grid gap-4 sm:grid-cols-2">
          <div className="space-y-1.5">
            <Label htmlFor="doc-review-limit">
              {t("tenant.doc_review_limit_label")}
            </Label>
            <div className="flex gap-2">
              <Input
                id="doc-review-limit"
                data-testid="doc-review-limit"
                inputMode="decimal"
                value={limit}
                placeholder={t("tenant.doc_review_limit_placeholder")}
                disabled={busy || !ready}
                onChange={(e) => setLimit(e.target.value)}
              />
              {editable ? (
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy || !ready}
                  onClick={saveLimit}
                >
                  {t("common.save")}
                </Button>
              ) : null}
            </div>
            <p className="text-text-3 text-xs">
              {savedLimit
                ? t("tenant.doc_review_limit_on", {
                    amount: formatAmount(savedLimit),
                  })
                : t("tenant.doc_review_limit_off")}
            </p>
          </div>

          <div className="space-y-1.5">
            <Label htmlFor="doc-review-tolerance">
              {t("tenant.doc_review_tolerance_label")}
            </Label>
            <div className="flex gap-2">
              <Input
                id="doc-review-tolerance"
                data-testid="doc-review-tolerance"
                inputMode="decimal"
                value={tolerance}
                disabled={busy || !ready}
                onChange={(e) => setTolerance(e.target.value)}
              />
              {editable ? (
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy || !ready}
                  onClick={saveTolerance}
                >
                  {t("common.save")}
                </Button>
              ) : null}
            </div>
            <p className="text-text-3 text-xs">
              {t("tenant.doc_review_tolerance_hint")}
            </p>
          </div>
        </div>

        <div className="space-y-2">
          <Label>{t("tenant.doc_review_blacklist_label")}</Label>
          <p className="text-text-3 text-xs">
            {t("tenant.doc_review_blacklist_hint")}
          </p>
          {parties.length === 0 ? (
            <p className="text-text-2 text-sm">
              {t("tenant.doc_review_blacklist_empty")}
            </p>
          ) : (
            <ul
              className="divide-y rounded-md border"
              data-testid="doc-review-blacklist"
            >
              {parties.map((p) => (
                <li
                  key={p.tax_id}
                  className="flex items-center justify-between gap-3 px-3 py-2 text-sm"
                >
                  <span className="min-w-0">
                    <span className="font-mono">{p.tax_id}</span>
                    {p.reason ? (
                      <span className="text-text-2"> · {p.reason}</span>
                    ) : null}
                  </span>
                  {editable ? (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={busy}
                      onClick={() =>
                        saveParties(
                          parties.filter((x) => x.tax_id !== p.tax_id),
                        )
                      }
                    >
                      {t("tenant.doc_review_blacklist_remove")}
                    </Button>
                  ) : null}
                </li>
              ))}
            </ul>
          )}
          {editable ? (
            <div className="flex flex-wrap gap-2">
              <Input
                aria-label={t("tenant.doc_review_blacklist_tax_id")}
                data-testid="doc-review-tax-id"
                className="w-40"
                inputMode="numeric"
                value={taxId}
                placeholder={t("tenant.doc_review_blacklist_tax_id")}
                disabled={busy || !ready}
                onChange={(e) => setTaxId(e.target.value)}
              />
              <Input
                aria-label={t("tenant.doc_review_blacklist_reason")}
                className="min-w-48 flex-1"
                value={reason}
                maxLength={MAX_REASON}
                placeholder={t("tenant.doc_review_blacklist_reason")}
                disabled={busy || !ready}
                onChange={(e) => setReason(e.target.value)}
              />
              <Button
                type="button"
                disabled={busy || !ready || taxId.trim() === ""}
                onClick={add}
              >
                {t("tenant.doc_review_blacklist_add")}
              </Button>
            </div>
          ) : null}
        </div>
        {error ? (
          <p role="alert" className="text-destructive text-sm">
            {error}
          </p>
        ) : null}
      </div>
    </EntitySectionCard>
  );
}
