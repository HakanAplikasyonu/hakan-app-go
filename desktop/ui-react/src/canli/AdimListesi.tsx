import {Check, CircleDashed, Hand, Loader, Pause, X, type LucideIcon} from 'lucide-react';
import {useEffect, useRef} from 'react';
import {useDil} from '../i18n';
import type {Adim, AdimHali} from './durum';

const IKON: Record<AdimHali, LucideIcon> = {bekliyor: CircleDashed, suruyor: Loader, duruyor: Pause, oldu: Check, olmadi: X, gecildi: Hand};

export const saniye = (a: Adim, simdi?: number) => {
  const son = a.bitti ?? simdi;
  return a.basladi && son ? Math.max(0, (son - a.basladi) / 1000) : undefined;
};

/** Adımlar sırayla; süren adım hep görünürde kalır. */
export function AdimListesi({adimlar, bitti}: {adimlar: Adim[]; bitti?: boolean}) {
  const {t, dil} = useDil();
  const liste = useRef<HTMLOListElement>(null);
  const suren = bitti ? undefined : adimlar.findLast((a) => a.hal !== 'bekliyor')?.id;
  useEffect(() => {
    liste.current?.querySelector('[aria-current]')?.scrollIntoView({block: 'nearest', behavior: 'smooth'});
  }, [suren]);
  return (
    <ol className="adimlar" ref={liste}>
      {adimlar.map((a) => {
        const Ikon = IKON[a.hal];
        const sn = saniye(a);
        return (
          <li key={a.id} data-hal={a.hal} aria-current={a.id === suren ? 'step' : undefined}>
            <span className="adim-isareti">
              <Ikon size={13} strokeWidth={2.6} aria-label={t(`guide.step_${a.hal}`)} />
            </span>
            <span className="adim-adi">{a.title}</span>
            {a.bitti && sn !== undefined ? <span className="zaman">{t('guide.seconds', {n: sn.toLocaleString(dil, {maximumFractionDigits: 1})})}</span> : null}
          </li>
        );
      })}
    </ol>
  );
}
