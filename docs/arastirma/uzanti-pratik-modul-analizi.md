# Pratik Modül uzantısı: analiz ve HAKAN için uygulanabilirlik (#942)

| | |
|---|---|
| Soru | Pratik Modül Chrome uzantısı (v1.1.10) tam olarak ne yapıyor? Aynı işleri kendi yöntemlerimizle WhatsApp uzantımıza, masaüstü yardımcımıza ve "HAKAN Ofis Yardımcısı" uzantısına (#938, #939) ne kadar sağlıklı uygulayabiliriz? #931 kararını değiştiriyor mu? |
| Tarih | 2026-11-29 |
| Kaynaklar | Uzantı paketinin statik okuması. Paket Oğuz'un onayıyla Google'ın resmi güncelleme adresinden indirildi ve repo dışında açıldı; hiçbir dosyası çalıştırılmadı. Pakette kaynak haritaları var; özgün kaynak dosyaları buradan okundu. Bizim kodumuz: `extensions/whatsapp`, `desktop/sidecar/helper`, `backend/internal/modules/automation`. Önceki rapor: [`rahat-aktarim-analizi.md`](rahat-aktarim-analizi.md) (#931). Kardeş rapor: [`uzanti-ofistakip-whatsapp-analizi.md`](uzanti-ofistakip-whatsapp-analizi.md) (#944). |
| Yapılmayanlar | Uzantının sunucularına (`api.pratikyazilim.com`, e-Mükellef siteleri), Luca'ya, GİB/SGK portallarına ve WhatsApp'a **hiç istek gönderilmedi**. Uzantı tarayıcıya yüklenmedi. Gerçek şifre kullanılmadı. Captcha resmi toplanmadı. Mağaza sayfası ve gizlilik beyanı bu çalışmada açılmadı. |
| Kod kopyalama | Yok. Bu belge yalnız davranışı anlatır. Alıntılar uç adı, alan adı, depolama anahtarı ve form alanı adıyla sınırlıdır. Paket ve açılmış kaynak repoya girmedi. |

İşaretler: **[S]** paketin statik okumasında görüldü · **[Ç]** çıkarım, doğrulanmadı.

## Karar (özet)

1. **Pratik Modül, e-Mükellef (Mikrogrup) bulut yazılımının tarayıcı ucu.** Üç işi var.
   - **Portallara hızlı giriş.** 10 hedef: GİB İVD, Dijital VD, e-Arşiv, SGK e-Bildirge 1/2, Vizite, İşveren Sistemi, İşe Giriş Çıkış, işyeri adres güncelleme ve e-Mükellef paneli.
   - **WhatsApp'tan toplu metin mesajı.**
   - **Luca'dan mükellef aktarımı.** Kullanıcının açık Luca oturumundan bütün mükelleflerin kimlik ve iletişim bilgisini, **GİB ve SGK şifreleriyle birlikte**, e-Mükellef sunucusuna yüklüyor.
2. **Captcha'yı kullanıcı giriyor; otomatik çözme yok.** Bu, #931'in captcha kararını destekleyen ikinci bir pazar örneği. Rahat Aktarım otomatik çözüyor, Pratik Modül ve OfisTakip çözmüyor.
3. **Şifre modeli #931'in tam tersi.** Mükellef portal şifreleri e-Mükellef sunucusunda duruyor ve her listede tarayıcıya toplu olarak geliyor. Şifreleme anahtarı aynı istekte giden erişim belirtecinden türetiliyor; bu fiilen gizleme düzeyinde bir koruma. Luca aktarımı da Luca'nın şifre ekranlarını okuyup şifreleri buluta taşıyor. **#931 kararı değişmez:** şifre sunucuda tutulmaz, Luca'dan okunmaz, yalnız ofis bilgisayarındaki kasada durur.
4. **WhatsApp tarafı daha az riskli ama yine insansız.** WhatsApp'ın iç modüllerine dokunmuyor. Her alıcı için `web.whatsapp.com/send` bağlantısıyla yeni sekme açıyor, Gönder düğmesine kendisi basıyor ve teslim işaretini bekliyor. Yalnız metin; belge yok. Seçiciler sunucudan güncellenebiliyor. Bizim #948'deki "yardımlı gönderim" kararımız (Gönder'e insan basar) değişmez. Sunucudan seçici haritası fikri #948'e not olarak eklenir.
5. **Değerli ve bizde olmayan iki fikir:**
   - **Luca'dan mükellef kartı içe aktarma.** Şifresiz yapılırsa çok değerli; #952 açıldı.
   - **Portal captcha'sını kendi ekranımızda göstermek.** Masaüstündeki telefon akışına benziyor. Uzantıda doğrudan portal uçlarına form göndermek ise önerilmez; #937 ve #939'a not düşüldü.

### Bu uzantıya özel kısa karar özeti

| Konu | Karar |
|---|---|
| Portal formunu doldurma (kullanıcı captcha'yı yazar, kullanıcı gönderir) | **Zaten planda** (#937 masaüstü, #939 uzantı). Değişiklik yok. |
| Şifreyi sunucuda tutup tarayıcıya dağıtma | **Alınmaz.** #931: şifre yalnız masaüstü kasasında. |
| Uzantının portal giriş formunu kendisi göndermesi (captcha uzantı ekranında) | **Alınmaz** (uzantıda). Masaüstünde captcha'yı telefona taşıma deseni zaten var. #939'a not. |
| Luca'dan şifre okuma | **Alınmaz** (#931). |
| Luca'dan mükellef kimlik ve iletişim bilgisi aktarma (şifresiz) | **Alınır:** #952 (#938'e bağlı). |
| WhatsApp toplu metin, insansız tıklama | **Alınmaz.** #948 yardımlı gönderim. |
| Sunucudan güncellenen WhatsApp seçici haritası | **Alınır:** #948'e not. |
| Uzantıdan panele şifresiz geçiş kodu | İyi fikir; WhatsApp uzantısında panel bağlantıları için ileride. Issue açılmadı. |

---

## 1. Uzantının tam analizi

### 1.1 Paket ve izinler [S]

| Alan | Gözlem |
|---|---|
| Manifest | MV3, sürüm 1.1.10. Açıklama: e-Mükellef yazılımını kullanan SMMM'ler için. |
| Yapı | Vue 2 + Quasar tarayıcı uzantısı derlemesi (Vuex, vue-router, axios). Kaynak haritaları pakette. Analitik ya da izleme kütüphanesi yok. |
| İzinler | `webNavigation`, `tabs`, `scripting`, `storage`. |
| Alan izinleri | `web.whatsapp.com`, `*.gib.gov.tr`, `*.sgk.gov.tr`, `*.efatura.gov.tr`, `auygs.luca.com.tr`. |
| İçerik betiği | Tek dosya. Yalnız 5 giriş sayfasında çalışıyor: Dijital VD girişi, SGK Vizite, İşveren Sistemi, işyeri adres güncelleme, e-Bildirge (eski) girişi. |
| Arka plan | ES modülü hizmet çalışanı: site açıcı, WhatsApp yöneticisi, belirteç servisi, Luca sayfası getirici. |
| Arayüz | Simgeye basınca açılır pencere yerine uzantının uygulama sayfası **yeni sekmede** açılıyor. |
| `web_accessible_resources` | Uygulamanın bütün sayfaları ve betikleri, arka plan betiği dahil, **her siteye** açık. Listede yanlışlıkla bir adres kalıbı da var. |
| Kullanılmayan dosyalar | Derlemeden kalma, manifestte geçmeyen üç büyük betik ve bağlantısı olmayan bir köprü dosyası. |
| Paket boyutu | ~2,6 MB sıkıştırılmış. Büyük kısmı kütüphane, yazı tipi ve kaynak haritası. |

**İzinlerin gerçek kullanımı:**

| İzin | Ne için | Değerlendirme |
|---|---|---|
| `tabs` | Portal ve WhatsApp sekmesi açma ve kapama. Ayrıca açık Luca sekmesi var mı diye **bütün sekmelerin adresini** okuma. | Gereğinden geniş [Ç] |
| `webNavigation` | Toplu mesaj sürerken WhatsApp sekmesi yüklendi mi. Dinleyici **bütün adresler ve bütün çerçeveler** için. | Gereğinden geniş; açılan sekmenin kendi olayı yeterdi |
| `scripting` | WhatsApp sekmesine "gönder" betiği enjekte etme (ayrık dünya) | — |
| `*.gib.gov.tr`, `*.sgk.gov.tr`, `*.efatura.gov.tr` | Giriş sayfalarında form doldurma; uzantı sayfasından portal giriş uçlarına doğrudan istek | Joker alan adları, kullanılan birkaç alt alandan geniş |
| `auygs.luca.com.tr` | Kullanıcının Luca çerezleriyle arka planda Luca sayfalarını çekme | Bkz. 1.7 |

### 1.2 Özellik envanteri [S]

| # | Özellik | Tetiklendiği yer | Ne yapıyor |
|---|---|---|---|
| F1 | **Giriş** | Uzantı sayfası | e-Mükellef panel e-postası ve şifresi. Gerekirse tek kullanımlık kodla ikinci adım. "Beni hatırla" açıksa yenileme belirteciyle sonraki açılışlarda şifre sorulmuyor. |
| F2 | **Ana sayfa** | Uzantı sayfası | Lisanslı modüller, mükellef sayıları (toplam/limit, aktif, pasif), e-posta ve SMS kredisi. |
| F3 | **Hızlı giriş, yöntem A** | Dijital VD, Vizite, İşveren Sistemi, e-Bildirge (eski), işyeri adres güncelleme | Kullanıcı mükellefi seçer. Şifreler sunucudan şifreli gelir, sayfada çözülür, arka plana mesajla gider. Portal sekmesi açılır. İçerik betiği alanları **insan yazar gibi** (karakter başına kısa bekleme) doldurur ve güvenlik kodu kutusuna odaklanır. **Kodu kullanıcı yazar ve formu kullanıcı gönderir.** |
| F4 | **Hızlı giriş, yöntem B** | İVD, e-Bildirge V2, İşe Giriş Çıkış, e-Arşiv | Uzantı sayfası portalın güvenlik kodu resmini **kendi ekranında** gösterir; kullanıcı kodu orada yazar. Giriş formunu portalın giriş ucuna **uzantı kendisi gönderir**, yanıtı ayrıştırır, başarılıysa portal sekmesini açar (GİB'de belirteçle). e-Arşiv girişinde kod yok. |
| F5 | **e-Arşiv (uygulama)** | Uzantı sayfası | e-Mükellef'in kendi e-Arşiv web uygulamasını açar. GİB kullanıcı kodu ve şifresi base64 olarak **adresin içinde** gider. |
| F6 | **e-Mükellef paneline geçiş** | Uzantı sayfası | Yenileme belirteciyle tek kullanımlık geçiş kodu alır; paneli şifresiz açar. |
| F7 | **WhatsApp toplu mesaj** | Uzantı sayfası → WhatsApp sekmeleri | Sunucudan mesaj grupları gelir; kullanıcı birini seçer. Her alıcı için `web.whatsapp.com/send?phone=…&text=…` ile yeni sekme açılır. Enjekte edilen betik yazı kutusunun dolmasını bekler, Gönder'e basar (olmazsa Enter, sonra Ctrl+Enter), son mesajda teslim işareti arar, sonucu sunucuya bildirir, sekmeyi kapatır. Yalnız metin. |
| F8 | **Sunucudan seçici haritası** | F7 başlarken | WhatsApp seçicileri ve hata metinleri sunucudan gelip varsayılanların üstüne yazılır. Seçiciler yeni sürüm yayınlamadan düzeltilebilir. |
| F9 | **Luca mükellef aktarımı** | Uzantı sayfası (Luca açık bir sekmedeyse) | Arka plan kullanıcının Luca çerezleriyle dört Luca ekranını çeker ve ayrıştırır, sonucu toplu olarak e-Mükellef sunucusuna yükler. Ekranlar: şirket listesi, e-Bildirge giriş bilgileri, GİB giriş bilgileri, şirket iletişim. Alınan bilgiler: unvan, vergi dairesi, VKN, TCKN, kuruluş ve kapanış tarihi, telefonlar, e-posta, **SGK kullanıcı adı, işyeri kodu, sistem ve işyeri şifresi, GİB kullanıcı kodu, parola ve şifre**. |

### 1.3 Ağ çağrıları tablosu [S]

**Sunucular:**
- Giriş için `api.pratikyazilim.com/emukellef/extension/smmm/`. Geliştirici modunda yerel bir adres kullanılıyor.
- Diğer bütün uçlar müşteri başına ayrı e-Mükellef sitesinde, `/emukellef/api/yonetim/extension/` altında. Site adresi girişte sunucudan geliyor.

**Kimlik:**
- `Authorization: Bearer` erişim belirteci (JWT) ve bir sürüm başlığı gidiyor.
- Bu başlıklar devlet portallarına giden isteklere eklenmiyor.

| Uç | Gönderilen | Dönen |
|---|---|---|
| `giris/girisyap` (Pratik API) | e-posta, şifre, beni hatırla; ikinci adımda kod | erişim ve yenileme belirteci, yönetici adı, site adresi |
| `extension/refresh_token` | yenileme belirteci | yeni belirteç çifti (her yenilemede yenileme belirteci de değişiyor) |
| `extension/gecis_kodu` | yenileme belirteci | panele geçiş kodu |
| `extension/cikis` | yenileme belirteci | — |
| `extension/anasayfa/bilgi` | — | site, modüller, kredi, mükellef sayıları |
| `extension/mukellef/liste` | — | mükellef listesi + **şifreli** GİB İVD kodu, parolası, şifresi |
| `extension/mukellef_sgk/liste` | — | mükellef listesi + SGK kullanıcı adları ve **şifreli** sistem/işyeri şifreleri |
| `extension/luca/mukellef_aktarim` | F9'daki bütün liste (**şifreler düz metin**, HTTPS içinde) | başarı |
| `whatsapp_toplu_mesaj/get_params` | — | seçici ve hata metni haritası |
| `whatsapp_toplu_mesaj/getir_mesaj` | WhatsApp sürümü | mesaj grupları |
| `whatsapp_toplu_mesaj/getir_mesajlar/{id}` | — | alıcı numarası ve metin listesi |
| `whatsapp_toplu_mesaj/gonderildi` | mesaj kimliği, gönderildi mi | — |

**Devlet portalları (yöntem B):** uzantı sayfasından doğrudan istek atılıyor.
- İVD: güvenlik kodu resmi ve `tvd_server/assos-login`.
- e-Arşiv: `earsiv-services/assos-login`.
- SGK: `EBildirgeV2` ve `SigortaliTescil` giriş uçları ile güvenlik kodu resimleri.
- Oturum çerezi tarayıcının ortak çerez kabına düştüğü için açılan portal sekmesi girişli geliyor [Ç].

**Luca:** arka planda dört ekran, kullanıcının çereziyle, istek başına 30 sn zaman aşımı. Getirici kendisine verilen herhangi bir adresi çekiyor; izinli adres listesi yok. Yalnız uzantının kendi parçaları çağırabiliyor [Ç].

### 1.4 Saklanan veriler [S]

| Yer | Anahtar | İçerik |
|---|---|---|
| `chrome.storage.local` | `access_token`, `refresh_token` | Belirteçler (kalıcı) |
| | `site-adres` | Müşterinin e-Mükellef site adresi |
| | `kullanici`, `eposta` | Yönetici adı ve resmi, giriş e-postası |
| | `loginParams` | Eski sürümden kalan kayıt. İçinden e-posta alınıp siliniyor. Kod yorumu eski sürümlerin şifreyi burada tuttuğunu düşündürüyor [Ç]. |
| Hizmet çalışanı belleği | WhatsApp kuyruğu | Çalışan uyursa kuyruk kaybolur [Ç] |

Portal şifreleri ve mükellef listeleri kalıcı depoya yazılmıyor. Yalnız bellekte ve uzantı içi mesajlarda dolaşıyor. `localStorage` kullanılmıyor.

### 1.5 Akış diyagramları

**F3–F4: hızlı giriş**

```mermaid
sequenceDiagram
    participant U as Kullanıcı
    participant E as Uzantı sayfası
    participant S as e-Mükellef sunucusu
    participant B as Arka plan
    participant P as Portal sekmesi
    E->>S: mükellef/liste (Bearer)
    S-->>E: mükellefler + şifreli portal bilgileri
    U->>E: Mükellef ve portal seç
    E->>E: Belirteçten anahtar türet, şifreleri çöz
    alt Yöntem A (form doldurma)
        E->>B: düz metin bilgiler (uzantı mesajı)
        B->>P: Sekmeyi aç, yüklenince "doldur"
        P->>P: Alanları karakter karakter yaz, kod kutusuna odaklan
        U->>P: Güvenlik kodunu yaz, Giriş'e bas
    else Yöntem B (uzantı gönderir)
        E->>P: Güvenlik kodu resmini portaldan çek, uzantıda göster
        U->>E: Kodu yaz
        E->>P: Giriş formunu portal ucuna gönder
        P-->>E: Belirteç ya da başarı işareti
        E->>P: Portal sekmesini aç (girişli)
    end
```

**F9: Luca mükellef aktarımı**

```mermaid
sequenceDiagram
    participant E as Uzantı sayfası
    participant B as Arka plan
    participant L as Luca (kullanıcının çereziyle)
    participant S as e-Mükellef sunucusu
    E->>E: Açık Luca sekmesi var mı (bütün sekme adresleri)
    E->>B: Şirket listesi ekranını getir
    B->>L: listSirketAction.do
    E->>B: e-Bildirge giriş bilgileri ekranı
    B->>L: editEBildirgeGirisDosyaAction.do
    E->>B: GİB giriş bilgileri ekranı
    B->>L: editGibSirketGirisAction.do
    loop her şirket
        B->>L: selectSirketIletisimAction.do
    end
    E->>E: Tabloları ayrıştır, birleştir
    E->>S: luca/mukellef_aktarim (kimlik, iletişim, GİB ve SGK şifreleri)
```

**F7: WhatsApp toplu mesaj**

```mermaid
sequenceDiagram
    participant E as Uzantı sayfası
    participant S as e-Mükellef sunucusu
    participant B as Arka plan
    participant W as WhatsApp sekmesi (her alıcı için yeni)
    E->>S: getir_mesaj, getir_mesajlar
    B->>S: get_params (seçici haritası)
    loop her alıcı (arada 1 sn)
        B->>W: web.whatsapp.com/send?phone&text ile aç
        B->>W: Yüklenince "gönder" betiğini enjekte et
        W->>W: Yazı kutusunu bekle, Gönder'e bas
        W->>W: Son mesajda teslim işaretini bekle (15 sn)
        B->>S: gonderildi (evet/hayır)
        B->>W: Sekmeyi kapat
    end
```

### 1.6 Hata ve yeniden deneme mantığı [S]

- **Belirteç:** süresi dolmak üzereyse yenilenir; aynı anda tek yenileme isteği gider.
  - Sunucu 5xx dönerse oturum korunur.
  - 4xx dönerse oturum biter ve giriş ekranı açılır.
  - Herhangi bir istekte 422 gelirse de oturum silinir.
- **Yapay beklemeler:** girişte 2 sn, listelerde 1 sn.
- **Sessiz hatalar:** isteklerin çoğunda hata yakalama yok, hata sessiz kalıyor.
- **Ağ hatası:** yanıt hiç gelmezse hata yakalayıcının kendisi de hata veriyor.
- **Portal girişi (yöntem B):** sonuç, yanıttaki bir metin ya da seçiciyle anlaşılıyor.
  - Tanınmayan yanıtta kullanıcıya bir şey söylenmiyor.
  - Her denemeden sonra yeni güvenlik kodu çekiliyor.
  - Otomatik yeniden deneme yok.
- **Luca:**
  - Üç ana ekrandan biri gelmezse aktarım duruyor.
  - Bir şirketin iletişim bilgisi gelmezse uyarıyla geçiliyor.
  - Luca oturumunun düştüğü sayfadaki yönlendirme metninden anlaşılıyor.
  - İstekler sırayla gidiyor; hız sınırı yok.
- **WhatsApp:**
  - Numara geçersizse ya da mesaj gönderilemiyorsa satır "gönderilmedi" sayılıyor.
  - Seçici bulunamazsa da "gönderilmedi" deniyor ve sayfada kırmızı uyarı çıkıyor.
  - Teslim işareti 15 sn'de görülmezse yine "gönderildi" sayılıyor, uyarı gösteriliyor.
  - Yeniden deneme yok.
  - Sohbet sayfasını beklerken **zaman sınırı yok**; WhatsApp açılmazsa (ör. QR gerekirse) kuyruk sonsuza kadar bekliyor ve iptal düğmesi yok.
  - Mesaj adresi `encodeURI` ile kuruluyor. Metinde `&`, `#` ya da `+` varsa mesaj kesilir ya da bozulur.

### 1.7 Güvenlik ve KVKK değerlendirmesi

**Şifreler nereye gidiyor?**

| Şifre | Kaynağı | Yolu | Değerlendirme |
|---|---|---|---|
| Mükellefin GİB İVD kodu, parolası, şifresi | e-Mükellef sunucusu (ofis girer ya da Luca'dan aktarılır) | Sunucu → (şifreli) uzantı sayfası → çözülür → uzantı mesajı → portal formu ya da portal ucuna doğrudan | Şifre bulutta, geri çözülebilir biçimde. Bütün mükelleflerin şifresi her listede tarayıcıya iner. |
| SGK kullanıcı adı, işyeri kodu, sistem ve işyeri şifresi | Aynı | Aynı | En hassası. Dört bilgi birlikte. |
| Luca'daki GİB ve SGK şifreleri | Luca'nın şifre ekranları | Luca → uzantı (çerezle) → **e-Mükellef sunucusu, düz metin** | Bütün mükelleflerin şifreleri tek tıkla başka bir firmanın bulutuna taşınıyor. |
| e-Arşiv şifresi | e-Mükellef sunucusu | **Adres içinde base64** | Tarayıcı geçmişine ve senkronizasyona düşer. |
| e-Mükellef panel şifresi | Kullanıcı | Pratik API'ye | Saklanmıyor (eski sürümlerde saklanmış olabilir [Ç]). |

**Bulunan riskler** (statik okumaya dayanır; hiçbiri denenmedi):

1. **Alan şifrelemesi gizlemeden öteye gitmiyor.** Şifreli alanların anahtarı, aynı istekte giden erişim belirtecinin kendisinden türetiliyor (HKDF → AES-GCM). Belirteci gören herkes (vekil sunucu, günlük, uç güvenlik aracı) şifreleri de çözebilir [S, Ç].
2. **Toplu şifre taşıma (Luca → bulut).** Ofisin bütün mükelleflerinin TCKN, VKN, telefon, e-posta ve portal şifreleri tek istekle üçüncü bir firmaya yükleniyor. Luca'nın bu şifreleri başka bir amaçla sakladığı düşünülürse #931'de `gib_sifre_getir` için yazılan sözleşme, şeffaflık ve amaçla sınırlılık riskleri burada daha büyük ölçekte geçerli.
3. **Şifre uzantı mesajlarında düz metin.** Uzantı sayfası → arka plan → portal sekmesi yolunda. Gönderen denetimi yok; ama dışarıdan mesaj kabul edilmediği için risk sınırlı [S, Ç].
4. **Şifre adreste.** e-Arşiv uygulaması yolu (F5).
5. **Geniş yüzey.** `web_accessible_resources` her siteye açık. Herhangi bir site uzantının kurulu olduğunu anlayabilir, arka plan betiğini okuyabilir, uygulama sayfasını çerçeveye alabilir. Ayrıca bütün adreslerde gezinme dinleyicisi, bütün sekme adreslerini okuma ve joker devlet alan adları var.
6. **Belirteç sunucunun söylediği siteye gidiyor.** Site adresini giriş sunucusu belirliyor ve uzantı belirteci oraya gönderiyor. Giriş sunucusu ele geçirilirse belirteçler başka yere yönlendirilebilir [Ç].
7. **Luca getiricisinde izinli adres listesi yok.** Arka plan, verilen her adresi kullanıcının çereziyle çekiyor. Yalnız uzantının kendi parçaları çağırabiliyor [Ç].
8. **Sunucu hata metni HTML olarak gösteriliyor.** Uzantının CSP'si satır içi betiği engellediği için risk düşük [Ç].
9. **Uzaktan ayar.** WhatsApp seçicileri sunucudan geliyor. Çalıştırılabilir kod değil, yalnız veri; mağaza "uzaktan kod" kuralıyla çatışmaz [Ç].
10. **İzleme yok.** Üçüncü taraf analitik bulunmadı. Mesaj başına gönderim sonucu kendi sunucusuna gidiyor.

**Mağaza beyanı:** bu çalışmada açılmadı.

**KVKK [Ç, hukuki görüş değildir]:**
- Portal şifreleri mükellefin vergi ve SGK verisine erişim anahtarıdır. Bulutta geri çözülebilir biçimde tutulmaları ve toplu dağıtılmaları KVKK m.12 (veri güvenliği) açısından ağır bir yük getirir.
- Luca aktarımı, Luca'ya belirli bir amaçla verilmiş bilgiyi (şifreler dahil) başka bir veri işleyene toplu olarak aktarır. Amaçla sınırlılık (m.4) ve aydınlatma (m.10) soruları doğar. Aktarımı ofis yapsa da mükellefin haberi olmayabilir.
- WhatsApp toplu mesajı, numara ve metnin Meta altyapısından geçmesi demektir. Aynı soru #944 raporunda da var.

### 1.8 Rakip karşılaştırması

| Özellik | Pratik Modül | HAKAN bugün |
|---|---|---|
| Portallara tek tıkla giriş | 10 hedef (GİB, SGK, e-Arşiv, e-Mükellef) | Yok (planda: #937 masaüstü, #939 uzantı) |
| Captcha | Kullanıcı yazar (portalda ya da uzantı ekranında) | Kullanıcı yazar (pencerede ya da telefonda) |
| Şifrenin kaynağı | e-Mükellef bulutu (ve Luca'dan aktarım) | Ofis bilgisayarındaki kasa |
| Giriş düğmesi | A: kullanıcı; B: uzantı kendisi gönderir | Kullanıcı (karar) |
| Luca'dan mükellef aktarımı | Var (şifrelerle birlikte) | Yok |
| WhatsApp'tan gelen belgeyi panele alma | Yok | **Var** |
| WhatsApp'tan giden mesaj | Toplu metin, insansız tıklama | Yok (planda #948, yardımlı) |
| WhatsApp'ta belge gönderme | Yok | Yok (planda #948) |
| Sunucudan seçici haritası | Var (WhatsApp) | WhatsApp'ta yok; Ofis Yardımcısı için planda (#931 §2.6) |
| Ofis özeti | Kredi ve mükellef sayıları | Gelen kutusu, KDV uyarıları, belge istekleri |
| Mobilden görev, PC başında kimse yokken | Yok | Var (masaüstü) |
| İzin modeli | Sabit, joker devlet alanları, her siteye açık kaynaklar | WhatsApp: tek site + onaylı sunucu |

---

## 2. WhatsApp uzantımıza uygulanabilirlik

### 2.1 Bugünkü uzantı

`extensions/whatsapp`, MV3. `storage` ve yalnız `web.whatsapp.com` iznini kullanıyor; sunucu adresi eşleştirmede isteniyor. Eşleştirme kodu normal bir oturuma çevriliyor. Gelen görsel ve PDF'i panele alıyor ve ofis özetini gösteriyor. Mesaj metni okunmuyor.

### 2.2 Pratik Modül'ün WhatsApp yöntemi bize uyar mı?

| Yön | Pratik Modül | Bizim için |
|---|---|---|
| WhatsApp iç modüllerine erişim | Yok; yalnız sayfa öğeleri | **Uygun.** #948'deki yardımlı gönderimle aynı ilke. |
| Sohbeti açma | `web.whatsapp.com/send?phone&text` ile **her alıcı için yeni sekme** | Kullanıcının mevcut sekmesinde sohbet açmak daha az yorucu. Sekme açıp kapamak kullanıcının o anki işini böler. Bağlantı yöntemi yedek olarak kullanılabilir; metin doğru kodlanmalı (`encodeURIComponent`). |
| Gönder'e basma | **Uzantı basıyor** (düğme, olmazsa Enter) | **Uygun değil.** #948 kararı: Gönder'e kullanıcı basar. |
| Teslim denetimi | Son mesajda teslim ya da okundu işareti | **Uygun.** Kullanıcı bastıktan sonra satırı "gönderildi" yapmak için aynı fikir (kendi seçicilerimizle). |
| Seçicilerin sunucudan gelmesi | Var | **Uygun:** #948'e not. Harita yalnız veri olmalı, imzalı ve sürümlü. |
| Belge | Yok | Bizde planlı (#948). |
| Zaman sınırı | Sohbet beklemede yok | Bizde her bekleme sınırlı olmalı; QR gerekiyorsa kullanıcıya söylenmeli. |

### 2.3 Hangi özellikler hangi uzantıda?

| Özellik | Yer | Not |
|---|---|---|
| Yardımlı giden mesaj | **WhatsApp uzantısı** (#948) | Pratik'in teslim işareti denetimi fikriyle |
| Portal formu doldurma | **Ofis Yardımcısı** (#939) | Pratik WhatsApp, portal ve Luca'yı tek uzantıya koymuş; bizim #931 gerekçemiz (ayrı güven düzeyi, ayrı paket) geçerli |
| Luca'dan mükellef aktarımı (şifresiz) | **Ofis Yardımcısı** (yeni issue) | Luca izni isteğe bağlı |
| Panele şifresiz geçiş | WhatsApp uzantısı ve Ofis Yardımcısı | İleride; bugün panel bağlantıları yeni sekmede, oturum zaten açıksa sorun yok |

### 2.4 İzin modeli

Pratik Modül, #931'de kaçınmayı önerdiğimiz izin modelinin bir örneği:
- joker devlet alan adları;
- bütün adreslerde gezinme dinleyicisi;
- bütün sekmelerin adresini okuma;
- her siteye açık uzantı kaynakları.

Bizde:
- WhatsApp uzantısına yeni izin eklenmez.
- Ofis Yardımcısı'nda yalnız `optional_host_permissions` ile, alan alan, kullanıcı açar.
- Uzantı kaynakları web'e açılmaz ya da yalnız gereken dosya, yalnız gereken siteye açılır.

### 2.5 Kimlik doğrulama ve şifre kaynağı

- Pratik'in modeli: kalıcı yenileme belirteci ve her açılışta otomatik giriş. Bizim eşleştirme oturumumuz da aynı rahatlığı veriyor ve panelden kapatılabiliyor. Değişiklik gerekmez.
- Portal şifresi için Pratik'in "bulutta tut, tarayıcıya dağıt" modeli **alınmaz**. #931 §2.5: şifre masaüstü kasasından, native messaging ile, tek istek için gelir.

### 2.6 Mağaza, güncelleme, sürüm

- Pratik Modül mağazada ve sürüm başlığıyla sunucuya kendini tanıtıyor. Sunucu eski sürümü reddedebilir. Bu, bizim API'mizde de uzantılar için yararlı bir desen: eski uzantı sürümüne "güncelleyin" demek. Ayrı issue açılmadı; #940'a uyar.
- Seçici haritası sunucudan geliyor; mağaza güncellemesi beklemeden düzeltme yapılabiliyor. #931 §2.6 önerisiyle aynı. WhatsApp uzantısı için de uygulanabilir (#948'e not).

---

## 3. Masaüstü uygulamasında aynı yöntem

| Pratik'in işi | Masaüstündeki karşılığı | Değerlendirme |
|---|---|---|
| Portal formunu doldurma (yöntem A) | **#937.** Ayrı profilde pencere, kasadan şifre, kodu kullanıcı yazar. | Aynı iş, daha güvenli şifre kaynağıyla. Pratik'in hedef listesi (Vizite, İşe Giriş Çıkış, işyeri adres güncelleme, e-Arşiv) #936 haritalarına aday portal olarak eklenebilir. |
| Captcha'yı kendi ekranında gösterme (yöntem B) | **Var.** SGK akışında güvenlik kodu resmi sunucuya, kod telefonda yazılıyor. | Pratik'in yöntemi bizim telefon akışının tarayıcı içi eşi. Masaüstünde portal ucuna doğrudan form göndermek yerine pencereyi chromedp ile sürmeye devam edilmeli: portal ne görüyorsa onu görür, belgelenmemiş uca bağlanmayız. |
| Giriş formunu uzantının kendisinin göndermesi | Önerilmez | Belgelenmemiş giriş uçlarına doğrudan istek, portal değişince sessizce bozulur ve "insan basar" ilkesini zayıflatır. |
| Luca'dan mükellef listesi | Sidecar zaten Luca'da şirket listesini görüyor | Masaüstü görevi olarak da yapılabilir ("Luca'daki mükellefleri getir"). Ama kullanıcı Luca'yı kendi tarayıcısında açıkken uzantıdan yapmak daha doğal. İkisi aynı sunucu ucunu kullanır. **Şifre ekranları hiçbir yoldan okunmaz.** |
| WhatsApp toplu gönderim | Uygun değil | #944 §3 ile aynı gerekçe. |

---

## 4. Captcha (güvenlik kodu)

### 4.1 Uzantının captcha yaklaşımı [S]

- **Otomatik çözme yok.** OCR kütüphanesi, çözücü hizmet ya da resim yükleme yok.
- **Yöntem A:** Portal sayfasında kod kutusuna odaklanılıyor; kodu kullanıcı yazıyor ve formu gönderiyor.
- **Yöntem B:** Portalın kod resmi uzantı sayfasında doğrudan portaldan gösteriliyor. Kullanıcı yazıyor, büyük harfe çevriliyor. Her denemeden sonra yeni resim çekiliyor. Otomatik deneme yok.

| Portal | Yöntem | Kod alanı |
|---|---|---|
| Dijital VD | A | portal sayfasında |
| SGK Vizite | A | portal sayfasında |
| SGK İşveren Sistemi | A | portal sayfasında |
| SGK e-Bildirge (eski) | A | portal sayfasında |
| SGK işyeri adres güncelleme | A | portal sayfasında |
| GİB İVD | B | uzantı ekranında |
| SGK e-Bildirge V2 | B | uzantı ekranında |
| SGK İşe Giriş Çıkış | B | uzantı ekranında |
| e-Arşiv Portal | B | kod yok |

### 4.2 #931 ile ilişkisi

- #931 kararı: **kodu kullanıcı girer; otomatik çözme hukuk görüşü olmadan yapılmaz; resim üçüncü tarafa gitmez.** Pratik Modül bu kararla tam uyumlu bir pazar örneği. Otomatik çözmeden de hızlı giriş ürünü satılabildiğini gösteriyor.
- "Kod kutusuna otomatik odaklanma" ve "yanlış koddan sonra yeni resmi hemen getirme" bizim pencere ve telefon akışında da uygulanmalı (#937'ye not).
- Captcha resmi toplanmadı, ölçüm yapılmadı.

---

## 5. Ne kadar sağlıklı kurabiliriz? (asıl soru)

### 5.1 Web uzantısı

**Net cevap:**
- **Portal formu doldurma** (kullanıcı kodu yazar ve gönderir), Ofis Yardımcısı'nda sağlıklı kurulur (#939). Şifre bulutta değil masaüstü kasasında olmak şartıyla.
- **Luca'dan şifresiz mükellef aktarımı** sağlıklı kurulur.
- **Yardımlı WhatsApp gönderimi** sağlıklı kurulur (#948).
- Şunlar sağlıklı değildir ve yapılmamalı:
  - şifreyi bulutta tutup tarayıcıya dağıtmak;
  - şifreyi Luca'dan okuyup taşımak;
  - portal giriş formunu uzantının kendisinin göndermesi;
  - WhatsApp'ta Gönder'e uzantının basması.

| Ölçüt | Portal doldurma (#939) | Luca mükellef aktarımı (şifresiz) | Yardımlı WhatsApp (#948) |
|---|---|---|---|
| Güvenilirlik | Orta. Form alanı adları (`userid`, `j_username`, `isyeri_kod` gibi) uzun süredir sabit görünüyor; Dijital VD tek sayfa uygulaması ve daha kırılgan. | Orta. Luca tabloları sütun sırasıyla okunuyor; sütun başlığıyla okumak daha sağlam. Kırılınca aktarım önizlemede durur. | Orta. Yazı kutusu ve teslim işareti seçicileri değişebilir; sunucudan harita ile hızlı düzeltme. |
| Bakım | Portal başına küçük harita | Düşük | Düşük–orta |
| Güvenlik / KVKK | Düşük–orta (kasa + native messaging) | Düşük–orta. Ofisin kendi mükellef verisi ofisin kendi sistemine geliyor. Kullanıcı önizleyip seçer. Şifre okunmaz. | Düşük |
| Kullanıcı deneyimi | Çok iyi (kendi tarayıcısı) | Çok iyi: onlarca mükellefi elle girmek yerine tek ekran | İyi |
| Tahmini iş | #931 tahmini geçerli (iskelet + köprü + portal başına 2–3 gün) | #938 iskeleti üstüne 3–5 gün: Luca listesi okuyucu, önizleme, eşleme (VKN), sunucuda toplu oluştur/güncelle ucu | #944 tahmini geçerli |

### 5.2 Masaüstü yardımcısı

**Net cevap:**
- Pratik'in hızlı giriş hedeflerinin hepsi masaüstünde sağlıklı kurulur (#937). Altyapı hazır: kasa, ayrı profil, harita, kodu telefonda yazma.
- Portal uçlarına doğrudan form göndermek yerine pencereyi sürmek daha dayanıklı.
- Luca mükellef listesi masaüstü görevi olarak da yapılabilir. İkincil yol olarak kalmalı.

| Ölçüt | Değerlendirme |
|---|---|
| Güvenilirlik | Orta–yüksek. Harita, `SCREEN_CHANGED`, sahte sayfa testleri. |
| Bakım | Portal başına harita + test. Pratik'in listesindeki üç ek SGK portalı (Vizite, İşe Giriş Çıkış, işyeri adres güncelleme) için 2–4 gün/portal. |
| Güvenlik / KVKK | Düşük. Şifre kasada, kod kullanıcıda. |
| Tahmini iş | #931 tahmini geçerli. Ek portallar portal başına 2–4 gün. |

### 5.3 Birlikte

- Pratik'in üç işinin üçü de bizim mimarimizde karşılık buluyor:
  - portal girişi: masaüstü ve Ofis Yardımcısı;
  - WhatsApp gönderimi: WhatsApp uzantısı, yardımlı;
  - Luca aktarımı: Ofis Yardımcısı, şifresiz.
- Farkımız şifre ve son düğme. Şifre bulutta değil ofis bilgisayarında, son düğmeye insan basar.

---

## 6. Riskler

| Risk | Olasılık | Etki | Önlem |
|---|---|---|---|
| "Şifreleri Luca'dan da alalım" baskısı (rakip yapıyor) | Yüksek | Yüksek | #931 kararı; kasaya toplu giriş kolaylığı (masaüstünde CSV/elle hızlı giriş), Luca'dan yalnız şifresiz kart bilgisi |
| Kullanıcı rakipteki "tek tıkla toplu WhatsApp"ı bekler | Yüksek | Orta | Yardımlı gönderimi hızlı tut; resmî kanal yol haritası |
| Portal arayüzü değişir | Yüksek | Orta | Harita, "öğe yok" sayacı, keşif modu |
| Luca tablo düzeni değişir | Orta | Düşük | Başlıkla okuma, önizleme, kırılınca durma |
| Luca'dan mükellef aktarımında yanlış eşleme (aynı unvan, farklı VKN) | Orta | Orta | VKN/TCKN anahtar; çakışmada kullanıcı seçer; önizleme |
| Aktarılan iletişim bilgisinin izinsiz kullanımı | Düşük | Orta | Aktarılan telefon ve e-posta yalnız mükellef kartına yazılır; mesaj izni ayrı (otomasyon kuralları) |
| Uzantı belirtecinin sızması | Düşük | Yüksek | Bizde belirteç şifre anahtarı değil; şifre uzantıya hiç gelmez |

---

## 7. #931 kararıyla karşılaştırma

| #931 kararı | Pratik Modül ne gösteriyor? | Sonuç |
|---|---|---|
| Masaüstü motor ve kasa + dar izinli ayrı uzantı | Pratik her şeyi tek, geniş izinli uzantıda yapıyor; şifre bulutta. | **Değişmiyor.** Pratik'in yüzeyi, ayrı ve dar izinli paket kararının gerekçesini güçlendiriyor. |
| Captcha'yı kullanıcı girer | Pratik de kullanıcıya yazdırıyor. | **Güçleniyor.** Otomatik çözmeden de ürün olduğunu gösteriyor. |
| Giriş düğmesine kullanıcı basar | Yöntem A'da uyumlu. Yöntem B'de uzantı gönderiyor (kod insanda). | **Değişmiyor.** Yöntem B, belgelenmemiş uca bağımlılık yüzünden önerilmez. |
| Şifre yalnız masaüstü kasasında; sunucuda tutulmaz | Pratik'te şifre sunucuda, geri çözülebilir, tarayıcıya toplu iniyor. | **Değişmiyor.** Pratik bu kararın neden doğru olduğunun somut örneği (1.7 risk 1–2). |
| Luca'dan şifre okunmaz | Pratik Luca'nın şifre ekranlarını okuyup buluta taşıyor. | **Değişmiyor, güçleniyor.** Luca'dan yalnız şifresiz kart bilgisi alınır (yeni issue). |
| WhatsApp uzantısı ayrı kalır | Pratik WhatsApp'ı portal uzantısına koymuş. | **Değişmiyor.** |

**Bizde olmayan değerli özellikler:** Luca'dan mükellef kartı aktarma (şifresiz), WhatsApp seçicilerinin sunucudan gelmesi, teslim işareti denetimi, ek SGK portal hedefleri (Vizite, İşe Giriş Çıkış, işyeri adres güncelleme), uzantıdan panele şifresiz geçiş.

---

## Önerilen issue'lar

1. **#952: Ofis Yardımcısı: Luca'dan mükellef kartı içe aktarma (şifresiz)** (`area:integrations`, `type:feature`, #938'e bağlı).
   - Kullanıcının açık Luca oturumunda şirket listesinden unvan, VKN/TCKN, vergi dairesi, kuruluş ve kapanış bilgisi alınır. Şirket iletişim ekranından telefon ve e-posta alınır.
   - Önizleme ekranında kullanıcı seçer. VKN ile mevcut kartla eşlenir; çakışmada kullanıcı karar verir.
   - Luca firma numarası karta yazılır.
   - **Luca'nın GİB ve e-Bildirge şifre ekranları okunmaz.**
2. **Not: #948.** Sunucudan imzalı, sürümlü seçici haritası. Gönderimden sonra teslim işaretiyle "gönderildi" doğrulaması. Bütün beklemelerde zaman sınırı. `wa.me/send` yedeğinde metnin doğru kodlanması.
3. **Not: #937.** Kod kutusuna otomatik odaklanma, yanlış koddan sonra yeni resmi hemen getirme. Portal ucuna doğrudan form göndermek yerine pencereyi sürmek.
4. **Not: #936.** Aday portallar: SGK Vizite, İşe Giriş Çıkış (SigortaliTescil), işyeri adres güncelleme, e-Arşiv Portal.
5. **Not: #939.** Pratik'in "şifreyi bulutta tut, tarayıcıya dağıt" ve "uzantı portal formunu kendisi gönderir" yöntemleri incelendi ve reddedildi. Native messaging + kasa kararı korunur.
6. **Not: #935.** Hukuk sorularına, Luca'daki portal şifrelerinin başka yazılımlarca toplu aktarımı (rakiplerde var) ve bunun ofis açısından KVKK sonucu eklenir.
