"use client";

import { useState } from "react";

import { EntitySectionCard } from "@/components/entity";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  usePatchTenantSettings,
  useTenantSettings,
} from "@/features/tenant/hooks/use-tenant-admin";
import { useLocale } from "@/providers/locale-provider";

/** organizations.settings anahtarı; backend accountingexport.SettingLucaDocTypes ile aynı. */
export const LUCA_DOC_TYPES_KEY = "luca_document_type_codes";

/** Belge türleri, backend accountingexport.DocKinds sırasıyla. */
export const LUCA_DOC_KINDS = [
  "fatura",
  "okc_fisi",
  "z_raporu",
  "dekont",
  "bordro",
  "kdv_tahakkuku",
  "serbest_meslek_makbuzu",
  "gider_pusulasi",
  "makbuz",
  "cek",
  "senet",
  "diger",
] as const;

/** Luca'nın yardım sayfalarındaki kodlar (accountingexport.DefaultLucaDocTypes). */
const DEFAULTS: Record<string, string> = { fatura: "FT", makbuz: "MK" };

/** Kayıtlı kodlar varsayılanların üstüne; boş kayıt varsayılanı kaldırır. */
export function lucaDocTypes(
  settings: Record<string, unknown>,
): Record<string, string> {
  const out: Record<string, string> = { ...DEFAULTS };
  const saved = settings[LUCA_DOC_TYPES_KEY];
  if (saved && typeof saved === "object") {
    for (const k of LUCA_DOC_KINDS) {
      const v = (saved as Record<string, unknown>)[k];
      if (typeof v === "string") out[k] = v.trim();
    }
  }
  return out;
}

/**
 * Ayarlar → Luca belge türü kodları (#780, e-Defter): Luca'ya giden her
 * fişin Belge Türü sütunu bu kodlarla dolar. Kodlar ofise göre Luca'da
 * tanımlıdır (Yönetici → Diğer Tanımlar → Belge Türleri).
 */
export function LucaDocTypesSetting({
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
  const saved = lucaDocTypes(settings);
  const [draft, setDraft] = useState<Record<string, string> | null>(null);
  const values = draft ?? saved;
  const busy = !canWrite || !query.data || patch.isPending;
  return (
    <EntitySectionCard title={t("tenant.luca_doc_types_title")}>
      <p className="text-text-2 mb-3 text-sm">
        {t("tenant.luca_doc_types_hint")}
      </p>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!draft) return;
          const codes: Record<string, string> = {};
          for (const k of LUCA_DOC_KINDS) codes[k] = (draft[k] ?? "").trim();
          patch.mutate(
            { settings: { ...settings, [LUCA_DOC_TYPES_KEY]: codes } },
            { onSuccess: () => setDraft(null) },
          );
        }}
      >
        <div className="grid gap-3 sm:grid-cols-2">
          {LUCA_DOC_KINDS.map((k) => (
            <Label
              key={k}
              className="flex items-center justify-between gap-3 text-sm leading-normal font-normal"
            >
              <span>{t(`tenant.luca_doc_type_${k}`)}</span>
              <Input
                className="w-24"
                maxLength={10}
                value={values[k] ?? ""}
                disabled={busy}
                onChange={(e) =>
                  setDraft({ ...values, [k]: e.target.value.toUpperCase() })
                }
              />
            </Label>
          ))}
        </div>
        {canWrite ? (
          <Button type="submit" size="sm" disabled={busy || draft === null}>
            {t("tenant.luca_doc_types_save")}
          </Button>
        ) : null}
      </form>
    </EntitySectionCard>
  );
}
