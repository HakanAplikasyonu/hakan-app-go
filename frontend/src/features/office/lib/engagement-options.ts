/** An active engagement with its taxpayer's identity, for pickers. */
export type EngagementOption = {
  engagement: string;
  title: string;
  taxId: string;
};

/**
 * Seçicide görünen ad: unvan, yoksa VKN. İkisi de henüz gelmediyse ham uuid
 * değil, bekleme işareti.
 */
export function engagementLabel(o: EngagementOption): string {
  return o.title || o.taxId || "…";
}

/**
 * Seçicinin sırası: unvana göre (Türkçe); adı henüz bilinmeyenler sonda.
 * Varsayılan mükellef de bu sıranın ilki (listede ilk görünen).
 */
export function sortEngagementOptions(
  options: readonly EngagementOption[],
): EngagementOption[] {
  return [...options].sort((a, b) => {
    const ka = a.title || a.taxId;
    const kb = b.title || b.taxId;
    if (!ka !== !kb) return ka ? -1 : 1;
    return (
      ka.localeCompare(kb, "tr") || a.engagement.localeCompare(b.engagement)
    );
  });
}

/**
 * Seçili mükellef: adresteki (ya da sabit) mükellef; adreste yoksa tercih
 * edilen, o da yoksa sıralı listenin ilki (adresteki mükellef listede
 * yoksa da ilki).
 */
export function pickEngagement(
  sorted: readonly EngagementOption[],
  wanted: string,
  preferred?: string | null,
): EngagementOption | null {
  const find = (id: string | null | undefined) =>
    id ? sorted.find((o) => o.engagement === id) : undefined;
  return (wanted ? find(wanted) : find(preferred)) ?? sorted[0] ?? null;
}
