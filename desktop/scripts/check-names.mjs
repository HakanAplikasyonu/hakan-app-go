// Kodda Türkçe ad olmaz (#1045): değişken, işlev, tür, dosya ve klasör adları
// İngilizcedir. Yorumlar, kullanıcı metinleri ve dizgiler denetlenmez.
//
//   npm run check:names
//
// Eski arayüz (ui/, tests/ui/) #1032 ile kalkacağı için kapsam dışıdır.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const SCOPE = ["sidecar", "src-tauri", "ui-react", "tests/ui-react", "scripts"];

// Luca'nın ya da sunucunun kendi alan adları; bizim seçimimiz değildir.
const ALLOWED = new Set(["Donem_id", "Donem"]);

// Kodda görülen ve görülmesi olası Türkçe sözcükler (ASCII yazımıyla).
// İngilizcesi de olan sözcükler (ile, son, is, an, ne …) yazılmaz.
const WORDS = new Set(
  `
    acar acik aciklama aciklamali acikti acilis acilista acinca acma ad adi adim adimi adimlar adimlari adlar adres ajan aktar aktarici aktarim aktarimi
    aktarimlar alac alacak alanlar almaz alti amac amaclar anahtar anahtari anahtarlari arama ayar ayari ayarlar ayarlari ayni ayrinti ayrintisi baglam
    baglami baglanti baglantilar bagli bak bakiye basar basari basi basili basilmaz basla basladi baslat baslayan baslik bekle bekleme beklenen bekler
    bekleyen bekliyor belge belgeler bicim bildir bildirim bildirimler bildirimleri bilgi bilgiler bilgisayar bilgisi bilinmez birak birakildi birakma
    birlestir biten bitir bitti bolum bolumler bolumu borc bosluk boyut boz bozuk bugun bugunku bul cagri cakisan calis calisan calisiyor calistiran canli
    cari cerceve cevir cevirmen cikar cikis cinsi cozum deger degeri degerler degistir degistirmezse dene deneme denemesi denetim denetimi denetle
    dengesiz depo desen dil diller dinle dogrulama dolgu dolu donem donemi donemler dosya dosyalar dosyasi dosyaya dugme dugmeler dugmeleri dugmesi dun
    duraklat duraklatildi durdu durdur durum durumu durur duruyor duzen duzeni duzenle edefter ekle eklenen ekran ekrani ekranlar eksik eposta erken
    esitleme eski etiket etiketi etkin evet evrak fatura firma firmalar fis fisi fisler formu gece gecer gecerli gecici gecikme gecildi gecmis geldi gelen
    genislik gercek gerek gerekcesi gerekli geri gezinme girdi girer girildi giriliyor giris girisi girisler girisleri gitti gizli gomulu gonder gorev
    gorevi gorsel gorulen gorunen gorunum gorunur goster gosterim grup guncel guncelleme guncellemeler gunluk guven hakanda harf harita haritada haritasi
    hata hatalar hatali hatasi hazir hepsi hesap hesaplar hicbir hiz hizi hizlar hizli hizmet hizmeti iade ic icerik ileti incele indir indirilen
    indirilenler indirme iptal isareti islem islemleri isler istek ister istiyor isyeri iz izin izle izlemeyi izlenecek izlenen izni iznini kabuk kanal
    kanali kancalar kanit kapali kapat kart karti kartlar kaydet kaydi kayit kayitli kaynak kendisi kes kesim kilavuz kimlik kipi kipler kisa klasor
    klasorler klasorleri klasoru kod kodu kok komut komutlar kontrol koy koyu kristal kristaller kullan kullanici kurali kurallar kurulu kurulum kurulumu
    kuruluyor kurus liste listele listeleme listesi lucada lucaya marka merkez mesaj mesgul metin metinler metni mizan muhasebe mukellef mukellefi
    mukellefler mukellefleri musteri neden nedeni notu odeme ofis ofisler oge ogeler ogesi oku okundu olan olanlar olay olayi olaylar olcum oldu olmadi
    onay onayi onayla onceki onem onizle onizleme ornek ornekten ortak otomatik oturum oturumlu oyna oyun ozet ozeti paleti paletler paneli parca parcala
    parcalar parola pencere penceresi pencereyi plana rapor rastgele reddedildi reddedilen rehber renk renkler resim resimli resmi rozet saat sabit sag
    saglayici saniye satir satiri satirlar sayfa sayfadan sayfalar sayi sayilar sayisi secenek secenekler secici secili secimi senaryo senaryolar sey
    sifre sil silinecek simdi sinir siniri siparis sira sirada sirasi sistem sn sol sonra sonraki sonrasi sonuc sonucu soru sorun sorunlar sorunlari
    sorunlu sorunu sorusu soyle soylenen suan sunucu sunucuyu suren surerken surum sururken suruyor suzgec tablo taci tamam tamama tanimda tanimi tanitma
    taraf tarih tasi taslak tazeleme tek teknik temel temiz tepsi tipi topla toplam tur turkce turler turu tutar tutucular uclar ucu unvan uygula uygulama
    varsa varsayilan vergi vergisi veri webden yan yanit yanlis yap yardim yardimci yardimcisi yari yasak yavas yayindaki yaz yazar yazi yazilan yazilir
    yazilmis yaziyor yazma yazmaz yeni yeniden yenile yer yeri yerler yetki yetkili yetkisi yil yinelenmez yok yokla yoksa yoksay yoksayilan yol yollar
    yollari yon yontemleri yukle yukleme yuklenebilir yukseklik yuz yuzey yuzeyi zaman
  `.trim().split(/\s+/),
);

