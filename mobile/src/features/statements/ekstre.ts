// Saf yardımcılar (#780 "Ekstre gönder"): hesap etiketi, sonuç ve hata
// metinleri. node --test ile sınanır, React Native'e bağlı değil.

/** Sunucu sınırı: en çok 20 MB. */
export const AZAMI_BAYT = 20 * 1024 * 1024;

/** Belge seçicinin kabul ettiği dosyalar: PDF, Excel, CSV, MT940 (düz metin). */
export const DOSYA_TURLERI = [
  'application/pdf',
  'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  'application/vnd.ms-excel',
  'text/csv',
  'text/comma-separated-values',
  'text/plain',
];

export type Hesap = {
  uuid: string;
  name: string;
  type: 'bank_account' | 'credit_card';
  bank_name?: string;
  iban_last4?: string;
  currency: string;
};

/** "Garanti BBVA · TL hesabı · …1234" gibi, hesapları ayırt edecek alt satır. */
export function hesapAlti(h: Hesap): string {
  const tur = h.type === 'credit_card' ? 'Kredi kartı' : `${h.currency === 'TRY' ? 'TL' : h.currency} hesabı`;
  return [h.bank_name, tur, h.iban_last4 ? `…${h.iban_last4}` : null].filter(Boolean).join(' · ');
}

export type Gonderim = {
  status: 'imported' | 'in_review';
  lines: number;
  inserted: number;
  skipped: number;
  from?: string;
  to?: string;
  reason?: string;
};

const AYLAR = ['Ocak', 'Şubat', 'Mart', 'Nisan', 'Mayıs', 'Haziran', 'Temmuz', 'Ağustos', 'Eylül', 'Ekim', 'Kasım', 'Aralık'];

/** "2026-11-03" → "3 Kasım 2026". */
export function tarih(iso: string | null | undefined): string {
  if (!iso) return '';
  const [y, m, d] = iso.slice(0, 10).split('-');
  const ay = AYLAR[Number(m) - 1];
  return ay ? `${Number(d)} ${ay} ${y}` : iso;
}

/** Gönderimden sonra kullanıcıya söylenecek cümle. */
export function sonucMetni(r: Gonderim): string {
  if (r.status === 'in_review') {
    return 'Ekstreniz ofisinize ulaştı. Dosya otomatik okunamadı; müşaviriniz kendisi aktaracak, sizin başka bir şey yapmanız gerekmiyor.';
  }
  const aralik = r.from && r.to ? `${tarih(r.from)} – ${tarih(r.to)} arası ` : '';
  if (r.inserted === 0) {
    return `Bu ekstredeki ${aralik}hareketler zaten ofisinizde vardı; yeni hareket eklenmedi.`;
  }
  const once = r.skipped > 0 ? ` ${r.skipped} hareket zaten vardı.` : '';
  return `Ekstre alındı: ${aralik}${r.inserted} yeni hareket ofisinize aktarıldı.${once}`;
}

type HataBilgisi = { status?: number; code?: string } | null | undefined;

/** Yükleme hatasını kullanıcıya söylenecek Türkçe cümleye çevirir. */
export function hataMetni(err: unknown): string {
  const e = err as HataBilgisi;
  if (e?.code === 'NO_ACTIVE_ENGAGEMENT') return 'Şirketinizin bağlı bir müşavirlik ofisi yok; ekstre gönderilemedi.';
  if (e?.status === 415) return 'Bu dosya türü gönderilemiyor. Bankanızdan PDF ya da Excel ekstre indirin ya da ekstrenin fotoğrafını çekin.';
  if (e?.status === 413) return "Dosya 20 MB'tan büyük. Daha kısa bir dönemin ekstresini gönderin.";
  if (e?.status === 404) return 'Seçtiğiniz hesap artık yok. Listeyi yenileyip yeniden seçin.';
  if (e?.status === 0) return 'Bağlantı yok. İnternete bağlanınca yeniden deneyin.';
  return 'Ekstre gönderilemedi. Biraz sonra yeniden deneyin.';
}
