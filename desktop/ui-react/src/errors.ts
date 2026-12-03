import type {MessageKey, Translate} from './i18n';
import trErrors from './locales/tr/errors.json';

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

/** Kodun metni; check.mjs kabuğun ve yardımcının her koduna metin ister. */
export const errorCodeText = (code: string, t: Translate) => t(code in trErrors ? (`errors.${code}` as MessageKey) : 'errors.GENERIC');

/** Kabuğun ya da yardımcının hatasını kullanıcının dilinde söyler. */
export function errorText(e: unknown, t: Translate): string {
  const {code, message} = splitError(e);
  lastTechnical = [code, message].filter(Boolean).join(' · ');
  return errorCodeText(code, t);
}
