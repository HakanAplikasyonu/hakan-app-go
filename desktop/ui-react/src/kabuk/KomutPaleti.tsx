import {CommandPalette, CommandPaletteInput} from '@astryxdesign/core/CommandPalette';
import {createStaticSource} from '@astryxdesign/core/Typeahead';
import {useEffect, useMemo} from 'react';
import {useDil} from '../i18n';
import {useMerkez} from '../merkez';
import {useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import {useGezinme, type Alt, type Sayfa} from './gezinme';

interface Komut {
  id: string;
  label: string;
  yap: () => unknown;
}

/** Ctrl/Cmd+K: her ekrana ve sık işlere yazarak gidilir. */
export function KomutPaleti({acik, setAcik}: {acik: boolean; setAcik: (a: boolean) => void}) {
  const {t} = useDil();
  const {git} = useGezinme();
  const m = useMerkez();
  const islem = useIslem();
  useEffect(() => {
    const bas = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setAcik(!acik);
      }
    };
    window.addEventListener('keydown', bas);
    return () => window.removeEventListener('keydown', bas);
  }, [acik, setAcik]);

  const komutlar = useMemo<Komut[]>(() => {
    const ekran = (id: string, label: string, sayfa: Sayfa, alt?: Alt): Komut => ({id, label, yap: () => git(sayfa, alt)});
    return [
      ekran('ozet', t('nav.ozet'), 'ozet'),
      ekran('aktarimlar', t('nav.aktarimlar'), 'aktarimlar'),
      ekran('belgeler', t('nav.belgeler'), 'belgeler'),
      ekran('klasor', t('documents.add'), 'belgeler', 'klasor-ekle'),
      ekran('web', t('nav.web'), 'web'),
      ekran('baglantilar', t('nav.baglantilar'), 'baglantilar'),
      ekran('luca', t('palette.luca'), 'baglantilar', 'luca'),
      ekran('sgk', t('palette.sgk'), 'baglantilar', 'sgk'),
      ekran('rehber', t('nav.rehber'), 'rehber'),
      ekran('ayarlar', t('nav.ayarlar'), 'ayarlar'),
      ekran('gorunum', t('settings.nav_look'), 'ayarlar', 'gorunum'),
      ekran('guncelleme', t('settings.nav_update'), 'ayarlar', 'guncelleme'),
      ekran('yardim', t('nav.yardim'), 'yardim'),
      {
        id: 'duraklat',
        label: t(m.duraklatildi ? 'settings.resume' : 'settings.pause'),
        yap: async () => {
          const p = await islem(() => kabuk.izlemeyiDuraklat(!m.duraklatildi));
          if (p !== undefined) m.setDuraklatildi(p);
        },
      },
    ];
  }, [git, islem, m, t]);

  return (
    <CommandPalette
      isOpen={acik}
      onOpenChange={setAcik}
      label={t('palette.title')}
      searchSource={createStaticSource(komutlar)}
      input={<CommandPaletteInput placeholder={t('palette.placeholder')} />}
      emptySearchText={t('palette.empty')}
      onValueChange={(id) => {
        setAcik(false);
        void komutlar.find((k) => k.id === id)?.yap();
      }}
    />
  );
}
