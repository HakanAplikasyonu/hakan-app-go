import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { warningText } from './catalog.ts';

// Every warning code the server can raise has a Turkish text in the app;
// otherwise the screen shows the raw code.
test('every backend warning code has a text', () => {
  const src = readFileSync(new URL('../../../../backend/internal/modules/warnings/catalog/catalog.go', import.meta.url), 'utf8');
  const body = src.slice(src.indexOf('var Codes = []Code{'));
  const codes = [...body.matchAll(/\{"([A-Z][A-Z0-9_]+)",/g)].map((m) => m[1]);
  assert.ok(codes.length > 30, `only ${codes.length} codes parsed`);
  const missing = codes.filter((c) => !Object.hasOwn(warningText, c));
  assert.deepEqual(missing, []);
});
