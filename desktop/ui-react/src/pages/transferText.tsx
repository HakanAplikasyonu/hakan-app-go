// Aktarımlar: Luca görevleri, SGK görevleri ve klasöre bırakılan dosyalar tek
// listede; her satır sonucunu ve nedenini söyler.
import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {ProgressBar} from '@astryxdesign/core/ProgressBar';
import {AppWindow} from 'lucide-react';
import {useEffect, useMemo, useState} from 'react';
import {sgkReason} from '../connections/Sgk';
import {StepList} from '../live/StepList';
import {collectSteps, type Step} from '../live/state';
import {noteText, useLanguage, type MessageKey, type Translate} from '../i18n';
import trText from '../locales/tr/transfers.json';
import {useHub} from '../hub';
import {Row, useAction, useShortTime} from '../common';
import {waitText, wantsCode} from '../problems';
import {shell} from '../tauri/shell';
import {useShellEvent} from '../tauri/hooks';
import type {StepEvent, Task} from '../tauri/types';

export interface TransferView {
  id: string;
  at: string;
  taxpayer: string;
  work: string;
  reason: string;
  color: 'success' | 'warning' | 'error' | 'neutral';
  result: string;
}

const existing = (key: string, t: Translate, otherwise: MessageKey) => t(key in trText ? (`transfers.${key}` as MessageKey) : otherwise);
const COLORS: Record<string, TransferView['color']> = {done: 'success', delivered: 'success', partial: 'warning', needs_check: 'warning', retry: 'warning', failed: 'error'};

export function useTransfers(): TransferView[] {
  const {t} = useLanguage();
  const {helper, sgk, agent, taxpayerName} = useHub();
  return useMemo(() => {
    const list: TransferView[] = [];
    for (const g of helper?.recent ?? []) {
      list.push({id: `l-${g.task_uuid}-${g.at}`, at: g.at, taxpayer: g.taxpayer ?? '', work: existing(`kind_${g.kind}`, t, 'transfers.kind_other'), reason: noteText(t, g.reason_note, g.reason), color: COLORS[g.outcome] ?? 'neutral', result: existing(`out_${g.outcome}`, t, 'transfers.out_other')});
    }
    (sgk?.recent ?? []).forEach((g, i) => {
      if (!g.at) return;
      list.push({id: `s-${g.at}-${i}`, at: g.at, taxpayer: g.taxpayer ?? '', work: t('transfers.kind_sgk'), reason: sgkReason(g, t), color: COLORS[g.outcome] ?? 'neutral', result: existing(`sgk_${g.outcome}`, t, 'transfers.out_other')});
    });
    (agent?.transfer?.recent ?? []).forEach((g, i) => {
      const succeeded = g.outcome === 'delivered';
      list.push({
        id: `k-${g.at}-${i}`,
        at: g.at,
        taxpayer: taxpayerName(g),
        work: [t(`transfers.folder_${g.driver}`), g.period].filter(Boolean).join(', '),
        reason: succeeded ? t('transfers.folder_done', {folder: g.folder ?? '', files: (g.files ?? []).join(', ')}) : noteText(t, g.reason_note, g.reason),
        color: COLORS[g.outcome] ?? 'neutral',
        result: existing(`out_${g.outcome}`, t, 'transfers.out_other'),
      });
    });
    return list.sort((a, b) => b.at.localeCompare(a.at));
  }, [agent, taxpayerName, sgk, t, helper]);
}

export function TransferRow({a}: {a: TransferView}) {
  const short = useShortTime();
  return <Row title={a.taxpayer || a.work} description={[a.taxpayer ? a.work : '', a.reason].filter(Boolean).join('. ')} end={<><span className="time">{short(a.at)}</span><Badge variant={a.color} label={a.result} /></>} />;
}

export const taskKind = (kind: string, t: Translate) => existing(`kind_${kind}`, t, 'transfers.kind_other');
export const taskName = (g: Task, t: Translate) => taskKind(g.kind ?? '', t);

/** Çalışan görevin Luca'daki adımları; görev değişince baştan başlar. */
function useDailySteps(task?: string): Step[] {
  const {t} = useLanguage();
  const [entry, setEntry] = useState<{task?: string; events: StepEvent[]}>({events: []});
  useEffect(() => {
    if (!task) return;
    let released = false;
    shell.steps().then(
      (a) => !released && setEntry({task, events: a.items ?? []}),
      () => undefined,
    );
    return () => {
      released = true;
    };
  }, [task]);
  useShellEvent('sidecar://event', ({event, data}) => {
    if (event !== 'helper.step' || !task) return;
    const o = data as StepEvent;
    setEntry((k) => (k.events.some((x) => x.seq === o.seq) ? k : {task, events: [...k.events, o]}));
  });
  return useMemo(() => (entry.task === task ? collectSteps([], entry.events, t) : []), [task, entry, t]);
}

/** Şu an çalışan görev; kullanıcıyı bekliyorsa ne yapacağını söyler. */
export function RunningTask() {
  const {t} = useLanguage();
  const action = useAction();
  const {helper, setHelper, setCodeOpen} = useHub();
  const [cancel, setCancel] = useState(false);
  const steps = useDailySteps(helper?.current?.task_uuid);
  const g = helper?.current;
  if (!g) return null;
  const waiting = g.waiting ? waitText(g.waiting, t) : '';
  return (
    <section className="task" data-waiting={waiting ? '' : undefined} aria-live="polite">
      <div className="task-header">
        <div>
          <h2>{g.taxpayer || taskName(g, t)}</h2>
          <span>{[g.taxpayer ? taskName(g, t) : '', g.total && g.total > 1 ? t('transfers.position', {n: g.position ?? 1, total: g.total}) : ''].filter(Boolean).join(', ')}</span>
        </div>
        <Badge variant={waiting ? 'warning' : 'info'} label={t(waiting ? 'transfers.waiting' : 'transfers.running')} />
      </div>
      <p>{waiting || noteText(t, g.message_note, g.message)}</p>
      {g.steps ? <ProgressBar label={t('transfers.progress')} isLabelHidden value={g.step ?? 0} max={g.steps} /> : null}
      {steps.length ? <StepList steps={steps} /> : null}
      <div className="buttons">
        {wantsCode(helper) ? (
          <Button variant="primary" label={t('connections.code_enter')} onClick={() => setCodeOpen(true)} />
        ) : (
        <Button
          variant={waiting ? 'primary' : 'secondary'}
          icon={<AppWindow size={15} aria-hidden />}
          label={t('transfers.show_window')}
          clickAction={async () => {
            const y = await action(() => shell.showLuca(true, false));
            if (y) setHelper(y);
          }}
          isDisabled={!waiting}
          tooltip={waiting ? undefined : t('transfers.show_window_busy')}
        />
        )}
        <Button variant="ghost" label={t('transfers.cancel')} onClick={() => setCancel(true)} />
      </div>
      <AlertDialog
        isOpen={cancel}
        onOpenChange={setCancel}
        title={t('transfers.cancel_title')}
        description={t('transfers.cancel_body', {name: taskName(g, t)})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('transfers.cancel')}
        onAction={async () => {
          const y = await action(shell.cancelTask, 'transfers.cancelled_ok');
          if (y) setHelper(y);
          setCancel(false);
        }}
      />
    </section>
  );
}
