import assert from 'node:assert/strict';
import { test } from 'node:test';

import { hataMetni, hesapAlti, sonucMetni, tarih } from './ekstre.ts';

test('hesap alt satırı: banka, tür, son dört hane', () => {
  assert.equal(
    hesapAlti({ uuid: 'a', name: 'Ana hesap', type: 'bank_account', bank_name: 'Garanti BBVA', iban_last4: '1326', currency: 'TRY' }),
    'Garanti BBVA · TL hesabı · …1326',
  );
  assert.equal(hesapAlti({ uuid: 'b', name: 'Kart', type: 'credit_card', currency: 'TRY' }), 'Kredi kartı');
  assert.equal(hesapAlti({ uuid: 'c', name: 'Döviz', type: 'bank_account', currency: 'USD' }), 'USD hesabı');
});

test('tarih', () => {
  assert.equal(tarih('2026-11-03'), '3 Kasım 2026');
  assert.equal(tarih(undefined), '');
});

test('sonuç metni', () => {
  assert.equal(
    sonucMetni({ status: 'imported', lines: 3, inserted: 3, skipped: 0, from: '2026-11-01', to: '2026-11-30' }),
    'Ekstre alındı: 1 Kasım 2026 – 30 Kasım 2026 arası 3 yeni hareket ofisinize aktarıldı.',
  );
  assert.equal(
    sonucMetni({ status: 'imported', lines: 5, inserted: 2, skipped: 3 }),
    'Ekstre alındı: 2 yeni hareket ofisinize aktarıldı. 3 hareket zaten vardı.',
  );
  assert.match(sonucMetni({ status: 'imported', lines: 3, inserted: 0, skipped: 3 }), /zaten ofisinizde vardı/);
  assert.match(sonucMetni({ status: 'in_review', lines: 0, inserted: 0, skipped: 0, reason: 'SCANNED_PDF' }), /müşaviriniz kendisi aktaracak/);
});

test('hata metni', () => {
  assert.match(hataMetni({ status: 409, code: 'NO_ACTIVE_ENGAGEMENT' }), /ofisi yok/);
  assert.match(hataMetni({ status: 415 }), /dosya türü/);
  assert.match(hataMetni({ status: 413 }), /20 MB/);
  assert.match(hataMetni({ status: 0, code: 'NETWORK_ERROR' }), /Bağlantı yok/);
  assert.match(hataMetni(new Error('x')), /gönderilemedi/);
});
