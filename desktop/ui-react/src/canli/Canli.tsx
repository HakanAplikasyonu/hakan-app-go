// Canlı izleme ekranı (#1036): adımlar, süren adımın ayrıntısı ve denetimler.
// Gösteride pencere ekranın solunda dar bir sütundur; tarayıcı sağındadır.
import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {SegmentedControl, SegmentedControlItem} from '@astryxdesign/core/SegmentedControl';
import {Spinner} from '@astryxdesign/core/Spinner';
import {useToast} from '@astryxdesign/core/Toast';
import {Copy, Pause, Play, RotateCcw, SkipForward, Square} from 'lucide-react';
import {useEffect, useState} from 'react';
import {useDil} from '../i18n';
import {lucaHali} from '../luca/LucaHali';
import {useMerkez} from '../merkez';
import {gorevTuru} from '../sayfalar/aktarim';
import {kabuk} from '../tauri/kabuk';
import type {Hiz, RehberDurumu, RehberOgesi} from '../tauri/turler';
import {AdimListesi, saniye} from './AdimListesi';
import {useCanli, type Adim} from './durum';

export function Canli() {
  const {t} = useDil();
  const {durum, adimlar, yap} = useCanli();
  const {yardimci, lucaGirisi} = useMerkez();
  const [durdurSorusu, setDurdurSorusu] = useState(false);
  if (!durum?.mode) return null;
  const kullanici = lucaHali(yardimci, lucaGirisi);
  const suren = adimlar.findLast((a) => a.hal !== 'bekliyor');
  const bitti = !durum.active;
  const biten = adimlar.filter((a) => a.bitti).length;
  const durdur = () => yap(kabuk.rehberDurdur);
  return (
    <main className="canli" data-bicim={durum.mode}>
      <header className="canli-bicim">
        <strong>{t(`guide.mode_${durum.mode}`)}</strong>
        <span>{t(`guide.mode_${durum.mode}_short`)}</span>
      </header>
      <section className="canli-ayrinti" aria-live="polite">
        {bitti && durum.result ? (
          <Sonuc sonuc={durum.result} adim={adimlar.findLast((a) => a.hal === 'olmadi')} />
        ) : durum.waiting === 'approval' && durum.review ? (
          <Onay is={durum.review} />
        ) : durum.waiting === 'task' ? (
          <div className="canli-bekleme">
            <Spinner size="sm" aria-label={t('guide.wait_task')} />
            <h1>{t('guide.wait_task')}</h1>
            <p>{t('guide.wait_task_note')}</p>
          </div>
        ) : kullanici === 'kod' || kullanici === 'elle' || kullanici === 'reddedildi' ? (
          <div className="canli-bekleme">
            <h1>{t(`guide.login_${kullanici}`)}</h1>
            <p>{t(`guide.login_${kullanici}_note`)}</p>
          </div>
        ) : suren ? (
          <AdimAyrintisi a={suren} />
        ) : (
          <div className="canli-bekleme">
            <Spinner size="sm" aria-label={t('guide.opening')} />
            <h1>{durum.title}</h1>
            <p>{t('guide.opening')}</p>
          </div>
        )}
      </section>
      {bitti && durum.result ? (
        <Ogeler ogeler={durum.result.items} />
      ) : (
        <section className="canli-adimlar">
          <h2>{durum.plan.length ? t('guide.progress', {n: biten, total: durum.plan.length}) : t('guide.steps')}</h2>
          <AdimListesi adimlar={adimlar} />
        </section>
      )}
      <footer className="canli-denetim">
        {bitti ? (
          <BittiDugmeleri />
        ) : (
          <>
            <div className="dugmeler">
              {durum.paused ? (
                <>
                  <Button variant="primary" label={t('guide.next')} icon={<SkipForward size={15} aria-hidden />} clickAction={() => yap(kabuk.rehberSonraki)} />
                  <Button label={t('guide.continue')} icon={<Play size={15} aria-hidden />} clickAction={() => yap(() => kabuk.rehberDuraklat(false))} />
                </>
              ) : (
                <Button variant="primary" label={t('guide.pause')} icon={<Pause size={15} aria-hidden />} isDisabled={!suren || !!durum.waiting} clickAction={() => yap(() => kabuk.rehberDuraklat(true))} />
              )}
              <Button label={t('guide.stop')} icon={<Square size={14} aria-hidden />} clickAction={async () => (durum.mode === 'gercek' && suren ? setDurdurSorusu(true) : durdur())} />
            </div>
            <SegmentedControl size="sm" label={t('guide.speed')} value={durum.speed} onChange={(h) => void yap(() => kabuk.rehberHizi(h as Hiz))}>
              <SegmentedControlItem value="normal" label={t('guide.speed_normal')} />
              <SegmentedControlItem value="yavas" label={t('guide.speed_yavas')} />
            </SegmentedControl>
          </>
        )}
      </footer>
      <AlertDialog
        isOpen={durdurSorusu}
        onOpenChange={setDurdurSorusu}
        title={t('guide.stop_title')}
        description={t('guide.stop_body')}
        cancelLabel={t('guide.stop_keep')}
        actionLabel={t('guide.stop')}
        onAction={async () => {
          await durdur();
          setDurdurSorusu(false);
        }}
      />
    </main>
  );
}

