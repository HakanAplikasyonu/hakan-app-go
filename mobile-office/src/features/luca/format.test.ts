import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  clampStart,
  codeMessage,
  failureText,
  isOpen,
  isReportKind,
  langOf,
  lastMonths,
  latestOf,
  phaseLabel,
  phaseOf,
  rangeLabel,
  startMonths,
  taskLabel,
  texts,
} from './format.ts';

test('server statuses map to the four phases', () => {
  assert.equal(phaseOf('queued'), 'waiting');
  for (const s of ['claimed', 'waiting_user', 'running']) assert.equal(phaseOf(s), 'running');
  assert.equal(phaseOf('done'), 'done');
  for (const s of ['failed', 'partial', 'needs_check', 'cancelled']) assert.equal(phaseOf(s), 'failed');
  assert.equal(isOpen('running'), true);
  assert.equal(isOpen('done'), false);
  assert.equal(phaseLabel('running'), 'Ofis bilgisayarında çalışıyor');
  assert.equal(phaseLabel('running', 'en'), 'Running on the office computer');
});

test('period labels and pickers', () => {
  assert.equal(rangeLabel('2026-01', '2026-10'), 'Ocak–Ekim 2026');
  assert.equal(rangeLabel(null, '2026-10'), 'Ekim 2026');
  assert.equal(rangeLabel('2026-10', '2026-10', 'en'), 'October 2026');
  assert.deepEqual(lastMonths('2026-02', 4), ['2026-02', '2026-01', '2025-12', '2025-11']);
  assert.deepEqual(startMonths('2026-03'), ['2026-01', '2026-02', '2026-03']);
  assert.equal(clampStart('2026-05', '2026-03'), '2026-01');
  assert.equal(clampStart('2025-11', '2026-03'), '2026-01');
  assert.equal(clampStart('2026-02', '2026-03'), '2026-02');
});

test('task labels in Turkish and English', () => {
  const tb = { kind: 'luca_trial_balance_export', period: '2026-10', period_start: '2026-01' };
  assert.equal(taskLabel(tb), 'Ocak–Ekim 2026 mizanı');
  assert.equal(taskLabel(tb, 'en'), 'Trial balance January–October 2026');
  assert.equal(taskLabel({ kind: 'luca_payroll_export', period: '2026-10', period_start: null }), 'Ekim 2026 bordrosu');
  assert.equal(isReportKind('luca_payroll_export'), true);
  assert.equal(isReportKind('luca_bulk_export'), false);
  assert.equal(texts('en').trialBalance, 'Pull trial balance from Luca');
});

test('errors: helper codes, server message first in Turkish', () => {
  assert.equal(codeMessage('NO_HELPER_COMPUTER'), 'Ofiste Luca yardımcısı çalışan bilgisayar yok.');
  assert.equal(codeMessage('NO_HELPER_COMPUTER', 'en'), 'No computer in the office runs the Luca helper.');
  assert.equal(codeMessage('UNKNOWN'), null);
  assert.equal(failureText({ error_code: 'IMPORT_FAILED', error_message: 'Dosyada hesap kodu bulunamadı.' }), 'Dosyada hesap kodu bulunamadı.');
  assert.equal(failureText({ error_code: 'IMPORT_FAILED', error_message: 'Dosyada hesap kodu bulunamadı.' }, 'en'), 'The file from Luca could not be imported.');
  assert.equal(failureText({ error_code: 'FIRM_NOT_FOUND' }), 'Mükellefin firması Luca’da bulunamadı.');
  assert.equal(failureText({}), 'Luca yardımcısı raporu getiremedi.');
});

test('device language and the latest task of a kind', () => {
  assert.equal(langOf('en-US'), 'en');
  assert.equal(langOf('tr-TR'), 'tr');
  assert.equal(langOf(undefined), 'tr');
  const mk = (uuid: string, kind: string, created_at: string) => ({ uuid, kind, status: 'done', period: '2026-10', period_start: null, created_at });
  const tasks = [
    mk('a', 'luca_payroll_export', '2026-11-01T10:00:00Z'),
    mk('b', 'luca_trial_balance_export', '2026-11-02T10:00:00Z'),
    mk('c', 'luca_payroll_export', '2026-11-03T10:00:00Z'),
  ];
  assert.equal(latestOf(tasks, 'luca_payroll_export')?.uuid, 'c');
  assert.equal(latestOf(tasks, 'luca_trial_balance_export')?.uuid, 'b');
  assert.equal(latestOf([], 'luca_payroll_export'), undefined);
});
