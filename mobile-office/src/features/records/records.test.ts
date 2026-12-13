import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  buildMonthRecords,
  canApprove,
  confidenceLabel,
  durationLabel,
  filterRecords,
  isNew,
  needsAttention,
  reasonText,
  recordTabCounts,
  type Expense,
  type Invoice,
  type PreviewEntry,
  type RetailSale,
  type Suggestion,
} from './records.ts';
import { shortLabel } from './short-labels.ts';

const inv = (over: Partial<Invoice> = {}) =>
  ({ uuid: 'i1', direction: 'incoming', status: 'active', issue_date: '2026-10-05', invoice_number: 'A1', counterparty_name: 'Satıcı', payable_amount: '120.00', currency: 'TRY', ...over }) as Invoice;

const sug = (over: Partial<Suggestion> = {}) =>
  ({
    uuid: 's1',
    kind: 'account_code',
    target_type: 'invoice_item',
    target_field: 'account_code',
    proposed_value: { account_code: '153.01', account_name: 'Ticari mallar' },
    applied_value: null,
    confidence: '0.55',
    rationale: 'Geçmiş kararlar',
    status: 'pending',
    provenance: { origin: 'rule', inputs: { invoice_uuid: 'i1' } },
    ...over,
  }) as unknown as Suggestion;

const expense = (over: Partial<Expense> = {}) =>
  ({
    uuid: 'e1',
    expense_date: '2026-10-07',
    amount: '50.00',
    currency: 'TRY',
    description: '',
    approval_status: 'pending',
    account_code: '770.01',
    account_confidence: '0.92',
    account_source: 'vendor_memory',
    suggested: true,
    vendor_name: 'Akaryakıt',
    has_attachment: true,
    checks: [],
    read_checks: [],
    journal: null,
    source_system: 'receipt_capture',
    capture_method: 'ocr',
    created_at: '2026-10-07T10:00:00Z',
    ...over,
  }) as unknown as Expense;

test('invoice gets its suggested code, the lowest pending confidence and needs attention when low', () => {
  const [r] = buildMonthRecords({ invoices: [inv()], suggestions: [sug()] });
  assert.equal(r.kind, 'purchase_invoice');
  assert.equal(r.code, '153.01');
  assert.equal(r.codeName, 'Ticari mallar');
  assert.equal(r.codeOrigin, 'suggested');
  assert.equal(r.status, 'suggested');
  assert.equal(confidenceLabel(r.confidence), '%55');
  assert.ok(needsAttention(r));
  assert.ok(canApprove(r));
});

test('invoice without a code needs one and cannot be approved', () => {
  const [r] = buildMonthRecords({ invoices: [inv({ direction: 'outgoing' })] });
  assert.equal(r.kind, 'sales_invoice');
  assert.equal(r.status, 'needs_code');
  assert.equal(canApprove(r), false);
});

test('cancelled invoices and rejected receipts are left out', () => {
  const list = buildMonthRecords({ invoices: [inv({ status: 'cancelled' })], expenses: [expense({ approval_status: 'rejected' })] });
  assert.equal(list.length, 0);
});

test('expense: suggestion, reason text, taxpayer capture marked new for a day', () => {
  const [r] = buildMonthRecords({ expenses: [expense()] });
  assert.equal(r.source, 'expense');
  assert.equal(r.codeOrigin, 'suggested');
  assert.equal(confidenceLabel(r.confidence), '%92');
  assert.equal(reasonText(r), 'Bu satıcının son onaylı masrafındaki hesap');
  assert.equal(r.fromTaxpayer, true);
  assert.equal(isNew(r, Date.parse('2026-10-07T20:00:00Z')), true);
  assert.equal(isNew(r, Date.parse('2026-10-09T20:00:00Z')), false);
});

