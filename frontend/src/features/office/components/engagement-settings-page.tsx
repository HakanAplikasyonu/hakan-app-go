"use client";

import Link from "next/link";

import { BosDurum } from "@/components/hakan";
import { Permission } from "@/config/permissions";
import { routes } from "@/config/routes";
import {
  PASSENGER_CAR_KKEG_VAT_KEY,
  passengerCarRate,
} from "@/features/tenant/components/passenger-car-kkeg-setting";
import { useTenantSettings } from "@/features/tenant/hooks/use-tenant-admin";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { CariOpeningPanel } from "./cari-opening-panel";
import { HighAmountLimitSection } from "./high-amount-limit-section";
import { InvoiceTaxAccountsSection } from "./invoice-tax-accounts-section";
import {
  LucaInvoiceLineModePanel,
  LucaPullSettingsPanel,
} from "./journal-double-booking";
import { Panel } from "./office-ui";
import { ReceiptAccountSettingsSection } from "./receipt-account-settings-dialog";
import { VehiclesSection } from "./vehicles-dialog";

/**
 * "Ayarlar" sekmesi (#1167): mükellefe özel, bugüne kadar farklı ekranlara
 * dağılmış ayarlar tek yerde. Bölümler var olan bileşenlerdir; eski giriş
 * noktaları (Masraflar → Hesap ayarları / Araçlar, Fişler ve Luca önizleme
 * düzeni, Hesap hafızası → cari açılış) kısayol olarak çalışmaya devam eder.
 * Her bölüm kendi okuma iznine bağlıdır.
 */
export function EngagementSettingsPage({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { can } = usePermission();
  const receipts = can(Permission.TenantReceiptsRead);
  const journals = can(Permission.TenantJournalsRead);
  const plan = can(Permission.TenantAccountPlanRead);
  const invoices = can(Permission.TenantInvoicesRead);
  const editReceipts = can(Permission.TenantReceiptsApprove);
  const warnings = can(Permission.TenantWarningsRead);

  if (!receipts && !journals && !plan && !invoices && !warnings)
    return (
      <BosDurum
        baslik={t("office.taxpayer_settings.forbidden_title")}
        aciklama={t("office.taxpayer_settings.forbidden")}
      />
    );

  return (
    <div className="min-w-0 space-y-5" data-testid="engagement-settings">
      <div>
        <h2 className="font-display text-xl font-bold">
          {t("office.taxpayer_settings.title")}
        </h2>
        <p className="text-text-2 text-sm">
          {t("office.taxpayer_settings.description")}
        </p>
      </div>

      {receipts ? (
        <Panel
          id="receipt-accounts"
          title={t("office.receipt_accounts.title")}
          description={t("office.receipt_accounts.description")}
        >
          <div className="p-4">
            <ReceiptAccountSettingsSection
              engagement={engagement}
              canEdit={editReceipts}
            />
          </div>
        </Panel>
      ) : null}

      {receipts ? (
        <Panel
          id="vehicles"
          title={t("office.expenses.vehicles")}
          description={t("office.taxpayer_settings.vehicles_description")}
        >
          <div className="space-y-4 p-4">
            <PassengerCarRateNote />
            <VehiclesSection engagement={engagement} canEdit={editReceipts} />
          </div>
        </Panel>
      ) : null}

      {journals ? <LucaInvoiceLineModePanel engagement={engagement} /> : null}

      {invoices ? (
        <Panel
          id="invoice-tax-accounts"
          title={t("office.taxpayer_settings.tax_accounts.title")}
          description={t("office.taxpayer_settings.tax_accounts.description")}
        >
          <div className="p-4">
            <InvoiceTaxAccountsSection
              engagement={engagement}
              canEdit={can(Permission.TenantJournalsWrite)}
            />
          </div>
        </Panel>
      ) : null}

      {warnings ? (
        <Panel
          id="high-amount"
          title={t("office.taxpayer_settings.high_amount.title")}
          description={t("office.taxpayer_settings.high_amount.description")}
        >
          <div className="p-4">
            {/* Mükellefe özel yüksek tutar sınırı (#1167); yazma uyarı
                kuralı yetkisiyle (sunucu PUT'u aynı izinle korur). */}
            <HighAmountLimitSection
              engagement={engagement}
              canEdit={can(Permission.TenantWarningRulesWrite)}
            />
          </div>
        </Panel>
      ) : null}

      {plan ? <CariOpeningPanel engagement={engagement} /> : null}

      {journals ? <LucaPullSettingsPanel engagement={engagement} /> : null}
    </div>
  );
}

/**
 * Ofisin binek otomobil KKEG oranı (salt okunur): masraf fişleri ve
 * faturalar bu oranla ayrılır; oran ofis ayarlarından değişir.
 */
function PassengerCarRateNote() {
  const { t } = useLocale();
  const { can } = usePermission();
  // Ofis ayarlarını okuyamayan rol oranı görmez (istek de atılmaz).
  if (!can(Permission.TenantSettingsRead))
    return (
      <p
        className="bg-surface-2 rounded-md px-3 py-2 text-sm"
        data-testid="taxpayer-settings-kkeg-rate"
      >
        {t("office.taxpayer_settings.kkeg_rate_unknown")}
      </p>
    );
  return <PassengerCarRateValue />;
}

function PassengerCarRateValue() {
  const { t } = useLocale();
  const { slug } = useTenant();
  const query = useTenantSettings(slug);
  const settings = (query.data?.settings ?? {}) as Record<string, unknown>;
  const known = !!query.data;
  return (
    <p
      className="bg-surface-2 rounded-md px-3 py-2 text-sm"
      data-testid="taxpayer-settings-kkeg-rate"
    >
      {known
        ? t("office.taxpayer_settings.kkeg_rate", {
            rate: passengerCarRate(settings),
            vat:
              settings[PASSENGER_CAR_KKEG_VAT_KEY] === true
                ? t("office.taxpayer_settings.kkeg_vat_on")
                : t("office.taxpayer_settings.kkeg_vat_off"),
          })
        : t("office.taxpayer_settings.kkeg_rate_unknown")}{" "}
      <Link
        href={`${routes.tenant.settings(slug)}#important-documents`}
        className="text-primary underline-offset-2 hover:underline"
      >
        {t("office.taxpayer_settings.kkeg_change")}
      </Link>
    </p>
  );
}
