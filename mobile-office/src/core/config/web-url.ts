/**
 * Ofis panelinin (web) adresi (#1167 mobil): mevzuat paylaşımının herkese açık
 * bağlantısı bu adreste (`/mevzuat/<ofis>/<paylaşım>`). Sıra masaüstü
 * uygulamasıyla aynı (desktop/src-tauri/src/office.rs): açıkça verilen
 * adres (`EXPO_PUBLIC_WEB_URL`) > API adresinin başındaki `api.` → `app.`.
 * Yerel geliştirmede (localhost, emülatörün 10.0.2.2'si) web 3000'dedir.
 * Türetilemezse boş: paylaşım metni bağlantısız gider.
 */
export function resolveWebUrl(explicit: string | undefined, apiUrl: string): string {
  const own = parse(explicit);
  if (own) return own;
  const api = parse(apiUrl);
  if (!api) return '';
  const u = new URL(api);
  if (u.hostname.startsWith('api.')) {
    u.hostname = `app.${u.hostname.slice(4)}`;
    return origin(u);
  }
  if (u.hostname === 'localhost' || u.hostname === '127.0.0.1' || u.hostname === '10.0.2.2') {
    u.port = '3000';
    return origin(u);
  }
  return '';
}

function parse(raw: string | undefined): string {
  const t = raw?.trim();
  if (!t) return '';
  try {
    const u = new URL(t);
    if (u.protocol !== 'https:' && u.protocol !== 'http:') return '';
    return origin(u);
  } catch {
    return '';
  }
}

function origin(u: URL): string {
  return `${u.protocol}//${u.host}`;
}

/** Herkese açık mevzuat sayfası (web: frontend/src/features/brand-kit/lib/share-text.ts). */
export function publicPostUrl(webUrl: string, officeSlug: string, postUuid: string): string {
  if (!webUrl) return '';
  return `${webUrl}/mevzuat/${encodeURIComponent(officeSlug)}/${encodeURIComponent(postUuid)}`;
}
