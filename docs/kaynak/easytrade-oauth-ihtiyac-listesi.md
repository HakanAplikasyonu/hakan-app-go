# Easytrade: Üçüncü Taraf Uygulama Yetkilendirme (OAuth 2) İhtiyaç Listesi

| | |
|---|---|
| Kime | Easytrade Yazılım Ekibi |
| Kimden | Şirket yönetimi |
| Konu | Üçüncü taraf uygulamaların, kullanıcı şifresi almadan Easytrade verisine erişebilmesi |
| Öncelik | **ACİL** |

Bu belge bir istek listesidir. Neye ihtiyacımız olduğunu ve her isteğin nasıl doğrulanacağını yazar. Nasıl yapılacağı tümüyle ekibin kararıdır.

---

## 1. Amaç ve kapsam

Bugün Easytrade verisine dışarıdan erişmek isteyen bir uygulama, kullanıcının e-posta ve şifresiyle giriş yapıp 30 günlük bir erişim anahtarı alıyor. Bunun dört sakıncası var:

- Kullanıcı, şifresini başka bir uygulamaya vermek zorunda kalıyor.
- Anahtar 30 günde bir düşüyor; kullanıcı yeniden şifre giriyor.
- Yetki sınırı yok: anahtarı alan uygulama, kullanıcının yapabildiği her şeyi yapabiliyor.
- Kullanıcı, tek bir uygulamanın erişimini Easytrade içinden görüp geri alamıyor.

İstediğimiz: Easytrade'de **genel bir üçüncü taraf uygulama yetkilendirme altyapısı** olsun. Mali müşavirlik yazılımları, ön muhasebe ve raporlama uygulamaları, mobil uygulamalar gibi dış uygulamalar:

- kullanıcının şifresini **hiç görmeden**,
- kullanıcının **açık onayıyla**,
- yalnız kullanıcının izin verdiği **şirket, şube ve yetkilerle**

Easytrade verisine erişebilsin. Kullanıcı bu erişimi istediği an Easytrade içinden geri alabilsin.

**Kapsam içi:** yetkilendirme, onay ekranı, yetki kapsamları, erişim ve yenileme anahtarları, iptal ve yönetim ekranları, uygulama kaydı, standart uçlar, değişiklik bildirimi, güvenlik ve kayıt, test ortamı ve geliştirici belgesi.

**Kapsam dışı:** mevcut e-posta + şifre girişinin kaldırılması. Mevcut yöntem çalışmaya devam etsin; yeni yöntem onun yanında, ona paralel çalışsın.

**Kabul ölçütleri**
- Bir dış uygulama, kullanıcının Easytrade şifresini hiçbir aşamada görmeden o kullanıcının verisine erişebiliyor.
- Mevcut e-posta + şifre girişi ve onunla alınan anahtarlar bugünkü gibi çalışıyor.

---

## 2. Yetkilendirme akışı

- Standart **OAuth 2 yetkilendirme kodu akışı** isteniyor.
- Kamuya açık istemciler (mobil ve masaüstü uygulamalar) için **PKCE zorunlu** olsun. Sunucu taraflı, gizli anahtar saklayabilen istemciler de desteklensin; onlarda da PKCE kullanılabilsin.
- Yönlendirme adresleri (redirect URI) uygulama kaydındaki adreslerle **birebir** eşleşsin. Kısmi eşleşme, joker karakter ve kayıtsız adres kabul edilmesin.
- `state` değeri istekle birlikte geri dönsün.
- Yetkilendirme kodu tek kullanımlık ve kısa ömürlü olsun (ömrü belgede yazsın). Aynı kod ikinci kez kullanılırsa o kodla verilmiş anahtarlar da iptal edilsin.
- Kullanıcı Easytrade'de oturum açmamışsa önce Easytrade'in kendi giriş ekranı (iki adımlı doğrulama varsa o da) gelsin; şifre yalnız Easytrade'in ekranına yazılsın.
- Şifreyle doğrudan anahtar veren akış (password grant) ve tarayıcıya doğrudan anahtar döndüren akış (implicit) **sunulmasın**.

**Kabul ölçütleri**
- PKCE'siz kamuya açık istemci isteği reddediliyor.
- Kayıtlı olmayan ya da birebir eşleşmeyen yönlendirme adresiyle gelen istek, kullanıcıyı o adrese yönlendirmeden reddediliyor.
- Kullanılmış yetkilendirme kodu ikinci kez kabul edilmiyor.
- Süresi dolmuş kod kabul edilmiyor.

