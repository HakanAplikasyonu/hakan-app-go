// HAKAN Asistan (#1167, mobil): sohbetin saf parçaları. React Native içe
// aktarmaz; node --test ile sınanır. Davranış ofis panelinin çekmecesiyle
// aynıdır (frontend/src/features/asistan/lib/asistan.ts ve
// hooks/use-asistan-chat.ts): dosyalar üçer üçer gider, her biri canlı bir
// kartla görünür, gönderilen dosyalar bitince özet satırı gelir.
import type { components } from '../../core/api/schema';

type S = components['schemas'];
export type AsistanMessage = S['AsistanMessage'];
export type AsistanFileCard = S['AsistanFileCard'];
export type AsistanCard = S['AsistanCard'];
export type AsistanAction = S['AsistanAction'];
export type AsistanLink = S['AsistanLink'];
export type AsistanListItem = S['AsistanListItem'];
export type AsistanQuestion = S['AsistanQuestion'];
export type AsistanKindAnswer = S['AsistanFileKindAnswer'];
export type AsistanConversation = S['EnvelopeAsistanConversation']['data'];
export type AsistanAnswer = S['EnvelopeAsistanAnswer']['data'];
export type AsistanTaxpayer = S['EnvelopeAsistanTaxpayers']['data']['items'][number];

/** Sohbetin açıldığı yer: mükellef ve ay (boşsa tüm ofis). */
export type ChatContext = { engagementUuid?: string; period?: string; title?: string };

/** Yolda olan dosya: sunucu yanıt verince yerini kartı alır. */
export type PendingUpload = {
  id: string;
  batch: string;
  name: string;
  state: 'uploading' | 'reading' | 'error';
  error?: string;
};

export type ChatEntry = { type: 'message'; message: AsistanMessage } | { type: 'upload'; upload: PendingUpload };

export type ChatState = {
  entries: ChatEntry[];
  loaded: boolean;
  /** Yanıtlar yapay zekâdan mı (yoksa kurallardan). */
  ai: boolean;
  starters: string[];
};

export const initialChat: ChatState = { entries: [], loaded: false, ai: false, starters: [] };

export type ChatAction =
  | { type: 'seed'; conversation: AsistanConversation }
  | { type: 'append'; messages: AsistanMessage[] }
  | { type: 'uploads'; uploads: PendingUpload[] }
  | { type: 'upload-patch'; id: string; patch: Partial<PendingUpload> }
  | { type: 'upload-done'; id: string; cards: AsistanFileCard[] }
  | { type: 'file'; messageUuid: string; card: AsistanFileCard }
  | { type: 'action'; messageUuid: string; action: AsistanAction }
  | { type: 'reset' };

/** Bir kart cevabını sohbet satırına çevirir (yükleme yanıtı mesaj taşımaz). */
export function fileMessage(card: AsistanFileCard, now: Date = new Date()): AsistanMessage {
  return {
    uuid: card.message_uuid,
    role: 'file',
    text: card.file_name,
    created_at: now.toISOString(),
    batch: card.batch,
    file: card,
    cards: [],
    suggestions: [],
  };
}

const hasMessage = (list: ChatEntry[], uuid: string) => list.some((e) => e.type === 'message' && e.message.uuid === uuid);

function mapMessage(list: ChatEntry[], uuid: string, update: (m: AsistanMessage) => AsistanMessage): ChatEntry[] {
  return list.map((e) => (e.type === 'message' && e.message.uuid === uuid ? { type: 'message', message: update(e.message) } : e));
}

