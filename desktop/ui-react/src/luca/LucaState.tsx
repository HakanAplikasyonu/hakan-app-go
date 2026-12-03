// Luca oturumunun şu anki hali: giriliyor, girildi, kod bekleniyor …
import {StatusDot} from '@astryxdesign/core/StatusDot';
import {useLanguage, type MessageKey} from '../i18n';
import {useHub} from '../hub';
import type {LucaLogin, HelperStatus} from '../tauri/types';

type State = 'closed' | 'signing_in' | 'open' | 'code' | 'rejected' | 'manual' | 'window_shown';

export function lucaState(y?: HelperStatus, g?: LucaLogin): State {
  const b = y?.browser;
  const pending = b?.waiting ?? '';
  if (b?.signing_in) return 'signing_in';
  if (b?.signed_in) return 'open';
  if (pending === 'login_otp' || pending === 'login_code') return 'code';
  if (g?.saved && y?.login?.rejected) return 'rejected';
  if (pending === 'login') return 'manual';
  return b?.open ? 'window_shown' : 'closed';
}

const COLORS: Record<State, 'success' | 'warning' | 'error' | 'neutral' | 'accent'> = {closed: 'neutral', signing_in: 'accent', open: 'success', code: 'warning', rejected: 'error', manual: 'warning', window_shown: 'neutral'};

export function LucaState() {
  const {t} = useLanguage();
  const {helper, lucaLogin} = useHub();
  const state = lucaState(helper, lucaLogin);
  const text = t(`connections.luca_${state}` as MessageKey);
  return (
    <span className="luca-state" role="status">
      <StatusDot variant={COLORS[state]} label={text} isPulsing={state === 'signing_in'} />
      {text}
    </span>
  );
}
