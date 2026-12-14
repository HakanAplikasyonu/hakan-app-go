/**
 * Ana sayfanın "Bugün olanlar" akışı (#1167 UX): art arda gelen aynı
 * olaylar (aynı mükellef, aynı tür, aynı sonuç) tek satırda toplanır:
 * "Atlas Gıda için 6 e-Fatura yüklendi · 02:51". Satırın saati en yeni
 * olayınki; bağlantısı da onun yeri. Saf modül.
 */

export type FeedUpload = {
  kind: "receipt" | "invoice" | "document";
  uuid: string;
  engagement_uuid: string;
  taxpayer_title: string;
  status: string;
  task_uuid: string | null;
  created_at: string;
};

export type FeedGroup<U extends FeedUpload = FeedUpload> = {
  /** Gruptaki en yeni olay (saat ve bağlantı ondan). */
  latest: U;
  count: number;
  failed: boolean;
};

/** Başarısız sayılan yükleme durumları. */
export function isFailedUpload(status: string): boolean {
  return /fail|error|rejected/i.test(status);
}

/**
 * Yeniden eskiye sıralı olayları (akış bugünün olaylarıdır) aynı mükellef,
 * tür ve sonuçta toplar; grup en yeni olayının yerinde durur. Belge
 * gönderimleri isteğe göre ayrı kalır (her biri başka bir isteği açar).
 */
export function groupFeed<U extends FeedUpload>(
  items: readonly U[],
): FeedGroup<U>[] {
  const out: FeedGroup<U>[] = [];
  const byKey = new Map<string, FeedGroup<U>>();
  for (const u of items) {
    const failed = isFailedUpload(u.status);
    const key = [
      u.engagement_uuid,
      u.kind,
      failed ? "failed" : "ok",
      u.kind === "document" ? (u.task_uuid ?? u.uuid) : "",
    ].join("|");
    const prev = byKey.get(key);
    if (prev) {
      prev.count += 1;
      continue;
    }
    const g = { latest: u, count: 1, failed };
    byKey.set(key, g);
    out.push(g);
  }
  return out;
}
