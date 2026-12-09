"use client";

import { EntitySectionCard } from "@/components/entity";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import {
  usePatchTenantSettings,
  useTenantSettings,
} from "@/features/tenant/hooks/use-tenant-admin";
import { useLocale } from "@/providers/locale-provider";

/**
 * organizations.settings anahtarları (backend missingdocs.AutoRequestSettings
 * ile aynı); yoksa kapalı.
 */
export const MONTHLY_DOC_AUTO_REQUEST_KINDS = [
  {
    key: "z_reports_auto_request",
    id: "z-reports",
    labelKey: "tenant.z_reports_auto_request_label",
    hintKey: "tenant.z_reports_auto_request_hint",
  },
  {
    key: "expenses_auto_request",
    id: "expenses",
    labelKey: "tenant.expenses_auto_request_label",
    hintKey: "tenant.expenses_auto_request_hint",
  },
  {
    key: "purchase_invoices_auto_request",
    id: "purchase-invoices",
    labelKey: "tenant.purchase_invoices_auto_request_label",
    hintKey: "tenant.purchase_invoices_auto_request_hint",
  },
] as const;

/**
 * Ayarlar → Ay başı belge talepleri (#780): ekstre talebinin yanında, her
 * ayın 1–5'inde geçen ayın gelmeyen Z raporları, masraf fişleri ve kâğıt alış
 * faturaları mükelleften kendiliğinden istenir. Her tür ayrı açılır;
 * varsayılan kapalı.
 */
export function MonthlyDocAutoRequestSetting({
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
  return (
    <EntitySectionCard title={t("tenant.monthly_doc_auto_request_title")}>
      <p className="text-text-2 text-sm">
        {t("tenant.monthly_doc_auto_request_description")}
      </p>
      {MONTHLY_DOC_AUTO_REQUEST_KINDS.map((kind) => {
        const id = `monthly-doc-auto-request-${kind.id}`;
        return (
          <div
            key={kind.key}
            className="border-line mt-4 flex items-start justify-between gap-4 border-t pt-4"
          >
            <div className="space-y-1">
              <Label htmlFor={id}>{t(kind.labelKey)}</Label>
              <p className="text-text-2 text-sm">{t(kind.hintKey)}</p>
            </div>
            <Switch
              id={id}
              checked={settings[kind.key] === true}
              disabled={!canWrite || !query.data || patch.isPending}
              onCheckedChange={(v) =>
                patch.mutate({ settings: { [kind.key]: v } })
              }
            />
          </div>
        );
      })}
    </EntitySectionCard>
  );
}
