import { getLocales } from 'expo-localization';
import { useRouter } from 'expo-router';
import { useEffect, useMemo, useRef, useState } from 'react';
import { View } from 'react-native';

import { PeriodChips } from '@/components/period-chips';
import { Button, Card, Chip, Notice, Text } from '@/components/ui';
import { errorMessage, isApiError } from '@/core/api/envelope';
import { useAuth } from '@/core/auth/auth-provider';
import { recentPeriods } from '@/features/clients/format';

import { useLucaReportTasks, useRefreshImported, useStartLucaReport, type AgentTask } from './api';
import {
  clampStart,
  codeMessage,
  failureText,
  langOf,
  lastMonths,
  latestOf,
  monthName,
  monthYear,
  phaseLabel,
  phaseOf,
  startMonths,
  taskLabel,
  texts,
  type Lang,
  type Phase,
  type ReportKind,
} from './format';

const TONE: Record<Phase, 'neutral' | 'brand' | 'success' | 'danger'> = {
  waiting: 'neutral',
  running: 'brand',
  done: 'success',
  failed: 'danger',
};

/**
 * Mükellef ekranında "Luca'dan mizan çek" / "Luca'dan bordro çek"
 * (luca-ajan-sozlesme 1.6). İstek ofisteki Luca yardımcısı bilgisayarına
 * gider; durum bekliyor / ofis bilgisayarında çalışıyor / tamamlandı / hata
 * olarak izlenir, tamamlanınca mizan ya da bordro sekmesi açılır.
 */
