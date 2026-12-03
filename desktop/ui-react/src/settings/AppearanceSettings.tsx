import {RadioList, RadioListItem} from '@astryxdesign/core/RadioList';
import {SegmentedControl, SegmentedControlItem} from '@astryxdesign/core/SegmentedControl';
import {Languages} from 'lucide-react';
import {useAppearance, type ColorMode, type Palette} from '../appearance';
import {LANGUAGES, useLanguage, type Language} from '../i18n';
import {CrownMark} from '../brand/Crown';
import {Group, Row} from '../common';

/** Seçilecek görünümün küçük pencere çizimi. */
function Preview({palette, mode}: {palette: Palette; mode: ColorMode}) {
  const half = (k: 'light' | 'dark') => (
    <span className="mini" data-mini={`${palette}-${k}`} key={k}>
      <span className="mini-menu">
        <CrownMark />
        <i />
        <i />
        <i />
      </span>
      <span className="mini-content">
        <b />
        <i />
        <i />
      </span>
    </span>
  );
  return <span className="preview">{mode === 'system' ? [half('light'), half('dark')] : half(mode)}</span>;
}

export function Appearance() {
  const {t, language, chooseLanguage} = useLanguage();
  const {palette, mode, choosePalette, chooseMode} = useAppearance();
  const previewMode = mode === 'dark' ? 'dark' : 'light';
  return (
    <>
      <RadioList containerClassName="options" label={t('settings.palette')} orientation="horizontal" value={palette} onChange={(v) => choosePalette(v as Palette)}>
        <RadioListItem value="m3" aria-label={t('settings.palette_m3')} label={<><Preview palette="m3" mode={previewMode} /><span className="option-name">{t('settings.palette_m3')}</span></>} />
        <RadioListItem value="n3" aria-label={t('settings.palette_n3')} label={<><Preview palette="n3" mode={previewMode} /><span className="option-name">{t('settings.palette_n3')}</span></>} />
      </RadioList>
      <RadioList containerClassName="options" label={t('settings.mode')} orientation="horizontal" value={mode} onChange={(v) => chooseMode(v as ColorMode)}>
        <RadioListItem value="light" aria-label={t('settings.mode_light')} label={<><Preview palette={palette} mode="light" /><span className="option-name">{t('settings.mode_light')}</span></>} />
        <RadioListItem value="dark" aria-label={t('settings.mode_dark')} label={<><Preview palette={palette} mode="dark" /><span className="option-name">{t('settings.mode_dark')}</span></>} />
        <RadioListItem value="system" aria-label={t('settings.mode_system')} label={<><Preview palette={palette} mode="system" /><span className="option-name">{t('settings.mode_system')}</span></>} />
      </RadioList>
      <Group>
        <Row
          icon={Languages}
          title={t('settings.lang_title')}
          description={t('settings.lang_note')}
          end={
            <SegmentedControl label={t('settings.lang_title')} value={language} onChange={(v) => chooseLanguage(v as Language)}>
              {Object.entries(LANGUAGES).map(([code, d]) => (
                <SegmentedControlItem key={code} value={code} label={d.name} />
              ))}
            </SegmentedControl>
          }
        />
      </Group>
    </>
  );
}
