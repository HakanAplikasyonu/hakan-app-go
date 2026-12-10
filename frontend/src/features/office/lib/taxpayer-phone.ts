/**
 * Mükellef telefonları (#1145): yazarken biçimleme, doğrulama ve gösterim.
 * Kural sunucudakiyle aynıdır (officedash.NormalizePhoneE164): Türkiye
 * numarası +90, baştaki 0 ya da 10 haneyle yazılır; alan kodu 2xx-5xx ya da
 * 850 olur. "+" ile başlayan yabancı numara rakamlarını korur (7-15 hane).
 */

export const PHONE_ROLES = ["sahip", "muhasebe", "calisan", "diger"] as const;
export type PhoneRole = (typeof PHONE_ROLES)[number];

const ALLOWED = /^[0-9 ()\-.+]*$/;

/** Türkiye numarasının 10 haneli ulusal kısmı; değilse null. */
function trNational(digits: string): string | null {
  let d = digits;
  if (d.length === 12 && d.startsWith("90")) d = d.slice(2);
  else if (d.length === 11 && d.startsWith("0")) d = d.slice(1);
  if (d.length !== 10) return null;
  if (!/^[2-5]/.test(d) && !d.startsWith("850")) return null;
  return d;
}

/**
 * Serbest yazılmış numarayı E.164'e çevirir ("+905550000001"); geçersizse
 * null.
 */
export function normalizePhoneE164(raw: string): string | null {
  const s = raw.trim();
  if (!s || !ALLOWED.test(s) || s.indexOf("+") > 0 || s.lastIndexOf("+") > 0) {
    return null;
  }
  const digits = s.replace(/\D/g, "");
  if (s.startsWith("+") && !digits.startsWith("90")) {
    if (digits.length < 7 || digits.length > 15 || digits.startsWith("0")) {
      return null;
    }
    return `+${digits}`;
  }
  const national = trNational(digits);
  return national ? `+90${national}` : null;
}

/** E.164 numarayı ekranda gösterir: "+90 555 000 00 01"; yabancı numara olduğu gibi. */
export function displayPhone(e164: string): string {
  if (!e164.startsWith("+90") || e164.length !== 13) return e164;
  const d = e164.slice(3);
  return `+90 ${d.slice(0, 3)} ${d.slice(3, 6)} ${d.slice(6, 8)} ${d.slice(8, 10)}`;
}

/**
 * Yazarken biçimler: Türkiye numarası "+90 5xx xxx xx xx" olur (yazılan
 * kadarı); "+" ile başlayan yabancı numaraya ve izin verilmeyen karaktere
 * dokunulmaz (doğrulama kaydederken uyarır).
 */
export function formatPhoneInput(raw: string): string {
  const s = raw.trimStart();
  if (!s) return "";
  if (!ALLOWED.test(s)) return raw;
  let digits = s.replace(/\D/g, "");
  if (s.startsWith("+") && !digits.startsWith("9")) return raw;
  // "90..." artısız yazılıyorsa bitene kadar dokunulmaz.
  if (!s.startsWith("+") && digits.startsWith("9")) return raw;
  if (digits.startsWith("90")) digits = digits.slice(2);
  else if (digits.startsWith("0")) digits = digits.slice(1);
  else if (s.startsWith("+") && digits === "9") return "+9";
  digits = digits.slice(0, 10);
  const parts = [
    digits.slice(0, 3),
    digits.slice(3, 6),
    digits.slice(6, 8),
    digits.slice(8, 10),
  ].filter(Boolean);
  return ["+90", ...parts].join(" ");
}

/** tel: bağlantısı için numara. */
export function telHref(e164: string): string {
  return `tel:${e164.replace(/[^\d+]/g, "")}`;
}