---

## 3. Onay ekranı (Türkçe)

Kullanıcıya gösterilecek onay ekranında şunlar olsun:

- Uygulamanın **adı ve logosu**.
- İstenen yetkiler, **sade Türkçe** ile (örnek: "Satış ve alış faturalarınızı görür", "Masraflarınızı ve fiş görsellerini görür"). Teknik kapsam adı kullanıcıya gösterilmesin.
- **Hangi şirket ve hangi şube(ler)e** erişim verileceğinin seçimi.
- Erişimin kullanıcı tarafından istenildiği an "Bağlı uygulamalar" ekranından geri alınabileceği bilgisi.
- "İzin ver" ve "Reddet" düğmeleri.

Ayrıca tanımlanmasını istediğimiz durumlar:

| Durum | İstenen davranış |
|---|---|
| Tek şirketi, tek şubesi olan kullanıcı | Şirket ve şube hazır seçili gelir; kullanıcı yalnız onaylar. |
| Birden çok şirketi olan kullanıcı | Kullanıcı şirket seçer. Tek onayda bir ya da birden çok şirket seçilebilsin; her şirket için şube seçimi ayrı yapılsın. |
| Çok şubeli şirket | "Tüm şubeler" ya da tek tek şube seçilebilsin. Sonradan açılan şubenin kapsama girip girmeyeceği ekranda belirtilsin. |
| Şirkette yetkisi sınırlı kullanıcı | Kullanıcı, kendisinde olmayan bir yetkiyi uygulamaya veremesin. Hangi rolün uygulama bağlayabileceği tanımlansın. |
| Mali müşavir hesabı | Müşavir, bağlı olduğu (müşavir ilişkisi onaylanmış) şirketler için, o ilişkinin kendisine tanıdığı yetkilerle sınırlı olarak onay verebilsin. Hangi şirketlere erişim verdiğini ekranda tek tek görsün ve seçsin. |
| Müşavir–şirket ilişkisi sonradan biterse | O ilişkiye dayanarak verilmiş erişim kendiliğinden sona ersin. |
| Kullanıcı reddederse | Uygulamaya standart "erişim reddedildi" hatası dönsün; hiçbir anahtar üretilmesin. |
| Aynı uygulamaya ikinci kez onay | Kullanıcı mevcut izni ve yeni istenen farkı görsün; yalnız fark için onay istenmesi yeterli. |

**Kabul ölçütleri**
- Onay ekranı Türkçe; uygulama adı, logosu, yetkiler, şirket ve şube seçimi görünüyor.
- Kullanıcının seçmediği şirket ve şubeye ait veri, o onayla alınan anahtarla okunamıyor.
- Müşavir hesabı, ilişkisi olmayan bir şirket için onay veremiyor.
- "Reddet" hiçbir anahtar üretmiyor.

---

## 4. Yetki kapsamları (scope)

En az aşağıdaki **salt okuma** kapsamları ayrı ayrı istenebilsin ve ayrı ayrı verilebilsin:

| Kapsam (içerik) | Kapsadığı veri |
|---|---|
| Şirket ve şube bilgileri | Şirket kimlik bilgileri, şubeler |
| Faturalar | Satış faturaları, alış faturaları, entegratörden gelen ve henüz işlenmemiş gelen faturalar; liste, detay (satırlar ve vergi kırılımı dahil), PDF ve UBL |
| Perakende satışlar | Perakende satışlar, iadeler, değişimler, gün sonu oturumları |
| Masraflar | Masraf kategorileri, masraflar, fiş görseli |
| Finansal işlemler | Tahsilat ve ödemeler; kasa, banka, kart ve POS hesapları ve hareketleri; virmanlar; çek ve senetler |
| Z raporları | Z raporu verisi (ilgili uç eklendiğinde bu kapsamla açılsın) |
| Cariler | Cari listesi, bakiyeler, ekstre |
| Ürünler | Ürün ve hizmet listesi |
| Personel | Personel işlemleri ve ekstresi |
| Raporlar | KDV raporu ve benzeri özet raporlar |
| Kesintisiz erişim (`offline_access`) | Kullanıcı ekranda değilken erişimi sürdürmek için yenileme anahtarı |