export function chatReducer(state: ChatState, action: ChatAction): ChatState {
  switch (action.type) {
    case 'seed':
      // Kayıtlı sohbet listeyi bir kez doldurur; sonrası yoklama ile gelir.
      if (state.loaded) return { ...state, ai: action.conversation.ai, starters: action.conversation.suggestions };
      return {
        entries: action.conversation.items.map((m) => ({ type: 'message', message: m })),
        loaded: true,
        ai: action.conversation.ai,
        starters: action.conversation.suggestions,
      };
    case 'append': {
      let entries = state.entries;
      for (const m of action.messages) {
        if (hasMessage(entries, m.uuid)) {
          // Aynı satır yeniden geldiyse (yoklama) sunucudaki hâli geçerlidir.
          entries = mapMessage(entries, m.uuid, () => m);
        } else {
          entries = [...entries, { type: 'message', message: m }];
        }
      }
      return entries === state.entries ? state : { ...state, entries };
    }
    case 'uploads':
      return { ...state, entries: [...state.entries, ...action.uploads.map((upload): ChatEntry => ({ type: 'upload', upload }))] };
    case 'upload-patch':
      return {
        ...state,
        entries: state.entries.map((e) => (e.type === 'upload' && e.upload.id === action.id ? { type: 'upload', upload: { ...e.upload, ...action.patch } } : e)),
      };
    case 'upload-done': {
      const at = state.entries.findIndex((e) => e.type === 'upload' && e.upload.id === action.id);
      // Yoklama kartı önce getirdiyse ikinci kez eklenmez.
      const cards: ChatEntry[] = action.cards
        .filter((c) => !hasMessage(state.entries, c.message_uuid))
        .map((c) => ({ type: 'message', message: fileMessage(c) }));
      if (at < 0) return { ...state, entries: [...state.entries, ...cards] };
      return { ...state, entries: [...state.entries.slice(0, at), ...cards, ...state.entries.slice(at + 1)] };
    }
    case 'file':
      return { ...state, entries: mapMessage(state.entries, action.messageUuid, (m) => ({ ...m, file: action.card })) };
    case 'action':
      return {
        ...state,
        entries: mapMessage(state.entries, action.messageUuid, (m) => ({
          ...m,
          cards: m.cards.map((c) =>
            c.action?.uuid === action.action.uuid
              ? { ...c, action: { ...action.action, items: action.action.items.length ? action.action.items : c.action.items } }
              : c,
          ),
        })),
      };
    case 'reset':
      return { ...state, entries: [] };
  }
  return state;
}

/** Sohbetteki son kayıtlı mesaj (yoklama `after` için). */
export function lastMessageUuid(state: ChatState): string | undefined {
  for (let i = state.entries.length - 1; i >= 0; i--) {
    const e = state.entries[i];
    if (e?.type === 'message') return e.message.uuid;
  }
  return undefined;
}

/** Yükleme sürüyor mu (yoklama ve gönder düğmesi için). */
export function uploadsRunning(state: ChatState): number {
  return state.entries.filter((e) => e.type === 'upload' && e.upload.state !== 'error').length;
}

// ---- dosyalar ----

/** Sohbetin aldığı dosyalar (kamera fotoğrafları dahil). */
export const ACCEPTED_EXTENSIONS = ['.jpg', '.jpeg', '.png', '.heic', '.heif', '.webp', '.pdf', '.xml', '.zip', '.xlsx', '.xls', '.csv', '.txt', '.sta', '.940', '.mt940'] as const;

/** Belge seçicinin gösterdiği türler (PDF, XML, ZIP, Excel, CSV, ekstre metni). */
export const DOCUMENT_TYPES = [
  'application/pdf',
  'application/xml',
  'text/xml',
  'application/zip',
  'application/x-zip-compressed',
  'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  'application/vnd.ms-excel',
  'text/csv',
  'text/plain',
  'application/octet-stream',
];

/** Sunucu dosya başına en çok 20 MB alır. */
export const MAX_FILE_BYTES = 20 * 1024 * 1024;

/** Yan yana giden yükleme sayısı. */
export const UPLOAD_CONCURRENCY = 3;

export type FileCheck = 'ok' | 'type' | 'size' | 'empty';

/** Dosya sunucuya gidebilir mi (ad ve boyuta göre; boyut bilinmiyorsa geçer). */
export function checkFile(name: string, size?: number | null): FileCheck {
  if (size != null && size <= 0) return 'empty';
  if (size != null && size > MAX_FILE_BYTES) return 'size';
  const lower = name.toLowerCase();
  return ACCEPTED_EXTENSIONS.some((ext) => lower.endsWith(ext)) ? 'ok' : 'type';
}

export const CHECK_MESSAGES: Record<Exclude<FileCheck, 'ok'>, string> = {
  type: 'Bu dosya türünü alamıyorum (fotoğraf, PDF, XML, ZIP, Excel, CSV ya da ekstre).',
  size: "Dosya 20 MB'tan büyük.",
  empty: 'Dosya boş.',
};

const MIME_EXT: Record<string, string> = {
  'image/jpeg': 'jpg',
  'image/jpg': 'jpg',
  'image/png': 'png',
  'image/heic': 'heic',
  'image/heif': 'heif',
  'image/webp': 'webp',
  'application/pdf': 'pdf',
};

