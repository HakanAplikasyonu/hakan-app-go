"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { EntitySectionCard } from "@/components/entity";
import { Label } from "@/components/ui/label";
import {
  NativeSelect,
  NativeSelectOption,
} from "@/components/ui/native-select";
import { Switch } from "@/components/ui/switch";
import {
  BULK_THRESHOLDS,
  normalizeThreshold,
  thresholdPercent,
} from "@/features/office/lib/bulk-approve";
import {
  bulkSettingsKey,
  receiptsService,
} from "@/features/office/services/receipts.service";
import { useLocale } from "@/providers/locale-provider";

/**
 * Ayarlar → Belgeler: masraf ve Z raporunda "temiz olanları toplu onayla"
 * (#780). Açıkken onay yetkisi olan kişi, uyarısı olmayan ve her alanı
 * eşiğin üstünde okunmuş belgeleri önizleyip tek seferde onaylar. Eşik
 * 0,80 – 0,99 (varsayılan 0,80). Otomatik onay yoktur.
 */
export function ReceiptBulkApproveSetting({
  slug,
  canWrite,
}: {
  slug: string;
  canWrite: boolean;
}) {
  const { t } = useLocale();
  const qc = useQueryClient();
  const query = useQuery({
    queryKey: bulkSettingsKey(slug),
    queryFn: () => receiptsService.bulkSettings(slug),
  });
  const save = useMutation({
    mutationFn: (input: { enabled?: boolean; confidence_threshold?: string }) =>
      receiptsService.saveBulkSettings(slug, input),
    onSuccess: (data) => qc.setQueryData(bulkSettingsKey(slug), data),
  });
  const on = query.data?.enabled !== false;
  const threshold =
    normalizeThreshold(query.data?.confidence_threshold) ?? "0.80";
  const busy = !canWrite || !query.data || save.isPending;
  return (
    <EntitySectionCard title={t("tenant.bulk_approve_title")}>
      <div className="space-y-4">
        <div className="flex items-start justify-between gap-4">
          <div className="space-y-1">
            <Label htmlFor="bulk-approve-enabled">
              {t("tenant.bulk_approve_label")}
            </Label>
            <p className="text-text-2 text-sm">
              {on ? t("tenant.bulk_approve_on") : t("tenant.bulk_approve_off")}
            </p>
          </div>
          <Switch
            id="bulk-approve-enabled"
            data-testid="bulk-approve-setting"
            checked={on}
            disabled={busy}
            onCheckedChange={(v) => save.mutate({ enabled: v })}
          />
        </div>
        <div className="max-w-xs space-y-1.5">
          <Label htmlFor="bulk-approve-threshold">
            {t("tenant.bulk_approve_threshold")}
          </Label>
          <NativeSelect
            id="bulk-approve-threshold"
            data-testid="bulk-approve-threshold"
            value={threshold}
            disabled={busy || !on}
            onChange={(e) =>
              save.mutate({ confidence_threshold: e.target.value })
            }
          >
            {(BULK_THRESHOLDS as readonly string[]).includes(
              threshold,
            ) ? null : (
              <NativeSelectOption value={threshold}>
                {thresholdPercent(threshold)}
              </NativeSelectOption>
            )}
            {BULK_THRESHOLDS.map((v) => (
              <NativeSelectOption key={v} value={v}>
                {t(
                  v === "0.80"
                    ? "tenant.bulk_approve_threshold_default"
                    : "tenant.bulk_approve_threshold_option",
                  { percent: thresholdPercent(v) },
                )}
              </NativeSelectOption>
            ))}
          </NativeSelect>
          <p className="text-text-3 text-xs">
            {t("tenant.bulk_approve_threshold_hint")}
          </p>
        </div>
      </div>
    </EntitySectionCard>
  );
}
