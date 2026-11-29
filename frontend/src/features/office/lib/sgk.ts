/**
 * Mükellef SGK bölümünün saf yardımcıları: görev durumu, Türkçe hata
 * anahtarı, uyarılar ve güvenlik kodu. Mobil ofisteki
 * `features/sgk/format.ts` ile aynı kurallar; birim testli.
 */

export type SgkTaskLike = {
  uuid: string;
  status: string;
  error_code?: string;
  error_message?: string;
  created_at: string;
  finished_at?: string;
  updated_at?: string;
  sgk?: {
    workplace_uuid: string;
    captcha: { uuid: string; answered: boolean; attempt: number } | null;
    document: { uuid: string; title: string; file_name: string } | null;
  } | null;
};

/** Ekranda görünen beş durum (ve iptal). */
export type SgkStatusKey =
  "queued" | "running" | "captcha" | "done" | "failed" | "cancelled";

export type SgkTone = "neutral" | "info" | "ok" | "warn" | "danger";

export const SGK_STATUS_TONE: Record<SgkStatusKey, SgkTone> = {
  queued: "neutral",
  running: "info",
  captcha: "warn",
  done: "ok",
  failed: "danger",
  cancelled: "neutral",
};

const OPEN = new Set(["queued", "claimed", "waiting_user", "running"]);

/** Görev henüz bitmedi (düğme pasif, liste kısa aralıkla yenilenir). */
export function isOpenTask(status: string): boolean {
  return OPEN.has(status);
}

/** Güvenlik kodu bekleniyor: resim var, kod daha yazılmadı. */
export function waitingCaptcha(t: SgkTaskLike): boolean {
  return (
    t.status === "waiting_user" && !!t.sgk?.captcha && !t.sgk.captcha.answered
  );
}

export function sgkStatusKey(t: SgkTaskLike): SgkStatusKey {
  switch (t.status) {
    case "queued":
      return "queued";
    case "claimed":
    case "running":
      return "running";
    case "waiting_user":
      // Kod gönderildiyse yardımcı girişi sürdürüyor.
      return waitingCaptcha(t) ? "captcha" : "running";
    case "done":
    case "partial":
      return "done";
    case "cancelled":
      return "cancelled";
    default:
      return "failed";
  }
}

/** Görev hata kodu → `office.sgk.error_*` anahtarı. */
const TASK_ERRORS: Record<string, string> = {
  SGK_WRONG_PASSWORD: "wrong_password",
  SGK_NOT_ACTIVATED: "not_activated",
  SGK_DEBT_FOUND: "debt_found",
  SGK_DOCUMENT_REFUSED: "refused",
  SGK_LOGIN_MISSING: "login_missing",
  SGK_LOGIN_REMOVED: "login_missing",
  CAPTCHA_EXPIRED: "captcha_expired",
  CAPTCHA_REJECTED: "captcha_rejected",
};

/**
 * Bitmiş, başarısız görevin açıklaması: bilinen kodda Türkçe metin anahtarı,
 * SGK'nın gerekçesi (borç var / belge verilmedi) ayrı döner. Bilinmeyen
 * kodda sunucunun metni, o da yoksa genel metin.
 */
export function sgkTaskError(
  t: SgkTaskLike,
): { key: string; reason?: string } | null {
  if (sgkStatusKey(t) !== "failed") return null;
  const reason = t.error_message?.trim() || undefined;
  const known = t.error_code ? TASK_ERRORS[t.error_code] : undefined;
  if (known === "debt_found" || known === "refused")
    return { key: `office.sgk.error_${known}`, reason };
  if (known) return { key: `office.sgk.error_${known}` };
  return reason
    ? { key: "office.sgk.error_other", reason }
    : { key: "office.sgk.error_generic" };
}

/** İstek ve kod uçlarının hata kodları → `office.sgk.api_*` anahtarı. */
const API_ERRORS = new Set([
  "HELPER_DISABLED",
  "SGK_TASK_OPEN",
  "SGK_NO_WORKPLACE",
  "CAPTCHA_EXPIRED",
  "CAPTCHA_ANSWERED",
  "NOT_FOUND",
  "VALIDATION_ERROR",
]);

export function sgkApiErrorKey(code: string | undefined): string | null {
  return code && API_ERRORS.has(code) ? `office.sgk.api_${code}` : null;
}

/** İşyerinin en yeni görevi (liste yeniden eskiye gelir). */
export function latestByWorkplace<T extends SgkTaskLike>(
  tasks: T[],
): Map<string, T> {
  const out = new Map<string, T>();
  for (const t of tasks) {
    const w = t.sgk?.workplace_uuid;
    if (!w) continue;
    const prev = out.get(w);
    if (!prev || Date.parse(t.created_at) > Date.parse(prev.created_at))
      out.set(w, t);
  }
  return out;
}

/** Arşive kaydedilmiş son belge ve tarihi. */
export function lastDocument<T extends SgkTaskLike>(
  tasks: T[],
): { task: T; at: string } | null {
  let best: { task: T; at: string } | null = null;
  for (const t of tasks) {
    if (!t.sgk?.document) continue;
    const at = t.finished_at ?? t.updated_at ?? t.created_at;
    if (!best || Date.parse(at) > Date.parse(best.at)) best = { task: t, at };
  }
  return best;
}

export type SgkWarning = "disabled" | "no_runner" | "map_placeholder";

/**
 * Bölümün üstündeki uyarılar: SGK yardımcısı kapalı, ofiste çevrimiçi
 * masaüstü yardımcısı yok, SGK ekran haritası yer tutucu.
 */
export function sgkWarnings(
  settings:
    | {
        sgk_enabled: boolean;
        luca_runner?: { online: boolean } | null;
        sgk_map?: { placeholder: boolean } | null;
      }
    | undefined,
): SgkWarning[] {
  if (!settings) return [];
  const out: SgkWarning[] = [];
  if (!settings.sgk_enabled) out.push("disabled");
  if (!settings.luca_runner?.online) out.push("no_runner");
  if (settings.sgk_map?.placeholder) out.push("map_placeholder");
  return out;
}

/** Sicil numarasının yalnız son haneleri: "•••• 4821". */
export function maskedSicil(suffix: string): string {
  const digits = suffix.replace(/\D/g, "").slice(-8);
  return `•••• ${digits}`;
}

/** Kod: boşluklar atılır; 3–12 harf ya da rakam (sunucuyla aynı kural). */
export function cleanCode(input: string): { code: string; valid: boolean } {
  const code = input.replace(/\s+/g, "");
  return { code, valid: /^[0-9A-Za-z]{3,12}$/.test(code) };
}

/** Kalan saniye (en az 0). */
export function secondsLeft(
  expiresAt: string | null | undefined,
  now: number,
): number {
  if (!expiresAt) return 0;
  const t = Date.parse(expiresAt);
  if (!Number.isFinite(t)) return 0;
  return Math.max(0, Math.floor((t - now) / 1000));
}

/** 272 → "4:32". */
export function countdownLabel(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}
