/**
 * Bildirim adreslerini ve derin bağlantıları uygulama ekranlarına eşler (#241).
 * Kalıp: mobile/src/core/push/links.ts (#201); ofis paneli yollarına uyarlandı.
 *
 * Backend bildirimin web yolunu push `data.url` içinde gönderir. Ofis paneli
 * `/t/{ofis-slug}/...` altındadır:
 *   /t/{slug}                                   → /           (ofis)
 *   /t/{slug}/engagements/{eng}?task={uuid}     → /tasks/{uuid}?engagement={eng}
 *   /t/{slug}/engagements/{eng}                 → /clients/{eng}
 *   /t/{slug}/warnings[?engagement={eng}]       → /warnings
 *   /t/{slug}/review                            → /review
 *   /t/{slug}/review?view=inbox                 → /gelen-kutusu
 *   /t/{slug}/engagements/{eng}/review?view=inbox[&period=] → /kayitlar/{eng} (mükellef fişi, #780 / #1167)
 *   /t/{slug}/engagements/{eng}/expenses        → /kayitlar/{eng} (okunamayan fiş)
 *   /t/{slug}/engagements/{eng}/trial-balance   → /belgeler/{eng}?tab=mizan (Luca'dan mizan)
 *   /t/{slug}/engagements/{eng}/payroll         → /belgeler/{eng}?tab=payroll (Luca'dan bordro)
 *   /t/{slug}/sgk-borcu-yoktur/{task}?engagement={eng} → /sgk/{task}?engagement={eng}
 * Aynı yollar evrensel bağlantı olarak (`https://{alan}/t/...`), kısa biçimler
 * uygulamanın şemasıyla gelir: `hakanofis://warnings`, `hakanofis://review`,
 * `hakanofis://clients/{eng}`, `hakanofis://tasks/{uuid}?engagement={eng}`.
 *
 * Saf modül: React Native içe aktarmaz, node --test ile sınanır.
 */

export type LinkTarget = { route: string; params?: Record<string, string>; office?: string };

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const SLUG = /^[a-z0-9][a-z0-9-]{0,63}$/i;

type Parsed = { parts: string[]; query: URLSearchParams };

function parse(input: string): Parsed | null {
  let s = input.trim();
  if (!s) return null;
  const scheme = /^([a-z][a-z0-9+.-]*):\/\/(.*)$/i.exec(s);
  if (scheme) {
    const proto = scheme[1].toLowerCase();
    const rest = scheme[2];
    if (proto === 'http' || proto === 'https') {
      const slash = rest.indexOf('/');
      s = slash < 0 ? '/' : rest.slice(slash);
    } else {
      // hakanofis://warnings → ilk parça host; hakanofis:///warnings da olur.
      s = '/' + rest;
    }
  }
  const [pathAndQuery] = s.split('#');
  const q = pathAndQuery.indexOf('?');
  const path = q < 0 ? pathAndQuery : pathAndQuery.slice(0, q);
  const query = new URLSearchParams(q < 0 ? '' : pathAndQuery.slice(q + 1));
  const parts = path
    .split('/')
    .filter(Boolean)
    .map((p) => {
      try {
        return decodeURIComponent(p);
      } catch {
        return '';
      }
    });
  if (parts.some((p) => p === '')) return null;
  return { parts, query };
}

const lower = (s: string) => s.toLowerCase();

