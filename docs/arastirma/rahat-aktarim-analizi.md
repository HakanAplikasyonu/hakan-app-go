# Rahat Aktarım uzantısı: analiz ve HAKAN için uygulanabilirlik (#931)

| | |
|---|---|
| Soru | Rahat Aktarım Chrome uzantısı (v1.0.20) tam olarak ne yapıyor? Aynı işleri kendi yöntemlerimizle WhatsApp uzantımıza ve masaüstü yardımcımıza ne kadar sağlıklı uygulayabiliriz? Güvenlik kodlarını (captcha) otomatik çözmeli miyiz? |
| Tarih | 2026-11-29 |
| Kaynaklar | Uzantı paketinin statik okuması (paket Oğuz'un onayıyla Google'ın resmi güncelleme adresinden indirildi, repo dışında açıldı, hiçbir dosyası çalıştırılmadı). Chrome Web Mağazası sayfası, rahataktarim.com'un herkese açık sayfaları, önceki notlar (`arastirma-rahat-aktarim-uzanti.md`, `arastirma-luca-sgk.md`, `arastirma-luca-ekranlar.md`, `arastirma-banka-qnb-edefter.md`, `luca-ajan-sozlesme.md`), bizim kodumuz (`extensions/whatsapp`, `desktop/sidecar/helper`). |
| Yapılmayanlar | `api.rahataktarim.com`'a, Luca'ya, GİB/SGK portallarına **hiç istek gönderilmedi**. Uzantı tarayıcıya yüklenmedi. Gerçek şifre kullanılmadı. Captcha resmi toplanmadı, çözücü kurulmadı, ölçüm yapılmadı. |
| Kod kopyalama | Yok. Bu belge yalnızca davranışı anlatır. Alıntılar uç adı, alan adı ve seçici adıyla sınırlıdır. Paket ve açılmış kaynak repoya girmedi. |

İşaretler: **[S]** paketin statik okumasında görüldü · **[D]** herkese açık kaynakta yazıyor · **[Ç]** çıkarım, doğrulanmadı.

## Karar (özet)

1. **Rahat Aktarım'ın modeli birebir kopyalanmamalı.** Uzantı her siteye erişiyor, şifreleri Luca'nın iç uçlarından ve kendi sunucusundan düz metin olarak çekiyor, sayfalar arasında denetimsiz mesajla taşıyor, SGK şifrelerini tarayıcı depolamasında süresiz tutuyor ve captcha resimlerini kendi sunucusundaki OCR'a gönderip sonucu kutuya yazıyor. Bunların her biri ya bizim kurallarımıza (şifre sunucuya gitmez, kodu insan girer) ya da KVKK ve portal sözleşmelerine aykırı ya da onlarla çatışma riski taşıyor.
2. **Önerilen yol: masaüstü yardımcısı motor ve şifre kasası olarak kalır; Luca ve portallar için ayrı, dar izinli küçük bir "HAKAN Ofis Yardımcısı" uzantısı eklenir.** Uzantı Luca ekranına HAKAN kısayolları ve "faturayı göster" düğmesi koyar; portal formlarını yalnızca kullanıcı tıklayınca, şifreyi masaüstündeki işletim sistemi kasasından alarak doldurur. WhatsApp uzantısı ayrı kalır.
3. **Captcha'yı kullanıcı girer** (bugünkü akış: pencerede ya da telefonda). Otomatik çözme hukuk görüşü alınmadan yapılmaz. Görüş olumlu gelse bile ölçüm yalnızca kendi ürettiğimiz sentetik görsellerle yapılır.
4. **Luca'nın `gib_sifre_getir` ve `sirket_isyeri_list` uçlarından şifre okunmaz.** Şifrenin kaynağı ofis bilgisayarındaki kendi kasamızdır.

Karar sayfası: [`rahat-aktarim-karar.html`](rahat-aktarim-karar.html).

---

## 1. Uzantının tam analizi

### 1.1 Paket ve izinler [S]

| Alan | Gözlem |
|---|---|
| Manifest | MV3, sürüm 1.0.20, ad ve açıklama yalnızca "Rahat Aktarım". |
| İzinler | `storage` + `host_permissions: *://*/*`. |
| İçerik betiği | Tek dosya, `matches: *://*/*`: **her sitenin her sayfasına** yükleniyor. İş yapıp yapmayacağına sayfa adresine bakarak kendisi karar veriyor. `all_frames` yok; Luca'nın iç çerçevelerine (`frm3`, `yan_frame`) üst belgeden erişiyor. |
| Arka plan | Çok küçük bir hizmet çalışanı. Tek işi: içerik betiğinden gelen `SIRKET_ID` ve `DONEM_ID`'yi `chrome.storage.local`'a yazmak. |
| Açılır pencere | React ile yazılmış ayar ekranı: API anahtarı, "faturaların orijinalini göster" seçeneği, mükellef seçip fatura numarasıyla arama. Gizli bir kod yazılınca "geliştirici modu" açılıyor ve sunucu adresi `http://localhost:34954` oluyor. |
| Paket boyutu | İçerik betiği yaklaşık 180 KB, açılır pencere yaklaşık 480 KB (küçültülmüş). Kaynak haritası yok. İçerik betiğinde yaklaşık 50 konsol günlüğü satırı var. |

### 1.2 Özellik envanteri [S]

