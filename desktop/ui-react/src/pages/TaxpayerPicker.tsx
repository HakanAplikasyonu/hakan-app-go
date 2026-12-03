import {Banner} from '@astryxdesign/core/Banner';
import {Selector} from '@astryxdesign/core/Selector';
import {useEffect} from 'react';
import {useLanguage} from '../i18n';
import {useHub} from '../hub';

/** Aranabilir mükellef seçimi. Liste yüklenemediyse nedenini söyler. */
export function TaxpayerPicker({value, onChange}: {value: string; onChange: (id: string) => void}) {
  const {t} = useLanguage();
  const {taxpayers, taxpayerError, loadTaxpayers} = useHub();
  // Sonradan atanan mükellef de listeye gelir.
  useEffect(() => {
    void loadTaxpayers();
  }, [loadTaxpayers]);
  if (!taxpayers.length) return <Banner status={taxpayerError ? 'error' : 'info'} title={taxpayerError || t('common.no_taxpayer')} />;
  return (
    <Selector
      label={t('settings.sgk_taxpayer')}
      placeholder={t('settings.sgk_taxpayer_pick')}
      searchPlaceholder={t('settings.sgk_taxpayer_search')}
      hasSearch
      size="lg"
      options={taxpayers.map((m) => ({value: m.id, label: m.name}))}
      value={value || undefined}
      onChange={onChange}
    />
  );
}
