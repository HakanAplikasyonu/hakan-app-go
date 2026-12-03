import type {Anahtar, Cevir, Dil} from './i18n';
import trHatalar from './locales/tr/errors.json';

const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i;
const TURKCE = /[çğıöşüÇĞİÖŞÜ]|\b(ve|bir|için|olmalı|gerekli|seçilmeli|bulunamadı)\b/;

let sonTeknik = '';
/** Ayarlar → Gelişmiş'te destek için gösterilen son teknik hata. */
export const sonTeknikHata = () => sonTeknik;

function parcala(e: unknown): {kod: string; ileti: string} {
  if (e && typeof e === 'object') {
    const o = e as {code?: unknown; message?: unknown};
    return {kod: String(o.code ?? ''), ileti: String(o.message ?? '')};
  }
  return {kod: '', ileti: String(e ?? '')};
}

export const hataKodu = (e: unknown) => parcala(e).kod;

/** Kabuğun ya da yardımcının hatasını kullanıcının dilinde söyler. */
export function hataMetni(e: unknown, t: Cevir, dil: Dil): string {
  const {kod, ileti} = parcala(e);
  sonTeknik = [kod, ileti].filter(Boolean).join(' · ');
  if (kod in trHatalar) return t(`errors.${kod}` as Anahtar);
  // Kabuk ve yardımcı bazı kısa iletileri hazır Türkçe verir. Koda
  // çevrilene kadar yalnızca Türkçe arayüzde gösterilir.
  if (dil === 'tr' && ileti && ileti.length < 160 && !UUID.test(ileti) && !/[{}[\]]/.test(ileti) && TURKCE.test(ileti)) {
    return ileti.charAt(0).toLocaleUpperCase('tr') + ileti.slice(1) + (/[.!?]$/.test(ileti) ? '' : '.');
  }
  return t('errors.GENERIC');
}
