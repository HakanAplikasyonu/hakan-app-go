"use client";

import { EntitySectionCard } from "@/components/entity";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import {
  usePatchTenantSettings,
  useTenantSettings,
} from "@/features/tenant/hooks/use-tenant-admin";
import { useLocale } from "@/providers/locale-provider";

/** organizations.settings anahtarı; yoksa açık (backend ile aynı). */
export const OFFICIAL_NOTICES_SETTING_KEY = "official_notices";

/**
 * Ayarlar → e-Tebligat takibi (#955): kapalıyken ekran, mükellef panelindeki
 * sekme ve hatırlatmalar durur; girilmiş kayıtlar silinmez.
 */
export function OfficialNoticesSetting({
  slug,
  canWrite,
}: {
  slug: string;
  canWrite: boolean;
}) {
  const { t } = useLocale();
  const query = useTenantSettings(slug);
  const patch = usePatchTenantSettings(slug);
  const settings = (query.data?.settings ?? {}) as Record<string, unknown>;
  const on = settings[OFFICIAL_NOTICES_SETTING_KEY] !== false;
  return (
    <EntitySectionCard title={t("notices.title")}>
      <div className="flex items-start justify-between gap-4">
        <div className="space-y-1">
          <Label htmlFor="official-notices">
            {t("tenant.official_notices_label")}
          </Label>
          <p className="text-text-2 text-sm">
            {t(
              on ? "tenant.official_notices_on" : "tenant.official_notices_off",
            )}
          </p>
        </div>
        <Switch
          id="official-notices"
          checked={on}
          disabled={!canWrite || !query.data || patch.isPending}
          onCheckedChange={(v) =>
            patch.mutate({ settings: { [OFFICIAL_NOTICES_SETTING_KEY]: v } })
          }
        />
      </div>
    </EntitySectionCard>
  );
}