function app(parts: string[], query: URLSearchParams): Omit<LinkTarget, 'office'> | null {
  const [head, id, ...rest] = parts;
  const engagement = query.get('engagement');
  // #780 Senaryo B: mükellef fişi bildirimi mükellefin gelen kutusuna
  // (/engagements/{eng}/review?view=inbox) ya da okunamayan fişler için
  // Masraflar'a (/engagements/{eng}/expenses) gider.
  if (head === 'engagements' && id && UUID.test(id) && rest.length === 1) {
    // Mobil denetim (#1167): mükellef fişi bildirimi o mükellefin ayın
    // kayıtlarını açar (yeni fiş "Yeni" işaretli başta; okunamayan fişler
    // listenin üstünde). Dönem verilmişse o ay.
    if ((rest[0] === 'review' && query.get('view') === 'inbox') || rest[0] === 'expenses') {
      const period = query.get('period');
      const params: Record<string, string> = { engagement: lower(id) };
      if (period && /^\d{4}-(0[1-9]|1[0-2])$/.test(period)) params.period = period;
      return { route: '/kayitlar/[engagement]', params };
    }
    if (rest[0] === 'review') return { route: '/clients/[engagement]', params: { engagement: lower(id) } };
    // Luca'dan mizan / bordro çekme bildirimi (sözleşme 1.6): mükellefin
    // Belgeler ekranında mizan ya da bordro sekmesi.
    if (rest[0] === 'trial-balance') return { route: '/belgeler/[engagement]', params: { engagement: lower(id), tab: 'mizan' } };
    if (rest[0] === 'payroll') return { route: '/belgeler/[engagement]', params: { engagement: lower(id), tab: 'payroll' } };
    // Dönem dışı fatura bildirimi (invoices/office/late_notice.go):
    // /engagements/{eng}/documents?belge={fatura}.
    const belge = query.get('belge');
    if (rest[0] === 'documents' && belge && UUID.test(belge)) {
      return { route: '/belge/[uuid]', params: { uuid: lower(belge), engagement: lower(id), kind: 'invoices' } };
    }
    // KDV izleme (vatforecast/watch) ve diğer mükellef sayfaları: mükellefin ekranı.
    if (rest[0] === 'report' || rest[0] === 'documents') return { route: '/clients/[engagement]', params: { engagement: lower(id) } };
    return null;
  }
  if (rest.length > 0) return null;
  switch (head) {
    case undefined:
      return { route: '/' };
    case 'warnings':
      if (id !== undefined) return null;
      return engagement && UUID.test(engagement) ? { route: '/warnings', params: { engagement: lower(engagement) } } : { route: '/warnings' };
    case 'review':
      if (id !== undefined) return null;
      return query.get('view') === 'inbox' ? { route: '/gelen-kutusu' } : { route: '/review' };
    case 'clients':
    case 'taxpayers':
      if (id === undefined) return { route: '/clients' };
      return UUID.test(id) ? { route: '/clients/[engagement]', params: { engagement: lower(id) } } : null;
    case 'engagements': {
      if (id === undefined || !UUID.test(id)) return null;
      const task = query.get('task');
      if (task && UUID.test(task)) return { route: '/tasks/[uuid]', params: { uuid: lower(task), engagement: lower(id) } };
      return { route: '/clients/[engagement]', params: { engagement: lower(id) } };
    }
    case 'sgk-borcu-yoktur':
      // SGK e-Borcu Yoktur görevi: güvenlik kodu ve belge (sözleşme 1.7).
      if (id === undefined || !UUID.test(id)) return null;
      return engagement && UUID.test(engagement)
        ? { route: '/sgk/[uuid]', params: { uuid: lower(id), engagement: lower(engagement) } }
        : { route: '/sgk/[uuid]', params: { uuid: lower(id) } };
    // Ofis raporları (vatforecast/reportrules) ve e-Tebligat: uygulamada ayrı
    // ekranı yok; pano açılır.
    case 'reports':
    case 'official-notices':
      return id === undefined ? { route: '/' } : null;
    case 'tasks':
      if (id === undefined || !UUID.test(id) || !engagement || !UUID.test(engagement)) return null;
      return { route: '/tasks/[uuid]', params: { uuid: lower(id), engagement: lower(engagement) } };
    default:
      return null;
  }
}

/**
 * Bildirim adresini ya da derin bağlantıyı ekrana eşler; uygulamada karşılığı
 * olmayan bağlantı için null (çağıran olduğu yerde kalır).
 */
export function resolveLink(input: string | null | undefined): LinkTarget | null {
  if (typeof input !== 'string') return null;
  const p = parse(input);
  if (!p) return null;
  if (p.parts.length === 0) return input.trim() ? { route: '/' } : null;
  if (p.parts[0] === 't') {
    const office = p.parts[1];
    if (office === undefined) return { route: '/' };
    if (!SLUG.test(office)) return null;
    const target = app(p.parts.slice(2), p.query);
    return target ? { ...target, office: lower(office) } : null;
  }
  return app(p.parts, p.query);
}

/** Push verisindeki `url` (data.url); ortak pakette (@hakan/mobile-core, #295). */
export { notificationUrl } from '@hakan/mobile-core/push/data';

/** expo-router yolu: `/tasks/[uuid]` + params → `/tasks/x?engagement=y`. */
export function hrefOf(t: Pick<LinkTarget, 'route' | 'params'>): string {
  let path = t.route;
  const rest = new URLSearchParams();
  for (const [k, v] of Object.entries(t.params ?? {})) {
    if (path.includes(`[${k}]`)) path = path.replace(`[${k}]`, encodeURIComponent(v));
    else rest.set(k, v);
  }
  const qs = rest.toString();
  return qs ? `${path}?${qs}` : path;
}

/**
 * +native-intent için: bilinen bağlantı uygulama yoluna dönüşür, bilinmeyen
 * bağlantı "bulunamadı" yerine ana sayfayı açar. Ofis değiştirme yalnızca
 * bildirime dokununca yapılır (use-notification-routing).
 */
export function systemPath(path: string): string {
  const t = resolveLink(path);
  return t ? hrefOf(t) : '/';
}