test('approved expense whose voucher is approved is approved; exported is transferred', () => {
  const a = buildMonthRecords({ expenses: [expense({ approval_status: 'approved', journal: { uuid: 'j1', status: 'approved', entry_no: 3 } as Expense['journal'] })] })[0];
  assert.equal(a.status, 'approved');
  assert.equal(canApprove(a), false);
  const t = buildMonthRecords({ expenses: [expense({ exported_at: '2026-11-01T00:00:00Z' })] })[0];
  assert.equal(t.status, 'transferred');
});

test('Z report takes its accounts from the settings and stays approvable', () => {
  const z = { uuid: 'z1', sale_date: '2026-10-03', z_report_number: '0042', okc_serial_number: 'AB1', total_amount: '900.00', currency: 'TRY', approval_status: 'pending', warnings: ['Z_NUMBER_GAP'], read_checks: [], breakdown_mismatch: false, journal: null, receipt_uuid: 'rc1', source_system: 'receipt_capture', created_at: '2026-10-03T08:00:00Z' } as unknown as RetailSale;
  const [r] = buildMonthRecords({ retailSales: [z] });
  assert.equal(r.kind, 'z_report');
  assert.equal(r.codeOrigin, 'setting');
  assert.equal(r.receipt, 'rc1');
  assert.deepEqual(r.warnings.map((w) => w.code), ['Z_NUMBER_GAP']);
  assert.equal(shortLabel('Z_NUMBER_GAP'), 'Z numarası atlanmış');
  assert.ok(canApprove(r));
});

test('voucher issues, data warnings and the review flag join the record', () => {
  const entry = {
    uuid: 'd1',
    period: '2026-10',
    entry_no: 7,
    status: 'draft',
    kind: 'expense',
    lines: [],
    issues: [{ code: 'period_locked', blocking: true }],
    sources: [{ kind: 'expense', uuid: 'e1' }],
  } as unknown as PreviewEntry;
  const warnings = [
    { uuid: 'w1', entity_type: 'expense', entity_uuid: 'e1', code: 'HIGH_AMOUNT', severity: 'warning', params: {}, status: 'open' },
    { uuid: 'w2', entity_type: 'expense', entity_uuid: 'e1', code: 'REVIEW_FLAGGED', severity: 'info', params: {}, status: 'open' },
  ] as never;
  const [r] = buildMonthRecords({ expenses: [expense()], entries: [entry], warnings });
  assert.equal(r.draft?.uuid, 'd1');
  assert.equal(r.flag, 'w2');
  assert.deepEqual(r.warnings.map((w) => w.code), ['period_locked', 'HIGH_AMOUNT']);
  assert.equal(canApprove(r), false, 'blocking issue');
  assert.equal(shortLabel('period_locked'), 'Dönem kapalı');
  assert.equal(shortLabel('SOMETHING_NEW'), 'Uyarı');
});

test('tab counts and filters', () => {
  const list = buildMonthRecords({ invoices: [inv(), inv({ uuid: 'i2', direction: 'outgoing' })], suggestions: [sug()], expenses: [expense({ suggested: false, account_confidence: null })] });
  const counts = recordTabCounts(list);
  assert.deepEqual(
    counts.map((c) => [c.tab, c.total, c.attention]),
    [
      ['', 3, 2],
      ['purchase_invoice', 1, 1],
      ['sales_invoice', 1, 1],
      ['expense', 1, 0],
      ['z_report', 0, 0],
      ['bank', 0, 0],
    ],
  );
  assert.equal(filterRecords(list, { kind: 'expense', attention: false, search: '' }).length, 1);
  assert.equal(filterRecords(list, { kind: '', attention: true, search: '' }).length, 2);
  assert.equal(filterRecords(list, { kind: '', attention: false, search: '770' }).length, 1);
});

test('durationLabel', () => {
  assert.equal(durationLabel(453), '7 sa 33 dk');
  assert.equal(durationLabel(120), '2 sa');
  assert.equal(durationLabel(5), '5 dk');
});