| # | Özellik | Tetiklendiği sayfa | Ne yapıyor |
|---|---|---|---|
| F1 | **Faturayı görüntüle (Luca)** | `auygs.luca.com.tr`: fiş detay tablosu, muavin tablosu ve muavin açılır penceresi | Satırların yanına bir simge koyuyor. Tıklanınca satırdan evrak/fatura numarası ve açıklamadaki karşı taraf adını okuyor, Luca'nın seçili şirket ve dönem kimliğiyle birlikte Rahat sunucusuna soruyor, gelen faturayı yeni pencerede açıyor. |
| F2 | **Faturayı görüntüle (Altos)** | Altos web muhasebe ekranları (ızgara satırları) | F1'in aynısı; şirket ve dönemi sayfanın tarayıcı depolamasındaki uygulama durumundan okuyor. Ayrıca gider fişi / Z raporu satırında "görseli aç" simgesi. |
| F3 | **Hızlı erişim menüsü (Luca)** | Luca üst çubuğu ("not defteri" bağlantısının yanına bir hücre ekliyor) | "Hızlı Erişim" açılır menüsü: Rahat Belge, Dijital Vergi Dairesi, GİB e-Arşiv Portal, İnternet VD, e-Beyanname, İnteraktif VD, Yeni Nesil ÖKC, Defter Beyan, e-Beyan, SGK e-Bildirge, SGK e-Bildirge V2. Her birinin yanında site simgesi (simge adresleri Google ve DuckDuckGo simge servislerinden de deneniyor). |
| F4 | **Giriş tipi seçimi** | F3 menüsü | GİB portallarında "mükellef olarak" ya da "müşavir olarak" giriş seçtiriyor. SGK'da işyeri birden çoksa "SGK Hesap Seçimi" listesi açıyor. |
| F5 | **Şifreyi Luca'dan çekme** | F3'te bir portal seçilince, Luca sekmesinde | Mükellef girişinde Luca'nın `/Luca/genel/gib_sifre_getir.jq`, müşavir girişinde `/Luca/yonetici/gib_sifre_getir.jq` ucunu kullanıcının açık Luca oturumuyla çağırıyor; yanıttaki GİB kullanıcı kodu ve şifresini alıyor. SGK için `/Luca/yonetici/sirket_isyeri_list.jq`'den işyeri listesini (kullanıcı adı, işyeri kodu, sistem şifresi, işyeri şifresi) alıyor. |
| F6 | **Şifreyi Rahat sunucusundan çekme** | F3'te "Rahat Belge" | `/advisor/get-integrator-credentials` ucundan entegratör kullanıcı adı ve şifresini **düz metin** alıyor. |
| F7 | **Portal formunu doldurma** | Hedef portal sekmesi | Yeni sekmeyi açıyor, şifreyi o sekmeye taşıyor (bkz. 1.5), kullanıcı adı ve şifre kutularını dolduruyor. Giriş düğmesine **kendisi basmıyor**; kullanıcının basmasını bekliyor. |
| F8 | **Adım adım tıklama (DVD)** | `dijital.gib.gov.tr/portal` | Giriş yapılınca (30 sn içinde adres değişmeli) "Hepsini gör" → seçilen servis kartı (İVD, e-Beyanname, İnteraktif VD, ÖKC, e-Beyan) → "ONAYLA" düğmelerine sırayla kendisi tıklıyor. Her adımda öğeyi önce seçiciyle, bulamazsa ikinci seçiciyle, o da olmazsa düğme metniyle arıyor. |
| F9 | **Captcha çözme** | DVD, Defter Beyan, SGK e-Bildirge 1 ve 2, `uyg.sgk.gov.tr` | Güvenlik kodu resmini sayfada tuvale çizip base64 PNG yapıyor, Rahat sunucusundaki OCR ucuna gönderiyor, gelen metni portal kuralına göre düzeltip kutuya yazıyor; yanına "Rahat Aktarım tarafından dolduruldu" etiketi koyuyor (ayrıntı §4.1). |
| F10 | **SGK V2 şifre hatırlama** | `ebildirge.sgk.gov.tr/EBildirgeV2` | Giriş formu gönderilirken sistem şifresini ve işyeri şifresini `chrome.storage.local`'a yazıyor. Sayfada "hatalı" uyarısı çıkınca (SGK kutuları boşaltıyor) şifreleri oradan geri dolduruyor. |
| F11 | **Shift ile çoklu seçim (Luca)** | Luca listelerindeki onay kutuları | Shift basılıyken iki kutu arasındaki tüm satırları işaretliyor. |
| F12 | **Fatura görüntüleyici** | F1/F2'nin açtığı pencere | HTML faturayı pencereye doğrudan yazıyor; PDF'i blob olarak açıyor; XML + XSLT gelirse tarayıcıda dönüştürüp gösteriyor. Açık/koyu tema seçimi sayfa `localStorage`'ında. Son birkaç fatura bellekte önbellekleniyor; aynı fatura 15 sn içinde ikinci kez istenmiyor. |
| F13 | **Popup fatura araması** | Uzantı simgesi | `/advisor/list-companies` ile mükellef listesi, `/advisor/list-invoices-from-number` ile numaradan arama, `/advisor/get-invoice` ile görüntüleme. |

### 1.3 Ağ çağrıları tablosu [S]

Rahat sunucusuna giden çağrılarda kimlik `api-key` başlığıyla gidiyor. Adres varsayılan `https://api.rahataktarim.com`, ama `chrome.storage.local`'daki `currentUrl` ile değiştirilebiliyor (geliştirici modu bunu yapıyor).

| Uç | Kim çağırıyor | Gönderilen | Dönen |
|---|---|---|---|
| `GET /advisor/get-invoice-by-number-and-name` | İçerik betiği (Luca, Altos) | Luca/Altos şirket kimliği, dönem kimliği, fatura no, karşı taraf adı, "orijinali göster" | `result` = `html` / `pdf` / `parsed` ve dosya (parsed: XML + XSLT) |
| `GET /advisor/get-integrator-credentials` | İçerik betiği (Luca) | Şirket kimliği, dönem kimliği | Entegratör kullanıcı adı ve **şifresi** |
| `POST /advisor/ocr-dvd-captcha` | İçerik betiği (portallar) | `imageBase64` (captcha resmi). Beş portal da aynı ucu kullanıyor. | `text` (okunan kod) |
| `GET /advisor/list-companies` | Açılır pencere | — | Mükellef listesi |
| `GET /advisor/list-invoices-from-number` | Açılır pencere | Fatura no, şirket | Eşleşen faturalar |
| `GET /advisor/get-invoice` | Açılır pencere | Fatura kimliği, şirket, biçim | Fatura |
| `GET /Luca/genel/gib_sifre_getir.jq` | İçerik betiği, **Luca oturumuyla** | Çerezler | Mükellefin GİB kullanıcı kodu ve şifresi |
| `GET /Luca/yonetici/gib_sifre_getir.jq` | İçerik betiği, Luca oturumuyla | Çerezler | Müşavirin GİB kullanıcı kodu ve şifresi |
| `POST /Luca/yonetici/sirket_isyeri_list.jq` | İçerik betiği, Luca oturumuyla | `sirketId` | SGK işyeri listesi ve şifreleri |
| Simge servisleri (Google, DuckDuckGo) | İçerik betiği (Luca menüsü) | Portal alan adı | Site simgesi |

**Anahtarsız OCR [S, Ç]:** Portal sekmesi Luca'dan açılmışsa (sayfanın yönlendireni `luca.com.tr` ise ya da kısa ömürlü "Luca'dan geldi" kaydı varsa) OCR isteği API anahtarı **olmadan** da gönderiliyor. Sunucunun bunu kabul edip etmediği bilinmiyor (istek atılmadı).

### 1.4 Saklanan veriler [S]

