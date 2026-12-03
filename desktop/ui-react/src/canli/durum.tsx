// Canlı izleme (#1036): süren gösterinin durumu ve adım olayları. Ekranı
// Canli.tsx çizer; gösteri sürerken uygulamanın geri kalanı yerini ona bırakır.
import {createContext, use, useCallback, useEffect, useMemo, useState, type ReactNode} from 'react';
import {useDil} from '../i18n';
import {useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import {useKabukOlayi} from '../tauri/kancalar';
import type {AdimOlayi, Bicim, RehberAdimi, RehberDurumu} from '../tauri/turler';

export type AdimHali = 'bekliyor' | 'suruyor' | 'duruyor' | 'oldu' | 'olmadi' | 'gecildi';

export interface Adim extends RehberAdimi {
  id: string;
  hal: AdimHali;
  beklenen?: string;
  gorulen?: string;
  basladi?: number;
  bitti?: number;
}

const HAL: Record<AdimOlayi['state'], AdimHali> = {started: 'suruyor', waiting: 'suruyor', paused: 'duruyor', done: 'oldu', stopped: 'olmadi', skipped: 'gecildi'};

/** Plan ile gelen olayları tek adım listesinde birleştirir. */
export function adimlariTopla(plan: RehberAdimi[], olaylar: AdimOlayi[]): Adim[] {
  const liste: Adim[] = plan.map((p, i) => ({...p, id: `p${i + 1}`, hal: 'bekliyor'}));
  const acik = new Map<string, Adim>();
  for (const o of olaylar) {
    let a = plan.length ? (o.place ? liste[o.place - 1] : undefined) : acik.get(o.key);
    if (!a) {
      if (plan.length) continue;
      a = {id: `o${o.seq}`, key: o.key, title: o.title, explain: o.explain ?? '', hal: 'bekliyor'};
      liste.push(a);
    }
    a.hal = HAL[o.state];
    if (o.expect) a.beklenen = o.expect;
    if (o.saw) a.gorulen = o.saw;
    const an = Date.parse(o.at);
    a.basladi ??= an;
    if (a.hal === 'oldu' || a.hal === 'olmadi' || a.hal === 'gecildi') {
      a.bitti = an;
      acik.delete(o.key);
    } else acik.set(o.key, a);
  }
  return liste;
}

interface CanliBaglami {
  durum?: RehberDurumu;
  adimlar: Adim[];
  acik: boolean;
  baslat: (mode: Bicim, scenario: string, screen?: string) => Promise<void>;
  /** Duraklat, sonraki, durdur, hız, onay: dönen durum yazılır. */
  yap: (is: () => Promise<RehberDurumu>) => Promise<void>;
  kapat: () => Promise<void>;
}
const Baglam = createContext<CanliBaglami | null>(null);

export function CanliSaglayici({children}: {children: ReactNode}) {
  const {dil} = useDil();
  const islem = useIslem();
  const [durum, setDurum] = useState<RehberDurumu>();
  const [olaylar, setOlaylar] = useState<AdimOlayi[]>([]);
  const [acik, setAcik] = useState(false);

  // Arayüz yenilendiyse süren gösteriye geri bağlanır.
  useEffect(() => {
    kabuk.rehberDurumu().then(
      ({status, steps}) => {
        if (!status?.active) return;
        setDurum(status);
        setOlaylar(steps);
        setAcik(true);
      },
      () => undefined,
    );
  }, []);

  useKabukOlayi('sidecar://event', ({event, data}) => {
    if (event === 'guide') setDurum(data as RehberDurumu);
    if (!acik) return;
    // Örnek Luca'nın adımları "guide.step", gerçek Luca'nınkiler "helper.step".
    const gercek = durum?.mode && durum.mode !== 'gosterim';
    if (event === (gercek ? 'helper.step' : 'guide.step')) {
      const o = data as AdimOlayi;
      setOlaylar((e) => (e.some((x) => x.seq === o.seq) ? e : [...e, o]));
    }
  });

  const baslat = useCallback(
    async (mode: Bicim, scenario: string, screen = '') => {
      setOlaylar([]);
      setDurum({active: true, mode, scenario, speed: 'normal', paused: false, plan: [], window_open: false});
      setAcik(true);
      const window = await kabuk.rehberDuzeni(true).catch(() => null);
      const d = await islem(() => kabuk.rehberBaslat({scenario, screen, mode, speed: 'normal', lang: dil, window}));
      if (d) {
        setDurum((simdi) => (simdi?.result ? simdi : d));
        return;
      }
      setAcik(false);
      await kabuk.rehberDuzeni(false).catch(() => null);
    },
    [dil, islem],
  );
  const yap = useCallback(
    async (is: () => Promise<RehberDurumu>) => {
      const d = await islem(is);
      if (d) setDurum(d);
    },
    [islem],
  );
  const kapat = useCallback(async () => {
    await islem(kabuk.rehberKapat);
    await kabuk.rehberDuzeni(false).catch(() => null);
    setAcik(false);
  }, [islem]);

  const adimlar = useMemo(() => adimlariTopla(durum?.plan ?? [], olaylar), [durum?.plan, olaylar]);
  const deger = useMemo(() => ({durum, adimlar, acik, baslat, yap, kapat}), [acik, adimlar, baslat, durum, kapat, yap]);
  return <Baglam value={deger}>{children}</Baglam>;
}

export function useCanli(): CanliBaglami {
  const b = use(Baglam);
  if (!b) throw new Error('CanliSaglayici yok');
  return b;
}
