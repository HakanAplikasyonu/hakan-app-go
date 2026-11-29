# E-Mükellef Toolbar uzantısı: analiz ve HAKAN için uygulanabilirlik (#941)

| | |
|---|---|
| Soru | E-Mükellef Toolbar Chrome uzantısı (v1.0.5) tam olarak ne yapıyor? Aynı işleri kendi yöntemlerimizle WhatsApp uzantımıza, masaüstü yardımcımıza ve "HAKAN Ofis Yardımcısı" uzantısına (#938, #939) ne kadar sağlıklı uygulayabiliriz? #931 kararını değiştiriyor mu? |
| Tarih | 2026-11-29 |
| Kaynaklar | Uzantı paketinin statik okuması. Paket Google'ın resmi güncelleme adresinden indirildi, repo dışında açıldı; hiçbir dosyası çalıştırılmadı. Pakette kaynak haritaları (source map) bulunduğu için özgün kaynak dosya adları ve geliştirici notları da okunabildi. Bizim belgelerimiz: [`rahat-aktarim-analizi.md`](rahat-aktarim-analizi.md) (#931), [`uzanti-ofistakip-whatsapp-analizi.md`](uzanti-ofistakip-whatsapp-analizi.md) (#944), [`../04-e-tebligat-takibi.md`](../04-e-tebligat-takibi.md) (#54), [`../05-dijital-vergi-dairesi-sgk.md`](../05-dijital-vergi-dairesi-sgk.md). |
| Yapılmayanlar | Uzantının sunucularına (`api.pratikyazilim.com`, ofis siteleri, `earsivfatura.emukellef.com.tr`), GİB ve SGK portallarına **hiç istek gönderilmedi**. Uzantı tarayıcıya yüklenmedi. Gerçek şifre kullanılmadı. Captcha resmi toplanmadı, çözülmedi, ölçülmedi. Mağaza sayfası ve mağazadaki gizlilik beyanı bu çalışmada açılmadı. |
| Kod kopyalama | Yok. Bu belge yalnız davranışı anlatır. Alıntılar uç adı, depolama anahtarı ve seçici adıyla sınırlıdır. Paket ve açılmış kaynak repoya girmedi. |

İşaretler: **[S]** paketin statik okumasında görüldü · **[N]** paketteki geliştirici notunda yazıyor (doğrulanmadı) · **[Ç]** çıkarım, doğrulanmadı.

## Karar (özet)

1. **Bu uzantı müşavirin değil, mükellefin aracı.** Mükellef, müşavirinin E-Mükellef yazılımında kendisi için açtığı hesapla uzantıya giriş yapıyor. Uzantı üç iş yapıyor:
   - Mükellefi kendi GİB hesabına tek tıkla sokuyor: Dijital Vergi Dairesi, e-Arşiv Portal ve E-Mükellef'in kendi e-Arşiv uygulaması.
   - Müşavirin E-Mükellef panelini (panel, e-Tebligatlar, muhasebe ücreti ödeme) şifresiz açıyor.
   - Mükellefin bağlı şirketleri arasında geçiş sağlıyor.
2. **GİB şifresi müşavir ofisinin E-Mükellef sunucusunda, geri çözülebilir biçimde duruyor [Ç].** Uzantı şifreyi her girişte sunucudan istiyor. Gelen paket, oturum belirtecinden türetilen anahtarla şifrelenmiş; uzantı paketi çözüp şifreyi elde ediyor. Belirteci ele geçiren şifreyi de çözer, yani bu şifreleme aktarımda ek bir kat sağlıyor ama sunucudaki saklamanın riskini azaltmıyor.
3. **Captcha çözmüyor.** Dijital Vergi Dairesi'nde kullanıcı kodunu ve şifreyi kutulara harf harf yazıyor, sonra güvenlik kodu kutusuna odaklanıyor. Kodu kullanıcı yazıyor, giriş düğmesine de kullanıcı basıyor. e-Arşiv Portal'da ise formu hiç kullanmıyor: portalın giriş servis ucuna şifreyi doğrudan gönderip dönen belirteçle portalı açıyor. Bu ekranda resimli kod adımı yok [S, Ç].
4. **Üç somut zayıflık var:**
   - E-Mükellef'in e-Arşiv uygulamasına GİB kodu ve şifresi adreste base64 olarak taşınıyor. Bu şifreleme değil, yalnız kodlama.
   - Panele giriş belirteci adres sorgusunda gidiyor.
   - `web_accessible_resources` bütün dosyaları bütün sitelere açıyor; her site uzantının kurulu olduğunu anlayabilir.
5. **HAKAN bu modeli kopyalamaz.** "Şifre HAKAN sunucusunda tutulmaz, kasası ofis bilgisayarı" kuralı (#931) mükellefe GİB'e "şifresiz giriş" vermeyi engelliyor. Bu bilinçli bir karar olarak kalmalı. Mükellef kendi şifresini kendi tarayıcısının parola yöneticisinde tutar.
6. **#931 kararı değişmiyor, güçleniyor.** Bu uzantı dar izinle (`storage` + birkaç alan adı) çalışabildiğini gösteriyor. Ayrıca form doldurup son adımı (kod ve giriş düğmesi) kullanıcıya bırakmak rakipte de olağan yöntem. Rahat Aktarım'ın tersine burada otomatik captcha yok.
7. **Bizde olmayan değerli işler:**
   - **e-Tebligat:** mükellefin tebligatını görmesi ve süre takibi.
   - **Müşavirlik ücreti:** mükellefin ücret bakiyesini görüp ödeme sayfasına geçmesi.
   - **Resmi portal kısayolları:** mükellef paneli ve mobilde şifresiz kısayollar.

   İlk ikisi için küçük issue taslakları aşağıda. Portal girişi #937 ve #939 ile örtüşüyor; oraya yalnız not düşülür.

### Bu uzantıya özel kısa karar özeti

| Konu | Karar |
|---|---|
| Mükellefe GİB'e "şifresiz giriş" | **Yapılmaz.** Şifre sunucuda tutulmaz. Mükellef kendi şifresini kendi tarayıcısında saklar; HAKAN yalnız doğru portal adresine kısayol verir. |
| Müşavir tarafında portal girişi | #937 (masaüstü) ve #939 (uzantı köprüsü) ile karşılanır. #937'nin hedef listesine e-Arşiv Portal eklenmesi önerilir. Servis ucuna doğrudan şifre gönderilmez; form doldurulur, düğmeye kullanıcı basar. |
| Captcha | Değişiklik yok: kullanıcı girer. Rakip de çözmüyor. |
| e-Tebligat | Faz 0 (elle kayıt + süre + hatırlatma) için issue taslağı. Otomatik sorgulama yok (`04-e-tebligat-takibi.md` kararı). |
| Müşavirlik ücreti | Mükellef panelinde bakiye görünümü; ödeme alımı ayrı karar. Araştırma issue'su taslağı. |
| Hesaplar arası geçiş | HAKAN'da var (mükellef panelinde şirket seçici). İş yok. |

---

## 1. Uzantının tam analizi

### 1.1 Paket ve izinler [S]

| Alan | Gözlem |
|---|---|
| Manifest | MV3, sürüm 1.0.5. Açıklamada, muhasebe bürolarının kullandığı e-Mükellef yazılımı için yapıldığı yazıyor. |
| Yayıncı izi | Paketteki yükleme adresi `cdn.pratikyazilim.com/emukellef/chrome-extension/…`, giriş API'si `api.pratikyazilim.com`. Geliştirici notlarında başka iç projelere (`muhasebe-app`, `pratik-modul`) gönderme var. `04-e-tebligat-takibi.md` e-Mükellef'i Zirve Bilgi Teknolojileri'ne bağlıyor; iki şirket arasındaki ilişki doğrulanmadı [Ç]. |
| İzinler | Yalnız `storage`. `tabs` izni yok (sekme açma ve sekme olayları izinsiz çalışıyor). |
| Alan izinleri | `https://*.gib.gov.tr/*`, `https://*.sgk.gov.tr/*`, `https://*.efatura.gov.tr/*`, `https://*/emukellef/*`. Sonuncusu **her alan adının `/emukellef/` yolunu** kapsıyor; her müşavir ofisinin E-Mükellef'i kendi alan adında çalıştığı için böyle [Ç]. **SGK izni kullanılmıyor**: paket içinde SGK'ya giden ya da SGK sayfasında çalışan kod yok. |
| İçerik betiği | Tek dosya, yalnız `https://dijital.gib.gov.tr/portal/login`. Çok küçük; tek işi form doldurmak. |
| Arka plan | Çok küçük hizmet çalışanı. Tek işi açılır pencereden gelen "DVD'yi aç" mesajıyla yeni sekme açmak ve sayfa yüklenince içerik betiğine kullanıcı kodu ve şifreyi göndermek. |
| Açılır pencere | Vue 2 + Bootstrap-Vue + Vuex + axios. Sayfalar: giriş (e-posta kodu adımıyla), ana ekran, çıkış, şifremi unuttum. Geliştirme sürümünde "tam ekran" düğmesi var; yayın sürümünde gizli. |
| Ayarlar sayfası | Yalnız tanıtım metni ve web adresi. Ayar yok. |
| `web_accessible_resources` | `resources: *`, `matches: *://*/*`. Paketteki **her dosya her siteden yüklenebiliyor** (bkz. 1.7). |
| CSP | Uzantı sayfaları için yalnız kendi betikleri. |
| Paket boyutu | Yaklaşık 1,1 MB; bunun büyük kısmı açılır penceredeki kütüphaneler ve stil. **Kaynak haritaları pakette** (açılır pencere için 3,5 MB); özgün kaynak kodu ve geliştirici yorumları okunabiliyor. |

### 1.2 Özellik envanteri [S]

| # | Özellik | Nerede | Ne yapıyor |
|---|---|---|---|
| E1 | **Mükellef girişi** | Açılır pencere | Vergi no, TC no ya da e-posta + şifre. "Beni hatırla" seçeneği. Şifre saklanmaz, yalnız kullanıcı adı hatırlanır. Sunucu isterse e-postaya giden **tek kullanımlık kod** adımı açılır. |
| E2 | **Şifremi unuttum** | Açılır pencere | Kullanıcı adını sunucuya gönderir. Sıfırlama bağlantısı e-postayla gider [Ç]. |
| E3 | **Ana ekran: mükellef ünvanı** | Açılır pencere | Sunucudan mükellef ünvanı, bakiye, bağlı hesaplar ve açık modüller gelir. Bakiye alınıyor ama ekranda gösterilmiyor. |
| E4 | **Hızlı giriş: Dijital Vergi Dairesi** | Açılır pencere → yeni sekme | Sunucudan GİB bilgisi istenir ve çözülür. Arka plan DVD giriş sayfasını açar. İçerik betiği kullanıcı kodu ve şifre kutularını harf harf doldurur, ardından güvenlik kodu kutusuna odaklanır. Kodu ve giriş düğmesini kullanıcı halleder. |
| E5 | **Hızlı giriş: e-Arşiv Portal** | Açılır pencere → yeni sekme | Açılır pencere GİB e-Arşiv Portal'ın giriş servis ucuna kullanıcı kodu ve şifreyi **doğrudan gönderir**. Dönen belirteçle portalı yeni sekmede, belirteç adreste olacak şekilde açar. Form ve kullanıcı adımı yok. |
| E6 | **Hızlı giriş: E-Mükellef e-Arşiv uygulaması** | Açılır pencere → yeni sekme | `earsivfatura.emukellef.com.tr/web/` adresini açar. GİB kullanıcı kodu ve şifresi JSON yapılıp base64'e çevrilir ve adresin `#` sonrası parametresine konur. |
| E7 | **E-Mükellef panelim** | Açılır pencere → yeni sekme | Ofis sitesinin mükellef giriş adresini **oturum belirteci adres sorgusunda** olacak şekilde açar. |
| E8 | **E-Tebligatlarım** | Aynı | E7'nin aynısı; panelin e-Tebligat sayfasına yönlendirir. Tebligat uzantıda gösterilmez, panelde görülür. |
| E9 | **Muhasebe ücreti öde** | Aynı | Ofiste ödeme modülü (`muhasebepos`) açıksa görünür. E7 ile panelin ödeme sayfasına yönlendirir. Ödeme uzantıda alınmaz. |
| E10 | **Hesaplar arası geçiş** | Açılır pencere | Sunucu bağlı hesapları **her biri kendi belirteciyle** birlikte gönderir. Seçilen hesabın belirteci etkin belirteç yapılır (24 saat). Geçiş başarısızsa önceki hesaba dönülür. |
| E11 | **Oturum yenileme** | Açılır pencere | Erişim belirtecinin süresi dolmadan bir dakika önce yenileme belirteciyle yenilenir. Aynı anda iki yenileme isteği gitmemesi için tek istek paylaşılır. "Beni hatırla" kapalıysa sunucu kısa ömürlü belirteç verir (erişim 30 dk, yenileme 2 saat) [N]. |
| E12 | **Sürüm göçü** | Açılış | 1.0.5'ten eski kurulumların bütün kayıtları silinir, yalnız kullanıcı adı taşınır. Geliştirici notuna göre eski sürümler şifre dahil her şeyi sayfa `localStorage`'ında tutuyordu [N]. |

### 1.3 Ağ çağrıları tablosu [S]

Giriş öncesi çağrılar sabit API adresine (`api.pratikyazilim.com`) gidiyor. Giriş yanıtı mükellefin bağlı olduğu ofis sitesinin adresini (`site`) döndürüyor; sonraki bütün çağrılar o siteye gidiyor. Gövdeler form kodlaması (`application/x-www-form-urlencoded`).

| Uç | Hedef | Gönderilen | Dönen |
|---|---|---|---|
| `POST /emukellef/extension/mukellef/giris/giris` | Sabit API | `vergi_no`, `sifre`, `remember`, gerekirse `kod` | Başarıda belirteç, yenileme belirteci, süre, ofis sitesi. Kod gerekiyorsa belirteçsiz bir ileti. |
| `POST /emukellef/extension/mukellef/sifremi_unuttum/gonder` | Sabit API | `vergi_no` | İleti |
| `POST <site>/emukellef/api/mukellef/extension/refresh_token` | Ofis sitesi | `refresh_token` | Yeni erişim ve (döner) yenileme belirteci |
| `POST <site>/emukellef/api/mukellef/extension/index` | Ofis sitesi | `Authorization` başlığı | Mükellef (ünvan), bakiye, bağlı hesaplar (her biri belirteçli), modüller |
| `POST <site>/emukellef/api/mukellef/extension/intvrg` | Ofis sitesi | `Authorization` başlığı | Mükellefin İnternet VD bilgisi: kullanıcı kodu, **şifre ve parola** (şifreli alanlar, bkz. 1.7) |
| `GET <site>/emukellef/mukellef/giris?token=…&redirect=…` | Ofis sitesi (yeni sekme) | Belirteç **adreste** | Panel oturumu |
| `POST earsivportal.efatura.gov.tr/earsiv-services/assos-login` | GİB | `assoscmd=anologin`, kullanıcı kodu, şifre (iki alanda) | Portal belirteci ya da hata iletisi |
| `GET earsivportal.efatura.gov.tr/index.jsp?token=…` | GİB (yeni sekme) | Portal belirteci adreste | Portal |
| `GET earsivfatura.emukellef.com.tr/web/#/giris?params=…` | E-Mükellef web uygulaması (yeni sekme) | GİB kodu ve şifresi base64 olarak `#` sonrasında | Uygulama (sonrası görülmedi) |
| `GET dijital.gib.gov.tr/portal/login` | GİB (yeni sekme) | — | Giriş sayfası; uzantı doldurur |

**Başlık kuralı [S]:** `Authorization` ve sürüm başlığı yalnız ofis sitesiyle **aynı kökene** giden isteklere ekleniyor. Köken, adres öneki ile değil gerçek köken karşılaştırmasıyla bulunuyor. GİB'e giden isteklerden bu başlık siliniyor. Bu doğru bir önlem.

### 1.4 Saklanan veriler [S]

| Yer | Anahtar | İçerik | Ömür |
|---|---|---|---|
| `chrome.storage.local` | `user-token` | Erişim belirteci (JWT) | Çıkışa ya da 401'e kadar |
| `chrome.storage.local` | `refresh-token` | Yenileme belirteci | Aynı |
| `chrome.storage.local` | `token-expires-at` | Bitiş zamanı | Aynı |
| `chrome.storage.local` | `site-adres` | Ofis sitesinin adresi | Kalıcı |
| `chrome.storage.local` | `vergi-no`, `remember` | Kullanıcı adı, "beni hatırla" | Kalıcı |
| `chrome.storage.local` | `app-version` | Göç denetimi için sürüm | Kalıcı |
| `chrome.storage.session` | `pending-code` | E-posta kodu beklenirken **kullanıcı adı ve şifre** | 15 dk; yalnız bellekte, tarayıcı kapanınca silinir |
| Bellek | GİB kullanıcı kodu, şifre, parola | `intvrg` yanıtından çözülen değerler | Açılır pencere kapanana kadar; arka plan ve içerik betiği mesajlarında geçici |

GİB şifresi diske yazılmıyor [S]. Belirteçler `chrome.storage.local`'da, yani diskte şifresiz duruyor. Bilgisayara erişen biri belirteçle `intvrg`'den GİB şifresini alabilir (bkz. 1.7).

### 1.5 Akış diyagramları

**Giriş ve oturum (E1, E11)** [S]

```mermaid
sequenceDiagram
    participant K as Mükellef
    participant P as Açılır pencere
    participant A as api.pratikyazilim.com
    participant O as Ofis sitesi (/emukellef/)
    K->>P: Vergi no / TC / e-posta + şifre
    P->>A: giris/giris
    alt Kod gerekiyor
        A-->>P: belirteç yok, ileti
        P->>P: kullanıcı adı + şifre → storage.session (15 dk)
        K->>P: e-postadaki kod
        P->>A: giris/giris + kod
    end
    A-->>P: belirteç, yenileme belirteci, süre, site
    P->>P: storage.local'a yaz (şifre yazılmaz)
    P->>O: index (Authorization)
    O-->>P: ünvan, bağlı hesaplar (belirteçli), modüller
    Note over P,O: Süre dolmadan 1 dk önce refresh_token<br/>401 gelirse oturum silinir, girişe dönülür
```

**Dijital Vergi Dairesi'ne giriş (E4)** [S]

```mermaid
sequenceDiagram
    participant K as Mükellef
    participant P as Açılır pencere
    participant O as Ofis sitesi
    participant B as Arka plan
    participant G as DVD sekmesi (içerik betiği)
    K->>P: "Dijital Vergi Dairesi"
    P->>O: intvrg (Authorization)
    O-->>P: kullanıcı kodu + şifreli şifre/parola
    P->>P: belirteçten anahtar türet, çöz
    P->>B: runtime mesajı (kod, şifre)
    B->>G: yeni sekme: dijital.gib.gov.tr/portal/login
    G-->>B: sekme yüklendi
    B->>G: sekme mesajı (kod, şifre)
    G->>G: 1 sn bekle; userid ve sifre kutularına harf harf yaz
    G->>G: dk (güvenlik kodu) kutusuna odaklan
    K->>G: güvenlik kodunu yazar, girişe basar
```

**e-Arşiv Portal'a giriş (E5)** [S]

```mermaid
sequenceDiagram
    participant K as Mükellef
    participant P as Açılır pencere
    participant O as Ofis sitesi
    participant E as earsivportal.efatura.gov.tr
    K->>P: "E-Arşiv Fatura Portal"
    P->>O: intvrg
    O-->>P: kullanıcı kodu + şifre (çözülür)
    P->>E: assos-login (anologin, kod, şifre)
    E-->>P: portal belirteci
    P->>E: yeni sekme: index.jsp?token=…
    Note over P,E: Form yok, kod adımı yok, kullanıcı düğmeye basmıyor
```

### 1.6 Hata ve yeniden deneme mantığı [S]

- **Ağ hatası:** Genel bir "daha sonra deneyin" iletisi. Yeniden deneme yok.
- **401:** Oturum silinir, giriş sayfasına dönülür.
- **Ana ekran verisi alınamazsa:** "Oturumunuz sonlanmış" uyarısı, 3 sn sonra çıkış.
- **Yenileme:** Yalnız 401 yanıtında oturum silinir. Ağ ya da sunucu hatasında eldeki belirteçle devam edilir. Aynı anda tek yenileme isteği gider. Bu önemli, çünkü yenileme belirteci her kullanımda değişiyor ve ikinci istek birincisini geçersiz kılar.
- **Hızlı giriş:** Bir giriş sürerken diğer düğmeler kilitli. Sunucu ya da GİB hata iletisi bildirim olarak gösteriliyor (e-Arşiv'de GİB'in kendi iletisi).
- **DVD doldurma:** Sabit 1 sn bekleme, sonra 75 ms aralıkla harf harf yazma. Kutu bulunamazsa sessizce geçiyor; hata bildirimi yok. Sekme ilk yüklendiğinde mesaj bir kez gönderiliyor; GİB sayfası o sırada başka bir adrese yönlenmişse mesaj kayboluyor, yeniden deneme yok [Ç].
- **Hesap geçişi:** Yeni hesapla ana ekran verisi alınamazsa önceki belirteç ve süre geri yükleniyor.
- **Seçiciler:** DVD'de yalnız üç ad tabanlı seçici (`input[name="userid"]`, `input[name="sifre"]`, `input[name="dk"]`). Derlenmiş stil sınıflarına bağlı değil; Rahat Aktarım'ın adım adım tıklamasından daha az kırılgan.

### 1.7 Güvenlik ve KVKK değerlendirmesi

**Şifreler nereye gidiyor?**

| Şifre | Kaynağı | Yolu | Değerlendirme |
|---|---|---|---|
| Mükellefin E-Mükellef şifresi | Mükellef yazar | Açılır pencere → sabit API | Saklanmıyor. Kod adımında 15 dk boyunca yalnız bellekte (`storage.session`). Kabul edilebilir. |
| Mükellefin GİB kullanıcı kodu, şifresi ve parolası | **Müşavir ofisinin E-Mükellef sunucusu** | Ofis sitesi → (belirteçten türetilen anahtarla şifreli) → açılır pencere → çözülür → arka plan → içerik betiği → DVD formu | Sunucu şifreyi geri çözülebilir biçimde tutuyor olmalı, çünkü her istekte farklı anahtarla şifreleyip gönderiyor [Ç]. |
| Aynı GİB bilgisi | Aynı | Açılır pencere → doğrudan GİB e-Arşiv giriş servis ucu | Form atlanıyor (bkz. risk 4). |
| Aynı GİB bilgisi | Aynı | Açılır pencere → `earsivfatura.emukellef.com.tr` adresi (`#` sonrası, base64) | Tarayıcı geçmişine ve senkronize geçmişe düz metin sayılacak biçimde yazılır (bkz. risk 1). |

**Aktarımdaki şifreleme [S]:** `intvrg` yanıtındaki şifre ve parola alanları, oturum belirtecinden HKDF-SHA256 ile türetilen anahtarla AES-256-GCM'de şifreli. Anahtarın tek girdisi belirteç olduğundan belirteci olan herkes şifreyi çözebilir. Bu katman yalnız yanıt gövdesini kaydeden ama başlığı kaydetmeyen bir ara katmana karşı korur. Sunucudaki saklamayı ve belirtecin çalınmasını ele almaz.

**Riskler**

| # | Risk | Açıklama | Düzey |
|---|---|---|---|
| 1 | GİB şifresi adreste | E6'da kod ve şifre base64 olarak adreste. `#` sonrası sunucuya gitmez ve yönlendiren başlığında görünmez. Ama tarayıcı geçmişine, Google hesabıyla senkronize geçmişe ve adres çubuğu önerilerine düşer. Base64 şifreleme değildir. | **Yüksek** |
| 2 | Oturum belirteci adres sorgusunda | E7–E9'da belirteç `?token=` ile gidiyor. Sunucu erişim kayıtlarına, tarayıcı geçmişine ve panelden dış sitelere giden yönlendiren başlığına düşebilir. Belirteç `intvrg` ile GİB şifresine eriştiği için etkisi büyük. | **Yüksek** |
| 3 | Sunucuda geri çözülebilir GİB şifresi | Ofis sitesinin ya da yayıncı altyapısının ele geçirilmesi bütün mükelleflerin GİB şifrelerini açar [Ç]. Veri sorumlusu ofis, işleyen yazılım firması olmalı; ancak bu ilişki uzantıda görünmüyor. | Yüksek |
| 4 | e-Arşiv giriş servis ucunun doğrudan kullanımı | Kullanıcı formu görmeden, düğmeye basmadan GİB'e programla giriş yapılıyor. GİB'in bu ucu üçüncü taraf kullanımına açıp açmadığı bilinmiyor. Portal kullanım koşullarıyla çatışma riski var (bkz. §4.3). | Orta–yüksek |
| 5 | Tüm dosyalar tüm sitelere açık | `web_accessible_resources: *` ile her web sitesi uzantının kurulu olup olmadığını anlayabilir. Bu, kişinin "bir müşavirin E-Mükellef müşterisi" olduğunu ifşa eder; kaynak haritaları da okunabilir. Dosyalarda şifre yok, ama parmak izi ve kod ifşası var. | Orta |
| 6 | Bağlı hesap belirteçleri toplu geliyor | `index` yanıtı bağlı her hesabın belirtecini birlikte veriyor. Bir belirteç sızarsa bütün bağlı şirketlerin GİB şifrelerine erişilebilir. | Orta |
| 7 | Belirteçler diskte şifresiz | `chrome.storage.local` diskte şifrelenmez. "Beni hatırla" açıkken belirteç ömrü varsayılan 24 saat, yenileme ile daha uzun [N, Ç]. | Orta |
| 8 | Kullanılmayan SGK izni | `*.sgk.gov.tr` izni var ama kodu yok. Gereksiz izin, ileride sessizce özellik eklenmesine zemin. Mağaza incelemesinde de sorun çıkarabilir. | Düşük |
| 9 | Eski sürümlerde şifre `localStorage`'da | Geliştirici notuna göre 1.0.5 öncesi şifre dahil her şey sayfa `localStorage`'ındaydı. 1.0.5 bunları siliyor. Güncellenmemiş kurulumlar risk taşır [N]. | Düşük (geçmiş) |

**İyi uygulamalar (örnek alınabilir) [S]:**
- Başlıklar yalnız aynı kökene gidiyor.
- Tek yenileme isteği paylaşılıyor.
- Geçici gizli veri için `storage.session` kullanılıyor.
- Sürüm göçünde eski gizli kayıtlar temizleniyor.
- Tek içerik betiği tek bir sayfada çalışıyor.
- Giriş düğmesine kullanıcı basıyor (DVD'de).

**KVKK [Ç, hukuki görüş değildir]:**
- Mükellefin GİB şifresini müşavirin yazılımında saklamak ve mükellefin bunu bir uzantıyla geri alması, amaçla sınırlılık açısından açıklanabilir: mükellef kendi hesabına giriyor.
- Ama şifrenin kimde, nasıl saklandığı ve kimlerin erişebildiği (ofis çalışanları, yazılım firması) mükellefe açıkça bildirilmeli.
- Uzantıda bu konuda bilgi yok.
- Mağaza gizlilik beyanı bu çalışmada okunmadı; yetkili bir kişinin açıp "kişisel bilgi / kimlik doğrulama bilgisi işlenir" beyanını kontrol etmesi önerilir.

### 1.8 Rakip karşılaştırması

| Özellik | E-Mükellef Toolbar | Rahat Aktarım (#931) | HAKAN bugün |
|---|---|---|---|
| Kimin aracı | Mükellef | Müşavir | Müşavir (masaüstü, uzantılar), mükellef (panel, mobil) |
| İzinler | `storage` + GİB, SGK, e-Fatura alanları + her sitenin `/emukellef/` yolu | `storage` + her site | WhatsApp uzantısı: tek site; #938: isteğe bağlı izinler |
| GİB şifresinin kaynağı | Müşavir ofisinin sunucusu | Luca iç uçları | Ofis bilgisayarındaki işletim sistemi kasası (#936, #937) |
| DVD girişi | Form doldurma, kod ve düğme kullanıcıda | Form doldurma + otomatik captcha + adım adım tıklama | Planlı (#937), kod ve düğme kullanıcıda |
| e-Arşiv Portal | Servis ucuna doğrudan giriş | Form doldurma | Yok |
| SGK | İzin var, özellik yok | e-Bildirge, İşveren | Masaüstü SGK görevi (e-Borcu Yoktur) |
| Captcha | Çözmüyor | Kendi OCR'ı | Kullanıcı girer |
| e-Tebligat | Panele bağlantı; tebligat panelde | Yok | Yok (araştırma #54, Faz 0 önerisi) |
| Müşavirlik ücreti ödeme | Panele bağlantı (modül açıksa) | Yok | Yok |
| Mükellefin çok şirketi | Bağlı hesaplar arası geçiş | — | Var (mükellef paneli şirket seçici) |
| Girişte e-posta kodu | Var (sunucu isterse) | — | Var (e-posta kodu akışı) |

---

## 2. WhatsApp uzantımıza uygulanabilirlik

`extensions/whatsapp` yalnız `web.whatsapp.com`'da gelen belgeyi panele alıyor (bkz. `rahat-aktarim-analizi.md` §2.1, `uzanti-ofistakip-whatsapp-analizi.md` §2.1).

**Bu uzantının hiçbir özelliği WhatsApp uzantısına girmez.** Portal girişi, mükellef oturumu ve e-Tebligat bağlantısı farklı güven düzeyinde işlerdir. #931'deki "ayrı uzantı" gerekçesi aynen geçerli.

WhatsApp uzantısına ve ortak koda alınabilecek **yöntemler** (kod değil, ilke):

| İlke | Bizde durum | Not |
|---|---|---|
| Başlık ve belirteç yalnız HAKAN API kökenine | Kontrol edilmeli | Ortak API istemcisinde köken karşılaştırması (önek değil). #938'de ortaklaşacak istemciye not. |
| Tek yenileme isteği paylaşımı | Kontrol edilmeli | Yenileme belirteci dönüyorsa iki paralel yenileme oturumu düşürür. |
| `web_accessible_resources` dar | Kontrol edilmeli | Yalnız gerçekten sayfaya gereken dosya, yalnız hedef site. |
| Mağaza paketinde kaynak haritası yok | Kontrol edilmeli | Derleme ayarında yayın paketinden çıkarılmalı. |

Bu maddeler küçük olduğu için ayrı issue önerilmedi; #938 (ortak istemci) ve #940 (yayın denetim listesi) notu olarak aşağıda.

## 3. Masaüstü uygulamasında aynı yöntem

| Uzantının işi | Masaüstündeki karşılığı | Not |
|---|---|---|
| DVD formunu doldurma, kod ve düğme kullanıcıda | **#937 ile örtüşür** | Aynı ilke; şifre kasadan gelir. Ad tabanlı üç seçici bu sayfanın sade olduğunu gösteriyor; #936 haritası için iyi bir başlangıç [Ç]. |
| e-Arşiv Portal girişi | **#937'ye hedef olarak eklenmeli** | Servis ucuna doğrudan şifre gönderilmez. Masaüstü portal formunu açar, kasadan doldurur, düğmeye kullanıcı basar. Belirteç adrese taşınmaz. |
| Mükellefe şifresiz GİB girişi | **Karşılığı yok, yapılmaz** | Masaüstü ofis bilgisayarında çalışır; mükellefin kendi bilgisayarında kasamız yok. Şifre sunucuya taşınmaz. |
| Panel kısayolları | Gerek yok | Masaüstü zaten HAKAN oturumuyla çalışıyor. |

## 4. Captcha (güvenlik kodu)

### 4.1 Uzantının yaptığı [S]

- **Dijital Vergi Dairesi:** Captcha çözmüyor, resmi okumuyor, hiçbir yere göndermiyor. Yalnız güvenlik kodu kutusuna (`dk`) odaklanıyor; kodu kullanıcı yazıyor, giriş düğmesine kullanıcı basıyor.
- **Harf harf yazma:** Kullanıcı kodu ve şifre kutulara 75 ms aralıkla tek tek yazılıyor ve her harfte giriş olayı tetikleniyor. Bunun amacı büyük olasılıkla sayfanın çerçeve kitaplığının değeri algılaması [Ç]. İnsan yazımı taklidi olarak da okunabilir; amacı koddan kesin anlaşılmıyor.
- **e-Arşiv Portal:** Kullanılan giriş servis ucunda resimli kod adımı görülmedi. Uzantı formu ve kod ekranını tümüyle atlıyor [S, Ç].
- **SGK:** Özellik yok.

### 4.2 Hukuki risk [Ç, hukuki görüş değildir]

- **DVD:** Kodu ve düğmeyi insan halledince risk düşük. #931'deki "kodu kullanıcı girer, düğmeye kullanıcı basar" kuralıyla aynı.
- **e-Arşiv servis ucu:** Captcha aşma değil. Ancak portalın web arayüzü yerine iç servis ucunun üçüncü taraf yazılımla, insan etkileşimi olmadan kullanılması:
  - GİB'in bu kullanıma izin verdiğine dair herkese açık bir metin bulunamadı. Bulunamaması izin anlamına gelmez.
  - Uç değişirse ya da GİB kod adımı eklerse araç sessizce bozulur.
  - Yetkisiz otomatik erişim tartışması riski var (TCK 243–245 bağlamı #935 hukuk sorularında).
- **Şifrenin üçüncü kişide saklanması:** GİB şifresi kişiye özeldir. Mükellefin şifresini müşavirin yazılım firmasının sunucusunda tutmak, sorumluluğu mükellef ve ofise yükler (`04-e-tebligat-takibi.md` §4 ile aynı değerlendirme).

### 4.3 Öneri

Değişiklik yok. Captcha'yı kullanıcı girer. Portal iç servis uçlarına doğrudan şifre gönderilmez; her portalda form doldurulur, son düğmeye kullanıcı basar. #935'teki hukuk sorularına iki madde eklenmesi önerilir (aşağıda not).

---

## 5. Ne kadar sağlıklı kurabiliriz?

### 5.1 Web uzantısı ("HAKAN Ofis Yardımcısı", #938/#939)

**Net cevap: DVD ve e-Arşiv Portal formunu müşavir tarafında, kullanıcı tıklayınca ve şifre masaüstü kasasından gelerek doldurmak sağlıklıdır (#939). Mükellefe GİB'e şifresiz giriş vermek sağlıklı değildir: şifre sunucuda saklanmadan yapılamaz ve kuralımızla çatışır.**

| Ölçüt | Değerlendirme |
|---|---|
| Güvenilirlik | DVD giriş sayfası ad tabanlı seçicilerle doldurulabiliyor; rakip üç seçiciyle yetiniyor. Kırılma olasılığı Rahat'ın adım adım tıklamasından düşük [Ç]. Yine de seçiciler sunucudan gelen haritada olmalı (#938). |
| Bakım | Düşük: portal başına birkaç seçici. |
| Güvenlik ve KVKK | Rakipteki 1, 2, 3, 5 ve 6 numaralı risklerin hiçbiri #938/#939 tasarımında yok: şifre adrese ve sunucuya gitmez, belirteç adrese konmaz, dosyalar sitelere açılmaz. |
| Kullanıcı deneyimi | Rakiple aynı: tek tık, kod kullanıcıda. |
| İş büyüklüğü | #939 tahminine ek olarak e-Arşiv Portal haritası 1–2 gün. |

### 5.2 Masaüstü yardımcısı

**Net cevap: #937'nin hedef listesine e-Arşiv Portal eklenirse rakibin müşavir tarafında işe yarayan her şeyi karşılarız. Mükellef tarafı masaüstünün işi değil.**

| Ölçüt | Değerlendirme |
|---|---|
| Güvenilirlik | Orta–yüksek (harita, keşif, sahte sayfa testi; #936). |
| Güvenlik | Kasa, ayrı profil, şifre sunucuya gitmez. |
| İş büyüklüğü | e-Arşiv Portal haritası ve sahte sayfa testi: 1–2 gün (#936/#937 içinde). |

### 5.3 Mükellef tarafı (panel ve mobil)

Rakibin asıl değeri mükellef tarafında: tek yerden GİB, e-Tebligat ve ücret ödeme. HAKAN'ın mükellef panelinde ve mobilinde bunun **şifresiz** karşılıkları sağlıklı kurulur:
- Resmi portal adreslerine kısayol (şifre kullanıcının kendi tarayıcısında).
- e-Tebligat süre takibi (Faz 0).
- Müşavirlik ücreti bakiyesi.

## 6. Riskler

| Risk | Olasılık | Etki | Önlem |
|---|---|---|---|
| Müşteri "E-Mükellef'te mükellef şifresiz GİB'e giriyordu" diye bekler | Yüksek | Orta | Panelde nedenini sade dille açıkla; kısayol ve tarayıcı parola yöneticisi önerisi |
| Şifreyi sunucuda saklama baskısı | Orta | Yüksek | #935 kararına "mükellef şifresi sunucuda tutulmaz, mükellef tarafında da" maddesi |
| e-Arşiv iç servis ucunu kullanma isteği | Orta | Orta–yüksek | Karar: kullanılmaz, form doldurulur |
| Kendi uzantımızda geniş `web_accessible_resources` ya da kaynak haritası | Düşük | Orta | #940 yayın denetim listesi |
| e-Tebligat süre hesabında yanlış varsayılan | Orta | Yüksek | Faz 0'da süre türü kullanıcı seçer, ürün varsayılan süre önermez (`04` §1) |

## 7. #931 kararıyla karşılaştırma

| #931 kararı | Bu uzantı ne gösteriyor? | Sonuç |
|---|---|---|
| Masaüstü motor ve kasa | Rakip kasayı sunucuda tutuyor; bunun riskleri (1.7 risk 2, 3, 6) somut. | **Güçleniyor** |
| Dar izinli ayrı uzantı | `storage` + birkaç alan adıyla bu işler yapılabiliyor. | **Güçleniyor** |
| Captcha'yı kullanıcı girer, düğmeye kullanıcı basar | Rakip de DVD'de böyle yapıyor. | **Güçleniyor** |
| Luca'dan şifre okunmaz | Konu dışı (Luca yok). | Değişmiyor |
| Yeni: portal iç servis uçları | e-Arşiv'de form atlanıyor. | **Ek karar önerisi:** iç servis uçlarına doğrudan şifre gönderilmez (#935'e not). |
| Yeni: mükellef tarafı | #931 yalnız müşavir tarafını ele almıştı. | **Ek karar önerisi:** mükellefe sunucu tarafında saklanan şifreyle giriş verilmez; şifresiz kısayol ve hatırlatma verilir. |

---

## Önerilen issue'lar

Issue'ları K1 açacak. Her biri tek PR. Etiketler mevcut etiket listesinden.

**1. Mükellef: e-Tebligat kaydı, süre hesabı ve hatırlatma (Faz 0)** (`area:web`, `area:mobile`, `type:feature`, `P1`)
- Kaynak: bu rapor §1.2 E8 ve `docs/04-e-tebligat-takibi.md` kararı (Faz 0).
- Kapsam:
  - Ofis ya da mükellef bir tebligatı elle ya da belge yükleyerek girer: tebliğ tarihi, kurum, konu, isteğe bağlı belge.
  - Tebliğ sayılma tarihi VUK 107/A'ya göre hesaplanır (iletim + 5 gün).
  - Cevap veya dava süresini giren kişi seçer; ürün varsayılan süre önermez.
  - Son günden önce mükellefe ve ofise bildirim gider (mevcut bildirim altyapısı).
  - Otomatik sorgulama yok, GİB'e istek yok.
  - Özellik ofis ayarından kapatılabilir.
- Bitti ölçütü:
  - Ofis panelinde ve mükellef panelinde liste ve ayrıntı var.
  - Tarih hesabı için birim testi var.
  - Hatırlatma bildirimi bir kez gider (tekrar çalıştırmada çoğalmaz).
  - e2e testi ve kılavuz paragrafı (`docs/kullanim/mukellef.md`, `ofis-calisani.md`) yazıldı.

**2. Araştırma: müşavirlik ücreti bakiyesi ve mükellefin ödeme sayfasına geçişi** (`area:web`, `type:research`, `P2`)
- Kaynak: bu rapor §1.2 E3, E9.
- Kapsam:
  - Ofisin mükelleften alacağı müşavirlik ücretinin HAKAN'da nerede tutulacağı araştırılır: cari, ayrı tablo ya da yalnız bakiye alanı.
  - Mükellef panelinde ve mobilde "bakiye" kartı tasarlanır.
  - Ödeme için iki seçenek karşılaştırılır:
    - (a) Ofisin kendi ödeme bağlantısını (bankanın sanal POS sayfası) eklemesi. HAKAN parayı tutmaz.
    - (b) Ödeme kuruluşu entegrasyonu.
  - KVKK ve 6493 (ödeme hizmetleri) açısından HAKAN'ın aracı sayılıp sayılmayacağı sorusu hukuk listesine yazılır.
- Bitti ölçütü:
  - Kısa karar notu `docs/arastirma/` altında.
  - Seçilen yol için uygulama issue taslağı yazıldı.
  - Kod yok.

**3. Mükellef paneli ve mobil: resmi portal kısayolları (şifresiz)** (`area:web`, `area:mobile`, `type:feature`, `P2`)
- Kaynak: bu rapor §1.2 E4–E6, §5.3.
- Kapsam:
  - Mükellef panelinde ve mobilde "Resmi portallar" kartı: Dijital Vergi Dairesi, e-Arşiv Portal (ve ofisin açtığı diğerleri).
  - Kartta her birinin ne işe yaradığı tek cümleyle anlatılır.
  - Bağlantı yalnız resmi adresi açar. HAKAN şifre tutmaz, doldurmaz, adrese parametre koymaz.
  - Kartta "şifrenizi tarayıcınızın parola yöneticisinde saklayabilirsiniz" bilgisi bulunur.
  - Ofis ayarından kapatılabilir.
- Bitti ölçütü:
  - Adres listesi tek bir yapılandırma dosyasında.
  - Bağlantıların adres dışı parametre taşımadığını denetleyen birim testi var.
  - e2e testi ve kılavuz paragrafı yazıldı.

**Mevcut issue'larla örtüşenler (yeni issue açılmaz, not düşülür):**

- **#935 ile örtüşür:** Karar kaydına iki madde eklenmeli:
  - (a) Portal iç servis uçlarına (ör. e-Arşiv giriş ucu) doğrudan şifre gönderilmez; form doldurulur, son düğmeye kullanıcı basar.
  - (b) Mükellefe sunucuda saklanan şifreyle portal girişi verilmez.

  Hukuk listesine de iki soru eklenmeli: üçüncü taraf yazılımın GİB iç servis ucunu kullanması ve mükellef GİB şifresinin müşavir yazılımında saklanması.
- **#936 ile örtüşür:** DVD giriş sayfasında ad tabanlı seçiciler (`userid`, `sifre`, `dk`) haritanın ilk adayı. e-Arşiv Portal giriş formu da haritaya eklenmeli.
- **#937 ile örtüşür:** Hedef listesine e-Arşiv Portal eklenmeli. Portal belirteci adrese taşınmaz.
- **#938 ile örtüşür:** Ortak API istemcisinde başlıklar yalnız HAKAN kökenine gider (köken karşılaştırması). Yenileme isteği tek istek olarak paylaşılır.
- **#939 ile örtüşür:** Şifre yalnız bellekte tutulur. Geçici durum gerekiyorsa yalnız `storage.session` kullanılır, `storage.local` kullanılmaz. Şifre hiçbir adrese parametre olarak konmaz.
- **#940 ile örtüşür:** Yayın denetim listesine eklenecekler:
  - `web_accessible_resources` dar (yalnız gereken dosya, yalnız hedef site).
  - Mağaza paketinde kaynak haritası yok.
  - Kullanılmayan alan izni yok.
