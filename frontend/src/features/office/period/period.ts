/**
 * Global dönem seçici (#326): ofis panelindeki bütün listeler tek bir muhasebe
 * dönemine (YYYY-MM) göre süzülür. Backend sözleşmesi `period` sorgu
 * parametresi (#333, `periodq`): geçersiz değer 400 INVALID_PERIOD.
 */

/** "Tüm dönemler": listeler süzülmez (`period` gönderilmez). */
export const ALL_PERIODS = "all";

export type PeriodChoice = typeof ALL_PERIODS | string;

const PERIOD_RE = /^(19|20)\d{2}-(0[1-9]|1[0-2])$/;

export function isPeriod(value: unknown): value is string {
  return typeof value === "string" && PERIOD_RE.test(value);
}

/** Ofis saatiyle (Europe/Istanbul) bugünün ayı. */
export function currentPeriod(now = new Date()) {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Europe/Istanbul",
    year: "numeric",
    month: "2-digit",
  }).formatToParts(now);
  const y = parts.find((p) => p.type === "year")?.value ?? "1970";
  const m = parts.find((p) => p.type === "month")?.value ?? "01";
  return `${y}-${m}`;
}

export function shiftPeriod(period: string, months: number) {
  const [y, m] = period.split("-").map(Number);
  const d = new Date(Date.UTC(y, m - 1 + months, 1));
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}`;
}

/** Beyan dönemi: bir önceki ay (beyannamesi bu ay veriliyor). */
export function declarationPeriod(now = new Date()) {
  return shiftPeriod(currentPeriod(now), -1);
}

/**
 * Üst çubuktaki « » düğmeleri (#1167 Faz 5): bir önceki / sonraki dönem.
 * "Tüm dönemler"deyken « beyan dönemini (geçen ay), » bu ayı açar. Bu
 * aydan ileriye gidilmez (seçicide de yok): undefined, düğme pasif.
 */
export function periodStep(
  choice: PeriodChoice,
  delta: -1 | 1,
  now = new Date(),
): string | undefined {
  const head = currentPeriod(now);
  const next = isPeriod(choice)
    ? shiftPeriod(choice, delta)
    : delta < 0
      ? declarationPeriod(now)
      : head;
  return next > head ? undefined : next;
}

/** Seçicide gösterilen dönemler: bu ay ve geriye doğru `count - 1` ay. */
export function recentPeriods(count = 18, now = new Date()) {
  const head = currentPeriod(now);
  return Array.from({ length: count }, (_, i) => shiftPeriod(head, -i));
}

/**
 * Dönemin beyan son günü (YYYY-MM-DD), sunucunun verdiği son günlerden
 * (dönem matrisi `deadlines`; hafta sonu ve resmi tatil iş gününe kayar).
 * Tarih burada hesaplanmaz: liste yoksa ya da dönem içinde değilse null.
 */
export function dueDateOf(
  deadlines:
    | readonly { period: string; kind: string; due_date: string }[]
    | null
    | undefined,
  period: string,
  kind: string,
): string | null {
  return (
    deadlines?.find((d) => d.period === period && d.kind === kind)?.due_date ??
    null
  );
}

/** Bugünün tarihi (YYYY-MM-DD), ofis saatiyle (Europe/Istanbul). */
export function todayInOffice(now = new Date()) {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Europe/Istanbul",
  }).format(now);
}

/**
 * Takvim günü (YYYY-MM-DD) metni: gün saat diliminden bağımsızdır (UTC
 * gece yarısı olarak biçimlenir, tarayıcının saat dilimi kaydırmaz).
 */
export function dayLabel(
  date: string,
  locale: string,
  options: Intl.DateTimeFormatOptions = { day: "numeric", month: "long" },
) {
  return new Intl.DateTimeFormat(locale === "tr" ? "tr-TR" : "en-GB", {
    ...options,
    timeZone: "UTC",
  }).format(new Date(`${date}T00:00:00Z`));
}

/** Bugünden (ofis saati) `date` (YYYY-MM-DD) gününe kalan gün. */
export function daysUntil(date: string, now = new Date()) {
  const today = todayInOffice(now);
  const a = Date.parse(`${today}T00:00:00Z`);
  const b = Date.parse(`${date}T00:00:00Z`);
  return Math.round((b - a) / 86_400_000);
}

/** "2026-10" → "Ekim 2026" (tr-TR). Dönem değilse değer aynen döner. */
export function periodLabel(period: string, locale: string) {
  if (!isPeriod(period)) return period;
  const [y, m] = period.split("-").map(Number);
  return new Intl.DateTimeFormat(locale === "tr" ? "tr-TR" : "en-GB", {
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  }).format(new Date(Date.UTC(y, m - 1, 1)));
}

export function monthName(period: string, locale: string) {
  const [y, m] = period.split("-").map(Number);
  return new Intl.DateTimeFormat(locale === "tr" ? "tr-TR" : "en-GB", {
    month: "long",
    timeZone: "UTC",
  }).format(new Date(Date.UTC(y, m - 1, 1)));
}

/**
 * Dönemle ilgisi olmayan ofis sayfaları (#1167 UX): Mevzuat, Kurumsal kimlik
 * ve Web sitesi. Efor da: süre işin yapıldığı takvim ayına sayılır, beyan
 * dönemine değil; sayfanın kendi ay seçicisi var. Üst çubuk bunlarda dönem
 * seçiciyi göstermez.
 */
const PERIODLESS_PAGES = new Set([
  "mevzuat",
  "kurumsal-kimlik",
  "site",
  "effort",
]);

/** Ofis sayfası dönem seçiciyi kullanıyor mu (`/t/{slug}/{sayfa}/…`). */
export function pageUsesPeriod(pathname: string): boolean {
  const m = /^\/t\/[^/]+\/([^/?#]+)/.exec(pathname);
  return !(m && PERIODLESS_PAGES.has(m[1]));
}
