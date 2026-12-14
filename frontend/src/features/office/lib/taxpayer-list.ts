/**
 * Mükellefler listesi (#1167 UX): arama (unvan, VKN/TCKN, kısa ad) ve satır
 * başına bu ayın durumu ("Dikkat ister" süzgeci ve sırası). Saf modül;
 * ekran taxpayers-page.tsx.
 */
import type { AgendaItem } from "./deadline-agenda";
import { SOON_DAYS } from "./today-priorities";

/** Türkçe harfleri ve noktalamayı sadeleştirir: "Gıda A.Ş." → "gida as". */
export function foldTr(s: string): string {
  return s
    .toLocaleLowerCase("tr")
    .replace(/[ıîì]/g, "i")
    .replace(/ğ/g, "g")
    .replace(/[üû]/g, "u")
    .replace(/ş/g, "s")
    .replace(/ö/g, "o")
    .replace(/ç/g, "c")
    .replace(/[âà]/g, "a")
    .replace(/[^\p{L}\p{N}\s]/gu, "")
    .replace(/\s+/g, " ")
    .trim();
}

/**
 * Arama: VKN/TCKN parçası, unvanın içinde geçen metin (Türkçe harf
 * duyarsız), sözcük başları ("atl gid" → Atlas Gıda) ya da kısa ad
 * (baş harfler: "agt" → Atlas Gıda Ticaret).
 */
export function matchesTaxpayer(
  row: { taxpayer_title: string; taxpayer_tax_id: string },
  query: string,
): boolean {
  const raw = query.trim();
  if (!raw) return true;
  if (/^\d+$/.test(raw)) return row.taxpayer_tax_id.includes(raw);
  const q = foldTr(raw);
  if (!q) return true;
  const title = foldTr(row.taxpayer_title);
  if (title.includes(q)) return true;
  const words = title.split(" ");
  const parts = q.split(" ");
  if (
    parts.length > 1 &&
    parts.every((p) => words.some((w) => w.startsWith(p)))
  )
    return true;
  if (parts.length === 1 && q.length >= 2 && q.length <= 6) {
    const initials = words.map((w) => w[0] ?? "").join("");
    if (initials.startsWith(q)) return true;
  }
  return false;
}

/** Satırın bu ayki işleri (sayılar), ekranda kısa çipler. */
export type RowSignals = {
  blockers: number;
  /** Engelleyici dışındaki açık uyarılar. */
  warnings: number;
  changeRequests: number;
  /** İstenmemiş eksik belge. */
  missing: number;
  /** Onay bekleyen öneri (bütün dönemler). */
  review: number;
  unreadable: number;
  failedTransfers: number;
  /** En yakın açık beyan son günü (geçmiş ya da 7 gün içinde). */
  deadline: { kind: string; period: string; daysLeft: number } | null;
};

export type SignalCell = {
  open_blockers: number;
  open_warnings: number;
  open_change_requests: number;
  missing_items: readonly { requested: boolean }[];
};

export function rowSignals(input: {
  cell: SignalCell | undefined;
  review?: number;
  attention?: readonly { kind: string; count: number }[];
  deadlines?: readonly AgendaItem[];
}): RowSignals {
  const c = input.cell;
  const sum = (kind: string) =>
    (input.attention ?? [])
      .filter((a) => a.kind === kind)
      .reduce((n, a) => n + a.count, 0);
  const near = (input.deadlines ?? [])
    .filter(
      (d) =>
        d.status !== "filed" &&
        d.status !== "unknown" &&
        d.daysLeft <= SOON_DAYS,
    )
    .sort((a, b) => a.daysLeft - b.daysLeft)[0];
  return {
    blockers: c?.open_blockers ?? 0,
    warnings: Math.max(0, (c?.open_warnings ?? 0) - (c?.open_blockers ?? 0)),
    changeRequests: c?.open_change_requests ?? 0,
    missing: (c?.missing_items ?? []).filter((i) => !i.requested).length,
    review: input.review ?? 0,
    unreadable: sum("unreadable_receipt"),
    failedTransfers: sum("failed_transfer"),
    deadline: near
      ? { kind: near.kind, period: near.period, daysLeft: near.daysLeft }
      : null,
  };
}

/**
 * "Dikkat ister": bekletilemeyecek bir iş var (son günü geçen ya da yaklaşan
 * beyan, engelleyici uyarı, açık talep, başarısız aktarım, istenmemiş eksik
 * belge, okunamayan fiş). Yalnız onay bekleyen öneri rutin iştir; süzgece
 * girmez, sırayı etkiler.
 */
export function needsAttention(s: RowSignals): boolean {
  return (
    s.deadline !== null ||
    s.blockers > 0 ||
    s.changeRequests > 0 ||
    s.failedTransfers > 0 ||
    s.missing > 0 ||
    s.unreadable > 0
  );
}

/** Sıralama puanı: büyük olan önce (geçen son gün en üstte). */
export function attentionScore(s: RowSignals): number {
  let n = 0;
  if (s.deadline)
    n += s.deadline.daysLeft < 0 ? 10_000 : 5_000 - s.deadline.daysLeft * 100;
  if (s.blockers) n += 4_000 + Math.min(s.blockers, 99);
  if (s.failedTransfers) n += 3_000 + Math.min(s.failedTransfers, 99);
  if (s.changeRequests) n += 2_000;
  if (s.missing) n += 1_000 + Math.min(s.missing, 99);
  if (s.unreadable) n += 500 + Math.min(s.unreadable, 99);
  n += Math.min(s.review, 400);
  return n;
}
