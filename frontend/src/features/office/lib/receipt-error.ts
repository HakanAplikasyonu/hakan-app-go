import { isApiError } from "@/lib/api";

import type { Translate } from "./double-booking";

/**
 * Masraf / Z raporu düzeltmesinin hata metni (#1130). Kilitli dönemdeki
 * kaydın düzeltilmesi (409 PERIOD_LOCKED) masraf ve Z raporuna özel
 * Türkçe metinle döner; yeni kayıt reddedilmez (geçmiş dönem takibi);
 * ortak `errors.codes.PERIOD_LOCKED` metni evrak yükleme akışı içindir.
 * Diğer API hataları sunucu / kod metniyle, ağ hataları yedek metinle.
 */
export function receiptErrorText(
  t: Translate,
  err: unknown,
  fallback: string,
): string {
  if (!isApiError(err)) return fallback;
  if (err.code === "PERIOD_LOCKED") {
    const period = err.details.find((d) => d.field === "period")?.message;
    return period
      ? t("office.receipts.period_locked", { period })
      : t("office.receipts.period_locked_any");
  }
  return err.message;
}
