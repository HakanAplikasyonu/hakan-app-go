"use client";

import { useState } from "react";

import { EntitySectionCard } from "@/components/entity";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import {
  usePatchTenantSettings,
  useTenantSettings,
} from "@/features/tenant/hooks/use-tenant-admin";
import { useLocale } from "@/providers/locale-provider";

/** organizations.settings anahtarları; backend posting.SettingFuelVendor*. */
export const FUEL_VENDOR_KEYWORDS_KEY = "fuel_vendor_keywords";
export const FUEL_VENDOR_TAX_IDS_KEY = "fuel_vendor_tax_ids";
/** Backend MaxFuelVendorEntries / MaxFuelVendorKeywordLen. */
export const MAX_FUEL_VENDOR_ENTRIES = 200;
export const MAX_FUEL_VENDOR_KEYWORD_LEN = 60;

function list(v: unknown): string[] {
  return Array.isArray(v)
    ? v.filter((x): x is string => typeof x === "string")
    : [];
}

/** Virgül ya da satır sonuyla ayrılmış, tekrarsız parçalar. */
export function splitEntries(text: string): string[] {
  const out: string[] = [];
  for (const raw of text.split(/[,;\n]/)) {
    const v = raw.trim();
    if (v && !out.includes(v)) out.push(v);
  }
  return out;
}

/**
 * Ayarlar → Akaryakıt istasyonları (#1167): binek otomobil KKEG'sinde ve
 * fişlerde akaryakıt satıcısı hazır unvan kelimeleriyle tanınır; ofis
 * tanınmayan istasyonların unvan kelimesini ya da VKN'sini ekler.
 */
export function FuelVendorsSetting({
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
  const savedKeywords = list(settings[FUEL_VENDOR_KEYWORDS_KEY]).join("\n");
  const savedTaxIds = list(settings[FUEL_VENDOR_TAX_IDS_KEY]).join("\n");
  const [keywordsDraft, setKeywordsDraft] = useState<string | null>(null);
  const [taxIdsDraft, setTaxIdsDraft] = useState<string | null>(null);
  const keywordsText = keywordsDraft ?? savedKeywords;
  const taxIdsText = taxIdsDraft ?? savedTaxIds;
  const keywords = splitEntries(keywordsText);
  const taxIds = splitEntries(taxIdsText).map((v) => v.replace(/[-./\s]/g, ""));
  const invalidIds = taxIds.filter((v) => !/^[0-9]{10,11}$/.test(v));
  const tooMany =
    keywords.length > MAX_FUEL_VENDOR_ENTRIES ||
    taxIds.length > MAX_FUEL_VENDOR_ENTRIES ||
    keywords.some((k) => k.length > MAX_FUEL_VENDOR_KEYWORD_LEN);
  const dirty = keywordsDraft !== null || taxIdsDraft !== null;
  const valid = invalidIds.length === 0 && !tooMany;
  const busy = !canWrite || !query.data || patch.isPending;

  return (
    <EntitySectionCard title={t("tenant.fuel_vendors_title")}>
      <p className="text-text-2 mb-3 text-sm">
        {t("tenant.fuel_vendors_description")}
      </p>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!valid) return;
          patch.mutate(
            {
              settings: {
                [FUEL_VENDOR_KEYWORDS_KEY]: keywords,
                [FUEL_VENDOR_TAX_IDS_KEY]: taxIds,
              },
            },
            {
              onSuccess: () => {
                setKeywordsDraft(null);
                setTaxIdsDraft(null);
              },
            },
          );
        }}
      >
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1">
            <Label htmlFor="fuel-vendor-keywords">
              {t("tenant.fuel_vendors_keywords")}
            </Label>
            <Textarea
              id="fuel-vendor-keywords"
              rows={4}
              value={keywordsText}
              disabled={busy}
              placeholder={t("tenant.fuel_vendors_placeholder")}
              onChange={(e) => setKeywordsDraft(e.target.value)}
            />
          </div>
          <div className="space-y-1">
            <Label htmlFor="fuel-vendor-taxids">
              {t("tenant.fuel_vendors_tax_ids")}
            </Label>
            <Textarea
              id="fuel-vendor-taxids"
              rows={4}
              className="font-mono text-sm"
              value={taxIdsText}
              disabled={busy}
              aria-invalid={invalidIds.length > 0}
              placeholder={t("tenant.fuel_vendors_placeholder")}
              onChange={(e) => setTaxIdsDraft(e.target.value)}
            />
          </div>
        </div>
        {invalidIds.length > 0 ? (
          <p className="text-status-blocking text-xs">
            {t("tenant.fuel_vendors_invalid", {
              items: invalidIds.slice(0, 5).join(", "),
            })}
          </p>
        ) : null}
        {tooMany ? (
          <p className="text-status-blocking text-xs">
            {t("tenant.fuel_vendors_too_many", {
              max: MAX_FUEL_VENDOR_ENTRIES,
              len: MAX_FUEL_VENDOR_KEYWORD_LEN,
            })}
          </p>
        ) : null}
        {canWrite ? (
          <Button type="submit" size="sm" disabled={busy || !valid || !dirty}>
            {t("tenant.fuel_vendors_save")}
          </Button>
        ) : null}
      </form>
    </EntitySectionCard>
  );
}