function AdimAyrintisi({a}: {a: Adim}) {
  const {t, dil} = useDil();
  const [simdi, setSimdi] = useState(() => Date.now());
  useEffect(() => {
    if (a.bitti) return;
    const z = setInterval(() => setSimdi(Date.now()), 200);
    return () => clearInterval(z);
  }, [a.bitti, a.id]);
  const sn = saniye(a, simdi);
  return (
    <div className="canli-adim" data-hal={a.hal}>
      <span className="canli-hal">
        {t(`guide.step_${a.hal}`)}
        {sn === undefined ? null : <span className="zaman">{t('guide.seconds', {n: sn.toLocaleString(dil, {minimumFractionDigits: 1, maximumFractionDigits: 1})})}</span>}
      </span>
      <h1>{a.title}</h1>
      {a.explain ? <p>{a.explain}</p> : null}
      {a.beklenen || a.gorulen ? (
        <dl>
          {a.beklenen ? (
            <div>
              <dt>{t('guide.expect')}</dt>
              <dd>{a.beklenen}</dd>
            </div>
          ) : null}
          {a.gorulen ? (
            <div>
              <dt>{t('guide.saw')}</dt>
              <dd>{a.gorulen}</dd>
            </div>
          ) : null}
        </dl>
      ) : null}
    </div>
  );
}

/** Gerçek iş: Luca'ya ne yazılacağı ve onay. */
function Onay({is}: {is: NonNullable<RehberDurumu['review']>}) {
  const {t} = useDil();
  const {yap} = useCanli();
  const satirlar: [string, string | number][] = [
    [t('common.taxpayer'), is.taxpayer],
    [t('guide.review_kind'), gorevTuru(is.kind, t)],
    [t('guide.review_period'), is.period ?? ''],
    [t('guide.review_files'), is.files],
    [t('guide.review_entries'), is.entries],
    [t('guide.review_accounts'), is.accounts],
  ];
  return (
    <div className="canli-adim">
      <h1>{t(is.writes ? 'guide.review_writes' : 'guide.review_reads')}</h1>
      <dl className="onay-listesi">
        {satirlar
          .filter(([, d]) => d)
          .map(([ad, d]) => (
            <div key={ad}>
              <dt>{ad}</dt>
              <dd>{d}</dd>
            </div>
          ))}
      </dl>
      <div className="dugmeler">
        <Button variant="primary" size="lg" label={t('guide.approve')} clickAction={() => yap(() => kabuk.rehberOnayi(true))} />
        <Button variant="ghost" size="lg" label={t('guide.not_now')} clickAction={() => yap(() => kabuk.rehberOnayi(false))} />
      </div>
    </div>
  );
}

