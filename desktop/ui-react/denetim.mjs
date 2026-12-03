// Arayüz kuralları (#1032): native görünümlü öğe, elle DOM ve koda gömülü
// metin yok; iki dilde aynı anahtarlar. `npm run denetim`
import {readdir, readFile} from 'node:fs/promises';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const kok = path.dirname(fileURLToPath(import.meta.url));
const sorunlar = [];

const YASAK = [
  [/<(select|dialog|details|progress|input|button|table|textarea|datalist)[\s>/]/, 'ham HTML denetimi; Astryx bileşeni kullanın'],
  [/<[a-z][a-z0-9]*\s[^<>]*\btitle=/, 'tarayıcı ipucu (title=); Astryx Tooltip kullanın'],
  [/\b(?:window\.)?(?:alert|confirm|prompt)\(/, 'sistem penceresi; Astryx AlertDialog kullanın'],
  [/\b(?:innerHTML|outerHTML|dangerouslySetInnerHTML|insertAdjacentHTML)\b|document\.createElement/, 'elle DOM'],
  [/\sstyle=\{/, 'satır içi stil; stil.css kullanın'],
];
const HARF = /[A-Za-zÇĞİÖŞÜçğıöşü]{2,}/;
// Marka adları çevrilmez.
const MARKA = /^(hakan|HAKAN|Luca|SGK)$/;

const dosyalar = (await readdir(path.join(kok, 'src'), {recursive: true})).filter((d) => /\.tsx?$/.test(d));
for (const dosya of dosyalar) {
  const metin = (await readFile(path.join(kok, 'src', dosya), 'utf8')).replace(/\/\*[\s\S]*?\*\//g, (y) => y.replace(/[^\n]/g, ' '));
  metin.split('\n').forEach((satir, i) => {
    const kod = satir.replace(/(^|\s)\/\/.*$/, '');
    const yaz = (neden) => sorunlar.push(`src/${dosya}:${i + 1} ${neden}`);
    for (const [desen, neden] of YASAK) if (desen.test(kod)) yaz(neden);
    if (!dosya.startsWith('tauri') && /@tauri-apps\/api/.test(kod)) yaz('Tauri yalnız src/tauri üzerinden çağrılır');
    if (!dosya.endsWith('.tsx')) return;
    // >metin< ve görünen metin alan özellikler.
    const gomulu = [...kod.matchAll(/>([^<>{}=;()]+)<\//g), ...kod.matchAll(/\b(?:label|placeholder|aria-label|baslik|aciklama|description|subtitle)="([^"]+)"/g)];
    for (const [, m] of gomulu) if (HARF.test(m) && !MARKA.test(m.trim())) yaz(`koda gömülü metin: "${m.trim()}"`);
  });
}

const oku = async (dil, ad) => JSON.parse(await readFile(path.join(kok, 'src/locales', dil, ad), 'utf8'));
const yerTutucular = (m) => (m.match(/\{\{\w+\}\}/g) ?? []).sort().join();
for (const ad of await readdir(path.join(kok, 'src/locales/tr'))) {
  if (ad === 'astryx.json') continue; // Astryx'in kendi İngilizcesi tam; yalnız Türkçe eksikler yazılır.
  const [tr, en] = [await oku('tr', ad), await oku('en', ad)];
  for (const a of new Set([...Object.keys(tr), ...Object.keys(en)])) {
    if (!tr[a] || !en[a]) sorunlar.push(`locales/${tr[a] ? 'en' : 'tr'}/${ad}: "${a}" eksik`);
    else if (yerTutucular(tr[a]) !== yerTutucular(en[a])) sorunlar.push(`locales/*/${ad}: "${a}" yer tutucuları farklı`);
  }
}

if (sorunlar.length) {
  console.error(sorunlar.join('\n'));
  process.exit(1);
}
console.log(`Arayüz denetimi temiz (${dosyalar.length} dosya).`);
