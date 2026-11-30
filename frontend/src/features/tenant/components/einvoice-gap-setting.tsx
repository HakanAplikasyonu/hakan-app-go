"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";

import { EntitySectionCard } from "@/components/entity";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { useWarningRules } from "@/features/office/hooks/use-warnings";
import {
  warningKeys,
  warningService,
} from "@/features/office/services/warnings.service";
import { useLocale } from "@/providers/locale-provider";

/**
 * Entegratör dönem eksiksizliği uyarıları (backend entegrator
 * completeness.go): UBL'i inmeyen ve entegratörde artık görünmeyen belge.
 */
export const EINVOICE_GAP_CODES = ["UBL_MISSING", "MISSING_AT_SOURCE"] as const;

/**
 * Ayarlar → Belgeler: entegratörde olup panele inmeyen fatura uyarısı
 * (#780). Anahtar iki uyarı kodunu ofis katmanında açıp kapatır (uyarı
 * kuralları); bağlantı kartındaki dönem özeti her zaman görünür.
 * Varsayılan açık.
 */
export function EinvoiceGapSetting({
  slug,
  canWrite,
}: {
  slug: string;
  canWrite: boolean;
}) {
  const { t } = useLocale();
  const qc = useQueryClient();
  const rules = useWarningRules(slug);
  const mine = (rules.data?.items ?? []).filter((r) =>
    (EINVOICE_GAP_CODES as readonly string[]).includes(r.code),
  );
  const save = useMutation({
    mutationFn: (enabled: boolean) =>
      Promise.all(
        mine.map((r) => warningService.setRuleEnabled(slug, r, enabled)),
      ),
    onSettled: () =>
      qc.invalidateQueries({ queryKey: warningKeys.rules(slug) }),
  });
  const on =
    mine.length === 0 || mine.some((r) => r.office?.enabled !== false);
  return (
    <EntitySectionCard title={t("tenant.einvoice_gap_title")}>
      <div className="flex items-start justify-between gap-4">
        <div className="space-y-1">
          <Label htmlFor="einvoice-gap-enabled">
            {t("tenant.einvoice_gap_label")}
          </Label>
          <p className="text-text-2 text-sm">
            {on
              ? t("tenant.einvoice_gap_on")
              : t("tenant.einvoice_gap_off")}
          </p>
        </div>
        <Switch
          id="einvoice-gap-enabled"
          data-testid="einvoice-gap-setting"
          checked={on}
          disabled={!canWrite || !mine.length || save.isPending}
          onCheckedChange={(v) => save.mutate(v)}
        />
      </div>
    </EntitySectionCard>
  );
}
