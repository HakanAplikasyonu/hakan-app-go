import assert from 'node:assert/strict';
import { test } from 'node:test';

import { receiptChecks } from './checks.ts';

test('receiptChecks maps the server codes to messages', () => {
  const got = receiptChecks({ checks: ['RECEIPT_BUYER_MISMATCH', 'PLATE_UNREADABLE'], plate_check: 'unreadable' });
  assert.deepEqual(
    got.map((c) => c.text),
    ['Bu fiş başka biri adına kesilmiş', 'Plaka okunamadı'],
  );
});

test('invoice checks: no buyer, already among the invoices', () => {
  const got = receiptChecks({ checks: ['RECEIPT_NO_BUYER', 'RECEIPT_ALREADY_IN_INVOICES'] });
  assert.deepEqual(
    got.map((c) => c.text),
    ['Faturada alıcı yok', 'Bu e-Fatura zaten faturalarda var'],
  );
  assert.ok(got.every((c) => c.hint !== ''));
});

test('a late receipt for a closed month is explained', () => {
  const got = receiptChecks({ checks: ['OUT_OF_PERIOD'] });
  assert.deepEqual(got.map((c) => c.text), ['Belge kapanmış bir döneme ait']);
  assert.ok(got[0].hint !== '');
});

test('receiptChecks: a code the office turned off is not sent, nothing shown', () => {
  assert.deepEqual(receiptChecks({ checks: [], plate_check: 'unreadable' }), []);
  assert.deepEqual(receiptChecks(null), []);
});

test('receiptChecks falls back to plate_check and skips unknown codes', () => {
  assert.deepEqual(
    receiptChecks({ plate_check: 'not_registered' }).map((c) => c.text),
    ['Plaka mükellefin araçlarında yok'],
  );
  assert.deepEqual(receiptChecks({ checks: ['SOMETHING_NEW', 'PLATE_NOT_REGISTERED', 'PLATE_NOT_REGISTERED'] }).length, 1);
});

test('read checks ask for a check of the read; they can be left to the caller', () => {
  const got = receiptChecks({ checks: [], read_checks: ['READ_VAT_SUM_MISMATCH', 'READ_PAYMENT_MISMATCH'] });
  assert.deepEqual(
    got.map((c) => c.code),
    ['READ_VAT_SUM_MISMATCH', 'READ_PAYMENT_MISMATCH'],
  );
  assert.ok(got.every((c) => c.text === 'Okuma kontrol edilmeli'));
  assert.deepEqual(receiptChecks({ checks: [], read_checks: ['READ_VAT_RATE_MISMATCH'] }, { withRead: false }), []);
});
