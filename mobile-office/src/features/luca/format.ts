/**
 * Luca'dan mizan / bordro çekme (luca-ajan-sozlesme 1.6): saf modül, node
 * --test ile sınanır. Görev ofisteki masaüstü Luca yardımcısına gider;
 * yardımcı raporu Luca'dan Excel olarak alır, HAKAN içe aktarır.
 * Metinler Türkçe ve İngilizce (cihaz dili).
 */

export type Lang = 'tr' | 'en';
export type ReportKind = 'luca_trial_balance_export' | 'luca_payroll_export';
/** Ekranda görünen durum: bekliyor / ofis bilgisayarında çalışıyor / tamamlandı / hata. */
export type Phase = 'waiting' | 'running' | 'done' | 'failed';

export type ReportTask = {
  uuid: string;
  kind: string;
  status: string;
  period: string | null;
  period_start: string | null;
  error_code?: string;
  error_message?: string;
  created_at: string;
};

/** Cihaz dil etiketinden ("en-US", "tr-TR") uygulama dili; Türkçe varsayılan. */
export function langOf(tag: string | null | undefined): Lang {
  return typeof tag === 'string' && tag.toLowerCase().startsWith('en') ? 'en' : 'tr';
}

export function isReportKind(kind: string): kind is ReportKind {
  return kind === 'luca_trial_balance_export' || kind === 'luca_payroll_export';
}

/** Sunucu durumu → ekrandaki dört durum. */
export function phaseOf(status: string): Phase {
  switch (status) {
    case 'queued':
      return 'waiting';
    case 'claimed':
    case 'waiting_user':
    case 'running':
      return 'running';
    case 'done':
      return 'done';
    default:
      // failed, partial, needs_check, cancelled
      return 'failed';
  }
}

export const isOpen = (status: string) => phaseOf(status) === 'waiting' || phaseOf(status) === 'running';

const MONTHS: Record<Lang, readonly string[]> = {
  tr: ['Ocak', 'Şubat', 'Mart', 'Nisan', 'Mayıs', 'Haziran', 'Temmuz', 'Ağustos', 'Eylül', 'Ekim', 'Kasım', 'Aralık'],
  en: ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'],
};

const PERIOD = /^(\d{4})-(0[1-9]|1[0-2])$/;

export function monthName(period: string, lang: Lang = 'tr'): string {
  const m = PERIOD.exec(period);
  return m ? MONTHS[lang][Number(m[2]) - 1] : period;
}

export function monthYear(period: string, lang: Lang = 'tr'): string {
  const m = PERIOD.exec(period);
  return m ? `${monthName(period, lang)} ${m[1]}` : period;
}

/** "Ocak–Ekim 2026" (mizan) ya da "Ekim 2026" (bordro, tek ay mizan). */
export function rangeLabel(start: string | null | undefined, end: string, lang: Lang = 'tr'): string {
  if (!start || start === end) return monthYear(end, lang);
  return `${monthName(start, lang)}–${monthYear(end, lang)}`;
}

/** Son `count` ay, yeni önce (bu ay dahil). `now` "YYYY-MM". */
export function lastMonths(now: string, count = 12): string[] {
  const m = PERIOD.exec(now);
  if (!m) return [];
  let y = Number(m[1]);
  let mo = Number(m[2]);
  const out: string[] = [];
  for (let i = 0; i < count; i++) {
    out.push(`${y}-${String(mo).padStart(2, '0')}`);
    mo -= 1;
    if (mo === 0) {
      mo = 12;
      y -= 1;
    }
  }
  return out;
}

/** Mizanın başlangıç ayları: bitiş ayının yılında Ocak'tan bitişe kadar. */
export function startMonths(end: string): string[] {
  const m = PERIOD.exec(end);
  if (!m) return [];
  const out: string[] = [];
  for (let i = 1; i <= Number(m[2]); i++) out.push(`${m[1]}-${String(i).padStart(2, '0')}`);
  return out;
}

/** Bitiş değişince başlangıç aynı yılda ve bitişten sonra olmamalı; değilse Ocak. */
export function clampStart(start: string, end: string): string {
  const m = PERIOD.exec(end);
  if (!m) return start;
  if (!PERIOD.test(start) || start.slice(0, 4) !== m[1] || start > end) return `${m[1]}-01`;
  return start;
}

