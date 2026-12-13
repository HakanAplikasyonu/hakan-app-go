/**
 * Hazır hesap listesi (#1167 UX): kod seçici açılınca aramadan önce
 * kaydın türüne uyan hesaplar ana hesaba göre gruplu gelir (masrafta 7xx
 * gider hesapları, alışta 15x / 25x / 7xx, satışta 60x); üstte önerilen
 * kod ve bu mükellefte son kullanılanlar. Arama yine çalışır, ama gerekmez.
 * Saf mantık; liste review-code-picker.tsx.
 */
import type { PreviewKind } from "./luca-preview";

export type QuickAccount = { code: string; name: string; is_leaf: boolean };

export type QuickGroup = {
  /** Ana hesap (ilk üç hane). */
  main: string;
  /** Ana hesabın adı (planda yoksa boş). */
  title: string;
  items: QuickAccount[];
};

/** Türün hazır listesi hangi kodlarla başlar (boş = yalnız son kullanılanlar). */
export const QUICK_PREFIXES: Record<PreviewKind, readonly string[]> = {
  expense: ["7"],
  purchase_invoice: ["15", "25", "7"],
  sales_invoice: ["60"],
  z_report: ["60"],
  bank: [],
  other: [],
};

/**
 * Planın hesaplarından hazır gruplar: yalnız seçilebilir (alt hesabı
 * olmayan) hesaplar, ana hesaba göre, kod sırasıyla. Ana hesabın kendisi
 * grubun başlığıdır; alt hesabı yoksa kendisi seçilir.
 */
export function quickGroups(
  accounts: readonly QuickAccount[],
  prefixes: readonly string[],
): QuickGroup[] {
  const names = new Map(accounts.map((a) => [a.code, a.name]));
  const by = new Map<string, QuickAccount[]>();
  const seen = new Set<string>();
  for (const a of [...accounts].sort((x, y) => x.code.localeCompare(y.code))) {
    if (!a.is_leaf || seen.has(a.code)) continue;
    if (!prefixes.some((p) => a.code.startsWith(p))) continue;
    seen.add(a.code);
    const main = a.code.slice(0, 3);
    const list = by.get(main) ?? [];
    list.push(a);
    by.set(main, list);
  }
  return [...by.entries()].map(([main, items]) => ({
    main,
    title: names.get(main) ?? "",
    items,
  }));
}

const KEY = (engagement: string) => `hakan.recent-codes.${engagement}`;
const MAX_RECENT = 6;

type Store = Pick<Storage, "getItem" | "setItem">;

function store(): Store | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}

/** Bu mükellefte son seçilen kodlar (en yeni başta). */
export function recentCodes(
  engagement: string | undefined,
  s: Store | null = store(),
): { code: string; name: string }[] {
  if (!engagement || !s) return [];
  try {
    const v = JSON.parse(s.getItem(KEY(engagement)) ?? "[]") as unknown;
    if (!Array.isArray(v)) return [];
    return v
      .filter(
        (x): x is { code: string; name?: string } =>
          !!x && typeof (x as { code?: unknown }).code === "string",
      )
      .map((x) => ({ code: x.code, name: x.name ?? "" }))
      .slice(0, MAX_RECENT);
  } catch {
    return [];
  }
}

/** Seçilen kodu son kullanılanların başına yazar. */
export function rememberCode(
  engagement: string | undefined,
  code: string,
  name = "",
  s: Store | null = store(),
) {
  if (!engagement || !s || !code) return;
  const prev = recentCodes(engagement, s).filter((x) => x.code !== code);
  try {
    s.setItem(
      KEY(engagement),
      JSON.stringify([{ code, name }, ...prev].slice(0, MAX_RECENT)),
    );
  } catch {
    // Dolu ya da kapalı depo: son kullanılanlar tutulmaz.
  }
}