const STRINGS = {
  go: String.raw`"(?:\\.|[^"\\\n])*"|${"`[^`]*`"}|'(?:\\.|[^'\\\n])+'`,
  rs: String.raw`b?r#"[\s\S]*?"#|b?"(?:\\[\s\S]|[^"\\])*"|b?'(?:\\[^']*|[^'\\\n])'`,
  // Şablon dizgisinin içindeki kod da denetim dışı kalır; düz kod yeterlidir.
  ts: String.raw`"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|${"`(?:\\\\[\\s\\S]|[^`\\\\])*`"}|(?<=[(,=:[!&|?{};]\s*|return\s+)\/(?![/*])(?:\\.|\[(?:\\.|[^\]\\\n])*\]|[^/\\\n[])+\/[a-z]*`,
};
const COMMENTS = String.raw`(?<!:)\/\/[^\n]*|\/\*[\s\S]*?\*\/`;
const LANGUAGES = { ".go": "go", ".rs": "rs", ".ts": "ts", ".tsx": "tsx", ".mjs": "ts", ".js": "ts" };

const wordsOf = (name) => (name.match(/\p{Lu}?[\p{Ll}]+|\p{Lu}+(?!\p{Ll})/gu) ?? []).map((w) => w.toLowerCase());

/** Addaki Türkçe parça; yoksa undefined. */
export function turkishPart(name) {
  if (ALLOWED.has(name)) return undefined;
  if (/[çğıöşüÇĞİÖŞÜ]/.test(name)) return name;
  return wordsOf(name).find((w) => WORDS.has(w));
}

/** Kaynaktaki Türkçe adlar: [satır, ad, sözcük]. */
export function turkishNames(source, language) {
  const found = [];
  // JSX metni dizgi değildir: `>metin<` atlanır.
  const jsx = language === "tsx" ? String.raw`|(?<=[>}])[^<>{}=;()]*[^\s<>{}=;()][^<>{}=;()]*(?=<\/|\{)` : "";
  const token = new RegExp(`(?:${COMMENTS}|${STRINGS[language === "tsx" ? "ts" : language]}${jsx})|(?<name>[\\p{L}_$][\\p{L}\\p{N}_$]*)`, "gu");
  for (const m of source.matchAll(token)) {
    const name = m.groups.name;
    const word = name && turkishPart(name);
    if (word) found.push([source.slice(0, m.index).split("\n").length, name, word]);
  }
  return found;
}

function main() {
  const files = execFileSync("git", ["ls-files", "-z", "--cached", "--others", "--exclude-standard", "--deduplicate", ...SCOPE], { cwd: root, encoding: "utf8" }).split("\0").filter(Boolean);
  const problems = [];
  let count = 0;
  for (const file of files) {
    const ext = path.extname(file);
    for (const part of file.split("/")) {
      const word = turkishPart(part.replace(/\.[^.]+$/, ""));
      if (word) problems.push(`${file}: dosya yolunda Türkçe ad "${part}" (${word})`);
    }
    if (!LANGUAGES[ext] || file.endsWith("check-names.mjs") || file.startsWith("src-tauri/gen/")) continue;
    let source;
    try {
      source = readFileSync(path.join(root, file), "utf8");
    } catch {
      continue; // Silinmiş ama henüz kaydedilmemiş dosya.
    }
    count++;
    for (const [line, name, word] of turkishNames(source, LANGUAGES[ext])) problems.push(`${file}:${line} Türkçe ad "${name}" (${word})`);
  }
  if (problems.length) {
    console.error(problems.join("\n"));
    console.error(`\n${problems.length} Türkçe ad. Adlar İngilizce olmalı (#1045).`);
    process.exit(1);
  }
  console.log(`Ad denetimi temiz (${count} dosya).`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) main();