const EXT_MIME: Record<string, string> = {
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  png: 'image/png',
  heic: 'image/heic',
  heif: 'image/heif',
  webp: 'image/webp',
  pdf: 'application/pdf',
  xml: 'application/xml',
  zip: 'application/zip',
  xlsx: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  xls: 'application/vnd.ms-excel',
  csv: 'text/csv',
  txt: 'text/plain',
};

/** Seçilen ya da çekilen dosya (React Native FormData dosya tanımı). */
export type PickedFile = { uri: string; name: string; mimeType: string; size?: number | null };

/**
 * Kameranın, galerinin ya da belge seçicinin verdiği öğeyi gönderilecek
 * dosyaya çevirir. Adı olmayan fotoğrafa uzantılı bir ad verilir
 * (HEIC dahil: sunucu HEIC'i alır).
 */
export function pickedFile(
  a: { uri: string; fileName?: string | null; name?: string | null; mimeType?: string | null; fileSize?: number | null; size?: number | null },
  fallback: string,
): PickedFile {
  const fromUri = decodeURIComponent(a.uri.split('?')[0]?.split('/').pop() ?? '');
  let name = (a.fileName ?? a.name ?? '').trim() || (/\.[a-z0-9]{2,5}$/i.test(fromUri) ? fromUri : '');
  const ext = /\.([a-z0-9]+)$/i.exec(name)?.[1]?.toLowerCase();
  let mimeType = (a.mimeType ?? '').toLowerCase();
  if (!name) {
    const e = MIME_EXT[mimeType] ?? 'jpg';
    name = `${fallback}.${e}`;
  } else if (!ext && MIME_EXT[mimeType]) {
    name = `${name}.${MIME_EXT[mimeType]}`;
  }
  if (!mimeType) mimeType = EXT_MIME[/\.([a-z0-9]+)$/i.exec(name)?.[1]?.toLowerCase() ?? ''] ?? 'application/octet-stream';
  return { uri: a.uri, name, mimeType, size: a.fileSize ?? a.size ?? null };
}

/**
 * `worker`'ı öğelerin üzerinde en çok `limit` tanesi aynı anda olacak
 * biçimde koşturur; biri düşerse ötekiler durmaz (hatayı worker bildirir).
 */
export async function runQueue<T>(items: readonly T[], limit: number, worker: (item: T, index: number) => Promise<void>): Promise<void> {
  let next = 0;
  const lanes = Array.from({ length: Math.max(1, Math.min(limit, items.length)) }, async () => {
    while (next < items.length) {
      const i = next++;
      await worker(items[i] as T, i).catch(() => undefined);
    }
  });
  await Promise.all(lanes);
}

/** Bir bırakışın kimliği (kartlarını ve özet satırını gruplar). */
export function newBatchId(now: number = Date.now()): string {
  return `m${now.toString(36)}${Math.random().toString(36).slice(2, 8)}`;
}

// ---- metinler ----

const MONTHS = ['Ocak', 'Şubat', 'Mart', 'Nisan', 'Mayıs', 'Haziran', 'Temmuz', 'Ağustos', 'Eylül', 'Ekim', 'Kasım', 'Aralık'];

/** "2026-10" → "Ekim 2026". */
export function monthLabel(period: string | undefined | null): string {
  if (!period || !/^\d{4}-\d{2}$/.test(period)) return period ?? '';
  const m = Number(period.slice(5));
  return `${MONTHS[m - 1] ?? ''} ${period.slice(0, 4)}`.trim();
}

/** Bağlam çipi için kısa unvan ("Atlas Gıda Ticaret A.Ş." → "Atlas Gıda"). */
export function shortTitle(title: string): string {
  const drop = new Set(['ticaret', 'tic', 'sanayi', 'san', 've', 'a.ş', 'aş', 'ltd', 'şti', 'limited', 'şirketi', 'anonim']);
  const words = title.split(/\s+/).filter((w) => w && !drop.has(w.toLocaleLowerCase('tr').replace(/[.,]+$/, '')));
  return (words.length ? words : [title]).slice(0, 3).join(' ');
}