- Kapsam adları, açıklamaları ve her kapsamın açtığı uçların listesi geliştirici belgesinde yazsın.
- Uygulama yalnız kendisine tanımlanmış (bkz. madde 8) kapsamları isteyebilsin.
- **Yazma kapsamları** (kayıt oluşturma, değiştirme, silme) bu aşamada istenmiyor; ileride eklenebilecek biçimde, okuma kapsamlarından **ayrı** tasarlansın. Okuma kapsamı hiçbir yazma işlemine izin vermesin.

**Kabul ölçütleri**
- Yalnız "Faturalar" kapsamı verilmiş anahtarla masraf ucu çağrılınca istek reddediliyor (bkz. madde 6).
- Salt okuma kapsamlarıyla hiçbir kayıt oluşturulamıyor, değiştirilemiyor, silinemiyor.
- `offline_access` verilmemişse yenileme anahtarı üretilmiyor.

---

## 5. Anahtarlar (token)

- **Erişim anahtarı** kısa ömürlü olsun.
- **Yenileme anahtarı** uzun ömürlü olsun ve **her kullanımda yenilensin** (rotation): her yenilemede yeni bir yenileme anahtarı verilsin, eskisi geçersiz olsun.
- Geçersiz kılınmış eski bir yenileme anahtarı yeniden kullanılırsa bu bir çalınma belirtisi sayılsın ve o onaya bağlı **bütün anahtar zinciri iptal edilsin**.
- Bir anahtarın **hangi kullanıcı, hangi uygulama, hangi şirket(ler), hangi şube(ler) ve hangi kapsamlarla** verildiği anahtar bilgisinden okunabilsin (bkz. madde 9, anahtar bilgisi ucu).
- Erişim anahtarının, yenileme anahtarının ve yetkilendirme kodunun **süreleri geliştirici belgesinde açıkça yazsın**. Yenileme anahtarının uzun süre hiç kullanılmadığında düşüp düşmediği ve süresi de yazsın.
- Aynı anda birden çok cihazdan yenileme yapıldığında (kısa aralıkla iki istek) kullanıcının erişimi yanlışlıkla düşmesin; bu durumdaki davranış belgede tanımlansın.

**Kabul ölçütleri**
- Süresi dolan erişim anahtarı `401` alıyor; yenileme anahtarıyla yeni çift alınabiliyor.
- Yenilemeden sonra eski yenileme anahtarı kabul edilmiyor.
- Eski yenileme anahtarı yeniden kullanıldığında zincirdeki güncel anahtarlar da geçersiz oluyor.
- Anahtar bilgisi; kullanıcı, uygulama, şirket, şube ve kapsamları döndürüyor.

---

## 6. Mevcut API ile uyum

- OAuth erişim anahtarı, bugün mevcut giriş anahtarıyla çalışan **`/api` uçlarının tamamında aynen** çalışsın: aynı adresler, aynı yanıt biçimi, aynı sayfalama (`page`, `per_page`, `meta`), aynı filtreler ve sıralama.
- Şirket ve şube bağlamı bugünkü gibi `X-Company-ID` ve `X-Branch-ID` başlıklarıyla verilsin. Başlıktaki şirket ya da şube, anahtarın izinli olduğu şirket ve şubeler arasında değilse istek reddedilsin.
- Kapsam dışı bir uca yapılan istek **`403`** ve **anlaşılır, sabit bir hata koduyla** dönsün (kapsam yetersiz). Yanıtta hangi kapsamın gerektiği yazsın.
- İzinli olmayan şirket ya da şube için yapılan istek de `403` ve ayrı bir hata koduyla dönsün.
- Geçersiz, süresi dolmuş ya da iptal edilmiş anahtar `401` dönsün; hata kodu üç durumu ayırt etsin.
- Mevcut hata davranışları (örneğin lisansı biten şirkette `403` ve `LICENSE_EXPIRED`) aynen korunsun.
- Dosya indirme uçları (fatura PDF ve UBL, masraf fiş görseli) OAuth anahtarıyla da çalışsın.

**Kabul ölçütleri**
- Aynı istek, mevcut giriş anahtarıyla ve yeterli kapsamlı OAuth anahtarıyla birebir aynı gövdeyi döndürüyor.
- Kapsam dışı uç `403` ve belgelenmiş hata kodunu döndürüyor; yanıtta gereken kapsam yazıyor.
- İzinli olmayan `X-Company-ID` ya da `X-Branch-ID` ile istek `403` alıyor.

