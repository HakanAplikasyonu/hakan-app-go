/**
 * "Bu ayın Luca aktarımları" (#1165, #1167): ayın Luca toplu aktarımlarından
 * her türün durumu. Web'deki frontend/src/features/office/lib/luca-kinds.ts
 * (monthKindStates) ile aynı kural; mobilde yalnız okunur. Saf modül,
 * node --test ile sınanır.
 */

/** Sunucunun dosya türleri, yükleme sırasında (AgentTaskFileKind). */
export const LUCA_KINDS = ['bank', 'z', 'incoming_invoices', 'outgoing_invoices', 'expenses', 'journals'] as const;
export type LucaKind = (typeof LUCA_KINDS)[number];

/** Web'deki "luca_helper.file_*" metinleri. */
export const kindLabel: Record<LucaKind, string> = {
  bank: 'Banka hareketleri',
  z: 'Z raporları',
  incoming_invoices: 'Alış faturaları',
  outgoing_invoices: 'Satış faturaları',
  expenses: 'Masraflar',
  journals: 'Onaylı fişler',
};

/** "open" sırada (yardımcı henüz almadı), "running" gönderiliyor, "sent" Luca'ya gitti. */
export type KindMonthState =
  | { kind: LucaKind; state: 'none' }
  | { kind: LucaKind; state: 'open' }
  | { kind: LucaKind; state: 'running' }
  | { kind: LucaKind; state: 'sent'; at: string | null };

export type MonthTaskLike = {
  kind: string;
  period?: string | null;
  kinds: readonly string[];
  status: string;
  created_at: string;
  finished_at?: string | null;
  summary?: readonly {
    kind: string;
    sent: number;
    cut: number;
    unknown: number;
  }[];
};

const OPEN = new Set(['queued', 'claimed', 'waiting_user', 'running']);
const RUNNING = new Set(['claimed', 'waiting_user', 'running']);
const FINISHED = new Set(['done', 'partial', 'needs_check']);

/** Türün açık (sırada ya da gönderiliyor) aktarımı var mı. */
export function isOpenState(s: KindMonthState | undefined): boolean {
  return s?.state === 'open' || s?.state === 'running';
}

/**
 * Ayın türlerinin durumu: gönderiliyorsa "running", sıradaysa "open"; bitmiş
 * bir aktarım o türden Luca'ya fiş yüklediyse "sent" (en son ne zaman);
 * yoksa "none". Özeti olmayan eski görevde bitmiş ve türü seçilmişse
 * gönderilmiş sayılır.
 */
export function monthKindStates(tasks: readonly MonthTaskLike[], period: string, kinds: readonly LucaKind[] = LUCA_KINDS): KindMonthState[] {
  const month = tasks.filter((t) => t.kind === 'luca_bulk_export' && t.period === period);
  return kinds.map((kind): KindMonthState => {
    const mine = month.filter((t) => t.kinds.includes(kind));
    if (mine.some((t) => RUNNING.has(t.status))) return { kind, state: 'running' };
    if (mine.some((t) => OPEN.has(t.status))) return { kind, state: 'open' };
    let at: string | null = null;
    let sent = false;
    for (const t of mine) {
      if (!FINISHED.has(t.status)) continue;
      const row = t.summary?.find((s) => s.kind === kind);
      const went = row ? row.sent + row.cut + row.unknown > 0 : !t.summary?.length;
      if (!went) continue;
      sent = true;
      const when = t.finished_at ?? t.created_at;
      if (!at || when > at) at = when;
    }
    return sent ? { kind, state: 'sent', at } : { kind, state: 'none' };
  });
}

/** Satır metni, web'deki "luca_send.state_*" ile aynı. */
export function stateText(s: KindMonthState, dateText: (at: string) => string): string {
  if (s.state === 'open') return 'Sırada: yardımcının alması bekleniyor';
  if (s.state === 'running') return "Luca'ya aktarılıyor";
  if (s.state === 'sent') return s.at ? `Luca'ya aktarıldı (${dateText(s.at)})` : "Luca'ya aktarıldı";
  return '';
}

/** Kart başlığı: bu ay için "Bu ayın Luca aktarımları", geçmiş ay için "Ekim 2026 Luca aktarımları". */
export function monthTitle(period: string, current: string, label: (p: string) => string | null): string {
  return period === current ? 'Bu ayın Luca aktarımları' : `${label(period) ?? period} Luca aktarımları`;
}
