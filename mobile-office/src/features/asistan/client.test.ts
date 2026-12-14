import assert from 'node:assert/strict';
import { test } from 'node:test';

import { createApiClient } from '@hakan/mobile-core/api/client';
import { ApiError } from '@hakan/mobile-core/api/envelope';
import { createSession, type KeyValueStore } from '@hakan/mobile-core/auth/session';

import { asistanError, createAsistanApi } from './client.ts';

type Call = { url: string; method: string; headers: Record<string, string>; body: unknown };

function memoryStore(): KeyValueStore {
  const data = new Map<string, string>();
  return { get: async (k) => data.get(k) ?? null, set: async (k, v) => void data.set(k, v), remove: async (k) => void data.delete(k) };
}

const ok = (data: unknown, status = 200) =>
  new Response(JSON.stringify({ success: true, data, meta: {} }), { status, headers: { 'Content-Type': 'application/json' } });
const fail = (status: number, code: string) =>
  new Response(JSON.stringify({ success: false, error: { code, message: code }, meta: {} }), { status, headers: { 'Content-Type': 'application/json' } });

async function setup(respond: (c: Call, n: number) => Response) {
  const session = createSession(memoryStore(), 'k');
  await session.setTokens({ access_token: 'a1', refresh_token: 'r1', token_type: 'Bearer', expires_in: 900, refresh_expires_at: 'x' });
  const calls: Call[] = [];
  const fetchFn = (async (url: string, init: RequestInit) => {
    const c = { url, method: String(init.method), headers: init.headers as Record<string, string>, body: init.body };
    calls.push(c);
    return respond(c, calls.length);
  }) as unknown as typeof fetch;
  const { api } = createApiClient({
    baseUrl: () => 'https://api.test',
    timeoutMs: 1000,
    session,
    scope: { option: 'organization', header: 'X-Organization' },
    fetch: fetchFn,
  });
  let refreshed = 0;
  const asistan = createAsistanApi({
    api,
    baseUrl: () => 'https://api.test',
    token: () => session.get()?.accessToken ?? null,
    refresh: async () => {
      refreshed++;
      await session.setTokens({ access_token: 'a2', refresh_token: 'r2', token_type: 'Bearer', expires_in: 900, refresh_expires_at: 'x' });
    },
    fetch: fetchFn,
    appendFile: (form, file) => form.append('file', new Blob(['x'], { type: file.mimeType }), file.name),
  });
  return { asistan, calls, refreshed: () => refreshed };
}

test('messages polls with after and sends the office header', async () => {
  const { asistan, calls } = await setup(() => ok({ items: [], ai: false, suggestions: [] }));
  await asistan.messages('ofis', 'm-9');
  assert.equal(calls[0]?.url, 'https://api.test/v1/tenant/asistan/messages?after=m-9');
  assert.equal(calls[0]?.headers['X-Organization'], 'ofis');
  assert.equal(calls[0]?.headers.Authorization, 'Bearer a1');
  await asistan.messages('ofis');
  assert.equal(calls[1]?.url, 'https://api.test/v1/tenant/asistan/messages');
});

test('ask posts JSON (no event stream) with the chat context', async () => {
  const { asistan, calls } = await setup(() => ok({ user: { uuid: 'u' }, reply: { uuid: 'r' } }, 201));
  const out = await asistan.ask('ofis', { text: 'KDV durumu ne?', engagement_uuid: 'e1', period: '2026-11' });
  assert.equal(out.reply.uuid, 'r');
  assert.equal(calls[0]?.method, 'POST');
  assert.equal(calls[0]?.headers.Accept, 'application/json');
  assert.deepEqual(JSON.parse(String(calls[0]?.body)), { text: 'KDV durumu ne?', engagement_uuid: 'e1', period: '2026-11' });
});

