"use client";

import Link from "next/link";

import { Button } from "@/components/ui/button";
import { routes } from "@/config/routes";
import { useLocale } from "@/providers/locale-provider";

/** Sunucunun "Belge Türü boş kalacak" hata kodu (409). */
export const LUCA_DOC_TYPE_MISSING = "LUCA_DOC_TYPE_MISSING";

/**
 * Hata, Luca belge türü kodu eksik türleri taşıyorsa onların ayar
 * anahtarları (fatura, dekont, z_raporu …); değilse null.
 */
export function missingDocTypes(e: unknown): string[] | null {
  const err = e as { code?: string; details?: { code?: string }[] };
  if (err?.code !== LUCA_DOC_TYPE_MISSING) return null;
  return (err.details ?? []).map((d) => d.code ?? "").filter(Boolean);
}

/**
 * Dosya inmeden önce uyarı (Oğuz'un geri bildirimi, e-Defter): bazı
 * belgelerin Luca belge türü kodu yok, ofisin "Diğer" kodu da tanımlı
 * değil. Müşavir ayarlardan kodu girer ya da dosyayı yine de indirir
 * (o fişler Luca'da "e-Defter uyumsuz" çıkar).
 */
export function LucaDocTypeWarning({
  slug,
  kinds,
  busy,
  onContinue,
}: {
  slug: string;
  kinds: string[];
  busy: boolean;
  onContinue: () => void;
}) {
  const { t } = useLocale();
  const names = kinds.map((k) => t(`tenant.luca_doc_type_${k}`)).join(", ");
  return (
    <div
      role="alert"
      className="bg-warn-tint text-warn space-y-2 rounded-md px-3 py-2 text-sm"
      data-testid="luca-doc-type-warning"
    >
      <p>{t("office.luca_doc_type_missing", { kinds: names })}</p>
      <div className="flex flex-wrap gap-2">
        <Button asChild size="sm" variant="outline">
          <Link href={routes.tenant.settings(slug)}>
            {t("office.luca_doc_type_settings")}
          </Link>
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={onContinue}
          data-testid="luca-doc-type-continue"
        >
          {t("office.luca_doc_type_continue")}
        </Button>
      </div>
    </div>
  );
}
