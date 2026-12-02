import type { StatusTone } from "@/components/tables";

/**
 * SGK işe giriş / işten çıkış bildirgeleri (denetim-sgk A2): durum rengi,
 * kalan gün metni, form denetimi ve gönderilecek gövde. Sunucu son günü ve
 * durumu hesaplar; burada yalnız gösterim ve form kuralları var.
 */

export type SgkNoticeKind = "hire" | "exit";
export type SgkNoticeStatus =
  | "pending"
  | "due_soon"
  | "overdue"
  | "filed"
  | "filed_late";
export type SgkHireRule = "standard" | "same_day" | "one_month";

export const SGK_HIRE_RULES: SgkHireRule[] = [
  "standard",
  "same_day",
  "one_month",
];

export const SGK_NOTICE_TONE: Record<SgkNoticeStatus, StatusTone> = {
  pending: "info",
  due_soon: "warn",
  overdue: "danger",
  filed: "ok",
  filed_late: "neutral",
};

/** Durumun i18n anahtarı; bilinmeyen durum "pending" gibi gösterilir. */
export function noticeStatusKey(status: string): string {
  return status in SGK_NOTICE_TONE
    ? `office.sgk_notices.status_${status}`
    : "office.sgk_notices.status_pending";
}

export function noticeTone(status: string): StatusTone {
  return SGK_NOTICE_TONE[status as SgkNoticeStatus] ?? "info";
}

/**
 * Kalan gün metninin anahtarı ve değişkeni: bugün son gün, N gün kaldı,
 * N gün geçti. Verilmiş bildirgede (null) metin yok.
 */
export function daysLeftLabel(
  daysLeft: number | null | undefined,
): { key: string; count: number } | null {
  if (daysLeft === null || daysLeft === undefined) return null;
  if (daysLeft === 0) return { key: "office.sgk_notices.due_today", count: 0 };
  if (daysLeft > 0)
    return { key: "office.sgk_notices.days_left", count: daysLeft };
  return { key: "office.sgk_notices.days_late", count: -daysLeft };
}

/** Kod listesinde "03 · Belirsiz süreli ... (istifa)". */
export function exitCodeLabel(code: string, name?: string | null): string {
  return name ? `${code} · ${name}` : code;
}

/** Europe/Istanbul takvim günü, yyyy-MM-dd ("verildi" varsayılanı). */
export function todayIstanbul(now: Date = new Date()): string {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Europe/Istanbul",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(now);
}

export type NoticeForm = {
  employee_uuid: string;
  kind: SgkNoticeKind;
  event_date: string;
  hire_rule: SgkHireRule;
  exit_code: string;
  filed: boolean;
  filed_at: string;
  note: string;
};

export const MAX_NOTE = 500;

/**
 * Formun hata anahtarı, yoksa null. Tarih boşsa sunucu personel kartındaki
 * giriş / çıkış tarihini kullanır; kartta da yoksa sunucu reddeder.
 */
export function noticeFormError(f: NoticeForm, today: string): string | null {
  if (!f.employee_uuid) return "office.sgk_notices.error_employee";
  if (f.kind === "exit" && !/^[0-9]{2}$/.test(f.exit_code))
    return "office.sgk_notices.error_exit_code";
  if (f.filed && !f.filed_at) return "office.sgk_notices.error_filed_at";
  if (f.filed && f.filed_at > today) return "office.sgk_notices.error_future";
  if (f.note.trim().length > MAX_NOTE) return "office.sgk_notices.error_note";
  return null;
}

/** Yeni kaydın gövdesi: yalnız türe uyan ve dolu alanlar gider. */
export function noticeBody(f: NoticeForm) {
  return {
    employee_uuid: f.employee_uuid,
    kind: f.kind,
    ...(f.event_date ? { event_date: f.event_date } : {}),
    ...(f.kind === "hire"
      ? { hire_rule: f.hire_rule }
      : { exit_code: f.exit_code }),
    ...(f.filed && f.filed_at ? { filed_at: f.filed_at } : {}),
    ...(f.note.trim() ? { note: f.note.trim() } : {}),
  };
}

/** Uç hata kodu → metin anahtarı. */
export function noticeApiErrorKey(code: string | undefined): string | null {
  switch (code) {
    case "SGK_NOTICE_EXISTS":
      return "office.sgk_notices.api_exists";
    case "VALIDATION_ERROR":
      return "office.sgk_notices.api_invalid";
    case "NOT_FOUND":
      return "office.sgk_notices.api_not_found";
    default:
      return null;
  }
}
