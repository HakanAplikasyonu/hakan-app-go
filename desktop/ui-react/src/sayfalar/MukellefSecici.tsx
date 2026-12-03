import {Banner} from '@astryxdesign/core/Banner';
import {Selector} from '@astryxdesign/core/Selector';
import {useEffect} from 'react';
import {useDil} from '../i18n';
import {useMerkez} from '../merkez';

/** Aranabilir mükellef seçimi. Liste yüklenemediyse nedenini söyler. */
export function MukellefSecici({value, onChange}: {value: string; onChange: (id: string) => void}) {
  const {t} = useDil();
  const {mukellefler, mukellefHatasi, mukellefleriYukle} = useMerkez();
  // Sonradan atanan mükellef de listeye gelir.
  useEffect(() => {
    void mukellefleriYukle();
  }, [mukellefleriYukle]);
  if (!mukellefler.length) return <Banner status={mukellefHatasi ? 'error' : 'info'} title={mukellefHatasi || t('common.no_taxpayer')} />;
  return (
    <Selector
      label={t('settings.sgk_taxpayer')}
      placeholder={t('settings.sgk_taxpayer_pick')}
      searchPlaceholder={t('settings.sgk_taxpayer_search')}
      hasSearch
      size="lg"
      options={mukellefler.map((m) => ({value: m.id, label: m.ad}))}
      value={value || undefined}
      onChange={onChange}
    />
  );
}
