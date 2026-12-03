import {Tab, TabList} from '@astryxdesign/core/TabList';
import type {ReactNode} from 'react';
import {useDil, type Anahtar} from '../i18n';
import {useGezinme, type AyarBolumu} from '../kabuk/gezinme';
import {SayfaBasi} from '../ortak';
import {Duzen} from './Duzen';
import {Gorunum} from './Gorunum';
import {Guncellemeler} from './Guncellemeler';
import {Uygulama} from './Uygulama';

const BOLUMLER: Record<AyarBolumu, {baslik: Anahtar; ekran: () => ReactNode}> = {
  uygulama: {baslik: 'settings.nav_app', ekran: Uygulama},
  gorunum: {baslik: 'settings.nav_look', ekran: Gorunum},
  duzen: {baslik: 'settings.nav_layout', ekran: Duzen},
  guncelleme: {baslik: 'settings.nav_update', ekran: Guncellemeler},
};

export function Ayarlar() {
  const {t} = useDil();
  const {alt, git} = useGezinme();
  const secili = alt && alt in BOLUMLER ? (alt as AyarBolumu) : 'uygulama';
  const Ekran = BOLUMLER[secili].ekran;
  return (
    <>
      <SayfaBasi baslik={t('settings.title')} />
      <TabList value={secili} onChange={(b) => git('ayarlar', b as AyarBolumu)} aria-label={t('settings.title')} hasDivider>
        {(Object.keys(BOLUMLER) as AyarBolumu[]).map((b) => (
          <Tab key={b} value={b} label={t(BOLUMLER[b].baslik)} />
        ))}
      </TabList>
      <Ekran />
    </>
  );
}
