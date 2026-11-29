import assert from 'node:assert/strict';
import { test } from 'node:test';

import { cleanCode, countdownLabel, isFinished, runSummary, secondsLeft, statusChip, statusText, statusTone, workplaceLabel } from './format.ts';

test('statusText follows the task and its code', () => {
  assert.equal(statusText({ status: 'queued' }), 'Sırada: ofis bilgisayarındaki yardımcı alacak');
  assert.equal(statusText({ status: 'waiting_user', sgk: { captcha: { answered: false }, document: null } }), 'Güvenlik kodu bekleniyor');
  assert.equal(statusChip({ status: 'waiting_user', sgk: { captcha: { answered: false }, document: null } }), 'Kod bekleniyor');
  assert.equal(statusText({ status: 'waiting_user', sgk: { captcha: { answered: true }, document: null } }), 'Kod gönderildi; yardımcı giriş yapıyor');
  assert.equal(
    statusText({ status: 'done', sgk: { captcha: null, document: { title: 'SGK e-Borcu Yoktur – 29.11.2026' } } }),
    'SGK e-Borcu Yoktur – 29.11.2026 arşive kaydedildi',
  );
  assert.equal(statusText({ status: 'failed', error_message: 'SGK şifresini güncelleyin.' }), 'SGK şifresini güncelleyin.');
  assert.equal(statusText({ status: 'failed' }), 'Yazı alınamadı');
  assert.equal(statusTone({ status: 'done' }), 'success');
  assert.equal(statusTone({ status: 'failed' }), 'danger');
  assert.equal(statusTone({ status: 'waiting_user' }), 'warning');
});

test('isFinished', () => {
  assert.equal(isFinished('done'), true);
  assert.equal(isFinished('failed'), true);
  assert.equal(isFinished('waiting_user'), false);
  assert.equal(isFinished('queued'), false);
});

test('cleanCode drops spaces and checks the rule', () => {
  assert.deepEqual(cleanCode(' 7k 2p9 '), { code: '7k2p9', valid: true });
  assert.equal(cleanCode('ab').valid, false);
  assert.equal(cleanCode('ab-12').valid, false);
  assert.equal(cleanCode('ğüş12').valid, false);
  assert.equal(cleanCode('a'.repeat(13)).valid, false);
});

test('countdown', () => {
  const now = Date.parse('2026-11-29T10:00:00Z');
  assert.equal(secondsLeft('2026-11-29T10:04:32Z', now), 272);
  assert.equal(secondsLeft('2026-11-29T09:59:00Z', now), 0);
  assert.equal(secondsLeft(null, now), 0);
  assert.equal(countdownLabel(272), '4:32');
  assert.equal(countdownLabel(5), '0:05');
});

test('workplaceLabel and runSummary', () => {
  assert.equal(workplaceLabel({ sicil_suffix: '4821', label: 'Merkez' }), 'Sicil …4821 · Merkez');
  assert.equal(workplaceLabel({ sicil_suffix: '4821', label: '' }), 'Sicil …4821');
  const s = runSummary({ items: [1, 2], skipped: [{ reason: 'open_task' }, { reason: 'no_workplace' }], runner_online: false });
  assert.match(s, /^2 işyeri için istek açıldı\./);
  assert.match(s, /1 işyerinde zaten açık istek var/);
  assert.match(s, /1 mükellefin SGK girişi/);
  assert.match(s, /çevrimdışı/);
});