function Sonuc({sonuc, adim}: {sonuc: NonNullable<RehberDurumu['result']>; adim?: Adim}) {
  const {t} = useDil();
  const {durum} = useCanli();
  const mode = durum?.mode ?? 'kontrol';
  return (
    <div className="canli-adim" data-hal={sonuc.outcome === 'ok' ? 'oldu' : 'olmadi'}>
      <span className="canli-hal">{durum?.title || t(`guide.mode_${mode}`)}</span>
      <h1>{t(sonuc.outcome === 'ok' ? `guide.ok_${mode}` : `guide.end_${sonuc.outcome}`)}</h1>
      <p>{sonuc.outcome === 'ok' ? t(`guide.ok_${mode}_note`) : adim ? t('guide.end_at', {step: adim.title}) : null}</p>
      {sonuc.outcome === 'stopped' && adim?.gorulen ? (
        <dl>
          <div>
            <dt>{t('guide.saw')}</dt>
            <dd>{adim.gorulen}</dd>
          </div>
        </dl>
      ) : null}
      {sonuc.written ? (
        <Banner status="warning" title={t(`guide.written_${sonuc.written}`)} description={t(`guide.written_${sonuc.written}_where`)} />
      ) : null}
    </div>
  );
}

/** Düğme düğme sonuç. */
function Ogeler({ogeler}: {ogeler: RehberOgesi[]}) {
  const {t} = useDil();
  const say = (s: RehberOgesi['state']) => ogeler.filter((o) => o.state === s).length;
  const neden = (o: RehberOgesi) => {
    if (o.state === 'done') return o.count > 1 ? t('guide.item_times', {n: o.count}) : '';
    if (o.reason === 'haritada_yok' || o.reason === 'sonra_gorunur') return t(`guide.reason_${o.reason}`);
    return o.state === 'skipped' ? t('guide.reason_not_pressed') : t('guide.reason_not_found');
  };
  const hal = {done: 'oldu', stopped: 'olmadi', skipped: 'gecildi'} as const;
  return (
    <section className="canli-adimlar">
      <h2>{[t('guide.items_done', {n: say('done')}), say('stopped') ? t('guide.items_stopped', {n: say('stopped')}) : '', say('skipped') ? t('guide.items_skipped', {n: say('skipped')}) : ''].filter(Boolean).join(', ')}</h2>
      <AdimListesi
        bitti
        adimlar={ogeler.map((o, i) => ({id: String(i), key: o.field, explain: '', hal: hal[o.state], title: [o.title, neden(o)].filter(Boolean).join(': ')}))}
      />
    </section>
  );
}

function BittiDugmeleri() {
  const {t, zaman} = useDil();
  const bildir = useToast();
  const {durum, kapat, baslat} = useCanli();
  if (!durum?.result || !durum.mode) return null;
  const {result, mode} = durum;
  // Rapor yalnız başlıkları taşır: firma, tutar ve ekran yazısı yoktur.
  const rapor = () =>
    [
      `HAKAN, ${durum.title || t(`guide.mode_${mode}`)}`,
      `${t(`guide.mode_${mode}`)}: ${t(`guide.mode_${mode}_short`)}`,
      `${zaman(result.at)}, ${t(result.outcome === 'ok' ? `guide.ok_${mode}` : `guide.end_${result.outcome}`)}`,
      '',
      ...result.items.map((o) => `${t(`guide.item_${o.state}`)}: ${o.title}`),
    ].join('\n');
  return (
    <div className="dugmeler">
      <Button variant="primary" label={t('guide.back')} clickAction={kapat} />
      {mode === 'kontrol' ? <Button label={t('guide.again')} icon={<RotateCcw size={14} aria-hidden />} clickAction={() => baslat(mode, durum.screen)} /> : null}
      <Button
        variant="ghost"
        label={t('guide.copy')}
        icon={<Copy size={14} aria-hidden />}
        clickAction={async () => {
          try {
            await navigator.clipboard.writeText(rapor());
            bildir({body: t('guide.copied')});
          } catch {
            bildir({body: t('guide.copy_failed'), type: 'error'});
          }
        }}
      />
    </div>
  );
}