const TEXT = {
  tr: {
    title: "Luca'dan çek",
    hint: 'İstek ofisteki Luca yardımcısı bilgisayarına gider; yardımcı raporu Luca’dan alıp HAKAN’a aktarır. Luca’da kayıt değiştirilmez.',
    trialBalance: "Luca'dan mizan çek",
    payroll: "Luca'dan bordro çek",
    endMonth: 'Dönem (bitiş ayı)',
    startMonth: 'Başlangıç ayı',
    month: 'Bordro ayı',
    send: 'İsteği gönder',
    cancel: 'Vazgeç',
    waiting: 'Bekliyor',
    running: 'Ofis bilgisayarında çalışıyor',
    done: 'Tamamlandı',
    failed: 'Hata',
    openTrialBalance: 'Mizanı aç',
    openPayroll: 'Bordroyu aç',
    trialBalanceOf: (label: string) => `${label} mizanı`,
    payrollOf: (label: string) => `${label} bordrosu`,
    failedFallback: 'Luca yardımcısı raporu getiremedi.',
    sent: 'İstek ofis bilgisayarına gönderildi.',
  },
  en: {
    title: 'Pull from Luca',
    hint: 'The request goes to the office computer running the Luca helper; it pulls the report from Luca and imports it into HAKAN. Nothing is changed in Luca.',
    trialBalance: 'Pull trial balance from Luca',
    payroll: 'Pull payroll from Luca',
    endMonth: 'Period (last month)',
    startMonth: 'First month',
    month: 'Payroll month',
    send: 'Send request',
    cancel: 'Cancel',
    waiting: 'Waiting',
    running: 'Running on the office computer',
    done: 'Done',
    failed: 'Failed',
    openTrialBalance: 'Open trial balance',
    openPayroll: 'Open payroll',
    trialBalanceOf: (label: string) => `Trial balance ${label}`,
    payrollOf: (label: string) => `Payroll ${label}`,
    failedFallback: 'The Luca helper could not bring the report.',
    sent: 'The request was sent to the office computer.',
  },
} as const;

export type Texts = (typeof TEXT)[Lang];

export function texts(lang: Lang): Texts {
  return TEXT[lang];
}

export function phaseLabel(phase: Phase, lang: Lang = 'tr'): string {
  return TEXT[lang][phase];
}

/** Görevin satır başlığı: "Ocak–Ekim 2026 mizanı", "Ekim 2026 bordrosu". */
export function taskLabel(t: Pick<ReportTask, 'kind' | 'period' | 'period_start'>, lang: Lang = 'tr'): string {
  const label = rangeLabel(t.period_start, t.period ?? '', lang);
  return t.kind === 'luca_payroll_export' ? TEXT[lang].payrollOf(label) : TEXT[lang].trialBalanceOf(label);
}

/** Hata kodlarının metni (sunucu ve yardımcı); bilinmeyen kod için sunucunun Türkçe metni. */
const ERRORS: Record<Lang, Readonly<Record<string, string>>> = {
  tr: {
    HELPER_DISABLED: 'Ofiste Luca yardımcısı kapalı; ofis panelinde Luca yardımcısını açın.',
    CONSENT_REQUIRED: 'Ofis Luca yardımcısına izin vermedi; izni ofis bilgisayarındaki yardımcıdan verin.',
    NO_HELPER_COMPUTER: 'Ofiste Luca yardımcısı çalışan bilgisayar yok.',
    REPORT_OPEN: 'Bu mükellef ve dönem için açık bir Luca görevi var; bitmesini bekleyin.',
    FIRM_NOT_FOUND: 'Mükellefin firması Luca’da bulunamadı.',
    FIRM_MISMATCH: 'Mükellefin firması Luca’da bulunamadı.',
    LOGIN_TIMEOUT: 'Ofis bilgisayarında Luca’ya giriş yapılmadı.',
    SCREEN_CHANGED: 'Luca’nın rapor ekranı tanınmadı; ofis bilgisayarında “Luca ekranlarını tanıt” gerekiyor.',
    DOWNLOAD_TIMEOUT: 'Luca’dan Excel dosyası inmedi.',
    USER_CANCELLED: 'Ofis bilgisayarında işlem durduruldu.',
  },
  en: {
    HELPER_DISABLED: 'The Luca helper is turned off for the office; turn it on in the office panel.',
    CONSENT_REQUIRED: 'The office has not consented to the Luca helper; give consent on the office computer.',
    NO_HELPER_COMPUTER: 'No computer in the office runs the Luca helper.',
    REPORT_OPEN: 'There is already an open Luca task for this client and period; wait for it to finish.',
    FIRM_NOT_FOUND: "The client's company was not found in Luca.",
    FIRM_MISMATCH: "The client's company was not found in Luca.",
    LOGIN_TIMEOUT: 'Nobody signed in to Luca on the office computer.',
    SCREEN_CHANGED: 'The Luca report screen was not recognised; run "Teach Luca screens" on the office computer.',
    DOWNLOAD_TIMEOUT: 'The Excel file did not download from Luca.',
    USER_CANCELLED: 'The task was stopped on the office computer.',
    IMPORT_FAILED: 'The file from Luca could not be imported.',
    REPORT_CONFLICT: 'This file was imported for another client before.',
  },
};

/** Kodun metni; yoksa null (çağıran sunucunun mesajını gösterir). */
export function codeMessage(code: string | null | undefined, lang: Lang = 'tr'): string | null {
  if (!code) return null;
  return Object.hasOwn(ERRORS[lang], code) ? ERRORS[lang][code] : null;
}

/** Biten görevin hata metni: Türkçede sunucunun / yardımcının açıklaması önce gelir. */
export function failureText(t: Pick<ReportTask, 'error_code' | 'error_message'>, lang: Lang = 'tr'): string {
  const msg = t.error_message?.trim();
  if (lang === 'tr' && msg) return msg;
  return codeMessage(t.error_code, lang) ?? msg ?? TEXT[lang].failedFallback;
}

/** Mükellefin en yeni rapor görevi (türe göre); listede yeni önce gelir. */
export function latestOf<T extends ReportTask>(tasks: readonly T[], kind: ReportKind): T | undefined {
  return tasks.filter((t) => t.kind === kind).sort((a, b) => b.created_at.localeCompare(a.created_at))[0];
}
