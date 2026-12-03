import type {MessageKey, Translate, Language} from './i18n';
import trErrors from './locales/tr/errors.json';

const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i;
const TURKISH = /[çğıöşüÇĞİÖŞÜ]|\b(ve|bir|için|olmalı|gerekli|seçilmeli|bulunamadı)\b/;

let lastTechnical = '';
/** Ayarlar → Gelişmiş'te destek için gösterilen son teknik hata. */
export const lastTechnicalError = () => lastTechnical;

function splitError(e: unknown): {code: string; message: string} {
  if (e && typeof e === 'object') {
    const o = e as {code?: unknown; message?: unknown};
    return {code: String(o.code ?? ''), message: String(o.message ?? '')};
  }
  return {code: '', message: String(e ?? '')};
}

export const errorCode = (e: unknown) => splitError(e).code;

/** Kabuğun ya da yardımcının hatasını kullanıcının dilinde söyler. */
export function errorText(e: unknown, t: Translate, language: Language): string {
  const {code, message} = splitError(e);
  lastTechnical = [code, message].filter(Boolean).join(' · ');
  if (code in trErrors) return t(`errors.${code}` as MessageKey);
  // Kabuk ve yardımcı bazı kısa iletileri hazır Türkçe verir. Koda
  // çevrilene kadar yalnızca Türkçe arayüzde gösterilir.
  if (language === 'tr' && message && message.length < 160 && !UUID.test(message) && !/[{}[\]]/.test(message) && TURKISH.test(message)) {
    return message.charAt(0).toLocaleUpperCase('tr') + message.slice(1) + (/[.!?]$/.test(message) ? '' : '.');
  }
  return t('errors.GENERIC');
}
