# Easytrade Müşavirim Ofis · WhatsApp (WhatsApp Web uzantısı)

Chrome / Edge uzantısıdır (Manifest V3, TypeScript). WhatsApp Web'de gelen bir görselin ya da PDF'in altına **Gider olarak kaydet**, **Z raporu olarak kaydet**, **Belge olarak kaydet** ve **Yabancı fatura olarak kaydet** (#780, ofiste KDV2 taslağı) düğmelerini ekler (issue #388). PDF, Excel (.xlsx, .xls) ve CSV dosyalarda **Banka ekstresi olarak kaydet** de vardır (#780); Excel ve CSV'de yalnızca o. Kullanıcının kurulum rehberi: [`docs/kullanim/whatsapp-uzantisi.md`](../../docs/kullanim/whatsapp-uzantisi.md).

## Akış

1. Ofis kullanıcısı panelde tek kullanımlık bir eşleştirme kodu alır ve uzantının açılır penceresine yazar. Uzantı bu kodu `POST /v1/auth/whatsapp/pair` ile normal bir oturuma çevirir. Oturum panelde Hesap → Oturumlar listesinde "HAKAN WhatsApp Web uzantısı" adıyla görünür ve oradan kapatılır.
2. Kullanıcı bir düğmeye bastığında uzantı önce sohbetin mükellefini sorar (`chat-lookup`).
   - Eşleme yoksa bir seçici açılır. Seçicide önce iletişim telefonu eşleşen mükellefler önerilir, ayrıca unvan ya da VKN ile aranabilir. Seçim, "Bu sohbet için hatırla" işaretliyse ofis genelinde saklanır (`chat-link`).
3. Belge kaydedilirken mükellefin açık belge talebi varsa uzantı dosyanın hangi talebe yanıt olduğunu sorar.
4. Dosya `POST …/whatsapp/captures` ile gönderilir:
   - Gider ve gelir fiş yakalamaya gider (AI okuma → onay bekleyen taslak).
   - Belge, seçilen talebe eklenir ya da mükellefin eki olarak saklanır.
   - Banka ekstresi (`target=bank_statement`, #780) panelin ekstre içe aktarımına gider (`banking/statement` importer: aynı ayrıştırıcılar, ofisin kayıtlı şablonları, aynı hesap eşleştirmesi). Uzantı önce mükellefin kullanımdaki banka hesaplarını listeler (`GET …/cash-boxes`, kasa ve kapatılmış hesaplar hariç) ve seçtirir; tek hesap varsa o seçili gelir, birden çoksa varsayılan "Dosyadan bulunsun"dur. Seçilen hesap `cash_box_uuid` ile gider ve yalnızca dosya hesap adı vermezse kullanılır. Yanıttaki `bank_statement` özeti (`inserted`, `skipped`, …) bildirimde ve şeritte rozet olarak gösterilir ("12 satır içe aktarıldı"). Biçimi tanınmayan dosyada sunucu `422 STATEMENT_LAYOUT_UNKNOWN` döner; uzantı dosyanın bir kez panelden içe aktarılmasını söyler. Fotoğraf (JPEG, PNG, WebP) ve taranmış PDF de gönderilir (#1167): sunucu sayfaları okur ve bakiyeleri denetler; tutarsa hemen aktarır (`bank_statement.status: imported`), tutmazsa ya da hesap bulunamazsa hiçbir şey yazmaz ve ekstre panelin Banka sayfasında kontrol bekler (`status: pending`, `reason`). Uzantı sonucu `message` / `status` ile gösterir ("Ekstre alındı, kontrol bekliyor"). Aynı sohbetten arka arkaya gelen fotoğraflar tek ekstrenin sayfalarıdır. Ayrıca `tenant.bank.write` gerekir. Kayıt `whatsapp_captures`'a yazılmaz; içe aktarım kendisi kayıttır (geri alma: `DELETE …/bank-statements/{importId}`).

## Ofis özeti (#780)

Eşleştirilmiş uzantı, aynı oturumla ve yeni izin istemeden ofisin özetini gösterir:

- **Rozet:** araç çubuğundaki simgede Gelen kutusunda bekleyen iş sayısı (`GET /v1/tenant/inbox`, `counts.total`; 100 ve üstü "99+", 0 ise rozet yok). Simgenin ipucunda türlere göre döküm (fatura, banka, gider, Z raporu, yabancı fatura, geç gelen belge).
- **Açılır pencere:** Gelen kutusu sayısı, son 5 KDV uyarısı (`GET /v1/tenant/vat-forecast/watch-events`) ve açık belge isteği olan en fazla 5 mükellef (`GET /v1/tenant/clients?filter=tasks`). Her satır paneldeki ilgili ekranı yeni sekmede açar: Gelen kutusu, Raporlar, Belge toplama ya da mükellefin belge istekleri.
- Kullanıcının yetkisi olmayan (ya da sunucuda henüz olmayan) bölüm gizlenir.
- Yenileme: `alarms` izni yok; WhatsApp Web sekmesi açıkken 5 dakikada bir ve açılır pencere açıldığında. Son yanıt 5 dakika önbellekte (`chrome.storage.session`) tutulur.
- Panel adresi API adresinden tahmin edilir (`api.` → `app.`, sondaki `/api` atılır); tutmazsa açılır pencerede **Panel adresi** alanına yazılır. Saf dönüşümler `src/summary.ts`, testleri `tests/summary.test.ts`.

## Gizlilik

- Sunucuya yalnızca kullanıcının tıkladığı dosya, dosya adı, sohbet kimliği ve sohbet adı gönderilir.
- Mesaj metni okunmaz. `src/dom.ts` yalnızca öznitelik okur; `src/chat.ts` WhatsApp'ın modüllerinden yalnızca aktif sohbetin kimliğini ve adını okur (mesaj listesine dokunmaz); `tests/dom.test.ts` metin okuyucuların kullanılmadığını denetler.
- Uzantı yalnızca `web.whatsapp.com` ile kullanıcının eşleştirmede yazdığı sunucu adresine erişir. Sunucu izni, eşleştirme sırasında yalnızca o adres için istenir (`optional_host_permissions`).
- Belge yakalayıcı (`src/main-world.ts`) yalnızca düğmeye basıldıktan sonraki 20 saniye kurulu kalır ve tek bir indirmeyi yakalar. Kullanıcının kendi indirmelerine dokunmaz.

## Yapı

| Dosya | Görev |
|---|---|
| `src/selectors.ts` | **Bütün WhatsApp Web seçicileri.** Başka dosya sayfa yapısı varsaymaz. |
| `src/dom.ts` | Sohbet kimliği, sohbet adı, kaydedilebilir medya, görüntüleyici. |
| `src/ui.ts` | Düğme şeridi, mükellef / talep seçici, bildirim (gölge DOM). |
| `src/flow.ts` | Bir tıklamanın akışı (mükellef → talep → gönderim). |
| `src/intercept.ts`, `src/main-world.ts` | WhatsApp'ın PDF indirmesini yakalama. |
| `src/chat.ts` | Aktif sohbetin kimliği ve adı, sayfanın kendi dünyasından (postMessage ile istek / yanıt). |
| `scripts/tani.js` | Konsola yapıştırılan, mesaj metni okumayan tanı betiği. |
| `src/content.ts` | İçerik betiği: tarama ve bağlantılar. |
| `src/api.ts`, `src/background.ts` | API istemcisi (hizmet çalışanı), belirteç yenileme. |
| `src/summary.ts` | Ofis özeti: rozet metni, KDV / belge isteği listeleri, panel bağlantıları. |
| `src/popup.ts`, `static/popup.html` | Sade eşleştirme penceresi (kod + Eşleştir), "WhatsApp Web'i aç", "Bağlantıyı test et" ve ofis özeti. |
| `src/setup.ts` | Açılır pencerenin saf yardımcıları: kod biçimi (XXXX-XXXX), test sonucu metni; testleri `tests/setup.test.ts`. |
| `tests/fixtures/*.html` | WhatsApp Web DOM örnekleri. |

## Geliştirme

```bash
cd extensions/whatsapp
npm ci
npm test          # vitest + jsdom, fixture'larla
npm run typecheck
npm run build     # dist/
```

`chrome://extensions` (ya da `edge://extensions`) adresinde **Geliştirici modu**nu açın, **Paketlenmemiş öğe yükle** ile `dist/` klasörünü seçin.

`HAKAN_API_URL=https://api.ofisiniz.com npm run build` komutu sunucu adresini pakete gömer; açılır pencerede adres alanı gizli kalır ("Gelişmiş" altında). Adres gömülmemişse alan açık gelir.

## Paket ve dağıtım (#780 kolay kurulum)

Kullanıcı paketi panelden indirir; elle zip hazırlanmaz, zip depoya commit'lenmez.

- `frontend/scripts/whatsapp-extension.mjs` (frontend `pnpm build` önce çalıştırır) bu klasörü derler ve paketler, sonucu `frontend/public/indir/` altına koyar:
  - `easytrade-whatsapp.zip`: sabit adres `/indir/easytrade-whatsapp.zip`, sürüm değişince de aynı kalır;
  - `easytrade-whatsapp-<sürüm>.zip`: sürümlü kopya;
  - `easytrade-whatsapp.json`: sürüm ve boyut (panelde düğmenin yanında gösterilir).
- Sunucu adresi derleme ortamından gelir: `WHATSAPP_API_URL` → `HAKAN_API_URL`. Docker imajında `--build-arg WHATSAPP_API_URL=…`; CI `publish-images` işinde depo değişkeni `vars.WHATSAPP_API_URL`.
- frontend imajının bağlamı `frontend/` olduğundan uzantı kaynağı ayrı bağlamla verilir: `docker build --build-context whatsapp=extensions/whatsapp frontend` (CI'da `build-contexts`).
- Panel durumu (Bağlandı / Bekleniyor) hesabın oturum listesinden okunur (`GET /v1/auth/sessions`, "WhatsApp Web uzantısı" etiketli oturum). Etiket belirteç yenilemesinde korunur.

## Chrome Web Store (#780)

- `WHATSAPP_API_URL=https://api.ofisiniz.com npm run package:store`: sunucu adresi gömülü, isteğe bağlı konak izni o sunucuya daraltılmış `magaza-easytrade-whatsapp-<sürüm>.zip` (CI yapıtı `easytrade-whatsapp-magaza`, depo değişkeni `vars.WHATSAPP_API_URL`).
- Mağaza görselleri ve kılavuz görüntüleri CI'da üretilir (`extension-whatsapp-gorseller`, yapıt `easytrade-whatsapp-magaza-gorselleri`): `scripts/screenshots.mjs` + `scripts/store-images-check.mjs`. Yerelde: `NODE_PATH=../../e2e/node_modules node scripts/screenshots.mjs` (Playwright e2e/ altında kurulu olmalı).
- Mağaza metinleri: [`store/`](store/). Gizlilik sayfası: panelde `/gizlilik/whatsapp-uzantisi`. Yükleme rehberi: [`docs/whatsapp-magaza-yukleme.md`](../../docs/whatsapp-magaza-yukleme.md).

## Seçiciler kırılırsa

WhatsApp Web DOM'unu habersiz değiştirebilir. Belirtiler: düğmeler görünmez, "Sohbet tanınamadı" ya da "Belgenin indirme düğmesi bulunamadı" uyarıları çıkar. Düzeltme adımları:

1. Kullanıcıdan tanı özeti isteyin: WhatsApp Web'de içinde bir görsel ve bir PDF olan sohbeti açıp F12 → Konsol'a [`scripts/tani.js`](scripts/tani.js) dosyasının tamamını yapıştırsın. Betik mesaj metnini okumaz, rakamları maskeler ve JSON özeti panoya kopyalar: `#main` ve `data-id` örnekleri, başlık / görsel / belge / indirme seçicilerinin sayıları, `data-icon` ve `data-testid` listeleri, son mesaj satırının öznitelik iskeleti ve aktif sohbet erişimcilerinin çalışıp çalışmadığı (kimliğin yalnızca soneki: `@c.us`, `@lid`, `@g.us`).
2. Özete göre `tests/fixtures/` altına yeni bir fixture ekleyin (ör. `chat-2026-11.html`); eskileri silmeyin, eski sürümler için geri dönüş testleri onlarla çalışır. Mesaj metinleri uydurma kalsın.
3. `src/selectors.ts` içindeki seçicileri düzeltin. Başka dosyada seçici yazmayın. Sohbet kimliği DOM'dan değil, WhatsApp'ın modül sisteminden okunuyorsa (güncel sürüm) erişimciler `src/chat.ts` içindedir; tanı özetindeki `sohbetErisimcisi` hangisinin çalıştığını gösterir.
4. `npm test` çalıştırın, ardından `dist/` klasörünü tarayıcıda yeniden yükleyip deneyin.
