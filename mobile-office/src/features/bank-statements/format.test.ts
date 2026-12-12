import assert from 'node:assert/strict';
import { test } from 'node:test';

import { pendingReviews, reasonSummary, reviewTitle } from './format.ts';

test('pendingReviews keeps only waiting statements', () => {
  const items = [
    { status: 'pending', reason: 'NO_BALANCE' },
    { status: 'imported', reason: 'BALANCE_BREAK' },
    { status: 'dismissed', reason: 'NO_ACCOUNT' },
    { status: 'pending', reason: 'BALANCE_BREAK' },
  ];
  assert.equal(pendingReviews(items).length, 2);
});

test('reviewTitle counts the statements, empty when none', () => {
  assert.equal(reviewTitle(0), '');
  assert.equal(reviewTitle(1), '1 banka ekstresi kontrol bekliyor');
  assert.equal(reviewTitle(3), '3 banka ekstresi kontrol bekliyor');
});

test('reasonSummary groups reasons in a fixed order', () => {
  const items = [
    { status: 'pending', reason: 'NO_ACCOUNT' },
    { status: 'pending', reason: 'BALANCE_BREAK' },
    { status: 'pending', reason: 'BALANCE_BREAK' },
    { status: 'pending', reason: 'SOMETHING_NEW' },
  ];
  assert.equal(reasonSummary(items), 'Bakiye tutmuyor (2) · Hesap bulunamadı · Kontrol gerekiyor');
  assert.equal(reasonSummary([]), '');
});