export function LucaReportCard({ engagement, title }: { engagement: string; title: string }) {
  const { can } = useAuth();
  const router = useRouter();
  const lang: Lang = langOf(getLocales()[0]?.languageTag);
  const tx = texts(lang);
  const canTrial = can('tenant.account_plan.write') && can('tenant.journals.read');
  const canPayroll = can('tenant.payroll.write') && can('tenant.journals.read');

  const tasks = useLucaReportTasks(engagement, canTrial || canPayroll);
  const start = useStartLucaReport(engagement);
  const refresh = useRefreshImported(engagement);

  const [current, previous] = useMemo(() => recentPeriods(), []);
  const months = useMemo(() => lastMonths(current, 12), [current]);
  const [picking, setPicking] = useState<ReportKind | null>(null);
  const [end, setEnd] = useState(previous);
  const [first, setFirst] = useState(`${previous.slice(0, 4)}-01`);
  // Bu ekrandan açılan görev: bitince ilgili sekme açılır.
  const [watching, setWatching] = useState<string | null>(null);

  const items = tasks.data ?? [];
  const watched = watching ? items.find((t) => t.uuid === watching) : undefined;

  // Bitişi bir kez işlemek için (effect içinde state değiştirilmez).
  const handled = useRef<string | null>(null);
  useEffect(() => {
    if (!watched || handled.current === watched.uuid) return;
    if (phaseOf(watched.status) !== 'done') return;
    handled.current = watched.uuid;
    const kind = watched.kind as ReportKind;
    void refresh(kind);
    router.push({
      pathname: '/belgeler/[engagement]',
      params: { engagement, title, tab: kind === 'luca_payroll_export' ? 'payroll' : 'mizan' },
    });
  }, [watched, engagement, title, router, refresh]);

  if (!canTrial && !canPayroll) return null;

  function send() {
    if (!picking) return;
    start.mutate(
      { kind: picking, period: end, period_start: picking === 'luca_trial_balance_export' ? first : '' },
      {
        onSuccess: (t) => {
          setPicking(null);
          setWatching(t.uuid);
        },
      },
    );
  }

  const startError = start.error
    ? ((isApiError(start.error) ? codeMessage(start.error.code, lang) : null) ?? errorMessage(start.error))
    : null;
  const rows = [
    canTrial ? latestOf(items, 'luca_trial_balance_export') : undefined,
    canPayroll ? latestOf(items, 'luca_payroll_export') : undefined,
  ].filter((t): t is AgentTask => !!t);

  return (
    <Card>
      <Text variant="heading">{tx.title}</Text>
      <Text variant="caption" tone="muted">
        {tx.hint}
      </Text>

      {rows.map((t) => (
        <TaskRow key={t.uuid} task={t} lang={lang} engagement={engagement} title={title} />
      ))}

      {picking ? (
        <View style={{ gap: 10 }} testID="luca-report-picker">
          <Text style={{ fontWeight: '600' }}>{picking === 'luca_payroll_export' ? tx.payroll : tx.trialBalance}</Text>
          <Text tone="muted">{picking === 'luca_payroll_export' ? tx.month : tx.endMonth}</Text>
          <PeriodChips
            periods={months.map((m) => ({ key: m, label: monthYear(m, lang) }))}
            selected={end}
            onSelect={(m) => {
              setEnd(m);
              setFirst((s) => clampStart(s, m));
            }}
            label={(p) => p.label}
            testIDPrefix="luca-report-end"
          />
          {picking === 'luca_trial_balance_export' ? (
            <>
              <Text tone="muted">{tx.startMonth}</Text>
              <PeriodChips
                periods={startMonths(end).map((m) => ({ key: m, label: monthName(m, lang) }))}
                selected={first}
                onSelect={setFirst}
                label={(p) => p.label}
                testIDPrefix="luca-report-start"
              />
            </>
          ) : null}
          {startError ? <Notice>{startError}</Notice> : null}
          <View style={{ flexDirection: 'row', gap: 10 }}>
            <View style={{ flex: 1 }}>
              <Button
                title={tx.cancel}
                variant="secondary"
                disabled={start.isPending}
                onPress={() => {
                  start.reset();
                  setPicking(null);
                }}
              />
            </View>
            <View style={{ flex: 1 }}>
              <Button testID="luca-report-send" title={tx.send} loading={start.isPending} onPress={send} />
            </View>
          </View>
        </View>
      ) : (
        <View style={{ gap: 8 }}>
          {canTrial ? (
            <Button
              testID="luca-report-trial-balance"
              title={tx.trialBalance}
              variant="secondary"
              onPress={() => {
                start.reset();
                setPicking('luca_trial_balance_export');
              }}
            />
          ) : null}
          {canPayroll ? (
            <Button
              testID="luca-report-payroll"
              title={tx.payroll}
              variant="secondary"
              onPress={() => {
                start.reset();
                setPicking('luca_payroll_export');
              }}
            />
          ) : null}
        </View>
      )}
      {start.isSuccess && !picking ? (
        <Text variant="caption" tone="muted">
          {tx.sent}
        </Text>
      ) : null}
    </Card>
  );
}

function TaskRow({ task, lang, engagement, title }: { task: AgentTask; lang: Lang; engagement: string; title: string }) {
  const router = useRouter();
  const tx = texts(lang);
  const phase = phaseOf(task.status);
  const label = taskLabel(task, lang);
  const payroll = task.kind === 'luca_payroll_export';
  return (
    <View style={{ gap: 6 }} testID={`luca-report-task-${task.kind}`} accessible accessibilityLabel={`${label}: ${phaseLabel(phase, lang)}`}>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 8 }}>
        <Text style={{ flex: 1 }} numberOfLines={2}>
          {label}
        </Text>
        <Chip tone={TONE[phase]} label={phaseLabel(phase, lang)} />
      </View>
      {phase === 'failed' ? (
        <Text variant="caption" tone="danger">
          {failureText(task, lang)}
        </Text>
      ) : null}
      {phase === 'done' ? (
        <Button
          testID={`luca-report-open-${payroll ? 'payroll' : 'mizan'}`}
          title={payroll ? tx.openPayroll : tx.openTrialBalance}
          variant="ghost"
          onPress={() =>
            router.push({ pathname: '/belgeler/[engagement]', params: { engagement, title, tab: payroll ? 'payroll' : 'mizan' } })
          }
        />
      ) : null}
    </View>
  );
}
