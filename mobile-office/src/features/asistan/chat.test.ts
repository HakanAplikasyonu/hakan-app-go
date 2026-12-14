import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  chatReducer,
  checkFile,
  contextLabel,
  duplicateCount,
  fileMessage,
  initialChat,
  isBatchSummary,
  lastMessageUuid,
  linkTarget,
  monthLabel,
  pickedFile,
  runQueue,
  shortTitle,
  uploadsRunning,
  type AsistanAction,
  type AsistanFileCard,
  type AsistanMessage,
  type ChatState,
} from './chat.ts';

const msg = (uuid: string, over: Partial<AsistanMessage> = {}): AsistanMessage => ({
  uuid,
  role: 'assistant',
  text: uuid,
  created_at: '2026-12-14T10:00:00Z',
  cards: [],
  suggestions: [],
  ...over,
});

const card = (over: Partial<AsistanFileCard> = {}): AsistanFileCard => ({
  uuid: 'd1',
  file_name: 'z.jpg',
  size_bytes: 10,
  kind: 'receipt',
  category: 'z_report',
  state: 'imported',
  title: 'Z raporu · Atlas Gıda · Ekim 2026',
  note: 'Okundu; onayınızı bekliyor.',
  engagement_uuid: 'e1',
  taxpayer_title: 'Atlas Gıda',
  period: '2026-10',
  result_uuid: null,
  link: null,
  question: null,
  count: 0,
  detail: null,
  batch: 'b1',
  message_uuid: 'f1',
  ...over,
});

const action = (over: Partial<AsistanAction> = {}): AsistanAction => ({
  uuid: 'a1',
  kind: 'request_documents',
  status: 'pending',
  title: "Atlas Gıda'dan 2 belge iste",
  summary: 'Onaylarsanız istek gider.',
  items: [{ title: 'Banka ekstresi', subtitle: '', value: '', link: null }],
  count: 2,
  confirm_label: 'İste',
  engagement_uuid: 'e1',
  taxpayer_title: 'Atlas Gıda',
  period: '2026-10',
  result: '',
  link: null,
  ...over,
});

const seeded = (items: AsistanMessage[]): ChatState =>
  chatReducer(initialChat, { type: 'seed', conversation: { items, ai: false, suggestions: ['Eksik belgeleri listele'] } });

test('seed fills the chat once; a later seed keeps the list', () => {
  const s = seeded([msg('m1')]);
  assert.equal(s.loaded, true);
  assert.equal(s.entries.length, 1);
  assert.deepEqual(s.starters, ['Eksik belgeleri listele']);
  const again = chatReducer(s, { type: 'seed', conversation: { items: [], ai: true, suggestions: [] } });
  assert.equal(again.entries.length, 1);
  assert.equal(again.ai, true);
});

test('append skips messages the chat already has (polling) and updates them', () => {
  let s = seeded([msg('m1')]);
  s = chatReducer(s, { type: 'append', messages: [msg('m1', { text: 'new' }), msg('m2')] });
  assert.deepEqual(
    s.entries.map((e) => (e.type === 'message' ? e.message.text : '')),
    ['new', 'm2'],
  );
  assert.equal(lastMessageUuid(s), 'm2');
});

test('uploads become cards in place; a ZIP gives several cards', () => {
  let s = seeded([]);
  s = chatReducer(s, {
    type: 'uploads',
    uploads: [
      { id: 'b-0', batch: 'b', name: 'a.zip', state: 'uploading' },
      { id: 'b-1', batch: 'b', name: 'b.jpg', state: 'uploading' },
    ],
  });
  assert.equal(uploadsRunning(s), 2);
  s = chatReducer(s, { type: 'upload-patch', id: 'b-0', patch: { state: 'reading' } });
  s = chatReducer(s, { type: 'upload-done', id: 'b-0', cards: [card({ message_uuid: 'f1' }), card({ message_uuid: 'f2' })] });
  assert.deepEqual(
    s.entries.map((e) => (e.type === 'message' ? e.message.uuid : e.upload.id)),
    ['f1', 'f2', 'b-1'],
  );
  s = chatReducer(s, { type: 'upload-patch', id: 'b-1', patch: { state: 'error', error: 'Dosya boş.' } });
  assert.equal(uploadsRunning(s), 0);
});

test('a card the poll already brought is not added twice', () => {
  let s = seeded([fileMessage(card({ message_uuid: 'f1' }))]);
  s = chatReducer(s, { type: 'uploads', uploads: [{ id: 'x', batch: 'b', name: 'z.jpg', state: 'uploading' }] });
  s = chatReducer(s, { type: 'upload-done', id: 'x', cards: [card({ message_uuid: 'f1' })] });
  assert.equal(s.entries.length, 1);
});

test('resolve and decide replace the card in place; empty items keep the old list', () => {
  let s = seeded([fileMessage(card({ state: 'needs_match' })), msg('m2', { cards: [{ type: 'action', title: 't', action: action() }] })]);
  s = chatReducer(s, { type: 'file', messageUuid: 'f1', card: card({ state: 'imported' }) });
  const f = s.entries[0];
  assert.equal(f?.type === 'message' && f.message.file?.state, 'imported');
  s = chatReducer(s, { type: 'action', messageUuid: 'm2', action: action({ status: 'cancelled', items: [], result: 'Vazgeçildi.' }) });
  const a = s.entries[1];
  assert.ok(a?.type === 'message');
  if (a?.type === 'message') {
    assert.equal(a.message.cards[0]?.action?.status, 'cancelled');
    assert.equal(a.message.cards[0]?.action?.items.length, 1);
  }
  assert.equal(chatReducer(s, { type: 'reset' }).entries.length, 0);
});

