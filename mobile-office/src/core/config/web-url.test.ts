import assert from 'node:assert/strict';
import { test } from 'node:test';

import { publicPostUrl, resolveWebUrl } from './web-url.ts';

test('explicit web url wins and is reduced to its origin', () => {
  assert.equal(resolveWebUrl('https://panel.example.com/giris/', 'https://api.example.com'), 'https://panel.example.com');
});

test('derived from the API url: api. → app.', () => {
  assert.equal(resolveWebUrl(undefined, 'https://api.example.com'), 'https://app.example.com');
  assert.equal(resolveWebUrl('  ', 'https://api.example.com/'), 'https://app.example.com');
});

test('local development: the web app on port 3000', () => {
  assert.equal(resolveWebUrl(undefined, 'http://localhost:8080'), 'http://localhost:3000');
  assert.equal(resolveWebUrl(undefined, 'http://10.0.2.2:8080'), 'http://10.0.2.2:3000');
});

test('nothing to derive: empty', () => {
  assert.equal(resolveWebUrl(undefined, 'https://example.com'), '');
  assert.equal(resolveWebUrl('javascript:alert(1)', 'nope'), '');
});

test('public post url', () => {
  assert.equal(publicPostUrl('https://app.example.com', 'ornek', 'p-1'), 'https://app.example.com/mevzuat/ornek/p-1');
  assert.equal(publicPostUrl('', 'ornek', 'p-1'), '');
});
