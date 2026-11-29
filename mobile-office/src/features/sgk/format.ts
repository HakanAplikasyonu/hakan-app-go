/**
 * SGK e-Borcu Yoktur yazısı (luca-ajan-sozlesme.md 1.7): durum metinleri,
 * güvenlik kodu ve istek özeti. Saf modül, node --test ile sınanır.
 */

export type SgkTaskLike = {
  status: string;
  error_message?: string;
  sgk?: { captcha: { answered: boolean } | null; document: { title: string } | null } | null;
};

export type ChipTone = 'neutral' | 'brand' | 'success' | 'warning' | 'danger';

/** Görevin kullanıcıya görünen durumu. */
export function statusText(t: SgkTaskLike): string {
  switch (t.status) {
    case 'queued':
      return 'Sırada: ofis bilgisayarındaki yardımcı alacak';
    case 'claimed':
    case 'running':
      return 'Yardımcı SGK İşveren Sistemi’nde çalışıyor';
    case 'waiting_user':
      if (t.sgk?.captcha && !t.sgk.captcha.answered) return 'Güvenlik kodu bekleniyor';
      if (t.sgk?.captcha?.answered) return 'Kod gönderildi; yardımcı giriş yapıyor';
      return 'Yardımcı bekliyor';
    case 'done':
      return t.sgk?.document ? `${t.sgk.document.title} arşive kaydedildi` : 'Belge alındı';
    case 'failed':
      return t.error_message?.trim() || 'Yazı alınamadı';
    case 'needs_check':
      return t.error_message?.trim() || 'Kontrol gerekiyor';
    case 'cancelled':
      return 'İptal edildi';
    default:
      return t.status;
  }
}

export function statusTone(t: SgkTaskLike): ChipTone {
  switch (t.status) {
    case 'done':
      return 'success';
    case 'failed':
      return 'danger';
    case 'waiting_user':
    case 'needs_check':
      return 'warning';
    case 'cancelled':
      return 'neutral';
    default:
      return 'brand';
  }
}

export function statusChip(t: SgkTaskLike): string {
  switch (t.status) {
    case 'queued':
      return 'Sırada';
    case 'claimed':
    case 'running':
      return 'Çalışıyor';
    case 'waiting_user':
      return t.sgk?.captcha && !t.sgk.captcha.answered ? 'Kod bekleniyor' : 'Bekliyor';
    case 'done':
      return 'Alındı';
    case 'failed':
      return 'Alınamadı';
    case 'needs_check':
      return 'Kontrol';
    case 'cancelled':
      return 'İptal';
    default:
      return t.status;
  }
}

/** Görev bitti mi (ekran yenilemeyi bırakır). */
export function isFinished(status: string): boolean {
  return ['done', 'partial', 'failed', 'needs_check', 'cancelled'].includes(status);
}

/** Kod: boşluklar atılır; 3–12 harf ya da rakam (sunucuyla aynı kural). */
export function cleanCode(input: string): { code: string; valid: boolean } {
  const code = input.replace(/\s+/g, '');
  return { code, valid: /^[0-9A-Za-z]{3,12}$/.test(code) };
}

/** Kalan saniye (en az 0). */
export function secondsLeft(expiresAt: string | null | undefined, now: number): number {
  if (!expiresAt) return 0;
  const t = Date.parse(expiresAt);
  if (!Number.isFinite(t)) return 0;
  return Math.max(0, Math.floor((t - now) / 1000));
}

/** 272 → "4:32". */
export function countdownLabel(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

export function workplaceLabel(w: { sicil_suffix: string; label?: string | null }): string {
  return `Sicil …${w.sicil_suffix}${w.label ? ` · ${w.label}` : ''}`;
}

export type RunLike = {
  items: unknown[];
  skipped: { reason: string }[];
  runner_online: boolean;
};

/** İstekten sonra gösterilen özet. */
export function runSummary(r: RunLike): string {
  const parts = [`${r.items.length} işyeri için istek açıldı.`];
  const open = r.skipped.filter((s) => s.reason === 'open_task').length;
  const none = r.skipped.filter((s) => s.reason === 'no_workplace').length;
  if (open) parts.push(`${open} işyerinde zaten açık istek var; yenisi açılmadı.`);
  if (none) parts.push(`${none} mükellefin SGK girişi ofis bilgisayarında kayıtlı değil.`);
  parts.push(
    r.runner_online
      ? 'Güvenlik kodu için telefonunuza bildirim gelecek.'
      : 'Ofis bilgisayarı şu an çevrimdışı; açılınca alınacak ve güvenlik kodu için bildirim gelecek.',
  );
  return parts.join(' ');
}
