// Palet ve açık / koyu seçimi. Eski arayüzle aynı localStorage anahtarları
// okunur; geçişte kullanıcının seçimi yerinde kalır.
import {LayerProvider} from '@astryxdesign/core/Layer';
import {Theme} from '@astryxdesign/core/theme';
import {createContext, use, useCallback, useMemo, useState, type ReactNode} from 'react';
import {hakanM3Theme} from './theme/hakan-m3';
import './theme/hakan-m3.css';
import {hakanN3Theme} from './theme/hakan-n3';
import './theme/hakan-n3.css';

export type Palet = 'm3' | 'n3';
export type Kip = 'light' | 'dark' | 'system';
const PALETLER: readonly Palet[] = ['m3', 'n3'];
const KIPLER: readonly Kip[] = ['light', 'dark', 'system'];

function oku<T extends string>(anahtar: string, gecerli: readonly T[], varsayilan: T): T {
  try {
    const v = localStorage.getItem(anahtar) as T | null;
    return v && gecerli.includes(v) ? v : varsayilan;
  } catch {
    return varsayilan;
  }
}

function yaz(anahtar: string, deger: string) {
  try {
    localStorage.setItem(anahtar, deger);
  } catch {
    // Depo kapalıysa seçim bu oturumda geçerli.
  }
}

interface Gorunum {
  palet: Palet;
  kip: Kip;
  paletSec: (p: Palet) => void;
  kipSec: (k: Kip) => void;
}
const Baglam = createContext<Gorunum | null>(null);

export function GorunumSaglayici({children}: {children: ReactNode}) {
  const [palet, setPalet] = useState(() => oku('hakan.palet', PALETLER, 'm3'));
  const [kip, setKip] = useState(() => oku('hakan.kip', KIPLER, 'system'));
  const paletSec = useCallback((p: Palet) => {
    setPalet(p);
    yaz('hakan.palet', p);
  }, []);
  const kipSec = useCallback((k: Kip) => {
    setKip(k);
    yaz('hakan.kip', k);
  }, []);
  const deger = useMemo(() => ({palet, kip, paletSec, kipSec}), [palet, kip, paletSec, kipSec]);
  return (
    <Baglam value={deger}>
      <Theme theme={palet === 'n3' ? hakanN3Theme : hakanM3Theme} mode={kip}>
        <LayerProvider>{children}</LayerProvider>
      </Theme>
    </Baglam>
  );
}

export function useGorunum(): Gorunum {
  const b = use(Baglam);
  if (!b) throw new Error('GorunumSaglayici yok');
  return b;
}
