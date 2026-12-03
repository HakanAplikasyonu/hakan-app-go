// "Neler yapabiliyorum?" (#1036): HAKAN işini sizin Luca'nızda gösterir.
// "Göster" Luca'yı açar, kayıtlı hesapla girer, ekranı açıp düğmeleri tek tek
// çerçeveler; uygulama yanına geçip adımları yazar (canli/LiveGuide.tsx).
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {Play} from 'lucide-react';
import {useEffect, useState} from 'react';
import {useLiveGuide} from '../live/state';
import {useLanguage} from '../i18n';
import {useNavigation} from '../shell/navigation';
import {LucaState} from '../luca/LucaState';
import {useHub} from '../hub';
import {Group, PageHeader, Row, useAction} from '../common';
import {shell} from '../tauri/shell';
import type {GuideScreen} from '../tauri/types';

export function Guide() {
  const {t, language} = useLanguage();
  const action = useAction();
  const {go} = useNavigation();
  const {helper, lucaLogin} = useHub();
  const {start} = useLiveGuide();
  const [screens, setScreens] = useState<GuideScreen[]>([]);
  const map = helper?.map?.version;
  useEffect(() => {
    void action(() => shell.guideList(language)).then((l) => l && setScreens(l.screens));
  }, [language, map, action]);
  const busy = !!helper?.current;
  if (helper?.map?.placeholder) {
    return (
      <>
        <PageHeader title={t('nav.guide')} description={t('guide.intro')} />
        <Banner status="info" title={t('guide.no_map')} description={t('guide.no_map_note')} endContent={<Button label={t('guide.teach')} onClick={() => go('help')} />} />
      </>
    );
  }
  return (
    <>
      <PageHeader title={t('nav.guide')} description={t('guide.intro')} />
      {lucaLogin && !lucaLogin.saved ? (
        <Banner status="info" title={t('guide.no_login')} description={t('guide.no_login_note')} endContent={<Button label={t('guide.add_login')} onClick={() => go('connections', 'luca')} />} />
      ) : null}
      <article className="scenario scenario-full">
        <div>
          <h2>{t('guide.all_title')}</h2>
          <p>{t('guide.all_note')}</p>
          <LucaState />
        </div>
        <div className="scenario-footer">
          <Button variant="primary" size="lg" label={t('guide.all_start')} icon={<Play size={15} aria-hidden />} isDisabled={busy} clickAction={() => start('check')} />
        </div>
      </article>
      <Group title={t('guide.screens')}>
        {screens.map((e) => (
          <Row
            key={e.id}
            title={e.title}
            description={e.known ? e.explain : t('guide.unknown')}
            end={e.known ? <Button label={t('guide.show')} aria-label={t('guide.show_what', {what: e.title})} isDisabled={busy} clickAction={() => start('check', e.id)} /> : null}
          />
        ))}
      </Group>
      <Group title={t('guide.real')}>
        <Row
          title={t('guide.real_title')}
          description={t('guide.real_note')}
          end={<Button label={t('guide.real_start')} isDisabled={busy} clickAction={() => start('real')} />}
        />
      </Group>
    </>
  );
}
