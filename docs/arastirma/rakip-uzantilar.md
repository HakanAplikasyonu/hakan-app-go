# Rakip uzantılar: toplu karşılaştırma ve tek yol haritası (#945)

| | |
|---|---|
| Soru | Beş rakip tarayıcı uzantısı (Rahat Aktarım, OfisTakip WhatsApp Web, Pratik Modül, E-Mükellef Toolbar, Deftral) birlikte ne gösteriyor? #931 kararı değişiyor mu? Hangi işleri hangi sırayla yapacağız? |
| Tarih | 2026-11-29 |
| Kaynaklar | Yalnız beş analiz raporu: [`rahat-aktarim-analizi.md`](rahat-aktarim-analizi.md) (#931), [`uzanti-ofistakip-whatsapp-analizi.md`](uzanti-ofistakip-whatsapp-analizi.md) (#944), [`uzanti-pratik-modul-analizi.md`](uzanti-pratik-modul-analizi.md) (#942), [`uzanti-emukellef-analizi.md`](uzanti-emukellef-analizi.md) (#941), [`uzanti-deftral-analizi.md`](uzanti-deftral-analizi.md) (#943). İlgili issue'lar: #935–#940, #948, #949, #952, #955–#958. |
| Yapılmayanlar | Bu birleştirme için hiçbir rakip sunucusuna, Luca'ya ya da devlet portalına istek gönderilmedi. Yeni paket indirilmedi. Rakip kodu, metni ya da simgesi kopyalanmadı. |
| Karar sayfası | [`rakip-uzantilar-karar.html`](rakip-uzantilar-karar.html) |

Raporlardaki **[Ç]** (çıkarım) işaretli bulgular burada da çıkarım olarak kalır. Hukuki değerlendirmeler görüş değildir.

## Kısa özet

1. **#931'in mimarisi korunur.** Masaüstü yardımcısı motor ve şifre kasası olarak kalır. Luca ve portallar için ayrı, dar izinli "HAKAN Ofis Yardımcısı" uzantısı yapılır. WhatsApp uzantısı ayrı kalır. Dört yeni raporun dördü de bu kararı güçlendiriyor.
2. **Son adım insanda.** Güvenlik kodunu (captcha) kullanıcı yazar. Portal girişinde, WhatsApp'ta "Gönder"de ve Luca'da "Faturaları Gönder"de son düğmeye kullanıcı basar. Beş rakipten yalnız Rahat Aktarım captcha'yı otomatik çözüyor; ötekiler çözmüyor ya da captcha'ya hiç dokunmuyor.
3. **Şifre yalnız ofis bilgisayarındaki kasada durur.** Luca'dan okunmaz, HAKAN sunucusunda tutulmaz. Yeni bulgularla iki madde eklenir:
   - Portal iç servis uçlarına (ör. e-Arşiv giriş ucu) doğrudan şifre gönderilmez; form doldurulur.
   - Mükellefe, sunucuda saklanan şifreyle "şifresiz GİB girişi" verilmez.
4. **Sıra değişir, mimari değişmez.** #931 "önce masaüstü portal girişi, sonra uzantı" diyordu. Yeni bulgular şifre ve captcha gerektirmeyen, değeri yüksek işler gösterdi: Luca QR Fatura aktarımı (#958), yardımlı WhatsApp gönderimi (#948), Luca'dan şifresiz mükellef kartı (#952), e-Tebligat süre takibi (#955). Bunlar hukuk yanıtını beklemeden öne alınır. Portal girişi (#936, #937, #939) hukuk sorularıyla (#935) birlikte ilerler.
5. **Rakiplerden en değerli üç fikir:** Luca'nın kendi QR Fatura ekranına satır besleme (Deftral), panelden WhatsApp'a mesaj ve belge gönderme (OfisTakip), Luca'dan mükellef listesini tek ekranda alma (Pratik Modül; biz şifresiz yaparız).

---

## 1. Özellik × uzantı matrisi

Kısaltmalar: **RA** Rahat Aktarım · **OT** OfisTakip WhatsApp Web · **PM** Pratik Modül · **EM** E-Mükellef Toolbar · **DF** Deftral.

| Özellik | RA | OT | PM | EM | DF | HAKAN bugün | HAKAN planlanan |
|---|---|---|---|---|---|---|---|
| Kimin aracı | Müşavir | Müşavir ofisi | Müşavir (e-Mükellef kullanıcısı) | Mükellef | Müşavir | Müşavir (masaüstü, uzantı, panel), mükellef (panel, mobil) | Aynı |
| Luca'da kısayol / üst menü | Var (portal menüsü) | Yok | Yok | Yok | Yok | Yok | #938 |
| Luca'da faturayı satırdan gösterme | Var (rakip sunucusundan) | Yok | Yok | Yok | Yok | Yok (fatura HAKAN panelinde) | #938 ("HAKAN'da aç") |
| Luca'ya fatura / fiş aktarımı | Sunucudan, Luca şifresi bulutta | Yok | Yok | Yok | **QR Fatura ekranına satır besleme**, kullanıcı gönderir; e-Arşiv için fiş Excel'i | Masaüstünden Excel Veri Aktarımı + Fiş Kes (#917), fiş Excel'i | #958 (QR Fatura, önce uzantı, sonra masaüstü) |
| Luca'dan firma / mükellef bilgisi | Seçili şirket ve dönem kimliği | VKN ↔ firma eşleme (ekrandan) | **Bütün mükellefler**, iletişim dahil | — | Luca cari listesi (Excel'den) | Yok | #938 (VKN eşleme), #952 (şifresiz kart aktarımı) |
| Luca'dan şifre okuma | **Var** (iç uçlardan GİB ve SGK) | Yok | **Var** (şifre ekranlarından, buluta toplu) | — | Yok | Yok | **Yapılmaz** |
| TÜRMOB kontör bakiyesi | Yok | Var (Luca ekranından) | Yok | Yok | Yok | Yok | #949 |
| Portal girişi | 11 hedef (GİB, SGK, entegratör) | Yok | 10 hedef (GİB, SGK, e-Arşiv) | DVD, e-Arşiv Portal, kendi e-Arşiv uygulaması | Yok | Yalnız SGK e-Borcu Yoktur görevi | #936, #937 (masaüstü), #939 (uzantı) |
| Giriş düğmesine kim basar | Kullanıcı (DVD'de sonraki adımlara uzantı tıklar) | — | A yönteminde kullanıcı; B'de uzantı forma doğrudan gönderir | DVD'de kullanıcı; e-Arşiv'de servis ucuna doğrudan | — | Kullanıcı | Kullanıcı |
| Captcha davranışı | **Otomatik** (kendi sunucusunda OCR) | Yok | Kullanıcı yazar (portalda ya da uzantı ekranında) | Kullanıcı yazar (DVD); e-Arşiv'de kod adımı yok | Yok (QR ekranı kod istemiyor [Ç]; Excel yolunda kullanıcı) | Kullanıcı (pencerede ya da telefonda) | Kullanıcı |
| Şifre kaynağı | Luca iç uçları + rakip sunucusu | Şifre yok | e-Mükellef sunucusu (+ Luca'dan aktarım) | Müşavir ofisinin e-Mükellef sunucusu | Şifre yok | Ofis bilgisayarındaki işletim sistemi kasası | Aynı (uzantıya native messaging ile tek seferlik) |
| Şifre saklama | Tarayıcı deposunda düz metin; SGK V2'de **süresiz** | — | Sunucuda geri çözülebilir; tarayıcıya toplu iner | Sunucuda geri çözülebilir [Ç]; e-Arşiv uygulamasına adreste base64 | — | Kasa, yalnız bellek | Aynı; uzantıda yalnız bellek |
| İzin genişliği | **Bütün siteler** | WhatsApp + kendi sitesi + bütün yerel adresler; Luca isteğe bağlı | Joker GİB/SGK/e-Fatura + Luca + WhatsApp; `tabs`, `webNavigation`; kaynaklar her siteye açık | `storage` + joker devlet alanları + her sitenin `/emukellef/` yolu; kaynaklar her siteye açık | Luca + `file://` + kendi sunucusu; entegratör siteleri çalışırken tek tek | WhatsApp: tek site + onaylı sunucu | Ofis Yardımcısı: yalnız isteğe bağlı, alan alan, kullanıcı açar |
| Yerel köprü | Yok (geliştirici modunda yerel adres) | **Sabit portlarda HTTP ajanı** | Yok | Yok | Yok | Yok | Native messaging (#939), port yok |
| Sunucu bağımlılığı | Rakip API'si (fatura, şifre, OCR) | Yerel ajan + kendi paneli | Pratik API + müşteri başına e-Mükellef sitesi | Pratik API + ofis sitesi | Kendi sunucusu + yurt dışı yapay zekâ | HAKAN sunucusu | HAKAN sunucusu |
| WhatsApp'tan gelen belge | Ayrı ürün (herkese açık kaynakta) | Yok | Yok | Yok | Yok | **Var** | Var |
| WhatsApp'a giden mesaj / belge | Yok | **Var**, insansız, iç modül kütüphanesiyle; belge dahil | Var, insansız tıklama; yalnız metin | Yok | Yok | Yok | #948 (yardımlı, Gönder'e kullanıcı basar) |
| e-Fatura / e-Arşiv okuma (PDF, QR, UBL) | Faturayı rakip sunucusu verir | Yok | Yok | Yok | **Var** (tarayıcıda QR, sunucuda kural + yapay zekâ) | Entegratör API'leri, UBL, OCR, QR | Önerilen issue B (PDF içi UBL ve QR, sunucuda) |
| e-Tebligat | Yok | Yok | Yok | Panele bağlantı | Yok | Yok (araştırma #54) | #955 (Faz 0: elle kayıt, süre, hatırlatma) |
| Mükellef paneli | Yok | Yok | Yok | Panel kısayolu, bağlı şirketler arası geçiş | Yok | **Var** (şirket seçici, mobil) | #957 (resmi portal kısayolları, şifresiz) |
| Müşavirlik ücreti ödeme | Yok | Yok | Yok | Ödeme sayfasına bağlantı (modül açıksa) | Yok | Yok | #956 (araştırma) |
| Mobilden görev, PC başında kimse yokken | Yok | Ajan kuyruğu (yalnız WhatsApp) | Yok | Yok | Yok | **Var** (masaüstü) | Var |
| Seçicilerin sunucudan güncellenmesi | Yok | Yok | Var (WhatsApp) | Yok | Yok | Masaüstünde harita dosyası | #938 ve #948 (imzalı, sürümlü harita) |
| İş modeli (raporlarda görülebildiği kadar) | API anahtarlı servis; Luca aktarımı sunucuda | OfisTakip panelinin parçası | e-Mükellef lisans modülleri, e-posta ve SMS kredisi, mükellef sınırı | e-Mükellef kullanan ofisin mükelleflerine | Hesap, aylık fatura kotası, yapay zekâ havuzu, misafir hesap | — | — |

Fiyatlar raporlarda yok. Rahat Aktarım dışındaki mağaza sayfaları bu çalışmalarda açılmadı.

---

## 2. Güvenlik ve KVKK riskleri

| Uzantı | Başlıca riskler | KVKK notu | Genel düzey |
|---|---|---|---|
| **Rahat Aktarım** | Bütün siteler izni. Luca iç uçlarından şifre okuma. Şifrenin sayfa içi mesajla hedefsiz taşınması; dinleyici kaynak denetlemiyor. SGK şifreleri süresiz, düz metin. Şifreler konsola yazılıyor. Fatura HTML'i Luca kökeninde açılıyor [Ç]. Captcha resmi rakip sunucusuna gidiyor; yanlış kod art arda gönderilebilir. | Amaçla sınırlılık (Luca'ya verilen şifre başka yazılımca okunuyor); veri güvenliği (düz metin, süresiz). | **Yüksek** |
| **OfisTakip** | Kullanılan kütüphane bütün WhatsApp sohbetlerine erişebilir [Ç]. İnsansız gönderim WhatsApp şartlarıyla çatışır; numara kapatılabilir. Yerel ajan uzantıyı gizli olmayan bir kimlikle tanıyor; başka program bağlanabilir [Ç]. Her yerel adrese içerik betiği. | Mali belge (tahakkuk) Meta altyapısından geçer; "kim gönderdi" bulanıklaşır. | **Orta–yüksek** |
| **Pratik Modül** | Alan şifrelemesi anahtarı belirteçten türetiliyor; fiilen gizleme. Luca'daki bütün GİB ve SGK şifrelerini buluta toplu taşıma. e-Arşiv şifresi adreste. Uzantı kaynakları her siteye açık; geniş `tabs` ve gezinme dinleyicisi. Uzantı portal giriş formunu kendisi gönderiyor (B yöntemi). | Bütün mükelleflerin TCKN, VKN, iletişim ve şifreleri üçüncü bir firmaya; amaçla sınırlılık ve aydınlatma soruları. | **Yüksek** |
| **E-Mükellef Toolbar** | GİB şifresi adreste base64. Oturum belirteci adres sorgusunda; bu belirteç GİB şifresine erişiyor. Sunucuda geri çözülebilir şifre [Ç]. e-Arşiv iç servis ucuna insansız giriş. Bütün dosyalar bütün sitelere açık; kaynak haritası pakette. Kullanılmayan SGK izni. | Mükellef şifresinin kimde ve kimlerin erişiminde olduğu mükellefe açıkça söylenmeli; uzantıda bilgi yok. | **Yüksek** |
| **Deftral** | Fatura içeriğinin tamamı (metin, görüntü, UBL, Excel) yurt dışı sunucuya ve yapay zekâ sağlayıcılarına gidiyor. Her tıklama hesaba bağlı kaydediliyor. Düzeltme ve geri bildirimde VKN ve tutar maskesiz. Uzantı sayfaları her HTTPS adresine bağlanabiliyor. Luca QR ekranını yazılımla beslemenin sözleşmeye uygunluğu belirsiz. | Yurt dışına aktarım için açık rıza alınıyor, ama müşavirin mükellefleri adına verdiği rızanın kapsamı tartışmalı. | **Orta** |
| **HAKAN (planlanan)** | Portal arayüzü değişince seçici kırılır. Native messaging kurulum sorunları. Luca QR ekranının değişmesi. | Şifre sunucuya gitmez; captcha resmi 5 dk, günlüğe yazılmaz; WhatsApp mesajı insan onayıyla. Meta altyapısı sorusu WhatsApp kanalında bizde de var. | **Düşük–orta** |

**Rakiplerden alınacak iyi uygulamalar (kendi kodumuzla):**
- Luca iznini isteğe bağlı isteme ve özellik kapatılınca geri bırakma (OfisTakip).
- Gönderen numara kilidi; belirsiz gönderimi otomatik tekrarlamama; tek seferlik iş kimliği (OfisTakip).
- Başlık ve belirteci yalnız aynı kökene gönderme; tek yenileme isteğini paylaşma; geçici gizli veri için yalnız `storage.session` (E-Mükellef).
- Site iznini çalışırken, yalnız o köken için isteme; yayınlanmış uzantıya sonradan sabit izin eklememe (Deftral).
- "Aktarıldı" bilgisini Luca'nın kendi "başarılı" sonucuna bağlama (Deftral).
- WhatsApp seçicilerini sunucudan veri olarak güncelleme; gönderimden sonra teslim işaretini denetleme (Pratik Modül).

---

## 3. HAKAN'ın yapmayacakları

| Yapılmaz | Görüldüğü rakip | Yerine |
|---|---|---|
| Bütün siteler izni, joker devlet alanları, her siteye açık uzantı kaynakları | RA, PM, EM | Yalnız isteğe bağlı, alan alan izin; kaynaklar web'e açılmaz |
| Luca'dan şifre okumak (iç uçlar ya da şifre ekranları) | RA, PM | Şifreyi kullanıcı bir kez kasaya girer |
| Portal şifresini sunucuda tutmak, tarayıcıya dağıtmak | PM, EM | Şifre yalnız ofis bilgisayarındaki kasada |
| Mükellefe sunucudaki şifreyle "şifresiz GİB girişi" | EM | Mükellef panelinde şifresiz resmi portal kısayolu (#957) |
| Şifreyi adrese, konsola, sayfa içi mesaja ya da kalıcı tarayıcı deposuna yazmak | RA, PM, EM | Yalnız bellek; gerekiyorsa `storage.session` |
| Belirteci adres sorgusuna koymak | EM | Başlıkta, yalnız HAKAN kökenine |
| Captcha'yı otomatik çözmek, resmi üçüncü tarafa ya da yapay zekâya göndermek | RA | Kodu kullanıcı yazar (sayfada ya da telefonda) |
| Portal iç servis uçlarına doğrudan şifre ya da form göndermek | PM, EM | Portal formu doldurulur, düğmeye kullanıcı basar |
| WhatsApp iç modül kütüphanesi; insansız, arka planda ya da zamanlanmış gönderim | OT, PM | Yardımlı gönderim (#948); arka plan gönderimi yalnız resmî kanalla |
| Sabit portlarda dinleyen yerel HTTP ajanı | OT | Native messaging (#939) |
| Fatura içeriğini yurt dışı yapay zekâya göndermek; uzantıda fatura okumak | DF | Fatura HAKAN'da UBL'den gelir |
| Fatura HTML'ini Luca kökeninde açmak | RA | Fatura HAKAN panelinde açılır |
| Mağaza paketinde kaynak haritası, kullanılmayan izin | PM, EM | #940 yayın denetim listesi |

---

## 4. #931 kararı: ne değişti?

| #931 maddesi | Yeni bulgu | Sonuç |
|---|---|---|
| Masaüstü motor ve kasa + dar izinli ayrı uzantı | OT ve DF dar izinle çalışıyor; PM ve EM geniş izinli tek uzantının risklerini gösteriyor. | **Güçlendi** |
| Captcha'yı kullanıcı girer | PM ve EM de kullanıcıya yazdırıyor; OT ve DF'de captcha yok. Otomatik çözmeden de ürün satılabiliyor. | **Güçlendi** |
| Son düğmeye insan basar | Aynı ilke WhatsApp "Gönder"ine ve Luca "Faturaları Gönder"ine genişler. | **Genişledi** |
| Şifre Luca'dan okunmaz, sunucuda tutulmaz | PM ve EM bulut modelinin somut riskleri. | **Güçlendi**; iki ek madde (iç servis ucu yok, mükellefe sunucudaki şifreyle giriş yok) |
| Native messaging, yerel port yok | OT'nin port tabanlı ajanının zayıflıkları görüldü. | **Güçlendi** |
| Önce masaüstü, sonra uzantı | Şifresiz ve captcha'sız Luca işleri (#958, #952, #949) ve WhatsApp gönderimi (#948) ortaya çıktı. | **Sıra değişti:** Ofis Yardımcısı iskeleti (#938) öne alınır; portal girişi #935 ile birlikte ilerler |

---

## 5. Tek sıralı yol haritası

Tahminler tek geliştirici içindir ve kaynak raporlardan alınmıştır. "(tahmin)" yazanlar raporlarda yoktu, burada kabaca verildi. "Paralel" yazan işler başka bir işçiyle aynı anda yürüyebilir (en çok iki işçi).

| Sıra | Aşama | Issue | İş | Tahmini süre | Not |
|---|---|---|---|---|---|
| 1 | 0. Hemen | #935 | Karar kaydı ve hukuk soruları | 2–3 gün (tahmin) | Beş raporun eklerini birleştirir (aşağıda) |
| 2 | 1. Şifresiz temel | #938 | Ofis Yardımcısı iskeleti: eşleştirme, isteğe bağlı Luca izni, sunucudan harita, "HAKAN'da aç", VKN ↔ mükellef eşleme | ~2,5 hafta | OT, EM ve DF notları burada birleşir |
| 3 | 1. Şifresiz temel | #948 | WhatsApp yardımlı gönderim | ~2–2,5 hafta | Paralel; #938'e bağlı değil |
| 4 | 1. Şifresiz temel | #955 | e-Tebligat Faz 0 (P1) | ~1–1,5 hafta (tahmin) | Paralel; web ve mobil |
| 5 | 2. Luca değeri | #958 | Luca QR Fatura aktarımı (uzantı) | ~2 hafta | #938'den sonra; masaüstü ikinci yolu ayrı PR, +3–4 gün |
| 6 | 2. Portal altyapısı | #936 | Masaüstü harita ve keşif: DVD, SGK, e-Arşiv Portal | ~1 hafta (+1–2 gün e-Arşiv) | Paralel; yalnız okuyan keşif |
| 7 | 2. Portal altyapısı | #937 | Masaüstü "Portala gir": DVD, SGK, e-Arşiv Portal | ~1–1,5 hafta | #935 yanıtı gelmeden yayına açılmaz |
| 8 | 3. Luca tamamlayıcıları | #952 | Luca'dan şifresiz mükellef kartı aktarımı | 3–5 gün | #938'den sonra |
| 9 | 3. Luca tamamlayıcıları | #949 | TÜRMOB kontör bakiyesi | 3–4 gün (+1–2 gün masaüstü) | #938'den sonra |
| 10 | 3. Mükellef tarafı | #957 | Mükellef paneli ve mobilde resmi portal kısayolları (şifresiz) | 3–4 gün (tahmin) | Paralel |
| 11 | 4. Uzantıda portal | #939 | Uzantı ↔ masaüstü köprüsü ve portal formu doldurma | ~1–1,5 hafta + portal başına 2–3 gün | #935 ve #937'den sonra |
| 12 | 4. Yayın | #940 | Mağaza yayını, yayın denetim listesi ve kırılma izleme | ~1 hafta | Ofis Yardımcısı'nın ilk yayını #958'den sonra yapılabilir |
| 13 | 5. Sonra | #956 | Müşavirlik ücreti araştırması (P2) | 2–3 gün (tahmin) | Kod yok |

Kaba toplam: tek hatta yaklaşık 15–18 hafta; iki işçiyle paralel hatlarla yaklaşık 9–11 hafta.

### Çakışanların birleştirilmesi (mevcut issue'lara eklenecek notlar)

- **#935:** karar kaydına iki madde: portal iç servis uçlarına şifre gönderilmez; mükellefe sunucudaki şifreyle giriş verilmez. Hukuk listesine: WhatsApp şartları ve otomatik gönderim; WhatsApp ile mali belge gönderiminde yurt dışına aktarım; GİB iç servis ucunun üçüncü taraf yazılımca kullanımı; mükellef GİB şifresinin müşavir yazılımında saklanması; Luca'daki portal şifrelerinin başka yazılımlarca toplu aktarımı; Luca QR Fatura ekranını yazılımla beslemenin sözleşmeye uygunluğu; fatura içeriğini yurt dışı yapay zekâya gönderen modelin KVKK karşılaştırması.
- **#936:** DVD için ad tabanlı seçiciler ilk aday. e-Arşiv Portal giriş formu haritaya eklenir.
- **#937:** hedeflere e-Arşiv Portal eklenir; portal belirteci adrese taşınmaz. Kod kutusuna otomatik odaklanma, yanlış koddan sonra yeni resmi hemen getirme. Portal ucuna form göndermek yerine pencere sürülür.
- **#938:** Luca'daki seçili firma ekranından VKN ↔ mükellef eşleme ve Luca firma numarasının karta yazılması. İzin kapatılınca geri bırakılır. Bütün site izinleri baştan isteğe bağlı. Betik yalnız gereken çerçeveye konur. Ortak API istemcisinde başlıklar yalnız HAKAN kökenine; tek yenileme isteği. "Luca'ya aktar (QR Fatura)" kısayolu.
- **#939:** port yerine native messaging kararı korunur. Şifre yalnız bellekte; geçici durum gerekiyorsa yalnız `storage.session`. Şifre hiçbir adrese parametre olarak konmaz. Bulut modeli ve uzantının formu kendisinin göndermesi reddedildi.
- **#940:** yayın denetim listesi: `web_accessible_resources` dar; pakette kaynak haritası yok; kullanılmayan izin yok; yayından sonra sabit izin eklenmez. İsteğe bağlı: uzantı sürümünü API'ye bildirir, eski sürüme "güncelleyin" denir.
- **#948:** sunucudan imzalı ve sürümlü seçici haritası; teslim işaretiyle "gönderildi" doğrulaması; bütün beklemelerde zaman sınırı; bağlantı yedeğinde metnin doğru kodlanması.

---

## Önerilen issue'lar

Taslaktır; açılmadı. Açılıp açılmayacağına koordinatör karar verir.

**A. Araştırma: otomasyon kurallarında WhatsApp kanalı için resmî kanal (WhatsApp Business Platform)** (`type:research`, `area:integrations`)
- Kaynak: `uzanti-ofistakip-whatsapp-analizi.md` §2.2-C, §5.3.
- Kapsam: işletme doğrulaması, şablon onayı, konuşma başına ücret, ofis numarasının taşınması ya da ayrı numara; yurt dışına aktarım ve aydınlatma metni; otomasyon kurallarındaki "yakında" kanalın açılış koşulları.
- Bitti: kısa karar notu `docs/arastirma/` altında; uygulama issue taslağı. Kod yok.

**B. Sunucu: fatura PDF'inde gömülü UBL XML'i ve GİB karekodunu okuma** (`type:feature`, `area:integrations`)
- Kaynak: `uzanti-deftral-analizi.md` §2.2, Önerilen issue'lar 4.
- Kapsam: WhatsApp, e-posta ya da yükleme ile gelen PDF'te gömülü UBL varsa esas alınır; yoksa GİB karekodu okunur; entegratörlerin bozuk karekod biçimlerine toleranslı ayrıştırıcı; kaynak önceliği (UBL > program > OCR) korunur. Dış yapay zekâ yok.
- Bitti: örnek dosyalarla birim testleri (sahte veri); mevcut OCR maskeleme kuralları değişmez.

**C. Masaüstü: ek SGK portal haritaları (Vizite, İşe Giriş Çıkış, işyeri adres güncelleme)** (`type:feature`, `area:desktop`)
- Kaynak: `uzanti-pratik-modul-analizi.md` §3, §5.2.
- Kapsam: #936 ve #937 deseniyle portal başına harita, sahte sayfa testi ve "Portala gir" hedefi; kod kullanıcıda, düğme kullanıcıda.
- Bağımlı: #937. Tahmin: portal başına 2–4 gün.
- Bitti: her portal için sahte sayfa testi; harita `placeholder=true` ile başlar.
