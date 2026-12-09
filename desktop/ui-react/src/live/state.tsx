// Canlı izleme (#1036): süren gösterinin durumu ve adım olayları. Ekranı
// LiveGuide.tsx çizer; gösteri sürerken uygulamanın geri kalanı yerini ona bırakır.
import {createContext, use, useCallback, useEffect, useMemo, useState, type ReactNode} from 'react';
import {noteText, useLanguage, type Translate} from '../i18n';
import {useAction} from '../common';
import {shell} from '../tauri/shell';
import {useShellEvent} from '../tauri/hooks';
import type {StepEvent, GuideMode, GuideStep, GuideStatus} from '../tauri/types';

export type StepState = 'waiting' | 'running' | 'standing' | 'succeeded' | 'failed' | 'skipped';

export interface Step extends GuideStep {
  id: string;
  state: StepState;
  expected?: string;
  seen?: string;
  startedAt?: number;
  finishedAt?: number;
}

const STATES: Record<StepEvent['state'], StepState> = {started: 'running', waiting: 'running', paused: 'standing', done: 'succeeded', stopped: 'failed', skipped: 'skipped'};

/** Plan ile gelen olayları tek adım listesinde birleştirir. */
export function collectSteps(plan: GuideStep[], events: StepEvent[], t: Translate): Step[] {
  const list: Step[] = plan.map((p, i) => ({...p, id: `p${i + 1}`, state: 'waiting'}));
  const open = new Map<string, Step>();
  for (const o of events) {
    let a = plan.length ? (o.place ? list[o.place - 1] : undefined) : open.get(o.key);
    if (!a) {
      if (plan.length) continue;
      a = {id: `o${o.seq}`, key: o.key, title: o.title_note ? noteText(t, o.title_note, o.title) : o.title, explain: o.explain ?? '', state: 'waiting'};
      list.push(a);
    }
    a.state = STATES[o.state];
    if (o.expect) a.expected = noteText(t, o.expect_note, o.expect);
    if (o.saw) a.seen = noteText(t, o.saw_note, o.saw);
    const moment = Date.parse(o.at);
    a.startedAt ??= moment;
    if (a.state === 'succeeded' || a.state === 'failed' || a.state === 'skipped') {
      a.finishedAt = moment;
      open.delete(o.key);
    } else open.set(o.key, a);
  }
  return list;
}

interface LiveGuideContext {
  status?: GuideStatus;
  steps: Step[];
  open: boolean;
  /** demo: scenario örnek Luca kartıdır; check: screen gerçek Luca ekranıdır. */
  start: (mode: GuideMode, screen?: string, scenario?: string) => Promise<void>;
  /** Duraklat, sonraki, durdur, hız, onay: dönen durum yazılır. */
  perform: (run: () => Promise<GuideStatus>) => Promise<void>;
  close: () => Promise<void>;
}
const Context = createContext<LiveGuideContext | null>(null);

export function LiveGuideProvider({children}: {children: ReactNode}) {
  const {t, language} = useLanguage();
  const action = useAction();
  const [status, setStatus] = useState<GuideStatus>();
  const [events, setEvents] = useState<StepEvent[]>([]);
  const [open, setOpen] = useState(false);

  // Arayüz yenilendiyse süren gösteriye geri bağlanır.
  useEffect(() => {
    shell.guideStatus().then(
      ({status, steps}) => {
        if (!status?.active) return;
        setStatus(status);
        setEvents(steps);
        setOpen(true);
      },
      () => undefined,
    );
  }, []);

  useShellEvent('sidecar://event', ({event, data}) => {
    if (event === 'guide') setStatus(data as GuideStatus);
    if (!open) return;
    // Kontrol ve gerçek iş günlük yardımcının adımlarıdır; örnek Luca
    // gösterisinin kendi tarayıcısı vardır ve adımları "guide.step" ile gelir.
    if (event === 'helper.step' || event === 'guide.step') {
      const o = data as StepEvent;
      setEvents((e) => (e.some((x) => x.seq === o.seq) ? e : [...e, o]));
    }
  });

  const start = useCallback(
    async (mode: GuideMode, screen = '', scenario = '') => {
      setEvents([]);
      setStatus({active: true, mode, screen, scenario, speed: 'normal', paused: false, plan: [], window_open: false});
      setOpen(true);
      const window = await shell.guideLayout(true).catch(() => null);
      const d = await action(() => shell.startGuide({screen, scenario, mode, speed: 'normal', lang: language, window}));
      if (d) {
        setStatus((now) => (now?.result ? now : d));
        return;
      }
      setOpen(false);
      await shell.guideLayout(false).catch(() => null);
    },
    [language, action],
  );
  const perform = useCallback(
    async (run: () => Promise<GuideStatus>) => {
      const d = await action(run);
      if (d) setStatus(d);
    },
    [action],
  );
  const close = useCallback(async () => {
    await action(shell.closeGuide);
    await shell.guideLayout(false).catch(() => null);
    setOpen(false);
  }, [action]);

  const steps = useMemo(() => collectSteps(status?.plan ?? [], events, t), [status?.plan, events, t]);
  const value = useMemo(() => ({status, steps, open, start, perform, close}), [open, steps, start, status, close, perform]);
  return <Context value={value}>{children}</Context>;
}

export function useLiveGuide(): LiveGuideContext {
  const b = use(Context);
  if (!b) throw new Error('LiveGuideProvider is missing');
  return b;
}
