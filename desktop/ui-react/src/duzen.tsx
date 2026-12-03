// Kişisel düzen (#1035): menü sırası, gizlenenler, Özet kartları, açılış
// ekranı. Bu bilgisayarda durur.
import {createContext, use, useCallback, useMemo, useState, type ReactNode} from 'react';
import {depoOku, depoYaz} from './depo';
import type {Sayfa} from './kabuk/gezinme';

/** Sırası ve görünürlüğü değişebilen menü satırları; Özet hep en üsttedir. */
export const MENU_SIRASI: readonly Sayfa[] = ['aktarimlar', 'belgeler', 'web', 'baglantilar', 'rehber'];
export const KARTLAR = ['durum', 'gorev', 'sayilar', 'son'] as const;
export type Kart = (typeof KARTLAR)[number];

export interface Duzen {
  sira: Sayfa[];
  gizli: Sayfa[];
  kartlar: Kart[];
  acilis: Sayfa;
  dar: boolean;
}
export const VARSAYILAN: Duzen = {sira: [...MENU_SIRASI], gizli: [], kartlar: [...KARTLAR], acilis: 'ozet', dar: false};

/** Eksik ya da eski kayıt: bilinmeyenler atılır, yeni ekranlar sona eklenir. */
export function duzenle(k: Partial<Duzen>): Duzen {
  const sira = (k.sira ?? []).filter((s, i, a) => MENU_SIRASI.includes(s) && a.indexOf(s) === i);
  return {
    sira: [...sira, ...MENU_SIRASI.filter((s) => !sira.includes(s))],
    gizli: (k.gizli ?? []).filter((s) => MENU_SIRASI.includes(s)),
    kartlar: (k.kartlar ?? VARSAYILAN.kartlar).filter((s) => KARTLAR.includes(s)),
    acilis: k.acilis ?? 'ozet',
    dar: !!k.dar,
  };
}

interface DuzenBaglami {
  duzen: Duzen;
  degistir: (d: Partial<Duzen>) => void;
}
const Baglam = createContext<DuzenBaglami | null>(null);

export function DuzenSaglayici({children}: {children: ReactNode}) {
  const [duzen, setDuzen] = useState(() => duzenle(depoOku('hakan.duzen', {})));
  const degistir = useCallback((d: Partial<Duzen>) => {
    setDuzen((o) => {
      const y = duzenle({...o, ...d});
      depoYaz('hakan.duzen', y);
      return y;
    });
  }, []);
  const deger = useMemo(() => ({duzen, degistir}), [degistir, duzen]);
  return <Baglam value={deger}>{children}</Baglam>;
}

export function useDuzen(): DuzenBaglami {
  const b = use(Baglam);
  if (!b) throw new Error('DuzenSaglayici yok');
  return b;
}