test('upload sends multipart with the batch and context; skips empty fields', async () => {
  const { asistan, calls } = await setup(() => ok({ items: [{ message_uuid: 'f1' }] }, 201));
  const out = await asistan.upload('ofis', { uri: 'file:///z.heic', name: 'z.heic', mimeType: 'image/heic' }, { batch: 'b1', engagement_uuid: 'e1', period: '' });
  assert.equal(out.items[0]?.message_uuid, 'f1');
  const c = calls[0]!;
  assert.equal(c.url, 'https://api.test/v1/tenant/asistan/files');
  assert.equal(c.headers['X-Organization'], 'ofis');
  assert.equal(c.headers['Content-Type'], undefined, 'fetch sets the multipart boundary itself');
  const form = c.body as FormData;
  assert.equal(form.get('batch'), 'b1');
  assert.equal(form.get('engagement_uuid'), 'e1');
  assert.equal(form.get('period'), null);
  assert.equal((form.get('file') as File).name, 'z.heic');
});

test('upload refreshes the session once on 401 and retries', async () => {
  const { asistan, calls, refreshed } = await setup((_c, n) => (n === 1 ? fail(401, 'UNAUTHENTICATED') : ok({ items: [] }, 201)));
  await asistan.upload('ofis', { uri: 'file:///a.pdf', name: 'a.pdf', mimeType: 'application/pdf' }, { batch: 'b' });
  assert.equal(refreshed(), 1);
  assert.equal(calls.length, 2);
  assert.equal(calls[1]?.headers.Authorization, 'Bearer a2');
});

test('upload errors carry the status; network trouble is status 0', async () => {
  const { asistan } = await setup(() => fail(403, 'FORBIDDEN'));
  await assert.rejects(
    asistan.upload('ofis', { uri: 'file:///a.pdf', name: 'a.pdf', mimeType: 'application/pdf' }, { batch: 'b' }),
    (e) => e instanceof ApiError && e.status === 403,
  );
  const down = await setup(() => {
    throw new TypeError('Network request failed');
  });
  await assert.rejects(
    down.asistan.upload('ofis', { uri: 'file:///a.pdf', name: 'a.pdf', mimeType: 'application/pdf' }, { batch: 'b' }),
    (e) => e instanceof ApiError && e.status === 0,
  );
});

test('resolve, close, decide, archive and taxpayer search hit their endpoints', async () => {
  const { asistan, calls } = await setup(() => ok({ items: [] }));
  await asistan.resolve('ofis', 'f/1', { kind: 'z_report' });
  await asistan.closeBatch('ofis', 'b1');
  await asistan.decide('ofis', 'a1', true);
  await asistan.decide('ofis', 'a1', false);
  await asistan.archive('ofis');
  await asistan.taxpayers('ofis', 'atl');
  assert.deepEqual(
    calls.map((c) => `${c.method} ${c.url.replace('https://api.test/v1/tenant/asistan', '')}`),
    [
      'POST /files/f%2F1/resolve',
      'POST /batches/b1/close',
      'POST /actions/a1/confirm',
      'POST /actions/a1/cancel',
      'POST /conversation/archive',
      'GET /taxpayers?q=atl',
    ],
  );
  assert.deepEqual(JSON.parse(String(calls[0]?.body)), { kind: 'z_report' });
});

test('asistanError speaks Turkish per case', () => {
  assert.equal(asistanError(new ApiError({ status: 403, code: 'FORBIDDEN', message: '' }), 'file'), 'Dosya yüklemek için yetkiniz yok.');
  assert.equal(asistanError(new ApiError({ status: 403, code: 'FORBIDDEN', message: '' }), 'ask'), 'Bunun için yetkiniz yok.');
  assert.equal(asistanError(new ApiError({ status: 409, code: 'CONFLICT', message: '' }), 'generic'), 'Bu iş zaten karara bağlanmış.');
  assert.equal(asistanError(new Error('x'), 'ask'), 'Yanıt alınamadı. Bağlantınızı kontrol edip tekrar deneyin.');
});
