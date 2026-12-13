/**
 * e-Defter beyan takibi (#1167): saf yardımcılar. Durum rengi, eksik
 * parçalar, tarih ve dönem adı; ekranlar ve testler bunları kullanır.
 */
import type { StatusTone } from "@/components/tables";
import type { components } from "@/generated/api";

export type EDefterPeriod = components["schemas"]["LedgerEDefterPeriod"];
export type EDefterStatus = EDefterPeriod["status"];
export type EDefterImportFile = components["schemas"]["LedgerImportFile"];

/** Durumun rengi: tamam yeşil, süresi geçen kırmızı, bekleyen sarı. */
export function statusTone(status: EDefterStatus): StatusTone {
  switch (status) {
    case "complete":
      return "ok";
    case "overdue":
      return "danger";
    case "berat_waiting":
    case "missing":
      return "warn";
    case "open":
      return "info";
    default:
      return "neutral";
  }
}

/**
 * Ofis e-Defter ızgarasındaki dolu ay çipinin rengi (lejantla aynı): tamam
 * yeşil, berat bekleniyor mavi, eksik sarı, süresi geçti kırmızı. Süren ve
 * takip dışı dönemler sade kalır.
 */
export function chipTone(status: EDefterStatus): StatusTone {
  switch (status) {
    case "complete":
      return "ok";
    case "berat_waiting":
      return "info";
    case "missing":
      return "warn";
    case "overdue":
      return "danger";
    default:
      return "neutral";
  }
}

/** Lejantta sırasıyla gösterilen durumlar. */
export const LEGEND_STATUSES = [
  "complete",
  "missing",
  "berat_waiting",
  "overdue",
] as const satisfies readonly EDefterStatus[];

/** Dönem bitti ve tamam değil (eksik sayılır). */
export function isIncomplete(p: Pick<EDefterPeriod, "status">): boolean {
  return (
    p.status === "missing" ||
    p.status === "berat_waiting" ||
    p.status === "overdue"
  );
}

/** Eksik parçalar: yevmiye, yevmiye beratı, kebir beratı (kebir şart değil). */
export function missingParts(
  p: Pick<EDefterPeriod, "yevmiye" | "yevmiye_berat" | "kebir_berat">,
): ("yevmiye" | "yevmiye_berat" | "kebir_berat")[] {
  const out: ("yevmiye" | "yevmiye_berat" | "kebir_berat")[] = [];
  if (!p.yevmiye) out.push("yevmiye");
  if (!p.yevmiye_berat) out.push("yevmiye_berat");
  if (!p.kebir_berat) out.push("kebir_berat");
  return out;
}

/** "2026-05-14" → "14.05.2026"; boşsa tire. */
export function dayLabel(day: string | null | undefined): string {
  if (!day || !/^\d{4}-\d{2}-\d{2}$/.test(day)) return "—";
  const [y, m, d] = day.split("-");
  return `${d}.${m}.${y}`;
}

/** İki gün arası takvim günü (b − a); "YYYY-MM-DD". */
export function daysBetween(a: string, b: string): number {
  const pa = Date.parse(`${a}T00:00:00Z`);
  const pb = Date.parse(`${b}T00:00:00Z`);
  return Math.round((pb - pa) / 86_400_000);
}

/** Kısa dönem adı: aylıkta "Oca", 3 aylıkta "1. Ç". */
export function shortPeriod(
  period: string,
  quarterly: boolean,
  locale: string,
): string {
  const [y, m] = period.split("-").map(Number);
  if (quarterly) return `${Math.ceil(m / 3)}. Ç`;
  return new Intl.DateTimeFormat(locale === "tr" ? "tr-TR" : "en-GB", {
    month: "short",
    timeZone: "UTC",
  }).format(new Date(Date.UTC(y, m - 1, 1)));
}

/** İçe aktarma sonucunun özeti: eklenen, önceden var olan, reddedilen. */
export function importCounts(files: EDefterImportFile[]) {
  return {
    created: files.filter((f) => f.status === "created").length,
    replayed: files.filter((f) => f.status === "replayed").length,
    rejected: files.filter((f) => f.status === "rejected").length,
  };
}

/** Seçilebilecek yıllar: bu yıl ve önceki dokuz yıl (saklama süresi 10 yıl). */
export function yearOptions(current: number, retention = 10): number[] {
  return Array.from({ length: retention }, (_, i) => current - i);
}
