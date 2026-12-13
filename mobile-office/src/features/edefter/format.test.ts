import assert from 'node:assert/strict';
import { test } from 'node:test';

import { rowChip, rowSubtitle, rowTone, warningSummary } from './format.ts';

test('dashboard summary', () => {
  assert.equal(warningSummary(undefined), null);
  assert.equal(warningSummary({ incomplete: 0, overdue: 0 }), null);
  assert.equal(warningSummary({ incomplete: 3, overdue: 0 }), '3 mükellef eksik');
  assert.equal(warningSummary({ incomplete: 3, overdue: 1 }), '1 mükellefin süresi geçti · 3 mükellef eksik');
  assert.equal(warningSummary({ incomplete: 2, overdue: 2 }), '2 mükellefin süresi geçti');
});

test('row subtitle and chip', () => {
  const r = { incomplete: 3, overdue: 1, next_due: '2026-04-14', next_due_period: '2026-01' };
  assert.equal(rowSubtitle(r), '1 dönemin süresi geçti · 2 dönem eksik · Son gün 14.04.2026 (Ocak 2026)');
  assert.equal(rowTone(r), 'danger');
  assert.equal(rowChip(r), 'Süresi geçti');
  const open = { incomplete: 1, overdue: 0, next_due: null, next_due_period: null };
  assert.equal(rowSubtitle(open), '1 dönem eksik');
  assert.equal(rowTone(open), 'warning');
  assert.equal(rowChip(open), 'Eksik');
});
