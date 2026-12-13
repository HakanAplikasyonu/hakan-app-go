/**
 * Mevzuat (#1167, mobil): saf yardımcılar, node --test ile sınanır. Metinler
 * ofis panelindekiyle aynı (frontend/src/locales/tr/legislation.json,
 * frontend/src/features/brand-kit/lib/share-text.ts).
 */

const MONTHS = ['Ocak', 'Şubat', 'Mart', 'Nisan', 'Mayıs', 'Haziran', 'Temmuz', 'Ağustos', 'Eylül', 'Ekim', 'Kasım', 'Aralık'];

/** "2026-12-11" → "11 Aralık 2026". */
export function issueDateLabel(iso: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  const month = m ? MONTHS[Number(m[2]) - 1] : undefined;
  return m && month ? `${Number(m[3])} ${month} ${m[1]}` : iso;
}

/** "TEBLİĞLER" → "Tebliğler". */
export function kindLabel(kind: string): string {
  const lower = kind.trim().toLocaleLowerCase('tr-TR');
  return lower ? lower.charAt(0).toLocaleUpperCase('tr-TR') + lower.slice(1) : '';
}

export const MAX_TITLE = 300;
export const MAX_NOTE = 3000;

const CLOSING = "Düzenlemenin tam metni Resmî Gazete'de. İşletmenizi nasıl etkilediğini birlikte değerlendirmek için bize ulaşabilirsiniz.";

const SUMMARY_ORDER = ['ne değişti', 'kimi ilgilendirir', 'ne yapmalı'];

/**
 * Kısa not düz metin olarak. Yeni notlar "Kimi ilgilendirir: …", "Ne
 * değişti: …", "Ne yapmalı: …" satırlarıdır; bunlar ne değişti, kimi
 * ilgilendirir, ne yapmalı sırasıyla cümlelere çevrilir (ofis panelindeki
 * summaryAsNote ile aynı). Eski tek paragraflık not olduğu gibi kalır.
 */
export function summaryText(summary: string | null | undefined): string {
  const text = (summary ?? '').trim();
  const found = new Map<string, string>();
  for (const line of text.split('\n')) {
    const i = line.indexOf(':');
    if (i < 0) continue;
    const label = line.slice(0, i).trim().toLocaleLowerCase('tr-TR');
    const body = line.slice(i + 1).trim();
    if (SUMMARY_ORDER.includes(label) && body && !found.has(label)) found.set(label, body);
  }
  if (found.size < 2) return text.replace(/\s+/g, ' ');
  return SUMMARY_ORDER.filter((l) => found.has(l))
    .map((l) => found.get(l) ?? '')
    .map((s) => (/[.!?…]$/.test(s) ? s : `${s}.`))
    .join(' ');
}

/** Onay formunun hazır notu: maddenin kısa notu varsa o, yoksa hazır cümle. */
export function defaultNote(item: { issue_date: string; summary: string | null }): string {
  if (item.summary?.trim()) return `${summaryText(item.summary)}\n\n${CLOSING}`;
  return `Bu düzenleme ${issueDateLabel(item.issue_date)} tarihli Resmî Gazete'de yayımlandı. İşletmenizi nasıl etkilediğini birlikte değerlendirmek için bize ulaşabilirsiniz.`;
}

/** Onay gövdesi ya da hata. */
export function approveBody(title: string, note: string): { body: { title: string; note: string } } | { error: string } {
  const t = title.trim();
  if (!t) return { error: 'Başlık boş olamaz.' };
  if (t.length > MAX_TITLE) return { error: `Başlık en çok ${MAX_TITLE} karakter olabilir.` };
  if (note.length > MAX_NOTE) return { error: `Not en çok ${MAX_NOTE} karakter olabilir.` };
  return { body: { title: t, note: note.trim() } };
}

/** WhatsApp'ta bir bakışta okunsun diye not kısaltılır. */
export const SHARE_NOTE_MAX = 600;

function clip(text: string, max: number): string {
  const t = text.trim();
  if (t.length <= max) return t;
  const cut = t.slice(0, max);
  const space = cut.lastIndexOf(' ');
  return `${(space > max * 0.6 ? cut.slice(0, space) : cut).trimEnd()}…`;
}

/** Paylaşım metni: başlık (WhatsApp'ta kalın), not, bağlantı, ofis adı. */
export function shareText(post: { title: string; note: string }, url: string, office: string): string {
  const parts = [`*${post.title.trim()}*`];
  const note = clip(post.note, SHARE_NOTE_MAX);
  if (note) parts.push(note);
  if (url) parts.push(url);
  if (office.trim()) parts.push(`— ${office.trim()}`);
  return parts.join('\n\n');
}

/** Satırın durumu: onaylanmadı, yayında ya da geri çekildi. */
export type PostState = 'none' | 'published' | 'withdrawn';

export function postState(item: { post: { status: 'published' | 'withdrawn' } | null }): PostState {
  return item.post ? item.post.status : 'none';
}