/** Sohbetin bağlam satırı: "Atlas Gıda · Ekim 2026" ya da "Tüm ofis". */
export function contextLabel(ctx: ChatContext): string {
  if (!ctx.engagementUuid) return 'Tüm ofis';
  const parts = [ctx.title ? shortTitle(ctx.title) : 'Mükellef'];
  if (ctx.period) parts.push(monthLabel(ctx.period));
  return parts.join(' · ');
}

export const STATE_LABELS: Record<AsistanFileCard['state'], string> = {
  imported: 'Kaydedildi',
  needs_match: 'Cevabınızı bekliyor',
  failed: 'Aktarılamadı',
  dismissed: 'Yok sayıldı',
  duplicate: 'Zaten yüklü',
};

export const ACTION_LABELS: Record<AsistanAction['status'], string> = {
  pending: 'Onayınızı bekliyor',
  done: 'Yapıldı',
  failed: 'Yapılamadı',
  cancelled: 'Vazgeçildi',
};

/** "Bu dosya ne?" sorusunun sık cevapları; ötekiler "Diğer türler"in ardında. */
export const MAIN_KINDS = new Set(['z_report', 'expense_receipt', 'bank_statement', 'e_invoice']);

/** Dosya kartının özet satırı mı (bırakışın ardından gelen "12 dosya: …"). */
export function isBatchSummary(m: AsistanMessage): boolean {
  return m.role === 'assistant' && !!m.batch && !m.file;
}

/** Bir bırakışta zaten yüklü çıkan dosyaların sayısı (yineleme uyarısı). */
export function duplicateCount(entries: ChatEntry[], batch: string): number {
  return entries.filter((e) => e.type === 'message' && e.message.batch === batch && e.message.file?.state === 'duplicate').length;
}

// ---- bağlantılar ----

export type LinkTarget =
  | { kind: 'route'; pathname: string; params: Record<string, string> }
  | { kind: 'web'; url: string }
  | { kind: 'none' };

/**
 * Kart bağlantısının açtığı ekran: mobilde karşılığı varsa uygulama ekranı,
 * yoksa ofis panelinin (web) sayfası. Web adresi bilinmiyorsa bağlantı yok.
 */
export function linkTarget(link: Pick<AsistanLink, 'screen' | 'engagement_uuid' | 'period'>, office: string, webUrl: string, title = ''): LinkTarget {
  const eng = link.engagement_uuid ?? '';
  const period = link.period && /^\d{4}-(0[1-9]|1[0-2])$/.test(link.period) ? link.period : '';
  const withPeriod = (p: Record<string, string>) => (period ? { ...p, period } : p);
  const web = (path: string): LinkTarget => (webUrl ? { kind: 'web', url: `${webUrl}/t/${encodeURIComponent(office)}${path}` } : { kind: 'none' });
  const base = { engagement: eng, title };
  if (eng) {
    switch (link.screen) {
      case 'month':
        return { kind: 'route', pathname: '/kayitlar/[engagement]', params: withPeriod(base) };
      case 'expenses':
        return { kind: 'route', pathname: '/kayitlar/[engagement]', params: withPeriod({ ...base, kind: 'expense' }) };
      case 'z_reports':
        return { kind: 'route', pathname: '/kayitlar/[engagement]', params: withPeriod({ ...base, kind: 'z_report' }) };
      case 'bank':
        return { kind: 'route', pathname: '/kayitlar/[engagement]', params: withPeriod({ ...base, kind: 'bank' }) };
      case 'invoices':
        return { kind: 'route', pathname: '/donem/[engagement]', params: withPeriod({ ...base, kind: 'invoices' }) };
      case 'payroll':
        return { kind: 'route', pathname: '/belgeler/[engagement]', params: { ...base, tab: 'payroll' } };
      case 'trial_balance':
        return { kind: 'route', pathname: '/belgeler/[engagement]', params: { ...base, tab: 'mizan' } };
      case 'documents':
        return { kind: 'route', pathname: '/belgeler/[engagement]', params: base };
      case 'report':
        return { kind: 'route', pathname: '/clients/[engagement]', params: base };
      case 'foreign_invoices':
        return web(`/engagements/${encodeURIComponent(eng)}/foreign-invoices`);
    }
  }
  if (link.screen === 'account_plan') return web('/account-plan');
  if (link.screen === 'agent_documents') return web('/agents');
  if (eng) return { kind: 'route', pathname: '/kayitlar/[engagement]', params: withPeriod(base) };
  return { kind: 'none' };
}
