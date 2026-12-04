// Ekranları görüntüye çevirir: node capture.mjs [ad…]
import {createRequire} from 'node:module';
import {mkdirSync} from 'node:fs';
import path from 'node:path';
const dir = import.meta.dirname;
const {chromium} = createRequire(path.resolve(dir, '../../../../e2e/package.json'))('playwright');
import {SCREENS} from './shots.mjs';
const only = process.argv.slice(2);
const out = path.join(dir, 'images');
mkdirSync(out, {recursive: true});
const browser = await chromium.launch();
for (const [name, query, o = {}] of SCREENS) {
  if (only.length && !only.some((x) => name.startsWith(x))) continue;
  const page = await browser.newPage({viewport: {width: o.w ?? 1040, height: o.h ?? 700}, deviceScaleFactor: 1.6, reducedMotion: 'reduce', locale: 'tr-TR'});
  const errors = [];
  page.on('pageerror', (e) => errors.push(e.message));
  await page.goto(`http://127.0.0.1:1431/?${query}`);
  await page.waitForTimeout(o.wait ?? 900);
  if (o.click) for (const c of [o.click].flat()) { await page.getByText(c, {exact: true}).first().click(); await page.waitForTimeout(400); }
  await page.screenshot({path: path.join(out, `${name}.png`)});
  console.log(name, errors.join(' | '));
  await page.close();
}
await browser.close();