test('batch summary and duplicate count', () => {
  const s = seeded([
    fileMessage(card({ message_uuid: 'f1', batch: 'b', state: 'duplicate' })),
    fileMessage(card({ message_uuid: 'f2', batch: 'b' })),
    msg('sum', { batch: 'b', text: '2 dosya: 1 Z raporu, 1 zaten yüklü' }),
  ]);
  const last = s.entries[2];
  assert.ok(last?.type === 'message' && isBatchSummary(last.message));
  assert.ok(!isBatchSummary(msg('x')));
  assert.equal(duplicateCount(s.entries, 'b'), 1);
});

test('checkFile accepts photos (HEIC too), PDF, XML, ZIP, Excel; refuses the rest', () => {
  assert.equal(checkFile('IMG_0001.HEIC', 1000), 'ok');
  assert.equal(checkFile('ekstre.pdf', 1000), 'ok');
  assert.equal(checkFile('fatura.xml'), 'ok');
  assert.equal(checkFile('arsiv.zip', 1000), 'ok');
  assert.equal(checkFile('mizan.xlsx', 1000), 'ok');
  assert.equal(checkFile('video.mov', 1000), 'type');
  assert.equal(checkFile('a.pdf', 0), 'empty');
  assert.equal(checkFile('a.pdf', 21 * 1024 * 1024), 'size');
});

test('pickedFile names a photo without a name and keeps HEIC', () => {
  assert.deepEqual(pickedFile({ uri: 'file:///x/ABC', mimeType: 'image/jpeg', fileSize: 5 }, 'foto-1'), {
    uri: 'file:///x/ABC',
    name: 'foto-1.jpg',
    mimeType: 'image/jpeg',
    size: 5,
  });
  const heic = pickedFile({ uri: 'file:///x/IMG_1.HEIC', fileName: 'IMG_1.HEIC', mimeType: null }, 'f');
  assert.equal(heic.name, 'IMG_1.HEIC');
  assert.equal(heic.mimeType, 'image/heic');
  const doc = pickedFile({ uri: 'file:///c/ekstre%20ekim.pdf', name: 'ekstre ekim.pdf', mimeType: 'application/pdf', size: 99 }, 'belge');
  assert.equal(doc.name, 'ekstre ekim.pdf');
  assert.equal(doc.size, 99);
  assert.equal(pickedFile({ uri: 'file:///c/IMG_9.heic' }, 'x').name, 'IMG_9.heic');
});

test('runQueue runs at most three at a time and survives a failure', async () => {
  let running = 0;
  let peak = 0;
  const done: number[] = [];
  await runQueue([1, 2, 3, 4, 5, 6, 7], 3, async (n) => {
    running++;
    peak = Math.max(peak, running);
    await new Promise((r) => setTimeout(r, 5));
    running--;
    if (n === 2) throw new Error('boom');
    done.push(n);
  });
  assert.equal(peak, 3);
  assert.deepEqual(
    done.sort((a, b) => a - b),
    [1, 3, 4, 5, 6, 7],
  );
});

test('labels', () => {
  assert.equal(monthLabel('2026-10'), 'Ekim 2026');
  assert.equal(shortTitle('Atlas Gıda Ticaret A.Ş.'), 'Atlas Gıda');
  assert.equal(contextLabel({}), 'Tüm ofis');
  assert.equal(contextLabel({ engagementUuid: 'e1', title: 'Atlas Gıda Ticaret A.Ş.', period: '2026-11' }), 'Atlas Gıda · Kasım 2026');
});

test('links open the matching mobile screen, else the office web page', () => {
  const web = 'https://app.example.com';
  assert.deepEqual(linkTarget({ screen: 'expenses', engagement_uuid: 'e1', period: '2026-10' }, 'ofis', web, 'Atlas'), {
    kind: 'route',
    pathname: '/kayitlar/[engagement]',
    params: { engagement: 'e1', title: 'Atlas', kind: 'expense', period: '2026-10' },
  });
  assert.deepEqual(linkTarget({ screen: 'payroll', engagement_uuid: 'e1' }, 'ofis', web), {
    kind: 'route',
    pathname: '/belgeler/[engagement]',
    params: { engagement: 'e1', title: '', tab: 'payroll' },
  });
  assert.equal(linkTarget({ screen: 'invoices', engagement_uuid: 'e1', period: '2026-10' }, 'ofis', web).kind, 'route');
  assert.deepEqual(linkTarget({ screen: 'agent_documents' }, 'ofis', web), { kind: 'web', url: 'https://app.example.com/t/ofis/agents' });
  assert.deepEqual(linkTarget({ screen: 'foreign_invoices', engagement_uuid: 'e1' }, 'ofis', web), {
    kind: 'web',
    url: 'https://app.example.com/t/ofis/engagements/e1/foreign-invoices',
  });
  assert.deepEqual(linkTarget({ screen: 'account_plan' }, 'ofis', ''), { kind: 'none' });
  // Geçersiz dönem taşınmaz.
  const t = linkTarget({ screen: 'month', engagement_uuid: 'e1', period: '2026-13' }, 'ofis', web);
  assert.ok(t.kind === 'route' && !('period' in t.params));
});