| Yer | Anahtar | İçerik | Ömür |
|---|---|---|---|
| `chrome.storage.local` | `ApiKey`, `currentUrl`, `showOriginalInvoice` | API anahtarı, sunucu adresi, ayar | Kalıcı |
| `chrome.storage.local` | `SIRKET_ID`, `DONEM_ID`, `companyId`, `periodId` | Luca/Altos seçili şirket ve dönem | Kalıcı |
| `chrome.storage.local` | `quickfill:<alan adı>` | **Kullanıcı adı ve şifre (düz metin)**, form seçicileri, "kullanıldı" işareti | 60 sn (SGK'da 300 sn); süresi geçenler açılışta temizleniyor |
| `chrome.storage.local` | `guidedsteps:<alan adı>` | Kullanıcı adı, şifre, tıklanacak adımlar | 300 sn |
| `chrome.storage.local` | `ocrcontext:<alan adı>` | "Luca'dan geldi, anahtarsız OCR'a izin" kaydı | Doldurma kaydıyla aynı |
| `chrome.storage.local` | `ebildirgev2_saved_passwords` | **SGK sistem şifresi ve işyeri şifresi (düz metin)** | **Süresiz**; silen kod görülmedi |
| Açılır pencere `localStorage` | `ApiKey`, `developerMode`, `showOriginalInvoice` | Ayarların ikinci kopyası | Kalıcı |
| Sayfa `localStorage` | `rf_viewer_theme` | Görüntüleyici teması | Kalıcı |

`chrome.storage.local` diskte şifrelenmeden durur; aynı bilgisayardaki başka bir program ya da tarayıcı profilinin kopyası bu değerleri okuyabilir [Ç].

### 1.5 Akış diyagramları

**Luca'da fatura görüntüleme (F1)** [S]

```mermaid
sequenceDiagram
    participant K as Kullanıcı
    participant L as Luca sekmesi (içerik betiği)
    participant R as api.rahataktarim.com
    participant P as Yeni pencere
    K->>L: Satırdaki "Faturayı görüntüle" simgesi
    L->>L: Satırdan fatura no + açıklamadan karşı taraf adı<br/>Şirket ve dönem: Luca sayfasından (storage'a da yazılır)
    L->>R: get-invoice-by-number-and-name (api-key)
    R-->>L: html | pdf | xml+xslt
    L->>P: Pencereyi aç, faturayı göster
    Note over L,P: HTML yanıt, Luca'dan açılan boş pencereye<br/>doğrudan yazılıyor (bkz. 1.7 risk 5)
```

**Portala tek tıkla giriş ve captcha (F3–F9)** [S]

```mermaid
sequenceDiagram
    participant K as Kullanıcı
    participant L as Luca sekmesi
    participant LS as Luca sunucusu
    participant S as chrome.storage.local
    participant G as Portal sekmesi (DVD / SGK)
    participant R as Rahat OCR
    K->>L: Hızlı Erişim → portal (→ mükellef/müşavir ya da SGK işyeri)
    L->>LS: gib_sifre_getir.jq / sirket_isyeri_list.jq (Luca çerezleriyle)
    LS-->>L: kullanıcı kodu + şifre (düz metin)
    L->>L: window.postMessage(şifre, hedef "*")
    L->>S: quickfill:<portal> (60–300 sn)
    L->>G: Yeni sekme açılır
    G->>S: Kayıt oku, "kullanıldı" işaretle
    G->>G: Kullanıcı adı ve şifre kutularını doldur
    G->>R: Captcha resmi (base64), en çok 3 deneme
    R-->>G: Metin → portal kuralıyla düzelt → kutuya yaz
    K->>G: Giriş düğmesine kendisi basar
    G->>G: (DVD) Hepsini gör → servis kartı → ONAYLA
```

**Bugünkü HAKAN SGK akışı (karşılaştırma)** (`sgk_runner.go`, sözleşme §9)

```mermaid
sequenceDiagram
    participant M as Mobil (müşavir)
    participant H as HAKAN sunucusu
    participant D as Masaüstü yardımcısı
    participant K as İşletim sistemi kasası
    participant S as uyg.sgk.gov.tr (ayrı profil)
    M->>H: "SGK borcu yoktur yazısı al"
    D->>H: Görev yoklama + claim
    D->>K: İşyeri şifreleri (yalnız bellek)
    D->>S: Formu doldur
    D->>H: Yalnız captcha öğesinin görüntüsü
    H-->>M: Bildirim: kodu yaz
    M->>H: Kod (bir kez)
    D->>H: take → kod
    D->>S: Kodu yaz, giriş, PDF indir
    D->>H: PDF → mükellef arşivi
    Note over H: Resim ve kod günlüğe yazılmaz,<br/>5 dk sonra silinir; şifre sunucuya hiç gelmez
```

### 1.6 Hata ve yeniden deneme mantığı [S]

- **Captcha:** Resim adresi her değiştiğinde sayaç sıfırlanıyor. Bir resim için en çok 3 istek; her başarısız istek arasında kısa bekleme. Üç kez boş/hatalı dönerse o portal için kilit; sayfa yenilenene kadar yeniden denemiyor. Kutuya kullanıcı bir şey yazdıysa dokunmuyor. Sayfa değişikliklerini bir gözlemciyle ve 5 sn'lik zamanlayıcıyla izliyor.
- **Yanlış kod:** Portal kodu reddedip yeni resim gösterirse resim adresi değiştiği için akış baştan başlıyor; yani yanlış kodlar art arda gönderilebilir. Giriş düğmesine kullanıcı bastığı için deneme sayısını fiilen kullanıcı belirliyor [Ç].
- **Şifre bulunamadı:** "Muhasebe programında bilgi bulunamadı" uyarısı ve açılan boş sekme kapatılıyor.
- **Adım adım tıklama:** Her adımda 3–5 sn bekleme; öğe bulunamazsa adım atlanmıyor, akış duruyor. Seçicilerin bir kısmı DVD'nin derlenmiş stil sınıflarına (`css-…` gibi) bağlı; bunlar portal her yeniden derlendiğinde değişebilir. Bu, mağazadaki "site güncellendi, 2–3 gün çalışmadı" yorumuyla uyumlu [D, Ç].
- **Fatura:** "Fatura bulunamadı" ve "API anahtarı geçersiz" uyarıları; aynı fatura 15 sn içinde ikinci kez istenmiyor.

### 1.7 Güvenlik ve KVKK değerlendirmesi

**Şifreler nereye gidiyor?**

| Şifre | Kaynağı | Yolu | Değerlendirme |
|---|---|---|---|
| Mükellefin GİB şifresi | Luca (`gib_sifre_getir`) | Luca → içerik betiği → sayfa içi mesaj → `chrome.storage.local` (60 sn) → portal formu | Rahat sunucusuna gitmiyor [S]. Ama Luca'nın başka bir amaçla sakladığı şifre, Luca'nın bilgisi dışında başka bir yazılım tarafından okunuyor. |
| Müşavirin GİB şifresi | Luca (`yonetici/gib_sifre_getir`) | Aynı | Aynı. |
| SGK işyeri şifreleri | Luca (`sirket_isyeri_list`) ve SGK V2 formu | Aynı + V2'de **süresiz** yerel kayıt | En hassası: dört bilgi birlikte, süresiz ve düz metin. |
| Entegratör şifresi | Rahat sunucusu | Sunucu → içerik betiği → form | Şifre Rahat sunucusunda **geri çözülebilir** biçimde duruyor [S, Ç]. |
| Luca şifresi | Rahat paneli (site) | Rahat sunucusu | Uzantı ile ilgisi yok; sunucu tarafı aktarım için saklanıyor [D]. |

**Bulunan riskler** (statik okumaya dayanır; hiçbiri denenmedi):

1. **İzin gereğinden çok geniş.** Her sitede çalışan içerik betiği, yalnızca on kadar alan adında iş yapıyor. Mağazada "yüksek riskli izin" etiketi alıyor [D]. Ele geçirilen bir güncelleme kullanıcının bütün sitelerine erişir.
2. **Şifre, sayfa içi mesajla ve hedef sınırı olmadan taşınıyor.** Luca sekmesinde şifre `postMessage(..., "*")` ile pencerenin kendisine gönderiliyor. Luca sayfasında çalışan her betik (Luca'nın kendi betikleri ve yüklediği üçüncü taraf betikler) bu mesajı dinleyebilir [S, Ç].
3. **Mesaj dinleyicisi kaynağı denetlemiyor.** Doldurma ve adım kayıtlarını yazan dinleyici her sitede çalışıyor ve mesajın hangi sayfadan geldiğine bakmıyor. Herhangi bir web sayfası, herhangi bir portal için sahte doldurma verisi, tıklama adımı ya da "anahtarsız OCR'a izin" kaydı yazdırabilir [S, Ç]. Etkisi sınırlı (kayıt 1–5 dk yaşıyor, adımlar yalnızca tıklama), ama kullanıcının portalında istenmeyen tıklamalara kapı açar.
4. **Şifreler konsola yazılıyor.** Doldurma mesajı alındığında mesajın tamamı (şifre dahil) içerik betiğinin konsoluna yazılıyor [S]. Uzaktan destek ya da ekran paylaşımında görünebilir.
5. **Fatura HTML'i Luca'nın kökeninde çalışıyor [Ç].** HTML fatura, Luca sekmesinden açılan boş pencereye doğrudan yazılıyor. Boş pencere açanın kökenini devraldığı için faturadaki bir betik Luca oturumuna erişebilir. Fatura HTML'i entegratörden ya da karşı taraftan geliyorsa bu bir saldırı yüzeyidir.
6. **SGK şifreleri süresiz ve düz metin.** `ebildirgev2_saved_passwords` hiç silinmiyor [S].
7. **Sunucu adresi değiştirilebilir.** Captcha resimleri ve şifre istekleri `currentUrl`'e gidiyor; gizli kodla açılan geliştirici modu bunu `localhost`'a çeviriyor. Kötü niyetli değil ama denetim dışı bir yönlendirme noktası.
8. **Captcha resimleri üçüncü tarafa gidiyor.** Resim kişisel veri içermez, ama hangi müşavirin hangi saatte hangi portala girdiği Rahat sunucusunda iz bırakır [Ç].

**Mağaza politikası [D, Ç]:** Chrome Web Mağazası kullanıcı verisi politikası, kimlik bilgisi işleyen uzantılardan bunu açıkça beyan etmesini, en dar izni istemesini ve veriyi güvenli taşımasını ister. Mağaza beyanı yalnızca "web sitesi içeriği" diyor; şifre işlendiği yazmıyor. Açıklama tek cümle ve portal girişinden ya da captcha'dan söz etmiyor.

**KVKK [Ç, hukuki görüş değildir]:**
- Şifreler, mükellefin vergi ve SGK verisine erişim anahtarıdır. KVKK m.12 veri güvenliği yükümlülüğü (uygun güvenlik düzeyi) uzantıyı dağıtan için de, kullanan ofis için de doğar. Düz metin ve süresiz saklama bu düzeyle zor bağdaşır.
- Luca'daki şifre Luca'ya belirli bir amaçla verilmiştir (Luca içindeki e-beyanname / SGK işlemleri). Başka bir yazılımın onu okuması amaçla sınırlılık ilkesine (m.4) takılabilir.
- Captcha resimleri tek başına kişisel veri değildir; ama istek, kimin hangi portala girdiğini gösteren meta veriyle birlikte işlenir.

**`gib_sifre_getir` yöntemi: önermeden önce risk değerlendirmesi**

| Risk | Açıklama | Düzey |
|---|---|---|
| Sözleşme | Luca sözleşmesinin tam metni herkese açık değil (`arastirma-luca-sgk.md` §1.4). Belgelenmemiş bir iç uçtan şifre okumak, Luca'nın izin vermediği bir kullanım sayılabilir; Luca ucu kapatabilir ya da hesabı askıya alabilir. | Yüksek, belirsiz |
| Kullanıcının oturumunda şifre okuma | Kullanıcı yalnızca "portala gir" der; şifrenin Luca'dan okunduğunu görmez. Açık rıza ve şeffaflık zayıf. | Yüksek |
| KVKK | Amaçla sınırlılık; veri sorumlusunun kim olduğu (Luca mı, ofis mi, uzantı yayıncısı mı) belirsizleşir. | Orta–yüksek |
| Teknik | Belgelenmemiş uç; alan adları değişirse sessizce bozulur. Uç yanıtı yanlış mükellefin şifresini dönerse yanlış hesaba giriş denenir; SGK ve GİB'de yanlış şifre hesap kilitlenmesine yol açar. | Orta |
| Bizim kurallarımız | `browser.go` üst notu ve tasarım §5: yardımcı şifre alanını okumaz, şifreyi kendi kasasından alır. Luca'dan şifre okumak bu kuralı deler. | Kesin çatışma |

**Sonuç:** HAKAN Luca'dan şifre **okumaz**. Şifrenin tek kaynağı, ofis bilgisayarındaki işletim sistemi kasasına kullanıcının bir kez girdiği bilgilerdir (bugünkü Luca ve SGK kayıtlı giriş deseni). İleride bir "Luca'dan içe aktar" kolaylığı istenirse bu ancak Luca'nın yazılı izni ve kullanıcının her mükellef için açık onayıyla düşünülebilir.

### 1.8 Rakip karşılaştırması

| Özellik | Rahat Aktarım | HAKAN bugün |
|---|---|---|
| Luca'da faturayı satırdan görüntüleme | Var (uzantı) | Yok. Fatura HAKAN panelinde. |
| Luca'ya fiş aktarımı | Sunucudan, Luca şifresi bulutta [D] | Masaüstü yardımcısı, kullanıcının bilgisayarında; şifre işletim sistemi kasasında; kodu kullanıcı girer |
| Portallara tek tıkla giriş | 11 hedef (GİB, SGK, Rahat Belge) | Yok (yalnız SGK e-Borcu Yoktur görevi, harita yer tutucu) |
| DVD'de adım adım tıklama | Var | Yok |
| Captcha | Otomatik (kendi OCR'ı) | Telefonda kullanıcı girer (SGK); Luca'da pencerede kullanıcı |
| Şifrenin kaynağı | Luca iç uçları + Rahat sunucusu | Kendi kasamız (ofis bilgisayarı) |
| Altos desteği | Var | Yok |
| WhatsApp'tan belge | Var (ayrı ürün) [D] | Var (`extensions/whatsapp`) |
| Mobilden görev, PC başında kimse yokken | Yok (uzantı açık sekme ister) | Var (yardımcı görevi yoklar) |
| Mizan/bordro çekme, e-Borcu Yoktur PDF'i arşive | Yok | Var (sözleşme §8, §9) |
| Hata raporu, çift aktarım koruması, denetim izi | Görülmedi | Var |
| İzin modeli | Bütün siteler | WhatsApp: tek site + kullanıcı onaylı sunucu |

---

## 2. WhatsApp uzantımıza uygulanabilirlik

### 2.1 Bugünkü uzantı

`extensions/whatsapp`: MV3, `storage` + yalnız `https://web.whatsapp.com/*`; sunucu adresi `optional_host_permissions` ile eşleştirmede istenir. Kimlik: panelde tek kullanımlık kod → `POST /v1/auth/whatsapp/pair` → normal oturum (Hesap → Oturumlar'da görünür, oradan kapatılır). Seçiciler tek dosyada (`src/selectors.ts`), tanı betiği var, testler fixture'larla. Dağıtım: panelden zip (mağaza yok).

### 2.2 Genişletmek mi, ayrı uzantı mı?

**Ayrı uzantı.** Gerekçe:

- **İzin şeffaflığı:** WhatsApp uzantısına Luca, GİB ve SGK alanları eklenirse kurulumda ya da güncellemede "bu siteleri de okuyabilir" uyarısı çıkar; yalnız WhatsApp için kuran kullanıcı ürker. `optional_host_permissions` ile sonradan istemek mümkün, ama tek uzantıda iki farklı güven düzeyi (sohbet belgeleri ve vergi/SGK şifreleri) karışır.
- **Risk ayrımı:** Portal girişine dokunan kod en hassas koddur. Ayrı paket, ayrı inceleme, ayrı sürüm. WhatsApp uzantısındaki bir hata portal tarafını etkilemez.
- **Kullanıcı farkı:** WhatsApp uzantısını ofisteki herkes kurabilir; portal yardımcısını yalnız yetkili müşavir ve çalışan kurar.
- **Ortak kod paylaşılır, paket paylaşılmaz:** eşleştirme, API istemcisi, belirteç yenileme, gölge DOM arayüzü küçük ortak bir klasöre taşınabilir.

### 2.3 Hangi özellikler uzantıda doğru durur?

| Özellik | Uzantıda mı? | Not |
|---|---|---|
| Luca satırında "HAKAN'da aç / faturayı göster" | **Evet** | Kullanıcının açık Luca oturumunda, sayfaya dokunmadan yalnız okuma: fatura/evrak no ve tarih okunur, HAKAN API'sinde ofis kapsamlı arama yapılır, fatura HAKAN panelinde ya da uzantının kendi sayfasında açılır. Luca kökeninde HTML yazılmaz (bkz. 1.7 risk 5). |
| Luca üst çubuğunda HAKAN hızlı erişim menüsü | **Evet** | Mükellefin HAKAN ekranları (gelen kutusu, belge istekleri, KDV uyarısı) ve portallara giriş. |
| Portal formunu doldurma | **Evet, koşullu** | Yalnız kullanıcı tıklayınca, yalnız izinli alan adlarında, şifre masaüstü kasasından gelir (2.5). Giriş düğmesine kullanıcı basar. |
| DVD'de servis seçme adımları | **Evet, isteğe bağlı** | Yalnız gezinme düğmeleri (onay/gönder/imza değil). Ofis ayarıyla açılır. |
| Captcha | **Hayır (otomatik çözme)** | Kullanıcı sayfada, kodu kendisi yazar. Uzantı yalnız kod kutusuna odaklanır. |
| Toplu ve uzaktan işler (fiş aktarımı, mizan, e-Borcu Yoktur) | **Hayır** | Masaüstü yardımcısında kalır (sekme kapalıyken çalışmalı, dosya/indirme yönetimi CDP'de sağlam). |

### 2.4 İzin modeli

- Zorunlu: `storage`. Sabit alan izni yok ya da yalnız HAKAN API adresi.
- `optional_host_permissions`: `https://auygs.luca.com.tr/*`, `https://dijital.gib.gov.tr/*`, `https://earsivportal.efatura.gov.tr/*`, `https://portal.defterbeyan.gov.tr/*`, `https://ebildirge.sgk.gov.tr/*`, `https://uyg.sgk.gov.tr/*`. Kullanıcı her birini ayarlarda tek tek açar (Chrome izin penceresi).
- İçerik betikleri `chrome.scripting.registerContentScripts` ile yalnız izin verilen alanlara kaydedilir; `*://*/*` asla yok.
- `nativeMessaging` (yalnız 2.5'teki köprü için).
- Sayfa içi mesaj kullanılmaz; uzantı parçaları arası iletişim `chrome.runtime` üzerinden ve gönderen denetlenerek yapılır.

### 2.5 Kimlik doğrulama ve şifre kaynağı

- **HAKAN'a bağlanma:** WhatsApp uzantısındaki eşleştirme akışının aynısı (panelde kod → oturum; oturum Hesap → Oturumlar'da "HAKAN Ofis Yardımcısı uzantısı" adıyla). Ofis seçimi oturumdan; mükellef seçimi Luca'daki VKN ile eşleştirilir ya da elle seçilir.
- **Portal şifresi:** Şifre HAKAN sunucusunda tutulmaz (kural). Uzantının da kendi deposunda tutmaması gerekir. İki yol:
  1. **Masaüstü kasası + native messaging (önerilen):** Masaüstü uygulaması kurulumda tarayıcıya bir yerel mesajlaşma tanımı yazar. Uzantı "DVD'ye mükellef X için gir" dediğinde masaüstü, kullanıcıdan işletim sistemi onayıyla şifreyi kasadan alır, uzantıya yalnız o istek için verir; uzantı yalnız bellekte tutar, formu doldurur, unutur. Yerel bir HTTP portu açılmaz (Rahat'ın `localhost` modu gibi değil).
  2. **Her seferinde kullanıcı yazar:** Masaüstü kurulu değilse uzantı yalnız kullanıcı adını doldurur, şifreyi kullanıcı girer (tarayıcının kendi parola yöneticisi de kullanılabilir).
- Kasada şifre yoksa uzantı "Bu mükellef için portal bilgisi masaüstünde kayıtlı değil" der; Luca'dan çekmeyi önermez.

### 2.6 Mağaza, güncelleme, sürüm

- WhatsApp uzantısı bugün panelden zip ile dağıtılıyor (geliştirici modu gerekir). Portal yardımcısı şifre işlediği için **Chrome Web Mağazası** (ve Edge Eklentileri) üzerinden, liste dışı (unlisted) yayınlanmalı: otomatik güncelleme ve Google incelemesi güven verir. Dar izinle inceleme genelde günler sürer; geniş izinde uzar.
- Kırılgan kısım seçicilerdir. Seçiciler uzantının içine gömülmez; HAKAN sunucusundan imzalı, sürümlü bir "ekran haritası" (masaüstündeki `maps/*.json` biçimine benzer) olarak çekilir. Portal değişince mağaza güncellemesi beklemeden harita düzeltilir. Harita yalnız seçici ve metin içerir, çalıştırılabilir kod içermez (mağaza "uzaktan kod" kuralı).
- Kurumsal kurulumda yönetici politikasıyla dağıtım mümkün.

---

## 3. Masaüstü uygulamasında aynı yöntem

Masaüstü yardımcısı (Tauri + Go sidecar, `desktop/sidecar/helper`) Edge/Chrome'u ayrı profil ve görünür pencerede chromedp ile sürüyor. Şifreler işletim sistemi kasasında (`login.go`, `sgk.rs`); ekran haritaları veri dosyası (`maps/luca.json`, `maps/sgk.json`); keşif modu seçicileri kullanıcı yanında olmadan topluyor (`discover.go`).

| Uzantının işi | Masaüstündeki karşılığı | Nasıl |
|---|---|---|
| Luca'ya ek düğme / menü | Kısmen | Ayrı profildeki Luca penceresine sayfa yüklendiğinde CDP ile küçük bir HAKAN çubuğu enjekte edilebilir. Ama kullanıcı günlük işini kendi tarayıcısında yapıyor; yardımcı penceresinde düğme pek görülmez. **Bu iş uzantıya daha uygun.** |
| Portallara giriş ve adım adım tıklama | **Tam** | `sgk_runner.go` deseni: harita (`maps/gib-dvd.json` vb.), kasadan şifre, form doldurma, captcha'yı pencerede ya da telefonda kullanıcı yazar, yanlış şifrede tek deneme. Görev olarak (mobilden) ya da masaüstünde "Portala gir" düğmesiyle. |
| Şifrenin kaynağı | **Kendi kasamız** | Luca ve SGK'da olduğu gibi: kullanıcı bir kez girer, kasa saklar, sidecar yalnız belleğe alır. Luca'dan okumaz. |
| Captcha | Kullanıcı | Bugünkü akış (sözleşme §9): yalnız captcha öğesinin görüntüsü sunucuya, telefonda kod, 5 dk ömür. |
| Fatura görüntüleme | Gerek yok | Fatura zaten HAKAN'da. |

**İş bölümü önerisi**

```mermaid
flowchart LR
    subgraph Tarayıcı["Kullanıcının kendi tarayıcısı"]
        U["HAKAN Ofis Yardımcısı uzantısı<br/>(dar izin)"]
        L["Luca sekmesi"]
        P["Portal sekmesi"]
    end
    subgraph PC["Ofis bilgisayarı"]
        D["Masaüstü uygulaması<br/>(Tauri kabuğu)"]
        K[("İşletim sistemi kasası")]
        S["Sidecar yardımcı<br/>(ayrı profil, chromedp)"]
    end
    H["HAKAN sunucusu"]
    M["Mobil"]
    U -- "okur, düğme koyar" --> L
    U -- "kullanıcı tıklayınca doldurur" --> P
    U <-- "native messaging<br/>(tek istek, onaylı)" --> D
    D --- K
    D --- S
    U <-- "oturum, fatura arama, ekran haritası" --> H
    S <-- "görev, captcha resmi, sonuç" --> H
    M <-- "görev aç, kodu yaz" --> H
```

- **Uzantı:** kullanıcının o an baktığı ekranda kolaylık (Luca'da kısayol ve fatura, portal formu).
- **Masaüstü:** uzaktan ve toplu işler (fiş aktarımı, mizan/bordro, e-Borcu Yoktur, ileride beyanname/tahakkuk indirme), şifre kasası ve native messaging ucu.
- Uzantı masaüstü yokken de temel işleri yapar (Luca kısayolu, fatura); yalnız şifre doldurma masaüstü ister.

---

## 4. Captcha (güvenlik kodu) araştırması

Bu bölüm yalnız araştırmadır. Gerçek portal captcha'ları toplanmadı, çözücü kurulmadı, eğitilmedi, doğruluk ölçülmedi.

### 4.1 Portal portal captcha türleri

Kaynak: uzantının portal başına uyguladığı düzeltme kuralları [S] ve herkese açık kullanım kılavuzları [D]. Kesin uzunluk ve karakter kümesi, portallar herkese açık bir belge yayımlamadığı için doğrulanmadı.

| Portal | Rahat'ın düzeltme kuralı [S] | Çıkarım | Diğer |
|---|---|---|---|
| Dijital Vergi Dairesi (`dijital.gib.gov.tr`) | Küçük harfe çevir | Harf + rakam, büyük/küçük harf duyarsız ya da küçük harfli [Ç] | İVD, e-Beyanname, İnteraktif VD, ÖKC, e-Beyan artık DVD girişinden geçiyor [S]; ayrı captcha'ları yok, tek giriş captcha'sı. |
| Defter Beyan (`portal.defterbeyan.gov.tr`) | Dokunma | Büyük/küçük harf duyarlı olabilir [Ç] | |
| SGK e-Bildirge (`ebildirge.sgk.gov.tr/WPEB`) | Harf-rakam dışını at, büyük harf, ilk 4 karakter | 4 karakter, büyük harf duyarsız [Ç] | Kullanıcı adı + işyeri kodu + sistem şifresi + işyeri şifresi + kod. |
| SGK e-Bildirge V2 | Harf-rakam dışını at, büyük harf, en çok 10 | Değişken uzunluk [Ç] | Hatalı girişte şifre kutuları boşalıyor (Rahat bu yüzden şifreyi saklıyor). |
| SGK İşveren Sistemi (`uyg.sgk.gov.tr`) | Harf-rakam dışını at, büyük harf, en çok 6 | Kısa harf-rakam [Ç] | Bizim e-Borcu Yoktur akışımızın hedefi. |
| GİB e-Arşiv Portal | Captcha çözme yok [S] | Girişte resimli kod yok ya da Rahat hedeflemiyor | |
| Luca | Captcha çözme yok [S] | Excel aktarım ekranında her yüklemede kod var (`arastirma-luca-ekranlar.md` §4) | Rahat da Luca kodunu çözmüyor. |

Örnek resim toplanmadı (issue'daki "20–50 örnek" maddesi bu görevde K1 kararıyla kapsam dışı).

### 4.2 Çözüm seçenekleri (genel değerlendirme, ölçümsüz)

| Seçenek | Beklenen başarı | Gecikme | Maliyet | Bakım | Not |
|---|---|---|---|---|---|
| (a) Kendi sunucumuzda açık kaynak OCR (Tesseract, PaddleOCR, ddddocr türü) | Genel OCR gürültülü, çarpık captcha'da zayıf; captcha'ya özel açık modeller (ddddocr gibi) basit görsellerde iyi olabilir [Ç] | Düşük (CPU'da yüz ms civarı) [Ç] | Düşük | Portal görseli değişince düşer; izlenmesi gerekir | Kendi altyapımız, üçüncü tarafa veri gitmez. |
| (b) Portala özel küçük model | Basit captcha'larda yüksek olabilir [Ç] | Çok düşük | Eğitim için etiketli veri gerekir | Yüksek: portal başına veri, yeniden eğitim | **Eğitim verisi gerçek portal resmi gerektirir; bu, kapsam ve hukuk sınırının dışında.** Yalnız sentetik veriyle eğitim gerçek başarıyı göstermez. |
| (c) Çok kipli dil modeli (ör. Claude) | Okunaklı captcha'larda iyi olabilir [Ç] | Saniyeler | Çağrı başına ücret | Düşük | Resim model sağlayıcısına gider: "üçüncü tarafa gönderilmez" kuralıyla ve sağlayıcının kullanım politikasıyla (bot karşıtı önlemi aşma) çatışır. **Uygun değil.** |
| (d) Kullanıcı girer (bugünkü) | Kullanıcı kadar | Kullanıcı kadar (telefonda 10–60 sn) | Yok | Yok | Hukuki risk en düşük. **Varsayılan.** |

### 4.3 Hukuki ve sözleşme riski [Ç, hukuki görüş değildir]

- **SGK e-Bildirge / e-Sigorta kullanıcı sözleşmesi:** Şifrenin işveren ya da yetkilisi dışında kullanılmaması, üçüncü kişi kullanımından işverenin sorumlu olması esas (`arastirma-luca-sgk.md` §2.2, §2.5). Captcha'yı yazılımla geçmek, sistemin "karşıdaki insan mı" denetimini bilerek etkisiz kılmaktır; SGK'nın buna izin verdiğine dair kaynak bulunamadı.
- **GİB ve portal kullanım koşulları:** DVD ve İVD şifresi kişiye özeldir; müşavir erişimi aracılık sözleşmesi ve müşavirin kendi şifresiyle tanımlıdır. Bot karşıtı önlemi otomatik aşmayı açıkça düzenleyen herkese açık bir metin bulunamadı; bulunamaması izin anlamına gelmez.
- **Bot karşıtı önlemi aşma:** Portal sahibi bunu yetkisiz otomatik erişim sayabilir; IP engeli, hesap askıya alma ya da daha sıkı doğrulamaya (SMS, e-Devlet) geçiş olabilir. Bilişim sistemlerine ilişkin ceza hükümleri (TCK 243–245) bağlamında tartışılma riski hukukçuya sorulmalıdır.
- **Hesap kilitlenmesi:** Yanlış okunan kod art arda gönderilirse (Rahat'ta resim değişince sayaç sıfırlanıyor) portal hesabı ya da IP kilitlenebilir. SGK'da yanlış şifre zaten kilit riski taşıyor; bizim kuralımız tek deneme.
- **KVKK:** Captcha resmi kişisel veri değildir; ama "kim, hangi mükellef için, ne zaman" meta verisiyle birlikte işlenir. Resim üçüncü taraf çözücüye ya da model sağlayıcısına gönderilmez (issue kuralı). Kendi altyapımızda işlense bile kayıt ve saklama süresi bugünkü gibi en aza indirilmelidir (5 dk, günlüğe yazılmaz).
- **Ofisin sorumluluğu:** İşlem mükellef adına yapıldığı için portal sözleşmesi ihlalinin sonucu önce ofise ve mükellefe döner.

### 4.4 Öneri

- **Varsayılan: kodu kullanıcı girer.** Kullanıcı tarayıcıdaysa (uzantı) sayfada; uzaktaysa (masaüstü görevi) telefonda. Bugünkü akış.
- Otomatik çözme ancak (1) yazılı hukuk görüşü, (2) ofis yöneticisinin açık ayarı, (3) yalnız ofisin yetkili olduğu mükellef hesabında ve kullanıcının başlattığı işlemde, (4) portal başına tek deneme, başarısızsa telefona düşen yedek akış koşullarıyla yeniden değerlendirilir.
- **Ölçüm gerekirse yalnız kendi ürettiğimiz sentetik görsellerle** (benzer yazı tipi, gürültü, çarpıtma) yapılır. Sentetik ölçüm yalnız seçenekleri kabaca sıralar; gerçek başarıyı göstermez. Şimdi ölçüm yapılmadı.

---

## 5. Ne kadar sağlıklı kurabiliriz? (asıl soru)

### 5.1 Web uzantısı ("HAKAN Ofis Yardımcısı")

**Net cevap: Luca'da kısayol/fatura ve kullanıcı tıklayınca portal formu doldurma için sağlıklı kurulur. Captcha çözme, şifreyi Luca'dan okuma ve şifreyi uzantıda ya da sunucuda saklama için sağlıklı değildir; yapılmamalı.**

| Ölçüt | Değerlendirme |
|---|---|
| Güvenilirlik | Orta. Luca ve DVD ekranı değişince seçiciler kırılır (DVD'nin derlenmiş stil sınıfları özellikle kırılgan). Fark etme: her eylemde "beklenen öğe yok" olayı HAKAN'a sayılarla bildirilir (içerik değil); günlük izleme ve harita sürümü. Seçiciler sunucudan gelen haritada olduğundan düzeltme saatler içinde, mağaza güncellemesi beklenmeden. |
| Bakım maliyeti | Orta. Portal başına bir harita; ayda birkaç saatlik izleme. Mağaza hesabı, Chrome + Edge, sürüm notları. |
| Güvenlik ve KVKK | Dar izin, sayfa içi mesaj yok, şifre yalnız bellekte ve yalnız masaüstü kasasından: düşük–orta risk. Rahat'taki 1–8 numaralı risklerin hiçbiri tasarımda yok. |
| Kullanıcı deneyimi | En iyisi: kullanıcının kendi tarayıcısı ve oturumu; ikinci pencere yok. Kod yine kullanıcıda. |
| Tahmini iş | İskelet + eşleştirme + izinler: 1 hafta. Luca kısayolu ve fatura göster (sunucuda arama ucu dahil): 1–1,5 hafta. Native messaging köprüsü (Windows + macOS): 1–1,5 hafta. Portal başına doldurma haritası: 2–3 gün. Mağaza yayını: 1 hafta (inceleme dahil). Toplam ilk sürüm (Luca + DVD + SGK): yaklaşık 5–6 hafta, tek geliştirici. |

### 5.2 Masaüstü yardımcısı

**Net cevap: Portallara giriş, adım adım gezinme ve uzaktan/toplu işler için en sağlıklı yer burası; altyapı (kasa, ayrı profil, harita, keşif, görev ve captcha akışı) zaten var. Luca ekranına düğme koymak için uygun değil (kullanıcı orada çalışmıyor).**

| Ölçüt | Değerlendirme |
|---|---|
| Güvenilirlik | Orta–yüksek. Harita veri dosyası ve sürümlü; beklenen öğe yoksa `SCREEN_CHANGED` ile durur; keşif modu seçicileri kullanıcıdan güvenle toplar; sahte Luca ile CI testi var. Portal değişince ilk görev hata verir, sorun görevde görünür. |
| Bakım maliyeti | Orta. Portal başına harita + sahte sayfa testi. Tarayıcı güncellemeleri chromedp'yi nadiren etkiler. |
| Güvenlik ve KVKK | Düşük risk. İşletim sistemi kasası, ayrı profil, parola kaydı kapalı, izinli alan adları, şifre sunucuya gitmez, captcha resmi 5 dk. Dikkat: hata ayıklama portunun korunması (tasarım §5). |
| Kullanıcı deneyimi | İyi ama "başka pencere" hissi; ilk girişte ikinci kez oturum açma. Mobilden tetikleme ve PC başında kimse yokken çalışma büyük artı. |
| Tahmini iş | Portal haritası + keşif genişletmesi: 1 hafta. "Portala gir" komutu (DVD ve SGK, kasadan şifre, kod kullanıcıda): 1–1,5 hafta. Her yeni portal: 2–4 gün. |

### 5.3 Birlikte

İkisi birbirini tamamlar: uzantı "önümdeki ekran", masaüstü "arkada ve uzaktan". Şifre tek yerde (masaüstü kasası). Önce masaüstü (altyapı hazır), sonra uzantı.

---

## 6. Riskler

| Risk | Olasılık | Etki | Önlem |
|---|---|---|---|
| Portal arayüzü değişir | Yüksek | Orta | Sunucudan harita, "öğe yok" sayacı, keşif modu, hızlı harita yayını |
| Portal otomasyonu yasaklar / sıkılaştırır | Orta | Yüksek | Captcha'yı insan girer; giriş düğmesine insan basar; hız sınırı; hukuk görüşü |
| Yanlış şifre ile hesap kilitlenmesi | Orta | Yüksek | Tek deneme, şifre reddi işareti (bugünkü SGK kuralı) |
| Mağaza reddi ya da gecikme | Orta | Orta | Dar izin, açık gizlilik beyanı, uzaktan kod yok |
| Native messaging kurulum sorunları (kurumsal politika) | Orta | Orta | Masaüstü yokken şifreyi kullanıcı yazar |
| Kullanıcı Rahat'taki "otomatik kod"u bekler | Yüksek | Orta | Telefonda kod akışını hızlı tut; bildirim; nedenini açıkla |
| Luca'dan şifre okuma baskısı | Orta | Yüksek | Karar: okunmaz; kasaya bir kez giriş kolaylaştırılır |
| Uzantı kodunun ele geçirilmesi | Düşük | Yüksek | Mağaza hesabı iki aşamalı doğrulama, dar izin, şifre uzantıda saklanmaz |

---

## Önerilen issue'lar

K1 açacak. Sıra önemlidir; her biri tek PR.

**1. Karar kaydı ve hukuk soruları: portal otomasyonu ve captcha** (`type:research`, `area:security`)
- Bu rapordaki kararları `docs/00-degerlendirme-ve-kararlar.md`'ye işle: Luca'dan şifre okunmaz; captcha'yı kullanıcı girer; giriş düğmesine kullanıcı basar; şifre yalnız masaüstü kasasında.
- Hukukçuya gidecek soru listesini hazırla: SGK e-Sigorta sözleşmesi, GİB/DVD kullanım koşulları, captcha'nın otomatik geçilmesi, Luca iç uçları.
- Bitti: karar maddeleri belgede; soru listesi Oğuz'a iletildi.

**2. Masaüstü: GİB DVD ve SGK portalları için ekran haritası ve keşif** (`area:desktop`)
- `maps/gib-dvd.json` (yer tutucu) ve keşif modunun portal adımları: giriş formu, captcha resmi ve kutusu, servis kartları, onay düğmesi.
- Keşif yalnız okur, değer okumaz (sözleşme §7 kuralları).
- Kasada GİB bilgisi kaydı: mükellef ve müşavir girişi ayrı anahtarlar; ön yüze şifre dönmez.
- Bitti: sahte DVD sayfasıyla CI testi; harita `placeholder=true`.

**3. Masaüstü: "Portala gir" komutu (DVD ve SGK)** (`area:desktop`)
- Masaüstünde mükellef seç → portal seç → ayrı profilde pencere açılır, kasadan form doldurulur.
- Captcha'yı kullanıcı pencerede ya da telefonda yazar (mevcut captcha uçları).
- Giriş düğmesine kullanıcı basar. DVD'de servis kartına kadar gezinme ofis ayarıyla.
- Yanlış şifrede tek deneme ve şifre reddi işareti.
- Bitti: sahte portal testleri; denetim kaydı (kim, hangi mükellef, hangi portal; şifre ve kod yok).

**4. Uzantı iskeleti: "HAKAN Ofis Yardımcısı" (Luca kısayolu ve fatura göster)** (`area:integrations`)
- Ayrı MV3 paketi; WhatsApp uzantısıyla ortak eşleştirme ve API istemcisi.
- İzinler: `storage` + `optional_host_permissions` (yalnız Luca, kullanıcı açar), içerik betiği yalnız izinli alana kaydedilir.
- Luca fiş/muavin satırında "HAKAN'da aç": evrak no ve tarih okunur, ofis kapsamlı fatura araması (uç yoksa sunucuya eklenir), sonuç HAKAN panelinde açılır. Luca kökeninde HTML yazılmaz.
- Seçiciler sunucudan sürümlü harita olarak gelir.
- Bitti: Luca fixture'larıyla testler; değer okumayan tanı betiği.

**5. Uzantı ↔ masaüstü köprüsü ve portal formu doldurma** (`area:integrations`, `area:desktop`)
- Native messaging tanımı masaüstü kurulumunda yazılır (Windows kayıt defteri, macOS tanım dosyası); yerel port açılmaz.
- Uzantı "mükellef X, portal Y" ister; masaüstü kullanıcı onayıyla kasadan tek seferlik verir; uzantı yalnız bellekte tutar.
- Optional izinler: DVD, Defter Beyan, e-Bildirge, İşveren Sistemi.
- Masaüstü yoksa yalnız kullanıcı adı doldurulur.
- Bitti: köprü testleri; şifrenin depoya, konsola ve sayfa içi mesaja hiç yazılmadığını denetleyen test.

**6. Mağaza yayını ve izleme** (`area:integrations`)
- Chrome Web Mağazası ve Edge Eklentileri'nde liste dışı yayın; gizlilik beyanında şifre işlendiği ve nereye gitmediği açıkça.
- "Beklenen öğe bulunamadı" sayacı (yalnız harita anahtarı ve sürüm) ve panelde uyarı.
- Bitti: yayınlanmış paket; sürüm notu; kırılma durumunda harita güncelleme rehberi.

Captcha otomatik çözme için issue **açılmaz**; 1 numaralı issue'daki hukuk görüşü olumlu gelirse sentetik ölçüm ayrı issue olarak düşünülür.
