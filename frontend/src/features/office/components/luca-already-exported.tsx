"use client";

import { RotateCcw } from "lucide-react";

import { Button } from "@/components/ui/button";
import { useLocale } from "@/providers/locale-provider";

import { dateText } from "../lib/double-booking";

/** Sunucunun "daha önce aktarıldı" ayrıntı kodu (422 NOTHING_TO_EXPORT). */
const ALREADY_EXPORTED = "DOCUMENT_ALREADY_EXPORTED";

export type AlreadyExported = { at: string; count: number };

/**
 * Hata, dönemin bütün belgeleri daha önce Luca'ya gittiği için boş kalan
 * bir indirmeyse (aynı dönem ikinci kez) en son aktarımın zamanı ve
 * dışarıda kalan belge sayısı; değilse (gerçekten boş dönem) null.
 */
export function alreadyExported(e: unknown): AlreadyExported | null {
  const err = e as {
    status?: number;
    details?: { field?: string; code?: string; message?: string }[];
  };
  if (err?.status !== 422) return null;
  const get = (field: string) =>
    (err.details ?? []).find(
      (d) => d.code === ALREADY_EXPORTED && d.field === field,
    )?.message;
  const at = get("exported_at");
  if (!at) return null;
  return { at, count: Number(get("count") ?? 0) };
}

/**
 * Aynı dönemi ikinci kez indirme (Oğuz'un geri bildirimi): hata yerine
 * sade bir bilgi ve "Yine de tekrar indir". Tekrar indirme dönemin bütün
 * belgelerini (daha önce aktarılanlar dahil) dosyaya koyar.
 */
export function LucaAlreadyExported({
  info,
  busy,
  onDownloadAgain,
}: {
  info: AlreadyExported;
  busy: boolean;
  onDownloadAgain: () => void;
}) {
  const { t, locale } = useLocale();
  return (
    <div
      role="status"
      className="bg-brand-tint text-brand-text space-y-2 rounded-md px-3 py-2 text-sm"
      data-testid="luca-already-exported"
    >
      <p>
        {t("office.luca_already_exported", {
          date: dateText(locale, info.at),
          count: info.count,
        })}
      </p>
      <Button
        size="sm"
        variant="outline"
        disabled={busy}
        onClick={onDownloadAgain}
        data-testid="luca-download-again"
      >
        <RotateCcw className="size-4" aria-hidden />
        {t("office.luca_download_again")}
      </Button>
    </div>
  );
}
