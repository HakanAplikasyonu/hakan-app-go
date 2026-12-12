import assert from 'node:assert/strict';
import { test } from 'node:test';

import { isOpenState, monthKindStates, monthTitle, stateText, type MonthTaskLike } from './month.ts';

const task = (over: Partial<MonthTaskLike>): MonthTaskLike => ({
  kind: 'luca_bulk_export',
  period: '2026-11',
  kinds: ['bank'],
  status: 'done',
  created_at: '2026-12-01T10:00:00Z',
  finished_at: '2026-12-01T10:05:00Z',
  ...over,
});

test('running beats queued, queued beats sent', () => {
  const tasks = [task({ kinds: ['bank', 'z'], status: 'queued' }), task({ kinds: ['z'], status: 'running' }), task({ kinds: ['expenses'] })];
  const [bank, z, expenses] = monthKindStates(tasks, '2026-11', ['bank', 'z', 'expenses']);
  assert.deepEqual(bank, { kind: 'bank', state: 'open' });
  assert.deepEqual(z, { kind: 'z', state: 'running' });
  assert.deepEqual(expenses, {
    kind: 'expenses',
    state: 'sent',
    at: '2026-12-01T10:05:00Z',
  });
  assert.equal(isOpenState(bank), true);
  assert.equal(isOpenState(expenses), false);
});

test('other months, other task kinds and failed runs do not count', () => {
  const tasks = [task({ period: '2026-10' }), task({ kind: 'luca_trial_balance_export' }), task({ status: 'failed' })];
  assert.deepEqual(monthKindStates(tasks, '2026-11', ['bank']), [{ kind: 'bank', state: 'none' }]);
});

test('a finished run sent the kind only when its summary says so', () => {
  const nothing = task({
    summary: [{ kind: 'bank', sent: 0, cut: 0, unknown: 0 }],
  });
  assert.equal(monthKindStates([nothing], '2026-11', ['bank'])[0].state, 'none');
  const went = task({
    summary: [{ kind: 'bank', sent: 0, cut: 3, unknown: 0 }],
    finished_at: null,
  });
  assert.deepEqual(monthKindStates([went], '2026-11', ['bank'])[0], {
    kind: 'bank',
    state: 'sent',
    at: '2026-12-01T10:00:00Z',
  });
  const latest = [task({}), task({ finished_at: '2026-12-03T08:00:00Z' })];
  assert.deepEqual(monthKindStates(latest, '2026-11', ['bank'])[0], {
    kind: 'bank',
    state: 'sent',
    at: '2026-12-03T08:00:00Z',
  });
});

test('state texts and the card title', () => {
  const d = (at: string) => at.slice(0, 10);
  assert.equal(stateText({ kind: 'bank', state: 'open' }, d), 'Sırada: yardımcının alması bekleniyor');
  assert.equal(stateText({ kind: 'bank', state: 'running' }, d), "Luca'ya aktarılıyor");
  assert.equal(stateText({ kind: 'bank', state: 'sent', at: '2026-12-01T10:05:00Z' }, d), "Luca'ya aktarıldı (2026-12-01)");
  assert.equal(stateText({ kind: 'bank', state: 'sent', at: null }, d), "Luca'ya aktarıldı");
  assert.equal(stateText({ kind: 'bank', state: 'none' }, d), '');
  assert.equal(
    monthTitle('2026-12', '2026-12', () => 'Aralık 2026'),
    'Bu ayın Luca aktarımları',
  );
  assert.equal(
    monthTitle('2026-11', '2026-12', () => 'Kasım 2026'),
    'Kasım 2026 Luca aktarımları',
  );
});
