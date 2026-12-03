import {Check, CircleDashed, Hand, Loader, Pause, X, type LucideIcon} from 'lucide-react';
import {useEffect, useRef} from 'react';
import {useLanguage} from '../i18n';
import type {Step, StepState} from './state';

const ICONS: Record<StepState, LucideIcon> = {waiting: CircleDashed, running: Loader, standing: Pause, succeeded: Check, failed: X, skipped: Hand};

export const seconds = (a: Step, now?: number) => {
  const end = a.finishedAt ?? now;
  return a.startedAt && end ? Math.max(0, (end - a.startedAt) / 1000) : undefined;
};

/** Adımlar sırayla; süren adım hep görünürde kalır. */
export function StepList({steps, ended}: {steps: Step[]; ended?: boolean}) {
  const {t, language} = useLanguage();
  const list = useRef<HTMLOListElement>(null);
  const current = ended ? undefined : steps.findLast((a) => a.state !== 'waiting')?.id;
  useEffect(() => {
    list.current?.querySelector('[aria-current]')?.scrollIntoView({block: 'nearest', behavior: 'smooth'});
  }, [current]);
  return (
    <ol className="steps" ref={list}>
      {steps.map((a) => {
        const Icon = ICONS[a.state];
        const secs = seconds(a);
        return (
          <li key={a.id} data-state={a.state} aria-current={a.id === current ? 'step' : undefined}>
            <span className="step-mark">
              <Icon size={13} strokeWidth={2.6} aria-label={t(`guide.step_${a.state}`)} />
            </span>
            <span className="step-name">{a.title}</span>
            {a.finishedAt && secs !== undefined ? <span className="time">{t('guide.seconds', {n: secs.toLocaleString(language, {maximumFractionDigits: 1})})}</span> : null}
          </li>
        );
      })}
    </ol>
  );
}
