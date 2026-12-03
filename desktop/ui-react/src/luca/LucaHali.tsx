// Luca oturumunun şu anki hali: giriliyor, girildi, kod bekleniyor …
import {StatusDot} from '@astryxdesign/core/StatusDot';
import {useDil, type Anahtar} from '../i18n';
import {useMerkez} from '../merkez';
import type {LucaGirisi, Yardimci} from '../tauri/turler';

type Hal = 'kapali' | 'giriliyor' | 'acik' | 'kod' | 'reddedildi' | 'elle' | 'pencere';

export function lucaHali(y?: Yardimci, g?: LucaGirisi): Hal {
  const b = y?.browser;
  const bekleyen = b?.waiting ?? '';
  if (b?.signing_in) return 'giriliyor';
  if (b?.signed_in) return 'acik';
  if (bekleyen === 'login_otp' || bekleyen === 'login_code') return 'kod';
  if (g?.saved && y?.login?.rejected) return 'reddedildi';
  if (bekleyen === 'login') return 'elle';
  return b?.open ? 'pencere' : 'kapali';
}

const RENK: Record<Hal, 'success' | 'warning' | 'error' | 'neutral' | 'accent'> = {kapali: 'neutral', giriliyor: 'accent', acik: 'success', kod: 'warning', reddedildi: 'error', elle: 'warning', pencere: 'neutral'};

export function LucaHali() {
  const {t} = useDil();
  const {yardimci, lucaGirisi} = useMerkez();
  const hal = lucaHali(yardimci, lucaGirisi);
  const metin = t(`connections.luca_${hal}` as Anahtar);
  return (
    <span className="luca-hali" role="status">
      <StatusDot variant={RENK[hal]} label={metin} isPulsing={hal === 'giriliyor'} />
      {metin}
    </span>
  );
}
