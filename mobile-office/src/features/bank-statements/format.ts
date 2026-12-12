/**
 * Kontrol bekleyen banka ekstreleri (#1167): WhatsApp'tan gelen, bakiyesi
 * tutmadığı, bakiye bilgisi olmadığı ya da hesabı bulunamadığı için
 * aktarılmayan ekstreler. Mobilde yalnız sayı ve neden görünür; kontrol
 * web'de Banka sayfasında yapılır. Saf modül, node --test ile sınanır.
 */

export type StatementReviewLike = { status: string; reason: string };

/** Web'deki "bank.review.reason_*" metinleri. */
export const reasonText: Record<string, string> = {
  BALANCE_BREAK: 'Bakiye tutmuyor',
  NO_BALANCE: 'Bakiye bilgisi yok',
  ROW_ERRORS: 'Okunamayan satır var',
  NO_ACCOUNT: 'Hesap bulunamadı',
  UNREADABLE: 'Fotoğraf okunamadı',
};

export const REVIEW_HINT = "Kontrolü web'de Banka sayfasından yapın.";

/** Bekleyenler (liste zaten bekleyenleri verir; durum yine de süzülür). */
export function pendingReviews<T extends StatementReviewLike>(items: readonly T[]): T[] {
  return items.filter((r) => r.status === 'pending');
}

/** "2 banka ekstresi kontrol bekliyor"; hiç yoksa boş. */
export function reviewTitle(count: number): string {
  return count > 0 ? `${count} banka ekstresi kontrol bekliyor` : '';
}

/** Nedenler, sayılarıyla ve sabit sırada: "Bakiye tutmuyor (2) · Hesap bulunamadı". */
export function reasonSummary(items: readonly StatementReviewLike[]): string {
  const counts = new Map<string, number>();
  for (const r of items) counts.set(r.reason, (counts.get(r.reason) ?? 0) + 1);
  const order = Object.keys(reasonText);
  const rank = (reason: string) => {
    const i = order.indexOf(reason);
    return i < 0 ? order.length : i;
  };
  return [...counts.entries()]
    .sort(([a], [b]) => rank(a) - rank(b))
    .map(([reason, n]) => `${reasonText[reason] ?? 'Kontrol gerekiyor'}${n > 1 ? ` (${n})` : ''}`)
    .join(' · ');
}
