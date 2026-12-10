/**
 * Mükellef sayfasının açılmış sekmeleri (Luca'nın açık sayfalar şeridi gibi):
 * "Diğer" menüsünden seçilen sekme çubukta gerçek bir sekme olarak kalır,
 * "×" ile kapanır. Liste kullanıcı başına tarayıcıda (localStorage) saklanır;
 * sekme kimliği mükellefin kök yolundan sonraki parçadır (`ledgers`), yani
 * açılan sekme bütün mükelleflerde açık görünür. Saf fonksiyonlar, birim
 * testli.
 */

/** Çubukta aynı anda açık kalabilecek "Diğer" sekmesi sayısı. */
export const PINNED_TABS_MAX = 6;

const KEY_PREFIX = "hakan.engagement-pinned-tabs";

/** Kullanıcının saklama anahtarı; oturum yoksa ortak anahtar. */
export function pinnedTabsKey(user: string | null | undefined): string {
  return user ? `${KEY_PREFIX}.${user}` : KEY_PREFIX;
}

/** Sekmenin kimliği: mükellefin genel bakış yolundan sonraki parça. */
export function tabId(overviewHref: string, href: string): string {
  const base = (overviewHref.split("?")[0] ?? "").replace(/\/+$/, "");
  const path = (href.split("?")[0] ?? "").replace(/\/+$/, "");
  return path.startsWith(`${base}/`) ? path.slice(base.length + 1) : path;
}

/** Bozuk, yinelenen ya da fazla kaydı ayıklar. */
export function normalizePinned(
  value: unknown,
  max: number = PINNED_TABS_MAX,
): string[] {
  if (!Array.isArray(value)) return [];
  const out: string[] = [];
  for (const x of value) {
    if (typeof x === "string" && x && !out.includes(x)) out.push(x);
  }
  // En yeniler kalır: fazlası baştan (en eski) düşer.
  return out.slice(Math.max(0, out.length - max));
}

/**
 * Sekmeyi açar. Zaten açıksa yeri değişmez; yeni sekme sona eklenir, sınır
 * aşılırsa en eski açılan kapanır.
 */
export function pinTab(
  list: readonly string[],
  id: string,
  max: number = PINNED_TABS_MAX,
): string[] {
  if (list.includes(id)) return [...list];
  return normalizePinned([...list, id], max);
}

/** Sekmeyi kapatır. */
export function unpinTab(list: readonly string[], id: string): string[] {
  return list.filter((x) => x !== id);
}

type StorageLike = Pick<Storage, "getItem" | "setItem">;

export function readPinned(
  storage: StorageLike | null | undefined,
  user: string | null | undefined,
): string[] {
  if (!storage) return [];
  try {
    const raw = storage.getItem(pinnedTabsKey(user));
    return raw ? normalizePinned(JSON.parse(raw)) : [];
  } catch {
    return [];
  }
}

export function writePinned(
  storage: StorageLike | null | undefined,
  user: string | null | undefined,
  list: readonly string[],
): void {
  if (!storage) return;
  try {
    storage.setItem(pinnedTabsKey(user), JSON.stringify(normalizePinned(list)));
  } catch {
    // Dolu ya da kapalı depolama: sekmeler yalnız bu oturumda açık kalır.
  }
}

/**
 * Kapatılan sekmeden sonra gidilecek yer: soldaki açık sekme, yoksa
 * sağdaki, o da yoksa `null` (genel bakış).
 */
export function neighborAfterClose(
  list: readonly string[],
  id: string,
): string | null {
  const i = list.indexOf(id);
  if (i < 0) return null;
  return list[i - 1] ?? list[i + 1] ?? null;
}

/** Türkçe büyük/küçük harf ve aksan duyarsız biçim (İ/ı, ş/s, ç/c …). */
function fold(s: string): string {
  return s
    .toLocaleLowerCase("tr-TR")
    .replace(/ı/g, "i")
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .trim();
}

/** Menüde yazarak süzme: etiket aranan metni içeriyorsa eşleşir. */
export function matchesTab(label: string, search: string): boolean {
  const q = fold(search);
  return !q || fold(label).includes(q);
}
