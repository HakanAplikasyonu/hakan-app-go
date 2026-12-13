import assert from 'node:assert/strict';
import { test } from 'node:test';

import { approveBody, defaultNote, issueDateLabel, kindLabel, MAX_TITLE, postState, shareText, SHARE_NOTE_MAX, summaryText } from './format.ts';

test('issue date and kind labels', () => {
  assert.equal(issueDateLabel('2026-12-01'), '1 Aralık 2026');
  assert.equal(issueDateLabel('2026-13-01'), '2026-13-01');
  assert.equal(kindLabel('TEBLİĞLER'), 'Tebliğler');
  assert.equal(kindLabel('YÖNETMELİKLER'), 'Yönetmelikler');
  assert.equal(kindLabel('  '), '');
});

test('default note: the item summary when there is one', () => {
  assert.match(defaultNote({ issue_date: '2026-12-01', summary: null }), /^Bu düzenleme 1 Aralık 2026 tarihli/);
  const withSummary = defaultNote({ issue_date: '2026-12-01', summary: ' Kısa not. ' });
  assert.ok(withSummary.startsWith('Kısa not.\n\n'));
  const structured = defaultNote({
    issue_date: '2026-12-01',
    summary: 'Kimi ilgilendirir: KDV iadesi alanlar.\nNe değişti: Belgeler sadeleşti\nNe yapmalı: Listeye bakın.',
  });
  assert.ok(structured.startsWith('Belgeler sadeleşti. KDV iadesi alanlar. Listeye bakın.\n\n'));
});

test('summary text: labeled lines become sentences, old notes stay', () => {
  assert.equal(summaryText('NE DEĞİŞTİ: a\nKimi ilgilendirir: b.'), 'a. b.');
  assert.equal(summaryText('Not: tek\nparagraf.'), 'Not: tek paragraf.');
  assert.equal(summaryText(null), '');
});

test('approve body is validated', () => {
  assert.deepEqual(approveBody('  Başlık ', ' not '), { body: { title: 'Başlık', note: 'not' } });
  assert.ok('error' in approveBody('   ', 'not'));
  assert.ok('error' in approveBody('x'.repeat(MAX_TITLE + 1), ''));
});

test('share text: bold title, note, link and office', () => {
  assert.equal(
    shareText({ title: 'KDV tebliği', note: 'Kısa not.' }, 'https://app.example/mevzuat/ornek/1', 'Örnek Mali Müşavirlik'),
    '*KDV tebliği*\n\nKısa not.\n\nhttps://app.example/mevzuat/ornek/1\n\n— Örnek Mali Müşavirlik',
  );
  assert.equal(shareText({ title: 'Başlık', note: '' }, '', ''), '*Başlık*');
  const long = shareText({ title: 'B', note: 'kelime '.repeat(200) }, '', '');
  assert.ok(long.length < SHARE_NOTE_MAX + 10);
  assert.ok(long.endsWith('…'));
});

test('post state', () => {
  assert.equal(postState({ post: null }), 'none');
  assert.equal(postState({ post: { status: 'published' } }), 'published');
  assert.equal(postState({ post: { status: 'withdrawn' } }), 'withdrawn');
});
