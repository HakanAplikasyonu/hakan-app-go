import {createContext, use, useCallback, useMemo, useState, type ReactNode} from 'react';
import {depoOku} from '../depo';

export const SAYFALAR = ['ozet', 'aktarimlar', 'belgeler', 'web', 'baglantilar', 'rehber', 'ayarlar', 'yardim'] as const;
export type Sayfa = (typeof SAYFALAR)[number];
export type BaglantiAdi = 'luca' | 'sgk' | 'zirve' | 'logo' | 'mikro';
export type AyarBolumu = 'uygulama' | 'gorunum' | 'duzen' | 'guncelleme';
export type Alt = BaglantiAdi | AyarBolumu | 'klasor-ekle';

interface Gezinme {
  sayfa: Sayfa;
  alt?: Alt;
  git: (sayfa: Sayfa, alt?: Alt) => void;
}
const Baglam = createContext<Gezinme | null>(null);

export function GezinmeSaglayici({children}: {children: ReactNode}) {
  const [yer, setYer] = useState<{sayfa: Sayfa; alt?: Alt}>(() => {
    const ilk = depoOku<{acilis?: Sayfa}>('hakan.duzen', {}).acilis;
    return {sayfa: ilk && SAYFALAR.includes(ilk) ? ilk : 'ozet'};
  });
  const git = useCallback((sayfa: Sayfa, alt?: Alt) => setYer({sayfa, alt}), []);
  const deger = useMemo(() => ({...yer, git}), [git, yer]);
  return <Baglam value={deger}>{children}</Baglam>;
}

export function useGezinme(): Gezinme {
  const b = use(Baglam);
  if (!b) throw new Error('GezinmeSaglayici yok');
  return b;
}
