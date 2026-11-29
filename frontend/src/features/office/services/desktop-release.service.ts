/**
 * Masaüstü ajanı indirme bağlantıları (Oğuz'un demo geri bildirimi).
 *
 * Paketleri `.github/workflows/desktop-release.yml` `desktop-vX.Y.Z` GitHub
 * Release'ine yükler. Depo herkese açık olduğundan sürüm listesi ve paketler
 * oturumsuz okunur; tarayıcı GitHub API'sini doğrudan çağırır (CSP yalnızca
 * frame-ancestors / base-uri kısıtlar, connect-src yok: next.config.ts).
 */
export const DESKTOP_RELEASES_API =
  "https://api.github.com/repos/HakanAplikasyonu/hakan-app-go/releases?per_page=100";

export const DESKTOP_RELEASES_PAGE =
  "https://github.com/HakanAplikasyonu/hakan-app-go/releases";

type GithubAsset = { name: string; browser_download_url: string; size?: number };

export type GithubRelease = {
  tag_name: string;
  name?: string | null;
  draft?: boolean;
  prerelease?: boolean;
  published_at?: string | null;
  html_url?: string;
  assets?: GithubAsset[];
};

export type DesktopDownload = { name: string; url: string; size?: number };

export type DesktopRelease = {
  tag: string;
  version: string;
  publishedAt?: string;
  pageUrl: string;
  prerelease: boolean;
  mac?: DesktopDownload;
  windows?: DesktopDownload;
  /** En yeni sürüm ön sürümse, varsa en yeni kararlı sürüm. */
  stable?: DesktopRelease;
};

const TAG_PREFIX = "desktop-v";

function pickAsset(
  assets: GithubAsset[],
  ...exts: string[]
): DesktopDownload | undefined {
  for (const ext of exts) {
    const a = assets.find((x) => x.name.toLowerCase().endsWith(ext));
    if (a) return { name: a.name, url: a.browser_download_url, size: a.size };
  }
  return undefined;
}

type SemVer = { core: number[]; pre: (number | string)[] };

/** "0.1.0-beta.10" → { core: [0,1,0], pre: ["beta", 10] }; geçersizse null. */
export function parseSemver(version: string): SemVer | null {
  const m = /^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$/.exec(
    version.trim(),
  );
  if (!m) return null;
  return {
    core: [Number(m[1]), Number(m[2]), Number(m[3])],
    pre: m[4]
      ? m[4].split(".").map((p) => (/^\d+$/.test(p) ? Number(p) : p))
      : [],
  };
}

/**
 * SemVer 2.0 sıralaması: b > a ise pozitif. Dizgi sıralaması "beta.10"u
 * "beta.8"in önüne koyar; ön sürüm parçaları sayıysa sayı olarak karşılaştırılır.
 * Ön sürüm, aynı çekirdeğin kararlı sürümünden eskidir (1.0.0-beta.9 < 1.0.0).
 */
export function compareSemver(a: string, b: string): number {
  const x = parseSemver(a);
  const y = parseSemver(b);
  if (!x || !y) return (x ? -1 : 0) - (y ? -1 : 0);
  for (let i = 0; i < 3; i++) {
    if (x.core[i] !== y.core[i]) return y.core[i] - x.core[i];
  }
  if (!x.pre.length || !y.pre.length) return x.pre.length - y.pre.length;
  for (let i = 0; i < Math.max(x.pre.length, y.pre.length); i++) {
    const p = x.pre[i];
    const q = y.pre[i];
    if (p === undefined) return 1;
    if (q === undefined) return -1;
    if (p === q) continue;
    if (typeof p === "number" && typeof q === "number") return q - p;
    if (typeof p === "number") return 1;
    if (typeof q === "number") return -1;
    return p < q ? 1 : -1;
  }
  return 0;
}

/**
 * En yeni `desktop-v*` sürümünü SemVer'e göre seçer (yayın tarihine ya da
 * etiket dizgisine göre değil). Taslak, sürümü okunamayan ve paketi olmayan
 * sürüm atlanır. Seçilen bir ön sürümse ve daha eski bir kararlı sürüm varsa
 * o da `stable` olarak döner (panel ikincil bağlantı gösterir).
 */
export function pickDesktopRelease(
  releases: GithubRelease[],
): DesktopRelease | null {
  const candidates = releases
    .filter((r) => r.tag_name?.startsWith(TAG_PREFIX) && !r.draft)
    .map((r) => {
      const assets = r.assets ?? [];
      const version = r.tag_name.slice(TAG_PREFIX.length);
      return {
        tag: r.tag_name,
        version,
        publishedAt: r.published_at ?? undefined,
        pageUrl: r.html_url ?? DESKTOP_RELEASES_PAGE,
        prerelease: Boolean(r.prerelease) || version.includes("-"),
        mac: pickAsset(assets, ".dmg"),
        // .msi kurumsal kurulum için; yoksa NSIS kurucusu (-setup.exe).
        windows: pickAsset(assets, ".msi", ".exe"),
      } satisfies DesktopRelease;
    })
    .filter((r) => parseSemver(r.version) && (r.mac || r.windows))
    .sort((a, b) => compareSemver(a.version, b.version));
  const latest = candidates[0];
  if (!latest) return null;
  const stable = latest.prerelease
    ? candidates.find((r) => !r.prerelease)
    : undefined;
  return stable ? { ...latest, stable } : latest;
}

/**
 * Sürüm listesini her seferinde GitHub'dan taze alır: tarayıcının HTTP
 * önbelleği (GitHub `max-age=60`) atlanır. Hata (oran sınırı 403/429, ağ)
 * sessizce eski bir bağlantıya düşmez; panel açık hata ve "Yeniden dene"
 * gösterir.
 */
export async function fetchLatestDesktopRelease(): Promise<DesktopRelease | null> {
  const res = await fetch(DESKTOP_RELEASES_API, {
    headers: { Accept: "application/vnd.github+json" },
    cache: "no-store",
  });
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`GitHub ${res.status}`);
  const data = (await res.json()) as unknown;
  return Array.isArray(data) ? pickDesktopRelease(data as GithubRelease[]) : null;
}
