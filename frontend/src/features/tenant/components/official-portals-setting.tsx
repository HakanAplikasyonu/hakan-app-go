"use client";

import { useQuery } from "@tanstack/react-query";

import { EntitySectionCard } from "@/components/entity";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import {
  usePatchTenantSettings,
  useTenantSettings,
} from "@/features/tenant/hooks/use-tenant-admin";
import {
  officePortalKeys,
  officePortalService,
  type OfficePortal,
} from "@/features/tenant/services/official-portals.service";
import { useLocale } from "@/providers/locale-provider";

/** organizations.settings anahtarı: gösterilen sitelerin listesi. */
export const OFFICIAL_PORTALS_SETTING = "taxpayer_official_portals";

/**
 * Ofisin gösterdiği siteler: ayar kaydedildiyse o liste, yoksa sunucunun
 * söylediği varsayılanlar (backend ile aynı kural).
 */
export function shownPortals(
  portals: OfficePortal[],
  saved: unknown,
): string[] {
  const keys = Array.isArray(saved)
    ? (p: OfficePortal) => saved.includes(p.key)
    : (p: OfficePortal) => p.shown;
  return portals.filter(keys).map((p) => p.key);
}

/**
 * Ayarlar → Mükellef paneli → Resmi portallar (#957): her resmi site için bir
 * anahtar. Hepsi kapalıysa kart mükellef panelinde ve mobilde görünmez.
 */
export function OfficialPortalsSetting({
  slug,
  canWrite,
}: {
  slug: string;
  canWrite: boolean;
}) {
  const { t, locale } = useLocale();
  const settingsQuery = useTenantSettings(slug);
  const patch = usePatchTenantSettings(slug);
  const list = useQuery({
    queryKey: officePortalKeys.list(slug),
    queryFn: () => officePortalService.list(slug),
  });
  const settings = (settingsQuery.data?.settings ?? {}) as Record<
    string,
    unknown
  >;
  const portals = list.data?.portals ?? [];
  const shown = shownPortals(portals, settings[OFFICIAL_PORTALS_SETTING]);

  return (
    <EntitySectionCard title={t("tenant.official_portals_title")}>
      <p className="text-text-2 text-sm">
        {t("tenant.official_portals_description")}
      </p>
      {list.isError ? (
        <p className="text-danger mt-4 text-sm">
          {t("tenant.official_portals_error")}
        </p>
      ) : null}
      <ul className="divide-line mt-2 divide-y">
        {portals.map((p) => (
          <li
            key={p.key}
            className="flex items-start justify-between gap-4 py-3"
          >
            <div className="space-y-1">
              <Label htmlFor={`portal-${p.key}`}>{p.name}</Label>
              <p className="text-text-2 text-sm">
                {locale === "tr" ? p.description.tr : p.description.en}
              </p>
            </div>
            <Switch
              id={`portal-${p.key}`}
              checked={shown.includes(p.key)}
              disabled={!canWrite || !settingsQuery.data || patch.isPending}
              onCheckedChange={(on) =>
                patch.mutate({
                  settings: {
                    [OFFICIAL_PORTALS_SETTING]: on
                      ? [...shown, p.key]
                      : shown.filter((k) => k !== p.key),
                  },
                })
              }
            />
          </li>
        ))}
      </ul>
    </EntitySectionCard>
  );
}
