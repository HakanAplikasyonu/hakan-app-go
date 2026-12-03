import {RadioList, RadioListItem} from '@astryxdesign/core/RadioList';
import {SegmentedControl, SegmentedControlItem} from '@astryxdesign/core/SegmentedControl';
import {Languages} from 'lucide-react';
import {useGorunum, type Kip, type Palet} from '../gorunum';
import {DILLER, useDil, type Dil} from '../i18n';
import {TacIsareti} from '../marka/Tac';
import {Grup, SayfaBasi, Satir} from './ortak';

/** Seçilecek görünümün küçük pencere çizimi. */
function Onizleme({palet, kip}: {palet: Palet; kip: Kip}) {
  const yari = (k: 'light' | 'dark') => (
    <span className="mini" data-mini={`${palet}-${k}`} key={k}>
      <span className="mini-menu">
        <TacIsareti />
        <i />
        <i />
        <i />
      </span>
      <span className="mini-icerik">
        <b />
        <i />
        <i />
      </span>
    </span>
  );
  return <span className="onizleme">{kip === 'system' ? [yari('light'), yari('dark')] : yari(kip)}</span>;
}

export function Gorunum() {
  const {t, dil, dilSec} = useDil();
  const {palet, kip, paletSec, kipSec} = useGorunum();
  const onizlemeKipi = kip === 'dark' ? 'dark' : 'light';
  return (
    <>
      <SayfaBasi baslik={t('settings.nav_look')} aciklama={t('settings.look_note')} />
      <RadioList containerClassName="secenekler iki" label={t('settings.palette')} orientation="horizontal" value={palet} onChange={(v) => paletSec(v as Palet)}>
        <RadioListItem value="m3" aria-label={t('settings.palette_m3')} label={<><Onizleme palet="m3" kip={onizlemeKipi} /><span className="secenek-adi">{t('settings.palette_m3')}</span></>} />
        <RadioListItem value="n3" aria-label={t('settings.palette_n3')} label={<><Onizleme palet="n3" kip={onizlemeKipi} /><span className="secenek-adi">{t('settings.palette_n3')}</span></>} />
      </RadioList>
      <RadioList containerClassName="secenekler uc" label={t('settings.mode')} orientation="horizontal" value={kip} onChange={(v) => kipSec(v as Kip)}>
        <RadioListItem value="light" aria-label={t('settings.mode_light')} label={<><Onizleme palet={palet} kip="light" /><span className="secenek-adi">{t('settings.mode_light')}</span></>} />
        <RadioListItem value="dark" aria-label={t('settings.mode_dark')} label={<><Onizleme palet={palet} kip="dark" /><span className="secenek-adi">{t('settings.mode_dark')}</span></>} />
        <RadioListItem value="system" aria-label={t('settings.mode_system')} label={<><Onizleme palet={palet} kip="system" /><span className="secenek-adi">{t('settings.mode_system')}</span></>} />
      </RadioList>
      <Grup>
        <Satir
          ikon={Languages}
          baslik={t('settings.lang_title')}
          aciklama={t('settings.lang_note')}
          uc={
            <SegmentedControl label={t('settings.lang_title')} value={dil} onChange={(v) => dilSec(v as Dil)}>
              {Object.entries(DILLER).map(([kod, d]) => (
                <SegmentedControlItem key={kod} value={kod} label={d.ad} />
              ))}
            </SegmentedControl>
          }
        />
      </Grup>
    </>
  );
}
