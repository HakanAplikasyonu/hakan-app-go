// Arayüz kuralları (#1032): native görünümlü öğe, elle DOM ve koda gömülü
// metin yok; iki dilde aynı anahtarlar. `npm run check`
import {readdir, readFile} from 'node:fs/promises';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const root = path.dirname(fileURLToPath(import.meta.url));
const problems = [];

const FORBIDDEN = [
  [/<(select|dialog|details|progress|input|button|table|textarea|datalist)[\s>/]/, 'ham HTML denetimi; Astryx bileşeni kullanın'],
  [/<[a-z][a-z0-9]*\s[^<>]*\btitle=/, 'tarayıcı ipucu (title=); Astryx Tooltip kullanın'],
  [/\b(?:window\.)?(?:alert|confirm|prompt)\(/, 'sistem penceresi; Astryx AlertDialog kullanın'],
  [/\b(?:innerHTML|outerHTML|dangerouslySetInnerHTML|insertAdjacentHTML)\b|document\.createElement/, 'elle DOM'],
  [/\sstyle=\{/, 'satır içi stil; styles.css kullanın'],
];
const LETTERS = /[A-Za-zÇĞİÖŞÜçğıöşü]{2,}/;
// Marka adları çevrilmez.
const BRANDS = /^(hakan|HAKAN|Luca|SGK)$/;

const files = (await readdir(path.join(root, 'src'), {recursive: true})).filter((d) => /\.tsx?$/.test(d));
for (const file of files) {
  const text = (await readFile(path.join(root, 'src', file), 'utf8')).replace(/\/\*[\s\S]*?\*\//g, (y) => y.replace(/[^\n]/g, ' '));
  text.split('\n').forEach((line, i) => {
    const code = line.replace(/(^|\s)\/\/.*$/, '');
    const report = (reason) => problems.push(`src/${file}:${i + 1} ${reason}`);
    for (const [pattern, reason] of FORBIDDEN) if (pattern.test(code)) report(reason);
    if (!file.startsWith('tauri') && /@tauri-apps\/api/.test(code)) report('Tauri yalnız src/tauri üzerinden çağrılır');
    if (!file.endsWith('.tsx')) return;
    // >metin< ve görünen metin alan özellikler.
    const embedded = [...code.matchAll(/>([^<>{}=;()]+)<\//g), ...code.matchAll(/\b(?:label|placeholder|aria-label|title|description|subtitle)="([^"]+)"/g)];
    for (const [, m] of embedded) if (LETTERS.test(m) && !BRANDS.test(m.trim())) report(`koda gömülü metin: "${m.trim()}"`);
  });
}

const readMessages = async (language, name) => JSON.parse(await readFile(path.join(root, 'src/locales', language, name), 'utf8'));
const placeholders = (m) => (m.match(/\{\{\w+\}\}/g) ?? []).sort().join();
for (const name of await readdir(path.join(root, 'src/locales/tr'))) {
  if (name === 'astryx.json') continue; // Astryx'in kendi İngilizcesi tam; yalnız Türkçe eksikler yazılır.
  const [tr, en] = [await readMessages('tr', name), await readMessages('en', name)];
  for (const a of new Set([...Object.keys(tr), ...Object.keys(en)])) {
    if (!tr[a] || !en[a]) problems.push(`locales/${tr[a] ? 'en' : 'tr'}/${name}: "${a}" eksik`);
    else if (placeholders(tr[a]) !== placeholders(en[a])) problems.push(`locales/*/${name}: "${a}" yer tutucuları farklı`);
  }
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log(`Arayüz denetimi temiz (${files.length} dosya).`);
