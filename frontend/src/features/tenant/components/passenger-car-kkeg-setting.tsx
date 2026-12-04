"use client";

import { useState } from "react";

import { EntitySectionCard } from "@/components/entity";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import {
  usePatchTenantSettings,
  useTenantSettings,
} from "@/features/tenant/hooks/use-tenant-admin";
import { useLocale } from "@/providers/locale-provider";

/** organizations.settings anahtarları; backend posting.PassengerCarRule ile aynı. */
export const PASSENGER_CAR_KKEG_RATE_KEY = "passenger_car_kkeg_rate";
export const PASSENGER_CAR_KKEG_VAT_KEY = "passenger_car_kkeg_vat";
const DEFAULT_RATE = 30;

/** Kayıtlı oran; yoksa ya da geçersizse %30. */
export function passengerCarRate(settings: Record<string, unknown>): number {
  const r = settings[PASSENGER_CAR_KKEG_RATE_KEY];
  return typeof r === "number" && r >= 0 && r <= 100 ? r : DEFAULT_RATE;
}

/**
 * Ayarlar → Binek otomobil KKEG'si (#780): araç listesinde binek işaretli
 * plakanın giderinden KKEG'ye ayrılan oran (varsayılan %30, 0 kapatır) ve
 * aynı oranda KDV'nin de KKEG'ye eklenmesi (varsayılan kapalı: KDV'nin
 * tamamı 191'de kalır).
 */
export function PassengerCarKKEGSetting({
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
  const rate = passengerCarRate(settings);
  const vat = settings[PASSENGER_CAR_KKEG_VAT_KEY] === true;
  const [draft, setDraft] = useState<string | null>(null);
  const value = draft ?? String(rate);
  const parsed = Number(value.replace(",", "."));
  const valid =
    value.trim() !== "" &&
    Number.isFinite(parsed) &&
    parsed >= 0 &&
    parsed <= 100;
  const busy = !canWrite || !query.data || patch.isPending;
  return (
    <EntitySectionCard title={t("tenant.passenger_car_kkeg_title")}>
      <form
        className="flex flex-wrap items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!valid) return;
          patch.mutate(
            {
              settings: {
                ...settings,
                [PASSENGER_CAR_KKEG_RATE_KEY]: Math.round(parsed * 100) / 100,
              },
            },
            { onSuccess: () => setDraft(null) },
          );
        }}
      >
        <Label className="flex flex-col gap-1 text-sm leading-normal font-normal">
          <span>{t("tenant.passenger_car_kkeg_rate")}</span>
          <Input
            inputMode="decimal"
            className="w-28"
            value={value}
            disabled={busy}
            aria-invalid={!valid}
            onChange={(e) => setDraft(e.target.value)}
          />
        </Label>
        {canWrite ? (
          <Button
            type="submit"
            size="sm"
            disabled={busy || !valid || draft === null}
          >
            {t("tenant.passenger_car_kkeg_save")}
          </Button>
        ) : null}
      </form>
      <p className="text-text-2 mt-1 text-sm">
        {rate === 0
          ? t("tenant.passenger_car_kkeg_off")
          : t("tenant.passenger_car_kkeg_on", { rate: String(rate) })}
      </p>
      <div className="mt-4 flex items-start justify-between gap-4">
        <div className="space-y-1">
          <Label htmlFor="passenger-car-kkeg-vat">
            {t("tenant.passenger_car_kkeg_vat_label", { rate: String(rate) })}
          </Label>
          <p className="text-text-2 text-sm">
            {vat
              ? t("tenant.passenger_car_kkeg_vat_on")
              : t("tenant.passenger_car_kkeg_vat_off")}
          </p>
        </div>
        <Switch
          id="passenger-car-kkeg-vat"
          checked={vat}
          disabled={busy}
          onCheckedChange={(v) =>
            patch.mutate({
              settings: { ...settings, [PASSENGER_CAR_KKEG_VAT_KEY]: v },
            })
          }
        />
      </div>
    </EntitySectionCard>
  );
}