---

## 7. İptal ve yönetim

- Easytrade ayarlarında bir **"Bağlı uygulamalar"** ekranı olsun. Kullanıcı burada:
  - erişim verdiği uygulamaları, verdiği tarihi, şirket ve şubeleri, kapsamları ve son kullanım zamanını görsün,
  - bir uygulamanın erişimini **tek tıkla** iptal edebilsin.
- **Şirket yöneticisi**, kendi şirketi için başka kullanıcıların (müşavir dahil) verdiği erişimleri de bu ekranda görsün ve iptal edebilsin.
- Uygulama da kendi anahtarını **iptal ucunu** çağırarak geri verebilsin (bkz. madde 9).
- İptal anında etkili olsun: iptal edilen onaya bağlı erişim ve yenileme anahtarları hemen geçersiz olsun.
- Aşağıdaki durumlarda erişimin ne olacağı **tanımlansın ve belgede yazsın**:

| Olay | Beklediğimiz davranış |
|---|---|
| Kullanıcı şifresini değiştirdi | Erişim sürsün (kullanıcı ayrıca iptal etmediyse). Farklı karar verilirse belgede yazsın. |
| Kullanıcı silindi ya da pasife alındı | O kullanıcının verdiği bütün erişimler sona ersin. |
| Kullanıcı şirketten çıkarıldı ya da rolü daraltıldı | O şirkete ait erişim sona ersin ya da yeni role göre daralsın. |
| Müşavir–şirket ilişkisi bitti | O ilişkiye dayanan erişim sona ersin. |
| Şirket lisansı bitti | Bugünkü lisans hatası dönsün; lisans yenilenince yeniden onay gerekmeden erişim sürsün. |
| Uygulama pasife alındı (madde 8) | O uygulamanın bütün anahtarları geçersiz olsun. |

**Kabul ölçütleri**
- Kullanıcı "Bağlı uygulamalar" ekranından iptal edince, uygulamanın bir sonraki isteği `401` alıyor ve yenileme de reddediliyor.
- Şirket yöneticisi, kendi şirketine verilmiş başka kullanıcı erişimini iptal edebiliyor.
- Tablodaki her olay için davranış belgede yazıyor ve yazdığı gibi çalışıyor.

---

## 8. Uygulama (istemci) kaydı

- Easytrade yöneticisinin dış uygulamaları tanımladığı bir **yönetim ekranı** olsun. Her uygulama için:
  - ad, logo, kısa açıklama, iletişim ve gizlilik metni adresi,
  - istemci türü (kamuya açık / gizli),
  - yönlendirme adresleri (birden çok),
  - **izinli kapsamlar** (uygulama yalnız bunları isteyebilir),
  - gizli anahtar üretme ve **yenileme** (yenilemede eski anahtar için kısa bir geçiş süresi tanımlanabilsin),
  - bildirim adresi ve bildirim imza anahtarı (bkz. madde 10),
  - etkin / pasif.
- Gizli anahtar yalnız üretildiği anda bir kez gösterilsin.
- **Test ortamı için ayrı istemci** tanımlanabilsin; test istemcisi canlı veriye erişemesin.
- Bir uygulamanın kaç kullanıcı ve şirket tarafından bağlandığı yönetim ekranında görülebilsin.

**Kabul ölçütleri**
- Yönetici ekrandan uygulama tanımlayabiliyor, yönlendirme adresi ve kapsam ekleyip çıkarabiliyor.
- Uygulamaya tanımlanmamış bir kapsam istenince istek reddediliyor.
- Pasife alınan uygulamanın anahtarları çalışmıyor; yeni onay ekranı açılmıyor.
- Gizli anahtar yenilenince eski anahtar (geçiş süresi sonunda) kabul edilmiyor.

---

## 9. Standart uçlar ve keşif

Aşağıdaki uçların hepsi sunulsun ve geliştirici belgesinde yer alsın:

