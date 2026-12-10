import { isApiError } from "@/lib/api";

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

/** Sunucu hata kodu → Türkçe ileti; bilinmeyen kodda sunucu metni. */
export function lucaApiErrorText(t: Translate, err: unknown, fallback: string) {
  if (!isApiError(err)) return fallback;
  const key = `office.luca_helper.error_${err.code}`;
  const msg = t(key);
  // Ön kontrol: her kırmızı satırın sunucudaki Türkçe metni eklenir.
  if (err.code === "PRECHECK_FAILED" && err.details.length) {
    const rows = err.details
      .map((d) => d.message)
      .filter(Boolean)
      .join(" ");
    return `${msg === key ? err.message : msg} ${rows}`.trim();
  }
  return msg === key ? err.message || fallback : msg;
}
