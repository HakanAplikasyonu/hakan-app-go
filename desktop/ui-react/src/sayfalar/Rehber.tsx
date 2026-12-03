// "Neler yapabiliyorum?" (#1036): HAKAN işini sizin Luca'nızda gösterir.
// "Göster" Luca'yı açar, kayıtlı hesapla girer, ekranı açıp düğmeleri tek tek
// çerçeveler; uygulama yanına geçip adımları yazar (canli/Canli.tsx).
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {Play} from 'lucide-react';
import {useEffect, useState} from 'react';
import {useCanli} from '../canli/durum';
import {useDil} from '../i18n';
import {useGezinme} from '../kabuk/gezinme';
import {LucaHali} from '../luca/LucaHali';
import {useMerkez} from '../merkez';
import {Grup, SayfaBasi, Satir, useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import type {RehberEkrani} from '../tauri/turler';

export function Rehber() {
  const {t, dil} = useDil();
  const islem = useIslem();
  const {git} = useGezinme();
  const {yardimci, lucaGirisi} = useMerkez();
  const {baslat} = useCanli();
  const [ekranlar, setEkranlar] = useState<RehberEkrani[]>([]);
  const harita = yardimci?.map?.version;
  useEffect(() => {
    void islem(() => kabuk.rehberListesi(dil)).then((l) => l && setEkranlar(l.screens));
  }, [dil, harita, islem]);
  const mesgul = !!yardimci?.current;
  if (yardimci?.map?.placeholder) {
    return (
      <>
        <SayfaBasi baslik={t('nav.rehber')} aciklama={t('guide.intro')} />
        <Banner status="info" title={t('guide.no_map')} description={t('guide.no_map_note')} endContent={<Button label={t('guide.teach')} onClick={() => git('yardim')} />} />
      </>
    );
  }
  return (
    <>
      <SayfaBasi baslik={t('nav.rehber')} aciklama={t('guide.intro')} />
      {lucaGirisi && !lucaGirisi.saved ? (
        <Banner status="info" title={t('guide.no_login')} description={t('guide.no_login_note')} endContent={<Button label={t('guide.add_login')} onClick={() => git('baglantilar', 'luca')} />} />
      ) : null}
      <article className="senaryo senaryo-tam">
        <div>
          <h2>{t('guide.all_title')}</h2>
          <p>{t('guide.all_note')}</p>
          <LucaHali />
        </div>
        <div className="senaryo-alt">
          <Button variant="primary" size="lg" label={t('guide.all_start')} icon={<Play size={15} aria-hidden />} isDisabled={mesgul} clickAction={() => baslat('kontrol')} />
        </div>
      </article>
      <Grup baslik={t('guide.screens')}>
        {ekranlar.map((e) => (
          <Satir
            key={e.id}
            baslik={e.title}
            aciklama={e.known ? e.explain : t('guide.unknown')}
            uc={e.known ? <Button label={t('guide.show')} aria-label={t('guide.show_what', {what: e.title})} isDisabled={mesgul} clickAction={() => baslat('kontrol', e.id)} /> : null}
          />
        ))}
      </Grup>
      <Grup baslik={t('guide.real')}>
        <Satir
          baslik={t('guide.real_title')}
          aciklama={t('guide.real_note')}
          uc={<Button label={t('guide.real_start')} isDisabled={mesgul} clickAction={() => baslat('gercek')} />}
        />
      </Grup>
    </>
  );
}
