import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Button} from '@astryxdesign/core/Button';
import {CircleAlert, Hourglass, TriangleAlert} from 'lucide-react';
import {useState} from 'react';
import {useDil, type Anahtar} from '../i18n';
import {klasorEtiketi, useMerkez} from '../merkez';
import {useIslem} from '../ortak';
import type {Cozum, Sorun, SorunYeri} from '../sorunlar';
import {kabuk} from '../tauri/kabuk';
import type {Klasor} from '../tauri/turler';
import {useGezinme} from './gezinme';

const DUGME: Record<Cozum['tur'], Anahtar> = {
  hizmet: 'problems.fix_service',
  yenile: 'problems.fix_retry',
  'klasor-cikar': 'problems.fix_folder',
  yoksay: 'problems.fix_ignore',
  'luca-penceresi': 'problems.fix_luca_window',
  'luca-kodu': 'problems.fix_luca_code',
  'luca-izni': 'problems.fix_luca_consent',
  'luca-ayari': 'problems.fix_luca_login',
  'sgk-ayari': 'problems.fix_sgk',
};
const IKON = {dur: CircleAlert, bak: TriangleAlert, bekler: Hourglass};

/** Bir sorunu tek tıkla çözen işlev; gerekirse ilgili ekrana götürür. */
export function useCozum() {
  const m = useMerkez();
  const {git} = useGezinme();
  const islem = useIslem();
  return async (c: Cozum) => {
    switch (c.tur) {
      case 'hizmet':
        await islem(kabuk.hizmetiYenidenBaslat, 'problems.fixed_service');
        return m.yenile();
      case 'yenile':
        return m.yenile();
      case 'yoksay':
        return m.yoksay(c.anahtar);
      case 'luca-penceresi': {
        const y = await islem(() => kabuk.lucaGoster(true, false));
        if (y) m.setYardimci(y);
        return;
      }
      case 'luca-kodu':
        return m.setKodAcik(true);
      case 'luca-izni': {
        const y = await islem(kabuk.ofisIzniVer, 'problems.fixed_consent');
        if (y) m.setYardimci(y);
        return;
      }
      case 'luca-ayari':
        return git('baglantilar', 'luca');
      case 'sgk-ayari':
        return git('baglantilar', 'sgk');
      case 'klasor-cikar':
        await islem(() => kabuk.klasorCikar(c.klasor.path));
        return m.yenile();
    }
  };
}

/** Sorunlar: ne oldu, belge etkilendi mi, tek düzeltme düğmesi. */
export function SorunListesi({yerler}: {yerler?: SorunYeri[]}) {
  const {t} = useDil();
  const {sorunlar} = useMerkez();
  const coz = useCozum();
  const [cikar, setCikar] = useState<Klasor>();
  const liste = yerler ? sorunlar.filter((s) => yerler.includes(s.yer)) : sorunlar;
  if (!liste.length) return null;
  const uygula = (s: Sorun) => {
    if (s.cozum?.tur === 'klasor-cikar') setCikar(s.cozum.klasor);
    else if (s.cozum) return coz(s.cozum);
  };
  return (
    <section className="sorunlar" aria-label={t('problems.list')}>
      {liste.map((s) => {
        const Ikon = IKON[s.onem];
        return (
          <article key={s.id} className="sorun" data-onem={s.onem}>
            <Ikon size={18} strokeWidth={2} aria-hidden />
            <div>
              <strong>{s.baslik}</strong>
              <p>{s.neden}</p>
            </div>
            {s.cozum ? <Button label={t(DUGME[s.cozum.tur])} variant={s.onem === 'dur' ? 'primary' : 'secondary'} clickAction={() => uygula(s)} /> : null}
          </article>
        );
      })}
      <AlertDialog
        isOpen={!!cikar}
        onOpenChange={(acik) => {
          if (!acik) setCikar(undefined);
        }}
        title={t('documents.remove_title')}
        description={t('documents.remove_body', {name: cikar ? klasorEtiketi(cikar) : ''})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('documents.remove')}
        onAction={async () => {
          if (cikar) await coz({tur: 'klasor-cikar', klasor: cikar});
          setCikar(undefined);
        }}
      />
    </section>
  );
}
