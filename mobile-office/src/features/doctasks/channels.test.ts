import assert from 'node:assert/strict';
import { test } from 'node:test';

import { canRemind, channelsText, remindAllText, extraChannels, isComingSoon, remindLabel, remindOptions, toggleChannel } from './channels.ts';

test('toggleChannel keeps push and a fixed order', () => {
  assert.deepEqual(toggleChannel(['push'], 'email'), ['push', 'email']);
  assert.deepEqual(toggleChannel(['push', 'email'], 'sms'), ['push', 'sms', 'email']);
  assert.deepEqual(toggleChannel(['push', 'sms', 'email'], 'sms'), ['push', 'email']);
  assert.deepEqual(toggleChannel(['push', 'sms'], 'push'), ['push', 'sms']);
});

test('extraChannels drops push', () => {
  assert.deepEqual(extraChannels(['push']), []);
  assert.deepEqual(extraChannels(['email', 'push', 'sms']), ['sms', 'email']);
});

test('channelsText', () => {
  assert.equal(channelsText([]), '');
  assert.equal(channelsText(['sms']), 'SMS');
  assert.equal(channelsText(['email', 'sms']), 'SMS ve e-posta');
  assert.equal(channelsText(['push', 'sms', 'email']), 'uygulama bildirimi, SMS ve e-posta');
});

test('canRemind only for open requests', () => {
  assert.equal(canRemind('open'), true);
  assert.equal(canRemind('submitted'), false);
  assert.equal(canRemind('matched'), false);
});

test('isComingSoon', () => {
  assert.equal(isComingSoon({ status: 404 }), true);
  assert.equal(isComingSoon({ status: 405 }), true);
  assert.equal(isComingSoon({ status: 400 }), false);
  assert.equal(isComingSoon(new Error('x')), false);
  assert.equal(isComingSoon(null), false);
});

test('remindOptions keeps days before the due day', () => {
  assert.deepEqual(remindOptions(7), [null, 1, 3]);
  assert.deepEqual(remindOptions(3), [null, 1]);
  assert.deepEqual(remindOptions(1), [null]);
  assert.deepEqual(remindOptions(null), [null]);
  assert.equal(remindLabel(null), 'Yok');
  assert.equal(remindLabel(3), '3 gün önce');
});

test('remindAllText', () => {
  assert.equal(remindAllText({ reminded: 3, skipped: 0 }), '3 istek tek mesajda hatırlatıldı.');
  assert.equal(remindAllText({ reminded: 2, skipped: 1 }), '2 istek tek mesajda hatırlatıldı. 1 istek son 24 saatte hatırlatıldığı için atlandı.');
  assert.equal(remindAllText({ reminded: 0, skipped: 2 }), '2 istek son 24 saatte zaten hatırlatılmıştı; yeni mesaj gitmedi.');
  assert.equal(remindAllText({ reminded: 0, skipped: 0 }), 'Açık istek yok.');
});
