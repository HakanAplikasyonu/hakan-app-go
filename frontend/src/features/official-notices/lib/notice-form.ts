import type { StatusTone } from "@/components/tables";

/**
 * e-Tebligat kaydı (#955): form denetimi, gönderilecek gövde ve kalan gün
 * gösterimi. Tebliğ günü sunucuda da aynı kuralla hesaplanır (iletildiği
 * günden sonraki beşinci gün, VUK 107/A); burada yalnız formda gösterilir.
 */

export const SERVICE_DAYS = 5;
export const MAX_INSTITUTION = 200;
export const MAX_SUBJECT = 300;
export const MAX_NOTE = 2000;
export const MAX_FILE_BYTES = 20 * 1024 * 1024;
export const FILE_ACCEPT =
  "application/pdf,image/jpeg,image/png,image/webp,image/heic";

const DAY_PATTERN = /^\d{4}-\d{2}-\d{2}$/;

/** yyyy-MM-dd + takvim günü; geçersiz girdi için "". */
export function addDays(day: string, days: number): string {
  if (!DAY_PATTERN.test(day)) return "";
  const d = new Date(`${day}T00:00:00Z`);
  if (Number.isNaN(d.getTime())) return "";
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** Tebliğ edilmiş sayılan gün. */
export function servedOn(deliveredOn: string): string {
  return addDays(deliveredOn, SERVICE_DAYS);
}

/** Yazıdaki süre (gün) → son gün; tam sayı değilse ya da sınır dışıysa "". */
export function dueFromDays(deliveredOn: string, days: string): string {
  const n = Number(days);
  if (!days.trim() || !Number.isInteger(n) || n < 1 || n > 365) return "";
  return addDays(servedOn(deliveredOn), n);
}

/** Europe/Istanbul takvim günü, yyyy-MM-dd. */
export function todayIstanbul(now: Date = new Date()): string {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Europe/Istanbul",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(now);
}

export type NoticeForm = {
  institution: string;
  subject: string;
  delivered_on: string;
  due_on: string;
  note: string;
};

/** Formun hata anahtarı, yoksa null. */
export function noticeFormError(f: NoticeForm, today: string): string | null {
  if (!f.institution.trim()) return "notices.error_institution";
  if (!f.subject.trim()) return "notices.error_subject";
  if (!f.delivered_on) return "notices.error_delivered_on";
  if (f.delivered_on > today) return "notices.error_future";
  if (f.due_on && f.due_on < f.delivered_on) return "notices.error_due_on";
  return null;
}

/** Gövde: boş son gün "" olarak gider, düzeltmede son günü kaldırır. */
export function noticeBody(f: NoticeForm) {
  return {
    institution: f.institution.trim(),
    subject: f.subject.trim(),
    delivered_on: f.delivered_on,
    due_on: f.due_on,
    note: f.note.trim(),
  };
}

export type NoticeStatus = {
  tone: StatusTone;
  key: string;
  count?: number;
};

/** Satırdaki durum: kapandı, son gün yok, N gün kaldı, bugün, geçti. */
export function noticeStatus(n: {
  closed_at?: string | null;
  days_left: number | null;
}): NoticeStatus {
  if (n.closed_at) return { tone: "ok", key: "notices.status_closed" };
  const left = n.days_left;
  if (left === null) return { tone: "neutral", key: "notices.status_no_due" };
  if (left < 0)
    return { tone: "danger", key: "notices.status_late", count: -left };
  if (left === 0) return { tone: "danger", key: "notices.status_today" };
  return {
    tone: left <= 3 ? "danger" : left <= 7 ? "warn" : "info",
    key: "notices.status_left",
    count: left,
  };
}

/** Uç hata kodu → metin anahtarı; bilinmeyen kodda null. */
export function noticeApiErrorKey(code: string | undefined): string | null {
  switch (code) {
    case "OFFICIAL_NOTICES_OFF":
      return "notices.api_off";
    case "VALIDATION_ERROR":
      return "notices.api_invalid";
    case "UPLOAD_TOO_LARGE":
      return "notices.error_file_size";
    case "UNSUPPORTED_FILE":
      return "notices.error_file_type";
    case "FILE_EMPTY":
      return "notices.error_file_empty";
    case "NOT_FOUND":
      return "notices.api_not_found";
    default:
      return null;
  }
}
