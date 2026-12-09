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
import {useLanguage} from '../i18n';
import {lucaState} from '../luca/LucaState';
import {useHub} from '../hub';
import {taskKind} from '../pages/transferText';
import {shell} from '../tauri/shell';
import type {Speed, GuideStatus, GuideItem} from '../tauri/types';
import {StepList, seconds} from './StepList';
import {useLiveGuide, type Step} from './state';

export function LiveGuide() {
  const {t} = useLanguage();
  const {status, steps, perform} = useLiveGuide();
  const {helper, lucaLogin} = useHub();
  const [stopAsked, setStopAsked] = useState(false);
  if (!status?.mode) return null;
  const login = lucaState(helper, lucaLogin);
  const current = steps.findLast((a) => a.state !== 'waiting');
  const over = !status.active;
  const doneCount = steps.filter((a) => a.finishedAt).length;
  const stop = () => perform(shell.stopGuide);
  return (
    <main className="live" data-mode={status.mode}>
      <header className="live-mode">
        <strong>{t(`guide.mode_${status.mode}`)}</strong>
        <span>{t(`guide.mode_${status.mode}_short`)}</span>
      </header>
      <section className="live-detail" aria-live="polite">
        {over && status.result ? (
          <Result result={status.result} step={steps.findLast((a) => a.state === 'failed')} />
        ) : status.waiting === 'approval' && status.review ? (
          <Approval review={status.review} />
        ) : status.waiting === 'task' ? (
          <div className="live-waiting">
            <Spinner size="sm" aria-label={t('guide.wait_task')} />
            <h1>{t('guide.wait_task')}</h1>
            <p>{t('guide.wait_task_note')}</p>
          </div>
        ) : status.mode !== 'demo' && (login === 'code' || login === 'manual' || login === 'rejected') ? (
          <div className="live-waiting">
            <h1>{t(`guide.login_${login}`)}</h1>
            <p>{t(`guide.login_${login}_note`)}</p>
          </div>
        ) : current ? (
          <StepDetail a={current} />
        ) : (
          <div className="live-waiting">
            <Spinner size="sm" aria-label={t('guide.opening')} />
            <h1>{status.title}</h1>
            <p>{t('guide.opening')}</p>
          </div>
        )}
      </section>
      {over && status.result ? (
        <Items items={status.result.items} />
      ) : (
        <section className="live-steps">
          <h2>{status.plan.length ? t('guide.progress', {n: doneCount, total: status.plan.length}) : t('guide.steps')}</h2>
          <StepList steps={steps} />
        </section>
      )}
      <footer className="live-controls">
        {over ? (
          <FinishedButtons />
        ) : (
          <>
            <div className="buttons">
              {status.paused ? (
                <>
                  <Button variant="primary" label={t('guide.next')} icon={<SkipForward size={15} aria-hidden />} clickAction={() => perform(shell.nextGuideStep)} />
                  <Button label={t('guide.continue')} icon={<Play size={15} aria-hidden />} clickAction={() => perform(() => shell.pauseGuide(false))} />
                </>
              ) : (
                <Button variant="primary" label={t('guide.pause')} icon={<Pause size={15} aria-hidden />} isDisabled={!current || !!status.waiting} clickAction={() => perform(() => shell.pauseGuide(true))} />
              )}
              <Button label={t('guide.stop')} icon={<Square size={14} aria-hidden />} clickAction={async () => (status.mode === 'real' && current ? setStopAsked(true) : stop())} />
            </div>
            <SegmentedControl size="sm" label={t('guide.speed')} value={status.speed} onChange={(h) => void perform(() => shell.setGuideSpeed(h as Speed))}>
              <SegmentedControlItem value="normal" label={t('guide.speed_normal')} />
              <SegmentedControlItem value="slow" label={t('guide.speed_slow')} />
            </SegmentedControl>
          </>
        )}
      </footer>
      <AlertDialog
        isOpen={stopAsked}
        onOpenChange={setStopAsked}
        title={t('guide.stop_title')}
        description={t('guide.stop_body')}
        cancelLabel={t('guide.stop_keep')}
        actionLabel={t('guide.stop')}
        onAction={async () => {
          await stop();
          setStopAsked(false);
        }}
      />
    </main>
  );
}

function StepDetail({a}: {a: Step}) {
  const {t, language} = useLanguage();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (a.finishedAt) return;
    const z = setInterval(() => setNow(Date.now()), 200);
    return () => clearInterval(z);
  }, [a.finishedAt, a.id]);
  const secs = seconds(a, now);
  return (
    <div className="live-step" data-state={a.state}>
      <span className="live-state">
        {t(`guide.step_${a.state}`)}
        {secs === undefined ? null : <span className="time">{t('guide.seconds', {n: secs.toLocaleString(language, {minimumFractionDigits: 1, maximumFractionDigits: 1})})}</span>}
      </span>
      <h1>{a.title}</h1>
      {a.explain ? <p>{a.explain}</p> : null}
      {a.expected || a.seen ? (
        <dl>
          {a.expected ? (
            <div>
              <dt>{t('guide.expect')}</dt>
              <dd>{a.expected}</dd>
            </div>
          ) : null}
          {a.seen ? (
            <div>
              <dt>{t('guide.saw')}</dt>
              <dd>{a.seen}</dd>
            </div>
          ) : null}
        </dl>
      ) : null}
    </div>
  );
}

