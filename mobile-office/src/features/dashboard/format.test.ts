import assert from 'node:assert/strict';
import { test } from 'node:test';

import { clock, countLabel, daysUntilVatDue, declarationPeriod, dueText, greeting, groupUploads, periodCrown } from './format.ts';

test('clock shows Istanbul time', () => {
  assert.equal(clock('2026-11-16T11:05:00Z'), '14:05');
  assert.equal(clock('nope'), '');
});

test('countLabel', () => {
  assert.equal(countLabel(0), 'Yok');
  assert.equal(countLabel(undefined), 'Yok');
  assert.equal(countLabel(12), '12');
  assert.equal(countLabel(1200), '999+');
});

test('greeting by Istanbul hour', () => {
  assert.equal(greeting(new Date('2026-11-16T06:00:00Z')), 'Günaydın'); // 09:00
  assert.equal(greeting(new Date('2026-11-16T12:00:00Z')), 'İyi günler'); // 15:00
  assert.equal(greeting(new Date('2026-11-16T18:00:00Z')), 'İyi akşamlar'); // 21:00
  assert.equal(greeting(new Date('2026-11-16T00:00:00Z')), 'İyi geceler'); // 03:00
  assert.equal(greeting(new Date('2026-11-16T01:30:00Z')), 'İyi geceler'); // 04:30
  assert.equal(greeting(new Date('2026-11-16T02:00:00Z')), 'Günaydın'); // 05:00
  assert.equal(greeting(new Date('2026-11-16T15:00:00Z')), 'İyi akşamlar'); // 18:00
  assert.equal(greeting(new Date('2026-11-16T19:00:00Z')), 'İyi geceler'); // 22:00
  assert.equal(greeting(new Date('2026-11-16T20:59:00Z')), 'İyi geceler'); // 23:59
});

test('declaration period and VAT due day', () => {
  assert.equal(declarationPeriod(new Date('2026-11-16T09:00:00Z')), '2026-10');
  assert.equal(declarationPeriod(new Date('2026-01-05T09:00:00Z')), '2025-12');
  assert.equal(declarationPeriod(new Date('2026-10-31T22:30:00Z')), '2026-10'); // İstanbul'da 1 Kasım
  assert.equal(daysUntilVatDue(new Date('2026-11-16T09:00:00Z')), 12);
  assert.equal(daysUntilVatDue(new Date('2026-11-29T09:00:00Z')), 0);
  assert.equal(dueText(12), '12 gün kaldı');
  assert.equal(dueText(0), 'bugün son gün');
});

test('period crown counts ready cells of the period', () => {
  const rows = [
    { cells: [{ period: '2026-10', ready: true }] },
    { cells: [{ period: '2026-10', ready: false }] },
    { cells: [{ period: '2026-09', ready: true }] },
  ];
  assert.deepEqual(periodCrown(rows, '2026-10'), { ready: 1, total: 2 });
  assert.deepEqual(periodCrown([], '2026-10'), { ready: 0, total: 0 });
});

test('groupUploads: one row per taxpayer, newest first, kinds counted', () => {
  const u = (kind: string, engagement: string, title: string, at: string) => ({
    kind,
    engagement_uuid: engagement,
    taxpayer_title: title,
    created_at: at,
  });
  const groups = groupUploads([
    u('receipt', 'a', 'Örnek Gıda', '2026-12-13T03:41:00Z'),
    u('receipt', 'a', 'Örnek Gıda', '2026-12-13T03:40:00Z'),
    u('invoice', 'b', 'Deneme Ltd.', '2026-12-13T05:00:00Z'),
    u('invoice', 'a', 'Örnek Gıda', '2026-12-13T03:10:00Z'),
    u('receipt', 'a', 'Örnek Gıda', '2026-12-13T03:00:00Z'),
  ]);
  assert.equal(groups.length, 2);
  assert.deepEqual(groups[0], { engagement_uuid: 'b', taxpayer_title: 'Deneme Ltd.', count: 1, summary: '1 e-Fatura', latest: '2026-12-13T05:00:00Z' });
  assert.equal(groups[1].summary, '3 fiş, 1 e-Fatura');
  assert.equal(groups[1].count, 4);
  assert.equal(clock(groups[1].latest), '06:41');
  assert.deepEqual(groupUploads([]), []);
});
