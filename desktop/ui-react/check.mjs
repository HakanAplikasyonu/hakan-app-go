// Arayüz kuralları (#1032): native görünümlü öğe, elle DOM ve koda gömülü
// metin yok; iki dilde aynı anahtarlar. Yardımcının (Go) ve kabuğun (Rust)
// döndürdüğü her kodun metni vardır (#1045). `npm run check`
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

const desktop = path.join(root, '..');
const readTable = async (file) => JSON.parse(await readFile(path.join(desktop, file), 'utf8'));
const sources = async (dir, extension) => {
  const names = (await readdir(path.join(desktop, dir), {recursive: true})).filter((n) => n.endsWith(extension) && !n.endsWith(`_test${extension}`));
  return (await Promise.all(names.map((n) => readFile(path.join(desktop, dir, n), 'utf8')))).join('\n');
};
const found = (text, pattern) => [...new Set([...text.matchAll(pattern)].map((m) => m[1]))];

// Yardımcının ve kabuğun kendi metinleri. İngilizcede yer tutucu eksik olabilir.
for (const dir of ['sidecar/notes', 'src-tauri/texts']) {
  const [tr, en] = [await readTable(`${dir}/tr.json`), await readTable(`${dir}/en.json`)];
  for (const a of new Set([...Object.keys(tr), ...Object.keys(en)])) {
    if (!tr[a] || !en[a]) problems.push(`${dir}/${tr[a] ? 'en' : 'tr'}.json: "${a}" eksik`);
    else for (const p of en[a].match(/\{\{\w+\}\}/g) ?? []) if (!tr[a].includes(p)) problems.push(`${dir}/en.json: "${a}" ${p} Türkçede yok`);
  }
}

// Çalışırken kurulan anahtarlar: kaynak koddaki her değerin metni olmalı.
const helper = await sources('sidecar/helper', '.go');
const rpc = (await Promise.all(['methods', 'rpc', 'sources', 'agent'].map((d) => sources(`sidecar/${d}`, '.go')))).join('\n') + (await readFile(path.join(desktop, 'sidecar/guide/guide.go'), 'utf8'));
const shell = await sources('src-tauri/src', '.rs');
const constants = Object.fromEntries([...(helper + rpc).matchAll(/\b(Code\w+)\s*=\s*"([A-Z][A-Z0-9_]+)"/g)].map((m) => [m[1], m[2]]));
const errorCodes = [
  ...found(rpc, /Errorf\(\s*"([A-Z][A-Z0-9_]+)"/g),
  ...found(rpc, /Errorf\(\s*(?:rpc\.)?(Code\w+)/g).map((c) => constants[c] ?? c),
  // {hata, kod} tabloları (knownHelperErr, guideErr).
  ...found(rpc, /\{\w+\.Err\w+, "([A-Z][A-Z0-9_]+)"\}/g),
  ...found(rpc, /\{\w+\.Err\w+, helper\.(Code\w+)\}/g).map((c) => constants[c] ?? c),
  ...found(shell, /RpcError::new\(\s*"([A-Z][A-Z0-9_]+)"/g),
];
const expected = [
  ['errors', '', errorCodes, 50],
  ['transfers', 'wait_', found(helper, /setWaiting\("(\w+)"/g), 8],
  ['transfers', 'kind_', found(helper, /\bKind\w+\s*=\s*"(luca_\w+)"/g), 5],
  ['transfers', 'out_', found(helper, /\bOutcome\w+\s*=\s*"(\w+)"/g), 5],
  ['settings', 'reason_', found(helper, /\bCodeSGK\w+\s*=\s*"(\w+)"/g), 7],
  ['problems', 'net_', found(rpc, /return "(session|timeout|server|offline)"/g), 4],
];
for (const [section, prefix, values, least] of expected) {
  const texts = await readMessages('tr', `${section}.json`);
  if (new Set(values).size < least) problems.push(`check.mjs: ${section}.${prefix}* için kaynakta yalnız ${values.length} değer bulundu; arama kalıbı bozulmuş`);
  for (const v of new Set(values)) if (!texts[prefix + v]) problems.push(`locales/*/${section}.json: "${prefix}${v}" eksik (kod kaynakta var)`);
}

if (problems.length) {
  console.error(problems.join('\n'));
  process.exit(1);
}
console.log(`Arayüz denetimi temiz (${files.length} dosya).`);