| Uç | İstenen |
|---|---|
| Yetkilendirme | Onay ekranını başlatır. |
| Anahtar (token) | Yetkilendirme koduyla ve yenileme anahtarıyla anahtar verir. |
| İptal (revocation) | Uygulama, erişim ya da yenileme anahtarını geri verir. |
| Anahtar bilgisi (introspection) | Anahtarın geçerli olup olmadığını; kullanıcı, uygulama, şirket, şube, kapsam ve bitiş zamanını döndürür. |
| Kullanıcı bilgisi | Onay veren kullanıcının kimliğini (değişmeyen kullanıcı kimliği, ad, e-posta) ve erişim verilen şirket ve şubelerin listesini döndürür. |
| Sunucu meta verisi | `/.well-known/oauth-authorization-server` adresinde; yukarıdaki uçların adresleri, desteklenen akışlar, kapsamlar ve PKCE yöntemleri. |

Hata yanıtları OAuth 2 standardındaki hata adlarıyla dönsün.

**Kabul ölçütleri**
- Meta veri adresi, diğer bütün uçların adreslerini ve desteklenen kapsamları döndürüyor.
- İptal ucundan sonra anahtar bilgisi ucu o anahtar için "geçersiz" diyor.
- Kullanıcı bilgisi ucu, erişim verilen şirket ve şubeleri onay ekranındaki seçimle aynı döndürüyor.

---

## 10. Değişiklik bildirimi (webhook)

- Yetkilendirilmiş uygulama, erişim izni olan şirketler için **olay aboneliği** kurabilsin. En az şu olaylar:
  - fatura (satış, alış, gelen kutusu) **oluştu / değişti / silindi ya da iptal edildi**,
  - masraf oluştu / değişti / silindi,
  - finansal işlem oluştu / değişti / silindi,
  - perakende satış, iade ve gün sonu oturumu oluştu / değişti,
  - **erişim iptal edildi** (kullanıcı, şirket yöneticisi ya da sistem tarafından; nedeniyle birlikte).
- Bildirim **yalnız "değişti" desin**: olay türü, kayıt türü, kayıt kimliği, şirket ve şube kimliği, olay zamanı ve benzersiz olay kimliği. Kaydın içeriği bildirimde taşınmasın; uygulama veriyi API'den okusun.
- Uygulama yalnız kapsamının izin verdiği kayıt türleri için bildirim alsın.
- Her bildirim **imzalı** olsun (HMAC, zaman damgası imzaya dahil) ki uygulama bildirimin Easytrade'den geldiğini ve eski bir bildirimin yeniden gönderilmediğini doğrulayabilsin.
- Teslim edilemeyen bildirim için **yeniden deneme** olsun; kaç kez ve hangi aralıklarla deneneceği belgede yazsın. Aynı olay yeniden gönderildiğinde olay kimliği aynı kalsın.
- Uzun süre teslim edilemeyen abonelik için ne olacağı (askıya alma, uygulama sahibine haber) tanımlansın.
- Bildirim kaçırılsa bile uygulamanın eksiği tamamlayabilmesi için, belirli bir andan sonra değişen kayıtları veren bir **değişiklik akışı ucu** çalışır ve belgeli olsun (mevcut `sync/pull` ucunun istek parametreleri ve yanıt yapısı belgede tam yer alsın).

**Kabul ölçütleri**
- Test ortamında bir fatura oluşturulunca uygulamanın adresine imzalı bildirim geliyor; imza belgedeki yöntemle doğrulanıyor.
- Uygulamanın adresi hata dönünce bildirim belgelenen aralıklarla yeniden deneniyor ve olay kimliği değişmiyor.
- Erişim iptal edilince "erişim iptal edildi" bildirimi geliyor.
- Kapsamında olmayan kayıt türü için bildirim gelmiyor.

---

## 11. Güvenlik ve kayıt

- **Hız sınırları:** uygulama başına ve kullanıcı (ya da şirket) başına sınır olsun. Sınır aşılınca `429` ve `Retry-After` başlığı dönsün. Sınır değerleri ve kalan hakkı gösteren başlıklar belgede yazsın.
- **Denetim kaydı:** kim, hangi uygulamaya, hangi şirket ve şubeler için, hangi kapsamlarla, ne zaman izin verdi ya da iptal etti; kayıt altına alınsın. Şirket yöneticisi kendi şirketine ait kayıtları görebilsin.
- **KVKK:** onay ekranındaki metin ve verilen onayın kaydı KVKK açısından yeterli olsun (hangi veri, hangi amaçla, hangi uygulamayla paylaşılıyor). Onay metninin sürümü kayıtla birlikte saklansın.
- Anahtarlar, yetkilendirme kodları ve gizli anahtarlar sunucu günlüklerine açık metin olarak düşmesin.
- Bütün uçlar yalnız HTTPS üzerinden çalışsın.
- Anahtar, hatalı denemelere karşı korunsun: art arda geçersiz istemci kimliği / gizli anahtar denemeleri sınırlandırılsın.

