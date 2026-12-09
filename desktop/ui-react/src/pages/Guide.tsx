// "Neler yapabiliyorum?" (#1036): HAKAN işini sizin Luca'nızda gösterir.
// "Göster" Luca'yı açar, kayıtlı hesapla girer, ekranı açıp düğmeleri tek tek
// çerçeveler; uygulama yanına geçip adımları yazar (canli/LiveGuide.tsx).
// Örnek Luca kartları gerçek Luca'ya hiç gitmez: bu bilgisayarda açılan
// örnek Luca'da (sidecar/sampleluca) her düğmeye basılır.
import {Badge} from '@astryxdesign/core/Badge';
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
import type {GuideDemo, GuideScreen} from '../tauri/types';

export function Guide() {
  const {t, language} = useLanguage();
  const action = useAction();
  const {go} = useNavigation();
  const {helper, lucaLogin} = useHub();
  const {start} = useLiveGuide();
  const [screens, setScreens] = useState<GuideScreen[]>([]);
  const [demos, setDemos] = useState<GuideDemo[]>([]);
  const map = helper?.map?.version;
  useEffect(() => {
    void action(() => shell.guideList(language)).then((l) => {
      if (!l) return;
      setScreens(l.screens);
      setDemos(l.demos ?? []);
    });
  }, [language, map, action]);
  const busy = !!helper?.current;
  if (helper?.map?.placeholder) {
    return (
      <>
        <PageHeader title={t('nav.guide')} description={t('guide.intro')} />
        <Banner status="info" title={t('guide.no_map')} description={t('guide.no_map_note')} endContent={<Button label={t('guide.teach')} onClick={() => go('help')} />} />
        <Demos demos={demos} />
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
      <Demos demos={demos} />
    </>
  );
}

/** Örnek Luca kartları: gerçek Luca'ya bağlanmaz, ona hiçbir şey yazmaz. */
function Demos({demos}: {demos: GuideDemo[]}) {
  const {t} = useLanguage();
  const {start} = useLiveGuide();
  if (!demos.length) return null;
  return (
    <section className="scenario-section">
      <div className="scenario-section-header">
        <h2>{t('guide.demo')}</h2>
        <p>{t('guide.demo_note')}</p>
      </div>
      <div className="scenario-grid">
        {demos.map((d) => (
          <article key={d.id} className="scenario">
            <h2>{d.title}</h2>
            <p>{d.explain}</p>
            <div className="scenario-footer">
              <div className="scenario-expect">
                <Badge variant={d.must_stop ? 'info' : 'neutral'} label={t(d.must_stop ? 'guide.demo_expect_stop' : 'guide.demo_expect_ok')} />
                <span>{t('guide.demo_seconds', {n: d.seconds})}</span>
              </div>
              <Button label={t('guide.demo_start')} aria-label={t('guide.show_what', {what: d.title})} icon={<Play size={14} aria-hidden />} clickAction={() => start('demo', '', d.id)} />
            </div>
          </article>
        ))}
      </div>
    </section>
  );
}
