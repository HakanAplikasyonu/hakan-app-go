# mobile-office/

Mali müşavir ve ofis çalışanları için mobil uygulama (M12, #236). Mükellef uygulamasından (`mobile/`) ayrı bir Expo projesidir: aynı Go API ve oturum modeli, ayrı paket kimliği ve mağaza kaydı.

| | Mükellef (`mobile/`) | Ofis (`mobile-office/`) |
|---|---|---|
| Ad | Hakan | Hakan Ofis |
| Paket kimliği | `app.hakan.mukellef` | `app.hakan.office` |
| Şema | `hakan://` | `hakanofis://` |
| Kapsam başlığı | `X-Taxpayer` | `X-Organization` |

## Çalıştırma

```bash
npm ci
EXPO_PUBLIC_API_URL=http://<bilgisayar-ip>:8080 npx expo start
```

| Değişken | Anlamı |
|---|---|
| `EXPO_PUBLIC_API_URL` | Go API kökü (`/v1` olmadan). Boşsa `http://localhost:8080`. Mağaza derlemesinde https zorunlu. |
| `EXPO_PUBLIC_APP_ENV` | `development` / `preview` / `production` (eas.json profilleri ayarlar). |
| `EXPO_PUBLIC_SENTRY_DSN` | Sentry DSN (https). Boşsa çökme raporu kapalı (#241). |
| `EXPO_PUBLIC_CLICKFIX_WIDGET_ID` | Destek (#387): ofis → yazılım sağlayıcısı ClickFix widget kimliği (web'deki `NEXT_PUBLIC_CLICKFIX_WIDGET_ID` ile aynı). Boşsa ana sayfada Destek düğmesi yok. Backend'de `CLICKFIX_IDENTITY_SECRET` tanımlıysa kullanıcı doğrulanmış tanıtılır. |
| `EXPO_PUBLIC_HELP_URL` | Web yardım merkezinin https adresi (`…/yardim`, #522). Ana sayfadaki **Yardım** düğmesi rolün kılavuzunu açar: sahip ve yönetici ofis yöneticisi, diğer roller ofis çalışanı kılavuzu. Boşsa düğme görünmez. |
| `EXPO_PUBLIC_WEB_URL` | Ofis panelinin (web) adresi (#1167). Mevzuat ekranındaki **Paylaş** düğmesi paylaşımın herkese açık bağlantısını (`/mevzuat/<ofis>/<paylaşım>`) bu adresle kurar. Boşsa API adresinden türetilir (`api.` → `app.`; yerelde 3000 portu); türetilemezse metin bağlantısız gider. |
| `EXPO_PUBLIC_CLICKFIX_EMBED_URL` | ClickFix webview sayfası (https). Boşsa `https://getclickfix.com/widget-embed.html`. |
| `EAS_OFFICE_PROJECT_ID` | `eas init` öncesinde push için EAS proje kimliği (mükellef uygulamasınınkinden ayrı). |

## Akış

`booting → signedOut (giriş) → denied | selectOffice (ofis seçici) → ready`

- Giriş `POST /v1/auth/login`; 2FA açıksa (`MFA_REQUIRED`) kod alanı açılır. Tokenlar güvenli depoda, `POST /v1/auth/refresh` ile yenilenir.
- Ofisler `GET /v1/auth/me` → `organizations`. Yalnızca ofis üyeliği olan hesap girer; yalnızca mükellef üyeliği olan hesap `denied` ekranında mükellef uygulamasına yönlendirilir.
- Son kullanılan ofis (üyelik ve erişim sürüyorsa) ya da seçilebilir tek ofis doğrudan açılır; askıdaki veya erişim süresi dolmuş ofis seçilemez. Seçim `GET /v1/tenant/context` (`X-Organization: <slug>`) ile doğrulanır.

## Mükellef belgeleri (#393)

Mükellef ayrıntısındaki **Belgeler** kartı `belgeler/[engagement]` ekranını açar; sekmeler kullanıcının okuma iznine göre görünür:

| Sekme | İzin | Uç |
|---|---|---|
| Bordro | `tenant.payroll.read` | `GET .../payroll/runs`, `GET .../payroll/documents` (personel bazında PDF) |
| Mizan | `tenant.account_plan.read` | `GET .../account-plan/trial-balances`, `GET .../account-plan/trial-balances/{latest\|uuid}?compare=previous&level=1` (son mizan, önceki dönemle karşılaştırma) |
| Evrak | `tenant.documents.read` | `GET .../archive-documents?q=&category=` (belge arşivi, arama) |
| İSG | `tenant.documents.read` | `GET .../archive-documents?category=isg&isg_kind=&expiring=true` (geçerlilik bitişi, 30 günlük yaklaşan bitiş uyarısı) |

Mükellef ayrıntısındaki İSG satırı süresi dolan ve 30 gün içinde biten İSG evrakını sayıyla gösterir. Mizan özeti (toplamlar ve ana hesap bakiyeleri) sistem paylaş menüsüyle metin olarak paylaşılır. Satıra dokununca belge önizlenir (Android'de varsayılan PDF görüntüleyici, iOS'ta sistem önizlemesi); sağdaki düğme sistem paylaş menüsünü açar (`expo-sharing`). Dosya `X-Organization` ve oturum belirteciyle önbelleğe indirilir (`src/features/files/open.ts`).

## Sıradaki iş (co-pilot, #392)

Panodaki **Sıradaki iş** satırı ofisin mükelleflerini dönem kapanışının sıradaki adımıyla listeler (`GET /v1/tenant/copilot/workflow`, `tenant.engagements.read`). İşi olanlar önce gelir. Dönem sunucudan gelir: önceki ay, ofis paneliyle aynı. Mükellef ayrıntısındaki **Sıradaki iş** kartı o mükellefin altı adımlık zincirini durumlarıyla gösterir (`GET .../engagements/{uuid}/copilot/workflow`): belgeler → banka → öneriler → fişler → aktarım → rapor.

Mobil salt okumadır. Ekran açan adımlar uygulamadaki ekrana gider: "Önerileri incele" onay kuyruğunu, "Eksik belgelere bak" görevleri açar. Onay isteyen adımlar (banka eşleştirme, fiş oluşturma ve onayı, aktarım, rapor) ofis panelinde çalışır. Metinler ofis panelinin çevirisiyle aynıdır (`src/features/copilot/format.ts`).

## Ofis dönemi, Mevzuat, e-Defter ve ayarlar (#1167)

Pano, **Gelen kutusu** ve **Sıradaki iş** tek ofis dönemini gösterir: beyan dönemi (önceki ay, Türkiye saati), "Kasım 2026" biçiminde. Gelen kutusunun sunucu varsayılanı içinde bulunulan ay olduğundan `period` açıkça gönderilir. Bugün gelen yüklemeler mükellefe göre tek satırdır ("5 fiş · 06:41").

| Ekran | İzin | Uç |
|---|---|---|
| Mevzuat (`mevzuat`) | `tenant.settings.read`, onay `tenant.settings.write` | `GET /v1/tenant/legislation?filter=relevant`, `POST …/seen`, `POST …/items/{uuid}/approve`, `GET …/posts/{uuid}`, `POST …/shares` |
| e-Defter (`e-defter`) | `tenant.documents.read` | `GET /v1/tenant/e-defter?only_incomplete=true` (bu yıl) |

Mevzuat'ta madde ofisin başlığı ve notuyla onaylanır; **Paylaş** telefonun paylaş menüsünü açar (WhatsApp vb.). Metin başlık, not, herkese açık sayfa bağlantısı (`EXPO_PUBLIC_WEB_URL` + `/mevzuat/<ofis>/<paylaşım>`) ve ofis adıdır. Panodaki e-Defter satırı yalnız eksik ya da süresi geçmiş berat varsa görünür.

Görünüm (palet, açık/koyu), Yardım, Destek, Ofis değiştir ve Çıkış **Profil ve ayarlar** ekranındadır (`ayarlar`); panonun sağ üstündeki baş harfler açar.

## Bildirimler ve derin bağlantılar (#241)

Push kaydı oturum açılınca yapılır; izin yalnızca ana sayfadaki “Bildirimleri aç” ile istenir. Bildirime dokununca `data.url` (ofis panelinin yolu) uygulama ekranına eşlenir (`src/core/push/links.ts`); bağlantı başka bir ofise aitse önce o ofis seçilir.

| Bildirim | Tür (`kind`) | Açılan ekran |
|---|---|---|
| Mükellef belge yükledi / görev tamamlandı | `doc_task_submitted` | Görev ayrıntısı (`/t/{slug}/engagements/{eng}?task={uuid}`) |
| Kritik (engelleyici) uyarı | `warnings_blocker` | Mükellefin uyarıları (`/t/{slug}/warnings?engagement={eng}`) |

Şema bağlantıları: `hakanofis://warnings`, `hakanofis://review`, `hakanofis://clients/{eng}`, `hakanofis://tasks/{uuid}?engagement={eng}`. Bilinmeyen bağlantı ana sayfayı açar; bilinmeyen ekran `+not-found`.

Hata ekranı (`ErrorBoundary`), bağlantısız açılış ekranı (oturum korunur, “Tekrar dene”) ve Sentry `mobile/` ile aynı kalıptadır.

## Kopyalanan çekirdek

Aşağıdakiler `mobile/src/` altından kopyalandı ve dosya başında kaynağı yazıyor. Ortak paket çıkarmak ayrı bir issue; o zamana kadar düzeltmeler iki tarafa da uygulanmalı.

- `core/api/client.ts` (`X-Taxpayer` yerine `X-Organization`), `core/api/envelope.ts`, `core/api/schema.d.ts` (üretilir)
- `core/auth/session.ts`, `core/storage.ts` (anahtarlar `hakanofis.*`), `core/push/push.ts`, `core/config/env.ts`
- `components/ui.tsx`, `components/brand-mark.tsx`, `core/theme.ts`, `core/brand.ts`
- `core/observability/sentry.ts`, `core/auth/launch.ts`, `core/config/safe-link.ts`, `app/+not-found.tsx`; `core/push/links.ts` ve `use-notification-routing.ts` aynı kalıpla ofis yollarına uyarlandı

## Komutlar

```bash
npm run lint
npm run typecheck
npm test               # node --test (saf modüller: src/**/*.test.ts)
npm run api:generate   # backend/docs/openapi.yaml → src/core/api/schema.d.ts
```

CI'daki `mobile-office` işi tipleri yeniden üretir (işlenmiş dosya eskiyse uyarı verir), ardından lint, tip ve test çalıştırır.

## Duman testleri ve sürüm (#242)

- **Maestro** (`.maestro/`): giriş → ofis seçimi → pano (derin bağlantı dahil) → inceleme onayı → belge talebi → mükellef belgeleri (bordro, mizan, İSG, evrak) → sıradaki iş (co-pilot) → HAKAN Asistan (soru, onay kartı; kamera emülatörde açılmaz) → çevrimdışı ve yeniden deneme (uçak modu) → çıkış. Geliştirme ya da preview derlemesi kurulu bir emülatörde, demo verisi olan bir backend'e karşı:

  ```bash
  maestro test -e MAESTRO_EMAIL=... -e MAESTRO_PASSWORD=... .maestro
  ```

  Hesap bir ofis kullanıcısı olmalı (ör. `make demo-seed` ile gelen `musavir@demo.hakan.local`). Kuyrukta bekleyen öneri yoksa onay adımı atlanır. Akışlar her gece Android emülatöründe koşar (#300, `.github/workflows/mobile-e2e.yml`; ayrıntı `mobile/README.md`, "Duman testleri"). Her push'ta CI ayrıca `npm test` akışların YAML'ını, `appId`'yi, komutları, sırayı ve dokunulan `testID`'lerin ekranlarda olduğunu denetler; `expo prebuild` (Android) eklentilerin yerel projeyi ürettiğini denetler.
- **OTA** (expo-updates): `runtimeVersion` politikası `appVersion`; güncelleme kendi kanalına gider (`npx eas-cli update --channel preview`). EAS proje kimliği yokken kapalı.
- **Gönderim:** `eas.json` `submit` profilleri (Android internal taslak, iOS kimlikleri `TBD_…`). Eksik dış bilgiler: `store/README.md`.

## Derleme

```bash
npx eas-cli build --profile development
```

Profiller: `development`, `development-simulator`, `preview`, `production`. Mağaza gönderimi ve sürüm hazırlığı #242'de.