**Kabul ölçütleri**
- Sınır aşıldığında `429` ve `Retry-After` dönüyor.
- Onay ve iptal işlemleri denetim kaydında, kullanıcı, uygulama, şirket, kapsam ve zaman bilgisiyle görünüyor.
- Onay kaydında onay metninin sürümü tutuluyor.

---

## 12. Test ortamı ve geliştirici belgesi

- Canlı veriden ayrı bir **test (sandbox) ortamı** olsun; içinde örnek şirket, birden çok şube, örnek faturalar, masraflar ve finansal işlemler bulunsun.
- Test ortamında en az şu hesaplar hazır olsun: tek şirketli kullanıcı, çok şirketli kullanıcı, çok şubeli şirket, mali müşavir hesabı ve ona bağlı en az iki şirket.
- **Geliştirici belgesi** (mevcut API belgesine eklenebilir) şunları içersin:
  - bütün yetkilendirme uçları, parametreleri ve örnek istek / yanıtları,
  - kapsam listesi ve her kapsamın açtığı uçlar,
  - hata kodlarının tam listesi ve anlamları,
  - anahtar süreleri, hız sınırları,
  - bildirim olayları, gövde biçimi, imza doğrulama ve yeniden deneme kuralları,
  - madde 3 ve madde 7'deki durum tablolarının kesinleşmiş hali.
- Mevcut API belgesinde bugün eksik olan şu noktalar da bu çalışmayla tamamlansın:
  - liste uçlarının yanıt şemaları (faturalar, hesap hareketleri),
  - fatura, masraf ve perakende satış listelerinde tarih filtresi anahtarları,
  - fatura satırındaki vergi kırılımının yapısı,
  - masraf ve fatura durum değerlerinin tam listesi,
  - masraf tutarının KDV dahil olup olmadığı.

**Teslimde istediklerimiz:** test ortamının adresi, test istemci kimliği ve gizli anahtarı, test kullanıcıları ve geliştirici belgesinin adresi.

**Kabul ölçütleri**
- Test ortamında, yalnız geliştirici belgesi okunarak, baştan sona bir yetkilendirme yapılıp fatura listesi çekilebiliyor.
- Belgedeki her hata kodu test ortamında üretilebiliyor.

---

## 13. Teslim ve bildirim

Çalışma bitince bize şu bilgilerin iletilmesini istiyoruz:

1. Canlı ve test ortamı için yetkilendirme sunucusu adresleri (meta veri adresi dahil).
2. Canlı ve test istemci bilgileri (istemci kimliği; gizli anahtar güvenli bir yolla).
3. Test kullanıcıları (madde 12'deki hesaplar).
4. Geliştirici belgesinin adresi.
5. Sürüm notu: bu listedeki her maddenin durumu (tamam / kısmen / sonraki sürüm) ve varsa farklı karar verilen noktalar.
6. Kesinleşen süreler: yetkilendirme kodu, erişim anahtarı, yenileme anahtarı, hız sınırları, bildirim yeniden deneme aralıkları.

Parça parça teslim bizim için uygundur. Önerdiğimiz sıra:

| Aşama | İçerik |
|---|---|
| 1 | Madde 2, 3, 4, 5, 6, 8, 9 ve test ortamı (bir uygulamanın onay alıp veri okuyabilmesi için gereken en küçük küme) |
| 2 | Madde 7 ("Bağlı uygulamalar" ekranı, iptal davranışları) ve madde 11 |
| 3 | Madde 10 (değişiklik bildirimi) ve belgedeki eksiklerin tamamlanması |

---

## Öncelik ve takvim

**Öncelik: ACİL.**

Ekipten ricamız:

- Bu listeyi inceleyip **tahmini teslim tarihini** (aşama aşama) bize bildirmesi,
- Yapılamayacak ya da farklı yapılması daha doğru olacak bir madde varsa, işe başlamadan önce bize yazması,
- Sorular için bu listeyi ileten kişiye doğrudan ulaşması.
