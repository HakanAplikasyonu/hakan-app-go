import {Heading} from '@astryxdesign/core/Heading';
import {useToast} from '@astryxdesign/core/Toast';
import type {LucideIcon} from 'lucide-react';
import {useCallback, type ReactNode} from 'react';
import {hataMetni} from './hata';
import {useDil, type Anahtar} from './i18n';

/** Bölüm başlığı: ne olduğu, tek cümle ve varsa asıl eylem. */
export function SayfaBasi({baslik, aciklama, uc}: {baslik: string; aciklama?: string; uc?: ReactNode}) {
  return (
    <header className="sayfa-basi">
      <div>
        <Heading level={1}>{baslik}</Heading>
        {aciklama ? <p>{aciklama}</p> : null}
      </div>
      {uc}
    </header>
  );
}

/** Başlığı dışarıda, satırları tek yüzeyde duran ayar grubu. */
export function Grup({baslik, aciklama, uc, children}: {baslik?: string; aciklama?: string; uc?: ReactNode; children: ReactNode}) {
  return (
    <section className="grup">
      {baslik ? (
        <div className="grup-basi">
          <Heading level={2}>{baslik}</Heading>
          {uc}
        </div>
      ) : null}
      <div className="grup-yuzey">{children}</div>
      {aciklama ? <p className="grup-notu">{aciklama}</p> : null}
    </section>
  );
}

/** İkonlu ayar satırı: solda ne olduğu, sağda denetimi. */
export function Satir({ikon: Ikon, baslik, aciklama, uc, alt}: {ikon?: LucideIcon; baslik: ReactNode; aciklama?: ReactNode; uc?: ReactNode; alt?: ReactNode}) {
  return (
    <div className="satir">
      {Ikon ? (
        <span className="satir-ikon">
          <Ikon size={17} strokeWidth={1.9} aria-hidden />
        </span>
      ) : null}
      <div className="satir-metin">
        <span className="satir-baslik">{baslik}</span>
        {aciklama ? <span className="satir-aciklama">{aciklama}</span> : null}
        {alt}
      </div>
      {uc ? <div className="satir-uc">{uc}</div> : null}
    </div>
  );
}

/**
 * Kabuk çağrısını yürütür: hata bildirim olarak görünür, başarıda istenirse
 * ileti gösterilir. Çağrı başarısızsa `undefined` döner.
 */
export function useIslem() {
  const {t, dil} = useDil();
  const bildir = useToast();
  return useCallback(
    async <T,>(is: () => Promise<T>, basari?: Anahtar): Promise<T | undefined> => {
      try {
        const sonuc = await is();
        if (basari) bildir({body: t(basari)});
        return sonuc;
      } catch (e) {
        bildir({body: hataMetni(e, t, dil), type: 'error'});
        return undefined;
      }
    },
    [bildir, dil, t],
  );
}

/** Bugünse saat, dünse "dün", eskiyse tarih. */
export function useKisaZaman() {
  const {t, dil} = useDil();
  return useCallback(
    (iso?: string | null) => {
      const d = iso ? new Date(iso) : null;
      if (!d || Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return '';
      const dun = new Date();
      if (d.toDateString() === dun.toDateString()) return d.toLocaleTimeString(dil, {timeStyle: 'short'});
      dun.setDate(dun.getDate() - 1);
      if (d.toDateString() === dun.toDateString()) return t('common.yesterday');
      return d.toLocaleDateString(dil, {day: 'numeric', month: 'short'});
    },
    [dil, t],
  );
}
