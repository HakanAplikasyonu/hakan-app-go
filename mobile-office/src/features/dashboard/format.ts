/** Pano metinleri: saf modül, node --test ile sınanır. */
export type UploadKind = 'receipt' | 'invoice' | 'document';

export const uploadKindLabel: Record<UploadKind, string> = {
  receipt: 'Fiş',
  invoice: 'e-Fatura (UBL)',
  document: 'Görev belgesi',
};

/** "14:05" (Europe/Istanbul) — panodaki yüklemeler bugüne ait. */
export function clock(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleTimeString('tr-TR', { hour: '2-digit', minute: '2-digit', timeZone: 'Europe/Istanbul' });
}

/** Sayı rozetleri: 0 → "Yok", 1000+ → "999+". */
export function countLabel(n: number | undefined | null): string {
  if (!n) return 'Yok';
  return n > 999 ? '999+' : String(n);
}

/** Türkiye saatine göre: 05–12 Günaydın, 12–18 İyi günler, 18–22 İyi akşamlar, 22–05 İyi geceler. */
export function greeting(now: Date = new Date()): string {
  const h = Number(new Intl.DateTimeFormat('en-GB', { hour: '2-digit', hourCycle: 'h23', timeZone: 'Europe/Istanbul' }).format(now));
  if (h >= 5 && h < 12) return 'Günaydın';
  if (h >= 12 && h < 18) return 'İyi günler';
  if (h >= 18 && h < 22) return 'İyi akşamlar';
  return 'İyi geceler';
}

function istanbulYearMonthDay(now: Date): [number, number, number] {
  const p = new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Istanbul', year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(now);
  const n = (t: string) => Number(p.find((x) => x.type === t)?.value);
  return [n('year'), n('month'), n('day')];
}

/** Beyan dönemi: bir önceki ay, "YYYY-MM" (Türkiye saati). */
export function declarationPeriod(now: Date = new Date()): string {
  const [y, m] = istanbulYearMonthDay(now);
  const py = m === 1 ? y - 1 : y;
  const pm = m === 1 ? 12 : m - 1;
  return `${py}-${String(pm).padStart(2, '0')}`;
}

/** KDV beyannamesi son günü: dönemi izleyen ayın 28'i. Bugünden kalan gün (geçtiyse 0). */
export function daysUntilVatDue(now: Date = new Date()): number {
  const [, , d] = istanbulYearMonthDay(now);
  return Math.max(0, 28 - d);
}

/** Dönem tacı: matristeki tek dönem hücrelerinden beyana hazır / toplam. */
export function periodCrown(rows: readonly { cells: readonly { period: string; ready: boolean }[] }[], period: string) {
  let ready = 0;
  let total = 0;
  for (const r of rows) {
    const cell = r.cells.find((c) => c.period === period);
    if (!cell) continue;
    total++;
    if (cell.ready) ready++;
  }
  return { ready, total };
}

/** "12 gün kaldı", "bugün son gün". */
export function dueText(days: number): string {
  return days <= 0 ? 'bugün son gün' : `${days} gün kaldı`;
}

/** Sayı ile birlikte kısa tür adı: "5 fiş", "1 e-Fatura". */
const uploadKindCount: Record<UploadKind, string> = {
  receipt: 'fiş',
  invoice: 'e-Fatura',
  document: 'görev belgesi',
};

type UploadLike = { kind: string; engagement_uuid: string; taxpayer_title: string; created_at: string };

export type UploadGroup = {
  engagement_uuid: string;
  taxpayer_title: string;
  /** Toplam yükleme. */
  count: number;
  /** "5 fiş", "2 fiş, 1 e-Fatura". */
  summary: string;
  /** En yeni yüklemenin saati (ISO). */
  latest: string;
};

/**
 * Bugün gelen yüklemeler mükellefe göre (#1167 mobil turu): aynı mükellefin
 * art arda beş fişi tek satır olur ("Atlas Gıda · 5 fiş · 06:41"). Sıra en
 * yeni yüklemeye göre; türler sabit sırada (fiş, e-Fatura, görev belgesi).
 */
export function groupUploads(uploads: readonly UploadLike[]): UploadGroup[] {
  const byEngagement = new Map<string, { title: string; latest: string; kinds: Map<string, number>; count: number }>();
  for (const u of uploads) {
    const g = byEngagement.get(u.engagement_uuid) ?? { title: u.taxpayer_title, latest: u.created_at, kinds: new Map(), count: 0 };
    g.count++;
    g.kinds.set(u.kind, (g.kinds.get(u.kind) ?? 0) + 1);
    if (Date.parse(u.created_at) > Date.parse(g.latest)) g.latest = u.created_at;
    byEngagement.set(u.engagement_uuid, g);
  }
  const order = Object.keys(uploadKindCount);
  const groups: UploadGroup[] = [];
  for (const [engagement_uuid, g] of byEngagement) {
    const kinds = [...g.kinds.entries()].sort(([a], [b]) => rank(order, a) - rank(order, b));
    const summary = kinds.map(([k, n]) => `${n} ${uploadKindCount[k as UploadKind] ?? 'belge'}`).join(', ');
    groups.push({ engagement_uuid, taxpayer_title: g.title, count: g.count, summary, latest: g.latest });
  }
  return groups.sort((a, b) => Date.parse(b.latest) - Date.parse(a.latest));
}

function rank(order: readonly string[], k: string): number {
  const i = order.indexOf(k);
  return i < 0 ? order.length : i;
}