/** Gerçek iş: Luca'ya ne yazılacağı ve onay. */
function Approval({review}: {review: NonNullable<GuideStatus['review']>}) {
  const {t} = useLanguage();
  const {perform} = useLiveGuide();
  const rows: [string, string | number][] = [
    [t('common.taxpayer'), review.taxpayer],
    [t('guide.review_kind'), taskKind(review.kind, t)],
    [t('guide.review_period'), review.period ?? ''],
    [t('guide.review_files'), review.files],
    [t('guide.review_entries'), review.entries],
    [t('guide.review_accounts'), review.accounts],
  ];
  return (
    <div className="live-step">
      <h1>{t(review.writes ? 'guide.review_writes' : 'guide.review_reads')}</h1>
      <dl className="approval-list">
        {rows
          .filter(([, d]) => d)
          .map(([name, d]) => (
            <div key={name}>
              <dt>{name}</dt>
              <dd>{d}</dd>
            </div>
          ))}
      </dl>
      <div className="buttons">
        <Button variant="primary" size="lg" label={t('guide.approve')} clickAction={() => perform(() => shell.approveGuide(true))} />
        <Button variant="ghost" size="lg" label={t('guide.not_now')} clickAction={() => perform(() => shell.approveGuide(false))} />
      </div>
    </div>
  );
}

function Result({result, step}: {result: NonNullable<GuideStatus['result']>; step?: Step}) {
  const {t} = useLanguage();
  const {status} = useLiveGuide();
  const mode = status?.mode ?? 'check';
  // Yanlış firma gösterisinde doğru sonuç durmaktır.
  const ok = mode === 'demo' && status?.must_stop ? ('ok_demo_stop' as const) : (`ok_${mode}` as const);
  return (
    <div className="live-step" data-state={result.outcome === 'ok' ? 'succeeded' : 'failed'}>
      <span className="live-state">{status?.title || t(`guide.mode_${mode}`)}</span>
      <h1>{t(result.outcome === 'ok' ? `guide.${ok}` : `guide.end_${result.outcome}`)}</h1>
      <p>{result.outcome === 'ok' ? t(`guide.${ok}_note`) : step ? t('guide.end_at', {step: step.title}) : null}</p>
      {result.outcome === 'stopped' && step?.seen ? (
        <dl>
          <div>
            <dt>{t('guide.saw')}</dt>
            <dd>{step.seen}</dd>
          </div>
        </dl>
      ) : null}
      {result.written ? (
        <Banner status="warning" title={t(`guide.written_${result.written}`)} description={t(`guide.written_${result.written}_where`)} />
      ) : null}
    </div>
  );
}

/** Düğme düğme sonuç. */
function Items({items}: {items: GuideItem[]}) {
  const {t} = useLanguage();
  const countOf = (s: GuideItem['state']) => items.filter((o) => o.state === s).length;
  const reason = (o: GuideItem) => {
    if (o.state === 'done') return o.count > 1 ? t('guide.item_times', {n: o.count}) : '';
    if (o.reason === 'not_mapped' || o.reason === 'appears_later') return t(`guide.reason_${o.reason}`);
    return o.state === 'skipped' ? t('guide.reason_not_pressed') : t('guide.reason_not_found');
  };
  const state = {done: 'succeeded', stopped: 'failed', skipped: 'skipped'} as const;
  return (
    <section className="live-steps">
      <h2>{[t('guide.items_done', {n: countOf('done')}), countOf('stopped') ? t('guide.items_stopped', {n: countOf('stopped')}) : '', countOf('skipped') ? t('guide.items_skipped', {n: countOf('skipped')}) : ''].filter(Boolean).join(', ')}</h2>
      <StepList
        ended
        steps={items.map((o, i) => ({id: String(i), key: o.field, explain: '', state: state[o.state], title: [o.title, reason(o)].filter(Boolean).join(': ')}))}
      />
    </section>
  );
}

function FinishedButtons() {
  const {t, time} = useLanguage();
  const notify = useToast();
  const {status, close, start} = useLiveGuide();
  if (!status?.result || !status.mode) return null;
  const {result, mode} = status;
  // Rapor yalnız başlıkları taşır: firma, tutar ve ekran yazısı yoktur.
  const report = () =>
    [
      `HAKAN, ${status.title || t(`guide.mode_${mode}`)}`,
      `${t(`guide.mode_${mode}`)}: ${t(`guide.mode_${mode}_short`)}`,
      `${time(result.at)}, ${t(result.outcome === 'ok' ? `guide.ok_${mode}` : `guide.end_${result.outcome}`)}`,
      '',
      ...result.items.map((o) => `${t(`guide.item_${o.state}`)}: ${o.title}`),
    ].join('\n');
  return (
    <div className="buttons">
      <Button variant="primary" label={t('guide.back')} clickAction={close} />
      {mode === 'check' || mode === 'demo' ? <Button label={t('guide.again')} icon={<RotateCcw size={14} aria-hidden />} clickAction={() => start(mode, status.screen, status.scenario)} /> : null}
      <Button
        variant="ghost"
        label={t('guide.copy')}
        icon={<Copy size={14} aria-hidden />}
        clickAction={async () => {
          try {
            await navigator.clipboard.writeText(report());
            notify({body: t('guide.copied')});
          } catch {
            notify({body: t('guide.copy_failed'), type: 'error'});
          }
        }}
      />
    </div>
  );
}
