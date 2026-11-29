# Deftral uzantısı: analiz ve HAKAN için uygulanabilirlik (#943)

| | |
|---|---|
| Soru | Deftral Chrome uzantısı (v1.9.1, "e-Fatura ve e-Arşiv okuma, fişe aktarma") tam olarak ne yapıyor? Faturayı Luca'ya nasıl aktarıyor? Aynı işleri kendi yöntemlerimizle WhatsApp uzantımıza, masaüstü yardımcımıza ve "HAKAN Ofis Yardımcısı" uzantısına (#938, #939) ne kadar sağlıklı uygulayabiliriz? #931 kararını değiştiriyor mu? |
| Tarih | 2026-11-29 |
| Kaynaklar | Uzantı paketinin statik okuması. Paket Oğuz'un onayıyla Google'ın resmi güncelleme adresinden indirildi ve repo dışında açıldı; hiçbir dosyası çalıştırılmadı. Kendi kodu küçültülmemiş ve okunaklı. Bizim kodumuz: `backend/internal/modules/{invoices,lucalists,entegrator,excelimport}`, `backend/internal/accountingexport/luca`, `desktop/sidecar/helper`. Önceki çalışmalar: [`luca-zirve-aktarim.md`](luca-zirve-aktarim.md) (#391), masaüstü Luca Fiş Kes (#917), [`rahat-aktarim-analizi.md`](rahat-aktarim-analizi.md) (#931). |
| Yapılmayanlar | Deftral sunucusuna (`deftral-backend.vercel.app`), Google girişine, Luca'ya ve entegratör portallarına **hiç istek gönderilmedi**. Uzantı tarayıcıya yüklenmedi. Gerçek şifre ya da gerçek fatura kullanılmadı. Luca'nın QR Fatura ekranı canlı görülmedi; davranışı uzantının koduna ve kod yorumlarına dayanır. Mağaza sayfası ve gizlilik beyanı bu çalışmada açılmadı. |
| Kod kopyalama | Yok. Bu belge yalnız davranışı anlatır. Alıntılar uç adı, seçici adı, depolama anahtarı ve alan adıyla sınırlıdır. Paket ve açılmış kaynak repoya girmedi. |

İşaretler: **[S]** paketin statik okumasında görüldü · **[Ç]** çıkarım, doğrulanmadı.

## Karar (özet)

1. **Deftral'ın Luca'ya aktarma yöntemi en değerli bulgu.** e-Fatura için Luca'nın "Excel Veri Aktarımı" ekranını kullanmıyor; **Luca'nın kendi "QR Fatura" ekranını** kullanıyor. Yol: Muhasebe › Akıllı Entegrasyon Noktası › QR Fatura › QR İle Fatura Yükle.
   - Her fatura için GİB QR kodundaki alanları taşıyan bir satır üretiyor. Bu satırı ekrandaki okuyucu kutusuna, bir barkod okuyucu yazıyormuş gibi tek tek bırakıyor.
   - Luca faturayı kendi listesinde gösteriyor. **"Faturaları Gönder" düğmesine kullanıcı basıyor.**
   - Bu yolda captcha (doğrulama kodu) **yok**, Excel dosyası yok, şifre yok. Luca'nın HTTP uçlarına doğrudan istek de yok.
2. **e-Arşiv listeleri için Luca fiş Excel'i** üretiyor. Dosyayı Luca'ya kullanıcı kendisi yüklüyor ve doğrulama kodunu kullanıcı yazıyor. Bu bizim bugünkü yolumuzla aynı (#391, `lucalists`).
3. **Fatura içeriğinin tamamı Deftral sunucusuna gidiyor:** PDF metni, sayfa görüntüleri, UBL XML ve Excel dosyaları. Orada yapay zekâyla (Anthropic, Google) okunuyor; KVKK metni yurt dışına aktarım için açık rıza alıyor. Bizim mimarimizde fatura zaten HAKAN'da; entegratör, UBL ya da OCR üzerinden geliyor. Bu kısmın bize katkısı yok.
4. **Önerilen yol:** HAKAN'da onaylı faturalar, Ofis Yardımcısı uzantısıyla Luca'nın QR Fatura ekranına aktarılır. Satırları biz kendi UBL verimizden üretiriz. "Faturaları Gönder"e kullanıcı basar. Luca'nın "başarılı" dediği faturalar ETTN ile "aktarıldı" olarak işaretlenir. #958 açıldı (#938'e bağlı).
   - Masaüstü yardımcısı aynı ekranı ikinci yol olarak sürebilir.
   - Excel + Fiş Kes yolu (#917) yevmiye fişleri için kalır.
5. **Captcha:** Deftral hiçbir yerde captcha çözmüyor. QR ekranı kod istemiyor; Excel yolunda kodu kullanıcı yazıyor. #931'in captcha kararı değişmez.
6. **#931 kararı değişmiyor, güçleniyor.**
   - Uzantı yalnız kullanıcının açık Luca sekmesinde çalışıyor.
   - Entegratör sitelerinin iznini çalışırken, site site istiyor.
   - Son düğmeye kullanıcı basıyor.
   - Şifre işlemiyor.
   Bunların hepsi #931'de önerdiğimiz model.

### Bu uzantıya özel kısa karar özeti

| Konu | Karar |
|---|---|
| Luca QR Fatura ekranına satır besleme (son düğme kullanıcıda) | **Alınır (kendi kodumuzla):** #958, Ofis Yardımcısı. Masaüstü ikinci yol. |
| Luca'nın "başarılı" dediği faturayı ETTN ile "aktarıldı" sayma | **Alınır:** aynı issue. Mevcut çift aktarım korumasına bağlanır. |
| Fatura içeriğini dış yapay zekâya gönderme | **Alınmaz.** Fatura HAKAN'da UBL'den gelir; OCR gerekiyorsa mevcut maskeleme kurallarımızla. |
| e-Arşiv Excel listesi → Luca fiş Excel'i | **Zaten var** (`excelimport`, `lucalists`). |
| PDF içindeki gömülü UBL XML'i okuma; entegratör QR kusurlarına toleranslı ayrıştırıcı | Not: PDF yüklemede değerlendirilecek. Ayrı issue açılmadı. |
| Entegratör sitesinden açık PDF'i "tara" (site başına izin) | Ofis Yardımcısı için ileride; bugün fatura entegratör API'sinden geliyor. Issue açılmadı. |
| İşletme defteri Luca CSV'si | Not: bizdeki işletme defteri dışa aktarımıyla karşılaştırılmalı (§1.8). |

---

## 1. Uzantının tam analizi

### 1.1 Paket ve izinler [S]

| Alan | Gözlem |
|---|---|
| Manifest | MV3, sürüm 1.9.1. Araç çubuğu simgesi bir yan panel açıyor (`side_panel`). |
| İzinler | `activeTab`, `scripting`, `tabs`, `webNavigation`, `sidePanel`, `identity`, `storage`, `alarms`. |
| Sabit alan izinleri | `*.luca.com.tr`, `file:///*`, kendi sunucusu (`deftral-backend.vercel.app`). |
| İsteğe bağlı alan izni | `*://*/*`. Ama kullanıcı bir PDF sekmesinde "Tara"ya basınca **yalnız o sitenin kökeni** isteniyor. Geliştiricinin manifestteki notu bunun bilinçli olduğunu söylüyor: entegratör siteleri sabit izne eklenirse yayınlanmış uzantı yeni izin onaylanana kadar kullanıcılarda kapanıyor. |
| İçerik betikleri | Sabit içerik betiği yok. Luca betiği gerektiğinde, Luca sekmesinin bütün çerçevelerine programla enjekte ediliyor. |
| Arka plan | Yalnız araç çubuğu rozeti ve saatlik bir duyuru ve kota yenileme alarmı. |
| Google girişi | `identity` ile Google hesabından giriş; Google belirteci Deftral sunucusuna verilip Deftral belirtecine çevriliyor. |
| CSP | Uzantı sayfaları **her HTTPS adresine** bağlanabiliyor (`connect-src https:`). |
| Kütüphaneler | pdf.js (PDF metni ve görüntüsü), jsQR (QR okuma), JSZip, SheetJS (XLSX). |
| Örnek dosyalar | `ornek/` altında sahte e-Fatura XML'leri ve e-Arşiv Excel'i (rehber için). Gerçek kişisel veri görülmedi. |
| Kullanılmayan kod | `excelImportToLuca.js` panelde yüklenmiyor. Adına rağmen Luca'ya dokunmuyor. |

**İzinlerin gerçek kullanımı:**

| İzin | Ne için | Değerlendirme |
|---|---|---|
| `tabs` | Luca sekmesini bulma, etkin sekmedeki PDF adresini okuma, sekmeye geçme, PDF'i ilgili sayfada yeniden açma, sekme başına rozet | Gerekli |
| `scripting` | Luca çerçevelerine betik koyma; diskteki PDF'i sekme içinden okuma; PDF'i sayfa numarasıyla yeniden yükleme | Gerekli |
| `webNavigation` | Yalnız Luca sekmesinin çerçevelerini listeleme | Dar kullanım |
| `activeTab` | Fiilen kullanılmıyor | Gereksiz [Ç] |
| `file:///*` | Diskten tarayıcıda açılmış PDF'leri okuma (kullanıcı ayrıca "dosya adreslerine erişim" anahtarını açmalı) | Geniş ama amaca uygun |
| `identity` | Google ile giriş | — |
| `alarms` | Saatlik rozet yenileme | — |

### 1.2 Özellik envanteri [S]

| # | Özellik | Tetiklendiği yer | Ne yapıyor |
|---|---|---|---|
| F1 | **PDF tarama** | Etkin sekmedeki PDF (entegratör portalı, `file://`) ya da yüklenen dosya | pdf.js ile metin ve koordinatlar çıkarılır, sayfalar görüntüye çevrilir. |
| F2 | **GİB QR okuma** | F1 | Sayfalar yüksek çözünürlükte tuvale çizilir, jsQR ile karekod aranır. Gerekirse ilk sayfanın üst kısmı büyütülerek yeniden denenir. GİB e-Fatura/e-Arşiv QR alanları okunur: VKN/TCKN, alıcı VKN, senaryo, tip, tarih, no, ETTN, para birimi, mal/hizmet toplamı, oran başına matrah ve KDV, vergiler dahil, ödenecek. Entegratörlerin bozuk QR biçimlerine toleranslı bir ayrıştırıcı var. Banka ve ödeme QR'ları atlanır. |
| F3 | **UBL XML ve ZIP** | Yüklenen dosya | ZIP içleri en çok 3 kat açılır (2000 XML, XML başına 20 MB). Zarf içindeki faturalar ayrılır. İmza, e-mühür ve gömülü XSLT sunucuya gitmeden çıkarılır. PDF içine gömülü XML varsa o esas alınır. |
| F4 | **Sunucuda okuma** | F1–F3 | Metin, koordinatlar, QR sonuçları, XML'ler ve QR bulunamayan sayfaların görüntüleri sunucuya gider. Kural, konum ve tutar katmanlarıyla okunur. Gerekirse yapay zekâ katmanı çalışır. Güven notu (A–F) ve "türetilmiş alan" işaretleri döner. |
| F5 | **Doğrulama** | F4 sonucu | Fatura no, tarih, tutar, iki tarafın VKN/TCKN'si (sağlama hanesiyle), KDV girilmiş mi, iptal veya ret damgası. QR ile metin karşılaştırması sunucuda. |
| F6 | **Mükellef tespiti** | F2 | QR'da her faturada geçen VKN mükellef sayılır: satıcıysa satış, alıcıysa alış. Bulunamazsa son 30 VKN'lik yerel geçmişten bakılır, o da olmazsa kullanıcıya sorulur. |
| F7 | **KDV ve özel durumlar** | F4 sonucu | %0/1/10/20 oranları, tevkifat, GV stopajı, yuvarlama, diğer vergiler (ÖİV, konaklama vergisi vb.). Tevkifatlı ve serbest meslek faturaları için ayrı bir satır şeması kullanılır. |
| F8 | **Luca QR Fatura aktarımı** | Kullanıcının açık Luca sekmesi, QR Fatura ekranı | Ayrıntı §1.5. Her faturanın satırı ekrandaki `#qr-reader` kutusuna bırakılır, Luca'nın listesine girdiği doğrulanır. Kullanıcı Luca'da "Faturaları Gönder"e basar. Uzantı sonuçları ETTN ile eşleştirir. |
| F9 | **e-Arşiv Excel → Luca fiş Excel'i** | Yüklenen Excel/CSV listesi | Sütunlar eşlenir (otomatik tahmin + kullanıcı). Oran → hesap kodu eşlemesi ve VKN → cari kodu ile satırlar sunucuda fişe çevrilir. Fatura başına 3 satır. Büyük listeler 130 faturalık parçalara bölünüp ZIP olarak iner. **Luca'ya yüklemeyi kullanıcı yapar.** |
| F10 | **İşletme defteri CSV'si** | Yüklenen liste | Sunucuda satırlara çevrilir; 36 sütunlu, `;` ayraçlı, Windows-1254 kodlu bir CSV iner. Biçim Luca'nın işletme defteri aktarımına benziyor [Ç]. |
| F11 | **Cari yönetimi** | Yan panel | Mükellef ve cariler sunucuda. Luca cari listesi Excel'den alınabiliyor. Bulanık eşleme: puan yüksekse otomatik, ortadaysa sorar, düşükse "eksik kodlar" listesine düşer. Kullanıcı kararı VKN başına öğrenilir. |
| F12 | **Önizleme ve düzeltme** | Yan panel | Düzenlenebilir ızgara. Sorunlu faturalar (iade, döviz, toplam tutmazlığı) düzeltilmeden aktarılmaz. |
| F13 | **Çıktı geçmişi** | Yan panel | Üretilen dosyalar sunucuda şifreli tutulur. |
| F14 | **Kota ve misafir hesabı** | Sunucu | Aylık fatura (ETTN ile sayılır), Excel oturumu ve yapay zekâ havuzu kotası. Misafir hesap bir kerelik haklarla. |
| F15 | **Duyurular, geri bildirim, rehber** | Yan panel ve rozet | Sunucu duyuruları; "bize yazın" ve yanıtlar; tanıtım turu; sürüm notları; gizlilik modu (verileri bulanıklaştırır). |

### 1.3 Ağ çağrıları tablosu [S]

Tek sunucu: `https://deftral-backend.vercel.app` (paketlenmemiş geliştirici derlemesinde `localhost:3000`). Kimlik `Authorization: Bearer` ile.

| Uç | Gönderilen | Dönen |
|---|---|---|
| `/api/analyze` | PDF'in tam metni ve koordinatları, QR sonuçları, mükellef, UBL XML'ler, QR bulunamayan sayfaların JPEG görüntüleri (istek başına ~3,5 MB) | faturalar, katman durumları, kota |
| `/api/ai-oku` | fatura taslağı, sayfa metni, en çok 4 sayfa görüntüsü | yapay zekâyla okunmuş fatura |
| `/api/kota-on` | ETTN listesi | kalan kota |
| `/api/parse-excel` | **Excel dosyasının tamamı** (base64) | başlıklar ve satırlar |
| `/api/convert-excel` | satırlar, sütun ve oran eşlemeleri, hesap kodları, VKN → cari kodu | fiş satırları ve sütunları |
| `/api/isletme-defteri` | satırlar ve eşlemeler | defter satırları |
| `/api/cariler` | mükellef ve cari işlemleri, Luca cari listesi | listeler, eşleme sonuçları |
| `/api/history` | üretilen çıktı satırları | kayıt kimliği, liste |
| `/api/aktarilanlar` | aktarılan faturaların anahtarları (ETTN ya da no + tarih + tutar) | anahtar → zaman |
| `/api/corrections` | **satıcı VKN'si (maskesiz)**, düzeltilen alanların eski ve yeni değerleri | — |
| `/api/feedback` | not, seçili fatura (VKN ve ETTN maskeli, **tutarlar maskesiz**) | bildirimler |
| `/api/events`, `/api/client-error` | kullanım olayları, hata yığını | — |
| `/api/user`, `/api/broadcast` | — | kota, kullanım, duyurular |
| `/api/register`, `/api/login`, `/api/google-login`, OTP uçları, `/api/misafir`, `/api/hesap-sil` | hesap işlemleri | belirteç |

**Luca:** HTTP isteği yok. Yalnız kullanıcının açık Luca sekmesindeki kutuya yazma ve ekranı okuma.

**Entegratör siteleri:** kullanıcının açtığı PDF, izin verilen kökenden uzantı sayfasınca indiriliyor. Kullanıcının o sitedeki çereziyle gidiyor [Ç]. Portala giriş, gezinme ya da toplu indirme yok.

**Dışarıya giden veri:** fatura metni, sayfa görüntüleri, XML'ler, Excel dosyaları ve cari listeleri sunucuya gidiyor. Uygulama içi KVKK metnine göre yapay zekâ sağlayıcıları Anthropic ve Google; barındırma Vercel, Neon ve Resend; hepsi yurt dışında. Aynı metin fatura dosyalarının sunucuda saklanmadığını, cari ve çıktı geçmişinin şifreli saklandığını söylüyor. Sunucu tarafı doğrulanamaz.

### 1.4 Saklanan veriler [S]

| Yer | Anahtar | İçerik |
|---|---|---|
| `chrome.storage.local` | `deftral_token`, `deftral_user`, `deftral_quota`, `deftral_kullanim` | belirteç (düz), kullanıcı, kota |
| | `deftral_invoice_draft` | en çok 200 faturanın **tam taslağı** (VKN, tutar, ETTN, kaynak adres); 1 gün, çıkışta silinir |
| | `deftral_aktarilanlar:<e-posta>` | aktarılan fatura anahtarları ve zamanı; 400 gün, en çok 20.000 kayıt; hesaplar arası eşitlenir |
| | rozet ve duyuru anahtarları | — |
| `localStorage` | `deftral_mukellef_gecmisi`, `deftral_selected_mukellef` | son 30 VKN, seçili mükellef |
| | giriş, tema, gizlilik modu, rehber bayrakları | — |
| IndexedDB `deftral_belgeler` | — | yüklenen PDF'ler (dosya başına en çok 30 MB); taslakla birlikte, çıkışta silinir |

Hesap kodları ve cariler sunucuda tutuluyor, yerelde değil.

### 1.5 Akış diyagramları

**F8: Luca QR Fatura ekranına aktarım**

```mermaid
sequenceDiagram
    participant U as Kullanıcı
    participant P as Deftral yan paneli
    participant L as Luca sekmesi (QR Fatura ekranı)
    participant S as Deftral sunucusu
    U->>L: Luca'da QR İle Fatura Yükle ekranını açar
    U->>P: Faturaları seçip "Luca'ya aktar"
    P->>L: Bütün çerçevelere betik koy, okuyucu kutusu (#qr-reader) olan çerçeveyi bul
    loop her fatura
        P->>L: Kutu boş mu? Fatura satırını yaz, Enter
        L->>L: Luca satırı ayrıştırır, faturayı listesine ekler (kart)
        P->>L: Kutu temizlendi mi (3 sn)? Listede bu ETTN var mı? Uyarı var mı?
        L-->>P: eklendi / zaten listede / reddedildi
    end
    U->>L: "Faturaları Gönder"
    loop her 2 sn, en çok 30 dk
        P->>L: Kartların başarılı/başarısız durumunu oku
    end
    P->>S: Luca'nın "başarılı" dediği faturaları "aktarıldı" olarak kaydet
```

**F1–F7: fatura okuma**

```mermaid
flowchart LR
    A["PDF / XML / ZIP"] --> B{"Gömülü ya da<br/>yüklenmiş UBL?"}
    B -- evet --> X["XML esas<br/>(imza ve XSLT çıkarılır)"]
    B -- hayır --> Q["Tarayıcıda QR (jsQR)"]
    Q --> T["Metin + koordinat<br/>+ QR'sız sayfa görüntüleri"]
    X --> S["Deftral sunucusu:<br/>kural, konum, tutar katmanları"]
    T --> S
    S -- belirsiz --> AI["Yapay zekâ katmanı<br/>(yurt dışı sağlayıcı)"]
    S --> V["Doğrulama + güven notu"]
    AI --> V
    V --> O["Önizleme"]
    O --> L["Luca QR ekranı (F8)"]
    O --> E["Fiş Excel'i (F9)"]
```

### 1.6 Hata ve yeniden deneme mantığı [S]

**Luca aktarımı:**
- Reddedilen fatura atlanır, döngü sürer. QR ekranı bulunamazsa döngü durur.
- Luca yanıt vermezse fatura "gönderildi" sayılmaz.
- Kuyrukta 3'ten fazla fatura varsa kullanıcı iptal edebilir.
- Luca 500 ms içinde gelen iki satırı birleştirip "hatalı fatura verisi" dediği için her satırdan önce kutunun boşalması beklenir.

**Çift aktarım koruması:**
- Yazmadan önce ETTN'in Luca'nın listesinde olup olmadığına bakılır. Luca da aynı ETTN'i ayrıca reddediyor.
- Bir fatura **ancak Luca "başarılı" dedikten sonra** "aktarıldı" listesine girer. Liste hesap başına cihazlar arası eşitlenir.
- Yeniden taranan faturanın işareti kaldırılır ve "daha önce aktarıldı" yazar.
- Luca'nın "daha önce yüklenmiş" ya da "mükerrer" mesajları "zaten kayıtlı" sayılır.
- Betik yeniden enjekte edilince iki dinleyici kurulmasın diye koruma var. Kod yorumuna göre eskiden bu yüzden çift fiş oluşmuş.

**Okuma:**
- Yapay zekâ isteği en çok 4 kez denenir: ağ hatasında 3 sn, 429'da 15 sn bekleyerek. 401, 403 ya da 503'te durur.
- Excel parçalarında hata çıkarsa uyarı olarak toplanır.
- 401 gelirse oturum kapanır.

**Hata metinleri:** teknik hatalar sade Türkçeye çevriliyor (çevrimdışı, zaman aşımı, kota).

### 1.7 Güvenlik ve KVKK değerlendirmesi

**İyi uygulamalar:**
1. Entegratör sitelerinin izni çalışırken ve yalnız o köken için isteniyor.
2. Luca'da yalnız okuyucu kutusuna yazılıyor. Kod yorumuna göre eski bir sürüm imlecin olduğu alana yazıyormuş; bu "sessiz yanlış" düzeltilmiş.
3. Son düğmeye kullanıcı basıyor.
4. "Aktarıldı" bilgisi Luca'nın kendi sonucuna bağlı.
5. UBL'deki imza ve XSLT sunucuya gönderilmeden çıkarılıyor.
6. Kayıtta yurt dışına aktarım için ayrı açık rıza kutusu var. Aydınlatma metni müşaviri veri sorumlusu, Deftral'ı veri işleyen olarak tanımlıyor.
7. Taslaklar ve PDF'ler bir gün sonra ve çıkışta siliniyor.

**Riskler** (statik okumaya dayanır; hiçbiri denenmedi):
1. **Fatura içeriğinin tamamı yurt dışına gidiyor.** Sunucu ve yapay zekâ sağlayıcıları yurt dışında. Mükellefin ve karşı tarafın VKN'si, unvanı ve tutarlar dahil. Açık rıza alınsa da müşavirin kendi mükellefleri için verdiği rızanın kapsamı tartışmalı [Ç, hukuki görüş değildir].
2. **Kullanım olayları hesaba bağlı.** Her düğme tıklaması, her durum metni ve her sunucu isteği (yol, süre, hata) kaydediliyor. Bunun için genel `fetch` işlevi sarılıyor. İçerik düzenli ifadelerle maskeleniyor; durum metnindeki bir unvan sızabilir [Ç].
3. **Düzeltme ve geri bildirim uçları.** Satıcı VKN'si maskesiz, tutarlar maskesiz gidiyor.
4. **Belirteç düz metin olarak yerel depoda.**
5. **Bağlantı politikası geniş.** Uzantı sayfaları her HTTPS adresine bağlanabiliyor. Onaylanan PDF kökenlerinin izni kalıcı.
6. **Luca'nın QR ekranını programla beslemek.** Ekran barkod okuyucu için tasarlanmış. Satırları yazılımın üretmesi Luca'nın beklediği kullanım mı, Luca sözleşmesinde bir sınır var mı bilinmiyor. Captcha ya da başka bir koruma aşılmıyor, son düğmeye insan basıyor; ama #935'teki Luca sorularına eklenmeli [Ç].
7. **Uzaktan kapatma.** Sunucu "beta kilidi" ile bütün kullanıcıları durdurabiliyor. Duyurular sunucudan HTML olarak geliyor (temizleyiciden geçiyor).

### 1.8 Rakip karşılaştırması

| Özellik | Deftral | HAKAN bugün |
|---|---|---|
| Faturanın kaynağı | Kullanıcının açtığı PDF, yüklenen XML/ZIP/Excel | Entegratör API'leri (İşNet, EDM, İzibiz, NES, Nilvera vb.), UBL yükleme, OCR, QR, Excel |
| Fatura okuma | Tarayıcıda QR + sunucuda kural ve yapay zekâ (yurt dışı) | UBL öncelikli; OCR'da maskeleme |
| Kaynak önceliği ve eşleme | Fatura anahtarı (ETTN ya da no + tarih + tutar) | ETTN, VKN + no + tarih; kaynak önceliği (UBL > program > OCR) |
| Luca'ya fatura aktarımı | **QR Fatura ekranına satır besleme, kullanıcı gönderir** | Luca fiş Excel'i (`lucalists`, yevmiye dışa aktarımı) + masaüstünden Excel Veri Aktarımı ve Fiş Kes (#917) |
| Luca'da doğrulama kodu | QR yolunda yok; Excel yolunda kullanıcı yazar | Excel yolunda kullanıcı yazar |
| Çift aktarım koruması | Luca "başarılı" deyince ETTN kaydı | Dışa aktarılan belge kaydı (`expense_export_documents`), aktarım geçmişi |
| e-Arşiv Excel listesi → fiş | Var | Var (Excel içe aktarma + Luca fiş dosyası) |
| Cari eşleme | Sunucuda bulanık eşleme, öğrenme | Hesap kuralları, öneri ve onay (`accountrules`) |
| İşletme defteri | Luca'ya benzer CSV | Karşılaştırılmalı [Ç] |
| Entegratör sitesindeki PDF'i yerinde okuma | Var | Yok (gerek az; fatura API'den geliyor) |
| Uzaktan ve toplu iş, mobilden görev | Yok | Var (masaüstü) |
| Veri nerede işleniyor | Deftral sunucusu + yurt dışı yapay zekâ | HAKAN sunucusu |
| Portal girişi, şifre, captcha | Yok | Masaüstünde (SGK, Luca), kodu kullanıcı girer |

---

## 2. WhatsApp uzantımıza uygulanabilirlik

### 2.1 Bugünkü uzantı

`extensions/whatsapp`, MV3. `storage` ve yalnız `web.whatsapp.com` iznini kullanıyor; sunucu adresi eşleştirmede isteniyor. Gelen görsel ve PDF'i gider, Z raporu, belge ya da yabancı fatura olarak panele alıyor.

### 2.2 Deftral'dan WhatsApp uzantısına ne geçer?

- **Luca aktarımı WhatsApp uzantısına girmez.** Luca sekmesine dokunan kod, #931 kararıyla Ofis Yardımcısı'nda (#938) durur.
- **WhatsApp'tan gelen PDF fatura** bugün "belge" ya da "yabancı fatura" olarak panele gidiyor. Deftral'ın yaptığı gibi PDF'teki GİB QR'ı ve gömülü UBL XML'i okumak sunucu tarafında yapılmalı; uzantıda değil. Uzantı yine yalnız dosyayı gönderir. Bu, fatura yakalamanın sunucu tarafı için bir not (§Önerilen issue'lar 4).
- **İzin modeli:** Deftral'ın "çalışırken, yalnız o köken için izin iste" deseni bizde zaten var (sunucu adresi). Değişiklik yok.

### 2.3 Hangi özellikler hangi uzantıda?

| Özellik | Yer | Not |
|---|---|---|
| Luca QR Fatura ekranına aktarım | **Ofis Yardımcısı** (#958) | Luca izni isteğe bağlı |
| Luca'nın sonucunu okuyup "aktarıldı" işaretleme | **Ofis Yardımcısı** | ETTN ile |
| Entegratör sitesindeki PDF'i okuma | Ofis Yardımcısı, ileride | Site başına çalışırken izin |
| WhatsApp'tan gelen PDF'te QR / UBL okuma | **Sunucu** | Uzantı değişmez |

### 2.4 İzin modeli

- Ofis Yardımcısı'nda Luca için `optional_host_permissions`, kullanıcı açar (#931 §2.4).
- İçerik betiği yalnız Luca'nın QR ekranında ve yalnız kullanıcı "aktar" deyince konur. Deftral her Luca sekmesinin bütün çerçevelerine koyuyor; biz önce QR ekranının çerçevesini adresiyle buluruz.
- Uzantı sayfalarının bağlantı politikası yalnız HAKAN API adresiyle sınırlı kalır.

### 2.5 Kimlik doğrulama ve veri kaynağı

- Ofis Yardımcısı, WhatsApp uzantısındaki eşleştirmeyle HAKAN'a bağlanır.
- Aktarılacak faturalar ve satırları **HAKAN sunucusundan** gelir: mükellefin onaylı alış ve satış faturaları, UBL'den. Uzantı fatura okumaz, yapay zekâ çağırmaz, PDF işlemez.
- Luca'da seçili firma ile HAKAN'daki mükellef VKN ile eşleşmezse aktarım başlamaz (#938'deki VKN eşleme).

### 2.6 Mağaza, güncelleme, sürüm

- Deftral'ın manifest notu önemli bir yayın dersi: yayınlanmış bir uzantıya sonradan sabit alan izni eklemek, yeni izin onaylanana kadar uzantıyı kullanıcılarda kapatır. Ofis Yardımcısı'nda bütün site izinleri baştan isteğe bağlı tanımlanmalı (#940'a uyar).
- QR ekranının seçicileri (okuyucu kutusu, fatura kartları, sonuç sınıfları, uyarı) sunucudan gelen sürümlü haritada tutulur (#931 §2.6).

---

## 3. Masaüstü uygulamasında aynı yöntem

Masaüstü yardımcısı bugün Luca'da Excel Veri Aktarımı → Yükle → Fiş Kes akışını sürüyor (#917). Doğrulama kodunu ve Authenticator kodunu kullanıcı yazıyor; "Yükle"ye kullanıcı basıyor.

| Deftral'ın işi | Masaüstündeki karşılığı | Değerlendirme |
|---|---|---|
| QR Fatura ekranına satır besleme | Luca haritasına `qr_invoice` ekranı: okuyucu kutusu, kartlar, sonuç; satırlar HAKAN'dan | **Mümkün, ikinci yol.** Avantajı mobilden tetiklenebilmesi ve PC başında kimse yokken listenin hazırlanması. "Faturaları Gönder"e kullanıcı basar, ya da ofis izniyle yardımcı basar (Fiş Kes kuralı). Doğrulama kodu yok. |
| Luca sonucunu okuyup "aktarıldı" sayma | Var (Fiş Kes sonucu okunuyor, belirsizse `needs_check`) | Aynı kural: belirsiz sonuç yeniden denenmez. |
| e-Arşiv Excel → fiş Excel'i | Var (Excel Veri Aktarımı) | Değişmez. |
| Fatura okuma (PDF/QR/yapay zekâ) | Gerek yok | Fatura HAKAN'da. |

**İş bölümü:**
- **Faturalar** (alış ve satış, ETTN'li): QR Fatura ekranından. Önce uzantı (kullanıcı Luca'yı kendi tarayıcısında açıkken), sonra masaüstü (uzaktan ya da toplu).
- **Yevmiye fişleri** (banka, Z raporu, gider, bordro): bugünkü Excel + Fiş Kes yolu.
- **Çift kayıt:** bir fatura QR yoluyla aktarıldıysa aynı fatura fiş Excel'ine bir daha girmez. Mükellefin entegratörü faturayı zaten Luca'ya gönderiyorsa (`invoices_reach_luca_directly`) QR aktarımı kapalıdır.

---

## 4. Captcha (güvenlik kodu)

**Deftral hiçbir yerde captcha çözmüyor** [S]. Kodda güvenlik kodu, captcha ya da resim OCR'ı yok.

| Yol | Doğrulama kodu | Deftral'da kim girer |
|---|---|---|
| Luca QR Fatura ekranı | Kod istemiyor (uzantının kodundan çıkarım) [Ç] | — |
| Luca Excel Veri Aktarımı | Her yüklemede var | Kullanıcı; dosyayı da kullanıcı yükler |
| Entegratör portalı | Uzantı portala girmiyor | — |

**#931 ile ilişkisi:**
- Captcha kararı değişmez.
- QR Fatura yolu, faturalar için doğrulama koduna hiç takılmayan, belgelenmiş bir Luca ekranı. Bu, masaüstündeki Excel yolunda her yüklemede kodu kullanıcıya yazdırma yükünü faturalar için ortadan kaldırabilir. Bunu bir korumayı aşarak değil, ekranın kendi tasarımıyla yapar.
- Luca'nın QR ekranı canlı görülmedi. Kod istemediği varsayımı ilk uygulamada doğrulanmalı. Kod istiyorsa kullanıcı girer.

---

## 5. Ne kadar sağlıklı kurabiliriz? (asıl soru)

### 5.1 Web uzantısı (Ofis Yardımcısı)

**Net cevap:**
- **Luca QR Fatura ekranına aktarım** sağlıklı kurulur. Satırlar HAKAN'ın onaylı UBL verisinden gelir, kullanıcı gönderir, Luca'nın sonucuyla ETTN bazında işaretlenir.
- **Fatura içeriğini dış yapay zekâya göndermek** ve **uzantıda fatura okumak** gerekmez; yapılmamalı.

| Ölçüt | Değerlendirme |
|---|---|
| Güvenilirlik | Orta–yüksek. Tek bir ekrana bağlı: okuyucu kutusu, fatura kartları, sonuç sınıfları. Satır biçimi GİB QR alanlarına dayanıyor; GİB'in QR biçimi kolay değişmez. Riskli kısım Luca'nın tevkifatlı ve serbest meslek faturaları için beklediği ayrı şema. Bu, uygulamada Luca'nın ekranında doğrulanmalı. |
| Bakım | Düşük. Bir ekran haritası; Luca değişince "beklenen öğe yok" sayacı. |
| Güvenlik / KVKK | Düşük risk. Veri zaten HAKAN'da; uzantı yalnız satır yazar ve sonucu okur. Şifre ve captcha yok. Son düğme kullanıcıda. |
| Kullanıcı deneyimi | Çok iyi. Excel indirme, yükleme ve kod yazma yok. Tek ekranda liste, kullanıcı "Gönder"e basar. |
| Tahmini iş | #938 iskeleti üstüne. Sunucuda "Luca'ya aktarılacak faturalar" ucu ve satır üretici (oran, tevkifat, istisna, döviz): 3–4 gün. Uzantıda QR ekranını bulma, satırları tek tek yazma, sonucu okuma: 3–4 gün. ETTN "aktarıldı" kaydı ve çift kayıt kuralı: 1–2 gün. Fixture'lı testler: 2 gün. Toplam yaklaşık 2 hafta. |

### 5.2 Masaüstü yardımcısı

**Net cevap:** aynı QR ekranı masaüstü haritasına eklenerek sağlıklı kurulur ve uzaktan ya da toplu aktarım için ikinci yol olur. Excel + Fiş Kes yolu yevmiye fişleri için kalır.

| Ölçüt | Değerlendirme |
|---|---|
| Güvenilirlik | Orta–yüksek. Harita, `SCREEN_CHANGED`, sahte Luca sayfasında test. |
| Bakım | Düşük. Bir harita bölümü. |
| Güvenlik / KVKK | Değişmez. Luca girişini ve kodunu kullanıcı yapar. |
| Tahmini iş | Uzantıdaki sunucu ucu hazırsa 3–4 gün: harita, görev türü, sonuç okuma, sahte sayfa testi. |

### 5.3 Birlikte

- Faturalar QR ekranından, yevmiye fişleri Excel'den gider.
- Uzantı "Luca önümde açık" anı için, masaüstü "uzaktan ve toplu" için.
- İkisi aynı sunucu ucunu ve aynı ETTN kaydını kullanır.
- Hiçbiri doğrulama kodunu çözmez.

---

## 6. Riskler

| Risk | Olasılık | Etki | Önlem |
|---|---|---|---|
| Luca QR ekranını değiştirir ya da programla beslemeyi engeller | Orta | Orta | Excel yolu yedek; harita; "öğe yok" sayacı. Luca web servisi başvurusu (#391 §5) sürer. |
| Luca sözleşmesinin QR ekranını programla beslemeyi sınırlaması | Belirsiz | Orta | #935 hukuk sorularına eklendi; son düğme kullanıcıda |
| Çift kayıt: entegratör de Luca'ya gönderiyor | Orta | Yüksek | `invoices_reach_luca_directly` açıksa QR aktarımı kapalı; ETTN kaydı; Luca'nın kendi ETTN reddi |
| Tevkifat, istisna, döviz satırlarının yanlış biçimi | Orta | Orta | Önizlemede sorunlu faturalar ayrı; Luca'nın reddi okunup gösterilir; ilk sürümde yalnız standart faturalar |
| Luca'nın iki satırı birleştirmesi (hızlı yazım) | Orta | Düşük | Her satırdan önce kutunun boşalmasını bekle; tek tek yaz |
| "Gönder"den sonra sonuç okunamaz | Düşük | Orta | Belirsiz (`needs_check`), yeniden aktarım yok |
| Yanlış firmaya aktarım | Düşük | Yüksek | Luca'daki VKN ile mükellef eşleşmeli (#938); satırdaki alıcı/satıcı VKN'si denetlenir |

---

## 7. #931 kararıyla karşılaştırma

| #931 kararı | Deftral ne gösteriyor? | Sonuç |
|---|---|---|
| Masaüstü motor ve kasa + dar izinli ayrı uzantı | Deftral yalnız Luca ve kendi sunucusu için sabit izin; entegratör sitelerini çalışırken site site istiyor. | **Güçleniyor.** Site başına çalışırken izin ve "sabit izni sonradan eklememe" dersi #938/#940'a. |
| Captcha'yı kullanıcı girer | Captcha yok; Excel yolunda kodu kullanıcı yazıyor. | **Güçleniyor.** Faturalar için kod gerektirmeyen Luca ekranı var. |
| Son düğmeye insan basar | "Faturaları Gönder"e kullanıcı basıyor. | **Uyumlu.** |
| Şifre Luca'dan okunmaz, sunucuda tutulmaz | Şifre işlenmiyor. | **Uyumlu.** |
| Luca'da kısayol ve "faturayı göster" (#938) | Deftral Luca'da yalnız QR ekranını kullanıyor. | **Genişliyor:** #938'e "Luca'ya aktar (QR Fatura)" eklenir. |

**Bizde olmayan değerli özellikler:**
- Luca QR Fatura ekranına aktarım.
- Luca'nın sonucuyla ETTN bazında "aktarıldı" kaydı.
- PDF'teki gömülü UBL'yi ve GİB QR'ını okuma (sunucuda; bizde QR yakalama yöntemi var, PDF yolu gözden geçirilmeli).
- Entegratör sitesindeki açık PDF'i yerinde okuma (düşük öncelik).

---

## Önerilen issue'lar

1. **#958: Ofis Yardımcısı: Luca QR Fatura ekranına fatura aktarımı** (`area:integrations`, `type:feature`, #938'e bağlı).
   - Sunucu, mükellefin onaylı faturalarından satırları üretir.
   - Uzantı satırları Luca'nın QR ekranına tek tek yazar. "Faturaları Gönder"e kullanıcı basar.
   - Luca'nın sonucu ETTN ile okunur. Başarılı olanlar "Luca'ya aktarıldı" kaydına girer; fiş Excel'ine bir daha girmez.
   - Entegratör Luca'ya doğrudan gönderiyorsa kapalı.
   - Masaüstü haritası ikinci yol olarak aynı issue'da, ayrı PR.
2. **Not: #938.** "Luca'ya aktar (QR Fatura)" kısayolu. Luca izinleri baştan isteğe bağlı. Betik yalnız gereken çerçeveye konur.
3. **Not: #935.** Luca'nın QR Fatura ekranını yazılımla beslemenin Luca sözleşmesine uygunluğu. Fatura içeriğini yurt dışı yapay zekâya gönderen rakip modelin KVKK karşılaştırması.
4. **Not (issue açılmadı):** fatura PDF'lerinde gömülü UBL XML'i ve GİB QR'ını sunucuda okumak ve entegratör QR kusurlarına toleranslı ayrıştırıcı. Bugünkü QR ve OCR yakalama yollarında ayrıca gözden geçirilecek.
5. **Not: #940.** Yayınlanmış uzantıya sonradan sabit alan izni eklemek uzantıyı kullanıcılarda kapatır. Bütün site izinleri baştan isteğe bağlı tanımlanır.
