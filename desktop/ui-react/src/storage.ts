// Yalnızca bu bilgisayarda duran küçük kayıtlar. Anahtarlar eski arayüzle
// aynıdır; depo kapalıysa uygulama varsayılanla çalışır.
export function readStore<T>(key: string, fallback: T): T {
  try {
    const v = localStorage.getItem(key);
    return v === null ? fallback : (JSON.parse(v) as T);
  } catch {
    return fallback;
  }
}

export function writeStore(key: string, value: unknown) {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Depo kapalı.
  }
}

// Eski sürümün kayıt adları; yalnız bir kez okunur.
const LEGACY_KEYS: [old: string, current: string][] = [
  ['hakan.dil', 'hakan.language'],
  ['hakan.palet', 'hakan.palette'],
  ['hakan.kip', 'hakan.mode'],
  ['hakan.gecmis', 'hakan.history'],
  ['hakan.indirilenler', 'hakan.downloads'],
  ['hakan.yoksay', 'hakan.ignored'],
  ['hakan.yukleme', 'hakan.upload'],
  ['hakan.kurulum.atlandi', 'hakan.setup.skipped'],
];

/** Eski sürümden kalan tercihleri yeni adlarına taşır. */
export function adoptLegacyStore() {
  try {
    for (const [old, current] of LEGACY_KEYS) {
      const v = localStorage.getItem(old);
      if (v === null) continue;
      if (localStorage.getItem(current) === null) localStorage.setItem(current, v);
      localStorage.removeItem(old);
    }
  } catch {
    // Depo kapalı.
  }
}
