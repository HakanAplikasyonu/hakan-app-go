# OfisTakip WhatsApp Web uzantısı: analiz ve HAKAN için uygulanabilirlik (#944)

| | |
|---|---|
| Soru | OfisTakip WhatsApp Web Chrome uzantısı (v1.0.2) tam olarak ne yapıyor? Aynı işleri kendi yöntemlerimizle WhatsApp uzantımıza, masaüstü yardımcımıza ve "HAKAN Ofis Yardımcısı" uzantısına (#938, #939) ne kadar sağlıklı uygulayabiliriz? #931 kararını değiştiriyor mu? |
| Tarih | 2026-11-29 |
| Kaynaklar | Uzantı paketinin statik okuması. Paket Oğuz'un onayıyla Google'ın resmi güncelleme adresinden indirildi ve repo dışında açıldı; hiçbir dosyası çalıştırılmadı. Paketin içindeki geliştirici notu (README) ve üçüncü taraf kütüphane notu. Bizim kodumuz: `extensions/whatsapp`, `backend/internal/modules/automation`, `desktop/sidecar/helper`. Önceki rapor: [`rahat-aktarim-analizi.md`](rahat-aktarim-analizi.md) (#931). |
| Yapılmayanlar | `ofistakip.com.tr`'ye, uzantının yerel ajanına, WhatsApp'a ve Luca'ya **hiç istek gönderilmedi**. Uzantı tarayıcıya yüklenmedi. Gerçek şifre ya da gerçek numara kullanılmadı. Mağaza sayfası ve mağazadaki gizlilik beyanı bu çalışmada açılmadı. |
| Kod kopyalama | Yok. Bu belge yalnız davranışı anlatır. Alıntılar uç adı, depolama anahtarı ve seçici adıyla sınırlıdır. Paket ve açılmış kaynak repoya girmedi. |

İşaretler: **[S]** paketin statik okumasında görüldü · **[R]** paketin kendi README'sinde yazıyor (doğrulanmadı) · **[Ç]** çıkarım, doğrulanmadı.

## Karar (özet)

1. **Bu uzantı bir portal yardımcısı değil, bir giden mesaj kanalı.** Ofisin web panelinden mükellefe WhatsApp mesajı ve belge (tahakkuk PDF'i dahil) gönderiyor. Gönderimi kullanıcının açık WhatsApp Web sekmesinden, kullanıcının hesabıyla yapıyor. Kuyruk, ofis bilgisayarında çalışan bir yerel ajandan geliyor. Ek olarak Luca ekranında görünen VKN ile Luca firma numarasını ofis kaydına eşliyor ve TÜRMOB e-Belge kontör bakiyesini okuyor. Şifre, captcha ya da portal girişi yok.
2. **Bizde eksik olan tam olarak bu kanal.** HAKAN'ın otomasyon kurallarında WhatsApp kanalı "yakında" diye kapalı (`backend/internal/modules/automation/rules.go`). Uzantımız bugün yalnız gelen belgeyi panele alıyor.
3. **Yöntemi birebir alınmamalı.** OfisTakip, WhatsApp'ın iç modüllerine erişen açık kaynak bir kütüphaneyi (WPPConnect WA-JS) sayfaya yüklüyor ve mesajları kullanıcı dokunmadan, arka planda gönderiyor. Bu yöntemin üç sorunu var:
   - WhatsApp'ın kullanım şartlarıyla çatışıyor ve hesabın kapatılması riskini taşıyor.
   - Kütüphane bütün sohbetlere erişebiliyor. Bu, "mesaj metni okunmaz" sözümüzle çelişir.
   - Mağaza onayı da garanti değil.
4. **Önerilen yol iki aşamalı:**
   - **Bugün: "yardımlı gönderim".** Panelde onaylanan mesaj ya da belge uzantıda sıraya girer. Uzantı ilgili sohbeti açar, metni ve dosyayı hazırlar. **Gönder'e kullanıcı basar.** Bu, #931'deki "son düğmeye insan basar" ilkesiyle aynıdır.
   - **İleride: resmi kanal.** Otomasyon kurallarının WhatsApp kanalı WhatsApp Business Platform (Cloud API) ile sunucudan açılır.
5. **Luca VKN eşleştirmesi ve kontör takibi değerli.** Bunlar WhatsApp uzantısına değil, "HAKAN Ofis Yardımcısı"na (#938) girer.
6. **#931 kararı değişmiyor, güçleniyor.** OfisTakip Luca iznini isteğe bağlı istiyor ve özellik kapatılınca izni geri bırakıyor; bu tam #931'deki izin modeli. Yerel köprü olarak sabit portlarda dinleyen bir HTTP ajanı kullanıyor; bunun zayıflıkları, #939'da native messaging'i seçmenin doğru olduğunu gösteriyor.

### Bu uzantıya özel kısa karar özeti

| Konu | Karar |
|---|---|
| Giden WhatsApp mesajı / belge | **Alınır, yöntem değişir:** yardımlı gönderim (kullanıcı basar). Arka planda gönderim yok. #948. |
| WA-JS benzeri iç modül kütüphanesi | **Alınmaz.** Yalnız bugünkü gibi aktif sohbet kimliği okunur. |
| Gönderim güvenlik desenleri | **Alınır (kendi kodumuzla):** gönderen numara denetimi, tek seferlik iş kimliği, sonucu belirsiz gönderimde otomatik tekrar yok. |
| Resmi kanal (Cloud API) | Otomasyon kurallarının WhatsApp kanalı için **ayrı karar ve iş**. |
| Luca VKN ile firma eşleştirme | **Alınır:** #938'e not. |
| TÜRMOB kontör bakiyesi | **Alınır:** #949 (#938'e bağlı). |
| Yerel HTTP ajanı | **Alınmaz:** #939'daki native messaging kararı korunur. |
| Captcha | Konu dışı; uzantıda yok. |

---

## 1. Uzantının tam analizi

### 1.1 Paket ve izinler [S]

| Alan | Gözlem |
|---|---|
| Manifest | MV3, sürüm 1.0.2, en düşük Chrome 102. Açıklama iki iş söylüyor: WhatsApp Web ile belge gönderme ve Luca'daki firma/kontör bilgisini aktarma. |
| İzinler | `storage`, `scripting`. `tabs` yok; sekme adreslerini yalnız alan izni verilen sitelerde görüyor. |
| Sabit alan izinleri | `web.whatsapp.com`, `ofistakip.com.tr` ve `www.`, ayrıca `localhost` ve `127.0.0.1` (http ve https, **her port**). |
| İsteğe bağlı alan izni | Yalnız `auygs.luca.com.tr`. Kullanıcı açılır pencerede Luca takibini açınca isteniyor, kapatınca geri bırakılıyor. |
| İçerik betikleri | (1) WhatsApp Web'de 10 sn'de bir arka planı uyandıran çok küçük bir betik. (2) OfisTakip sitesinde ve yerel adreslerde panel köprüsü. (3) Luca betiği manifestte yok. İzin verilince `chrome.scripting.registerContentScripts` ile yalnız `/Luca/*` adreslerine, bütün çerçevelerde kaydediliyor. |
| Arka plan | Hizmet çalışanı. Gönderim döngüsü bir dosyada, Luca gözlemi ayrı bir dosyada. |
| Açılır pencere | Bağlantı durumu, bağlı WhatsApp numarası, birden çok WhatsApp sekmesi varsa sekme seçimi. Luca bölümünde takibi açma/kapama, "bu ofisi kullan", son görülen firma ve kontör. |
| Üçüncü taraf kod | `vendor/wppconnect-wa.js`: WPPConnect WA-JS 4.6.1 (Apache-2.0, ~520 KB). Pakete gömülü, CDN'den indirilmiyor. Sürümü ve özeti README'de yazılı [R]. |
| Paket boyutu | ~176 KB sıkıştırılmış. Kendi kodu küçültülmemiş ve okunaklı, toplam ~70 KB. Kaynak haritası gerekmedi. |

### 1.2 Özellik envanteri [S]

| # | Özellik | Tetiklendiği yer | Ne yapıyor |
|---|---|---|---|
| F1 | **Panelden WhatsApp'a gönderim** | Ofis panelinde "Tarayıcıdaki WhatsApp Web" kanalı seçilmiş bir firma kuyruğu [R] | Yerel ajan görevi verir. Uzantı görevi açık WhatsApp sekmesinde yürütür: numarayı WhatsApp'ta doğrular, metni ya da belgeleri gönderir, WhatsApp'ın sunucu onayını bekler, sonucu ajana bildirir. Kullanıcı hiçbir şeye basmaz. |
| F2 | **Belge gönderimi** | F1 görevi | Görev başına en çok 10 belge ve toplam 20 MiB. Belgeler "belge" türünde gidiyor. Metin varsa ilk belgenin açıklamasına ekleniyor. Belge yoksa düz metin gönderiliyor. |
| F3 | **Gönderen numara kilidi** | Her mesaj ve belgeden önce | Görevde beklenen gönderen numarası var. WhatsApp'ta açık hesap bu numara değilse gönderim durur. Hesap değişince kuyruk "yeniden eşleştir" der. |
| F4 | **Bağlantı durumu** | Açılır pencere ve panel köprüsü | WhatsApp yüklü mü, oturum açık mı, çevrimiçi mi, bağlı numara ne, ajan bulundu mu, firma kuyruğu bağlı mı. |
| F5 | **Sekme seçimi** | Açılır pencere | Birden çok WhatsApp Web sekmesi varsa kullanıcı birini seçer. Gönderim sürerken değiştirilemez. |
| F6 | **Panel köprüsü** | OfisTakip sayfası | Panel, uzantı kurulu mu ve bağlantı durumu ne diye sorabilir. **Panel uzantıya gönderim emri veremez**; görev yalnız yerel ajandan gelir. |
| F7 | **Analitiği kapatma** | WhatsApp sekmesi | WA-JS'nin varsayılan Google Analytics davranışını kütüphane yüklenmeden kapatıyor ve her gönderimden önce kapalı olduğunu doğruluyor. Doğrulanamazsa sekmenin yenilenmesini istiyor. |
| F8 | **Luca firma eşleştirme** | Luca'da firma seçilip "Seçili Müşteri ve Dönem Bilgileri" görününce | Ekrandaki 10 haneli Vergi No, firma kodu ve Luca firma numarası okunur. Açık OfisTakip sekmesi üzerinden sunucuya gönderilir. Sunucu VKN'si eşleşen tek yetkili mükellefin kartına Luca firma numarasını yazar. VKN tarayıcıda saklanmaz. |
| F9 | **TÜRMOB kontör takibi** | Luca satış faturaları entegrasyonundaki "TÜRMOB'dan Getir" penceresi | Penceredeki "Kalan kontör sayısı" okunur ve firmayla birlikte OfisTakip'e kaydedilir. Aynı firma için daha eski bir gözlem gönderilmez. Açılır pencere açılınca etkin Luca sekmesi yeniden taranır. |
| F10 | **Ofis seçimi** | Açılır pencere, "Bu ofisi kullan" | Aynı profilde birden çok OfisTakip ofisi ya da kullanıcısı açıksa Luca gözlemlerinin hangisine yazılacağını kullanıcı seçer. |

### 1.3 Ağ çağrıları tablosu [S]

**Yerel ajan (OfisTakip Agent).** Adres `http://127.0.0.1` ve sırayla denenen sabit portlar: 7629, 7631, 7643, 7687, 7817. Her istekte uzantının kendi kimliği bir başlıkta (`X-OfisTakip-Extension`) gidiyor. Çerez gönderilmiyor.

| Uç | Ne zaman | Gönderilen | Dönen |
|---|---|---|---|
| `POST /api/whatsapp-web/extension/connect` | Belirteç yoksa ya da süresi dolmak üzereyse; port başına 1,2 sn | istemci kimliği (rastgele UUID), sekme hazır mı, bağlı numara | kısa ömürlü belirteç ve ömrü (varsayılan 1 saat) |
| `POST …/poll` | WhatsApp sekmesi açıkken her 10 sn; 15 sn zaman aşımı | istemci kimliği, belirteç, sekme hazır mı, bağlı numara | `job` ya da boş. Görev: iş kimliği, beklenen gönderen, alıcı numarası (`90…`), metin, dosyalar (ad, tür, base64, açıklama) |
| `POST …/result` | Görev bitince ya da sonucu kesinleşince | iş kimliği, durum (`sent` / `failed` / `unknown`), mesaj, onaylanan gönderim sayısı, WhatsApp mesaj kimlikleri | — |
| `POST …/status` | Her döngünün sonunda | istemci kimliği, belirteç, sekme durumu, numara | bağlantı durumu, firma kuyruğu bağlı mı, kiracı kimliği |

**OfisTakip sunucusu.** Uzantı bu sunucuya kendisi istek atmıyor. İsteği açık OfisTakip sekmesindeki içerik betiği, sayfanın kendi kökeninden ve kullanıcının çereziyle atıyor. Böylece CSRF anahtarı sekmeden dışarı çıkmıyor.

| Uç | Gönderilen | Dönen |
|---|---|---|
| `GET /api/turmob/luca-gozlem/baglam` | çerez | bağlam anahtarı (ofis + kullanıcı), CSRF anahtarı, ofis adı |
| `POST /api/turmob/luca-gozlem` | firma kodu, Luca firma no, kontör, gözlem zamanı, bağlam anahtarı | başarı ve sabit bir mesaj |
| `POST /api/turmob/luca-gozlem/firma-eslestir` | firma kodu, Luca firma no, VKN, gözlem zamanı, bağlam anahtarı | başarı, eşleşen OfisTakip firma kodu |

**WhatsApp.** Uzantı WhatsApp'a ağ isteği atmıyor. Numara doğrulama ve gönderim WA-JS üzerinden, WhatsApp'ın kendi bağlantısıyla yapılıyor. Kullanılan işlevler: kişi var mı, metin gönder, dosya gönder. İki seçenek açık: onayı bekle; sohbeti okundu yapma.

**Luca.** Ağ isteği yok, yalnız ekran okuma.

**Uzantının kendi analitiği ya da uzaktan kodu yok** [S]. WA-JS, WhatsApp'ın modül yükleyicisini kullandığı için WhatsApp'ın kendi uzak parçalarını yükleyebiliyor [R].

### 1.4 Saklanan veriler [S]

| Yer | Anahtar | İçerik |
|---|---|---|
| `chrome.storage.local` | `clientId` | Rastgele istemci kimliği |
| | `selectedTabId` | Seçilen WhatsApp sekmesi |
| | `lucaKontorEnabled` | Luca takibi açık mı |
| | `lucaOffice` | Seçilen ofisin kökeni ve bağlam anahtarı |
| `chrome.storage.session` (tarayıcı kapanınca silinir) | `agentUrl`, `extensionToken`, `tokenExpiresAt` | Ajan adresi ve belirteci. **Sayfaya verilmiyor.** |
| | `pendingJob` | Sürmekte olan görevin kimliği, sekmesi, ilerlemesi, sonucu. Gönderimden **önce** yazılıyor. |
| | `webStatus` | Son bağlantı durumu |
| | `lucaBinding`, `lucaConnection`, `lucaLast`, `lucaCompany`, `lucaMatches`, `lucaReadState` | Luca bağlantısı, son kontör gözlemi (firma kodu, sayı, zaman), son firma eşleştirme sonucu, okuma durumu |
| WhatsApp sayfası (MAIN dünyası) | `window.__ofistakipWhatsAppJobs` | Görevlerin durumu, sayısı, mesaj kimlikleri. Belge içeriği burada tutulmuyor. |
| | `window.WPP`, `window.WPPConfig` | Yüklenen kütüphane ve ayarı |

Şifre, VKN ya da mesaj içeriği kalıcı depoya yazılmıyor. Belge içeriği yalnız görev sürerken sayfa belleğinde duruyor.

### 1.5 Akış diyagramları

**F1–F3: panelden WhatsApp'a gönderim**

```mermaid
sequenceDiagram
    participant P as OfisTakip paneli / sunucu kuyruğu
    participant A as Yerel ajan (127.0.0.1)
    participant C as İçerik betiği (WhatsApp sekmesi)
    participant B as Uzantı arka planı
    participant W as WhatsApp sayfası (WA-JS)
    P->>A: Firma kuyruğundaki iş (ajan sunucudan çeker) [R]
    loop her 10 sn
        C->>B: uyan
        B->>W: Oturum açık mı, çevrimiçi mi, numara ne?
        B->>A: connect (gerekirse) + poll
    end
    A-->>B: görev (alıcı, metin, belgeler, beklenen gönderen)
    B->>B: pendingJob'u kaydet (yeniden gönderimi önler)
    B->>W: Görevi sayfada başlat
    W->>W: Gönderen numara = beklenen mi?
    W->>W: Alıcı WhatsApp'ta var mı?
    W->>W: Metin / belgeleri sırayla gönder, her biri için onay ≥ 1 bekle (90 sn)
    B->>W: Sonraki döngüde iş durumunu oku
    B->>A: result (sent / failed / unknown + mesaj kimlikleri)
    A->>P: Sonuç [R]
```

**F8–F9: Luca'dan OfisTakip'e firma ve kontör**

```mermaid
sequenceDiagram
    participant L as Luca sekmesi (içerik betiği, bütün çerçeveler)
    participant B as Uzantı arka planı
    participant O as OfisTakip sekmesi (köprü betiği)
    participant S as OfisTakip sunucusu
    L->>L: Pencere başlığından firma kodu, açılır listeden Luca firma no
    L->>L: "Vergi No" ya da "Kalan kontör sayısı" etiketini gör
    L->>B: Gözlem (firma, VKN ya da kontör, zaman)
    B->>B: 5 dk'dan eski mi? Aynı firmanın daha yeni kaydı var mı?
    B->>O: Kaydet isteği (bağlam anahtarıyla)
    O->>S: GET baglam (çerez) → CSRF anahtarı
    O->>S: POST luca-gozlem ya da firma-eslestir
    S-->>O: sonuç
    O-->>B: yalnız bilinen mesajlar geçer, sunucu hatası ham aktarılmaz
```

### 1.6 Hata ve yeniden deneme mantığı [S]

- **Belirsiz gönderim tekrarlanmaz.** Gönderim başladıktan sonra hata çıkarsa sonuç `unknown` olur. Kalan belgeler durdurulur, otomatik tekrar yapılmaz. Kullanıcıya "tekrar göndermeden önce konuşmayı kontrol edin" denir.
- **Gönderim başlamadan hata:** sonuç `failed` olur. Nedenler: numara geçersiz, alıcı WhatsApp'ta yok, oturum kapalı, dosya bozuk ya da çok büyük.
- **Yeniden başlamaya karşı koruma:** görev, gönderimden önce oturum deposuna yazılır. Hizmet çalışanı uyuyup uyansa da aynı görev yeniden başlatılmaz. Sekme kapanır ya da yenilenirse sonuç `unknown` olur.
- **Tek görev:** sayfada aynı anda yalnız bir görev çalışır. İkinci görev "başka gönderim sürüyor" diye reddedilir.
- **Zaman aşımları:** alıcı doğrulama 30 sn, her mesaj ya da belge için onay 90 sn, ajan bağlantısı 1,2 sn (port başına), yoklama 15 sn, Luca kaydı 10 sn.
- **Ajan yeniden başlarsa:** sonuç bildirimi 404 alırsa yerel kayıt silinir, mesaj yeniden gönderilmez.
- **Belirteç:** 401, 403, zaman aşımı ya da ağ hatasında belirteç silinir ve bir sonraki döngüde yeniden alınır.
- **Luca:** POST'un sonucu belirsizse tekrar gönderilmez. OfisTakip sekmesi kaybolursa ofis yeniden aranır. 5 dakikadan eski gözlem atılır.

### 1.7 Güvenlik ve KVKK değerlendirmesi

**İyi uygulamalar** (bizim de benimsememiz gerekenler):

1. Panel köprüsü yalnız durum sorar. Gönderim emri yalnız yerel ajandan, belirteçle gelir. Herhangi bir web sayfası mesaj gönderemez.
2. Her mesajdan önce gönderen numara denetlenir. Yanlış hesaptan gönderim engellenir.
3. Başarı ancak WhatsApp'ın sunucu onayı ve mesaj kimliği gelince kaydedilir. Belirsiz sonuç tekrar edilmez, böylece çift gönderim olmaz.
4. Gizli mod sekmeleri dışarıda bırakılır.
5. Luca izni isteğe bağlıdır ve kapatınca geri bırakılır. VKN saklanmaz.
6. CSRF anahtarı panel sekmesinde kalır. Sunucunun ham hata metinleri kullanıcıya aktarılmaz.

**Riskler** (statik okumaya dayanır; hiçbiri denenmedi):

1. **WA-JS bütün WhatsApp'a erişir.** Kütüphane WhatsApp'ın iç modüllerini açar. Uzantı yalnız kişi doğrulama ve gönderim yapıyor, ama aynı kütüphane bütün sohbetleri, mesajları ve kişileri okuyabilir. Bir güncellemede bu yetki kullanılabilir; kullanıcı bunu göremez [Ç].
2. **WhatsApp kullanım şartları.** WhatsApp, yetkisiz otomatik ya da toplu mesajlaşmayı ve resmî olmayan istemcileri yasaklıyor. Kullanıcı dokunmadan, kuyruktan, zamanlanmış gönderim bu tanıma girebilir. Hesap kısıtlanırsa ya da kapatılırsa ofisin mükelleflerle konuştuğu numara gider [Ç, hukuki görüş değildir]. README de bunun resmî Cloud API olmadığını ve mağaza onayını garanti etmediğini yazıyor [R].
3. **Yerel ajanın kimlik denetimi zayıf.** Ajan uzantıyı bir başlıktaki uzantı kimliğinden tanıyor. Bu kimlik gizli değil; bilgisayardaki herhangi bir program aynı başlıkla bağlanıp belirteç alabilir. Ajanın kaynağı (köken) ayrıca denetleyip denetlemediği görülemedi [Ç]. Sabit portlar da başka programlarla çakışabilir.
4. **Yerel adreslerde geniş içerik betiği.** Panel köprüsü her `localhost` ve `127.0.0.1` sayfasına, her portta yükleniyor. Asıl iş için sayfada OfisTakip işareti aranıyor. Ama "kurulu mu, sürümü ne" sorusuna her yerel sayfa yanıt alabiliyor. Geliştirici bilgisayarlarında küçük bir bilgi sızıntısı [S, Ç].
5. **Görev durumu sayfa belleğinde.** İş durumu ve mesaj kimlikleri WhatsApp sayfasının kendi dünyasında, genel bir değişkende tutuluyor. Sayfadaki her betik görebilir. İçerik (numara, metin, belge) bu değişkende yok [S].
6. **Belgeler yerel ajandan base64 olarak geliyor.** Tahakkuk PDF'i gibi mali veriler sunucu → ajan → uzantı → WhatsApp yolunu izliyor. Ajan ile uzantı arası şifresiz yerel HTTP. Yerel olduğu için düşük risk, ama araya giren bir yerel program okuyabilir [Ç].

**Mağaza beyanı:** Mağaza sayfası bu çalışmada açılmadı. README'ye göre 1.0.1 sürümü Chrome Web Mağazası'nda yayında; Edge mağazasında yok [R].

**KVKK [Ç, hukuki görüş değildir]:**
- Alıcı numarası, mesaj metni ve tahakkuk PDF'leri kişisel ve mali veridir. WhatsApp üzerinden gönderim, verinin Meta altyapısından geçmesi demektir. Bu, uzantı yönteminden bağımsız olarak her WhatsApp kanalında (Cloud API dahil) yurt dışına aktarım ve aydınlatma sorusunu doğurur. Bizde de aynı soru geçerli.
- Kullanıcı dokunmadan gönderimde "kim gönderdi" sorusu bulanıklaşır. Ofis çalışanının hesabından, çalışan görmeden mesaj gider. Denetim izi ofis panelinde tutulmalıdır.

### 1.8 Rakip karşılaştırması

| Özellik | OfisTakip | HAKAN bugün |
|---|---|---|
| WhatsApp'tan gelen belgeyi panele alma | Yok | **Var** (gider, Z raporu, belge, yabancı fatura düğmeleri) |
| Panelden WhatsApp'a mesaj / belge gönderme | **Var** (kuyruk, zamanlanmış, tahakkuk PDF) | Yok (otomasyonda WhatsApp kanalı "yakında") |
| Gönderimde kullanıcı onayı | Yok (arka planda) | — |
| Gönderen numara kilidi | Var | — |
| WhatsApp iç modüllerine erişim | Tam kütüphane (WA-JS) | Yalnız aktif sohbetin kimliği ve adı |
| Çalışmak için gereken | Açık WhatsApp sekmesi + yerel ajan + aynı profil | Açık WhatsApp sekmesi |
| Ofis özeti (rozet, KDV uyarıları, belge istekleri) | Yok | **Var** |
| Sohbet ↔ mükellef eşleme | Telefon numarasıyla, sunucuda [R] | Telefon önerisi + elle seçim + hatırlama |
| Luca firma ↔ mükellef eşleme (VKN) | **Var** | Yok (#938 planında) |
| TÜRMOB kontör bakiyesi | **Var** | Yok |
| İzinler | WhatsApp + kendi sitesi + bütün yerel adresler; Luca isteğe bağlı | WhatsApp; sunucu adresi eşleştirmede isteğe bağlı |
| Dağıtım | Chrome Web Mağazası [R] | Panelden zip; mağaza hazırlığı sürüyor |
| Portal girişi, şifre, captcha | Yok | Masaüstünde (SGK, Luca) |

---

## 2. WhatsApp uzantımıza uygulanabilirlik

### 2.1 Bugünkü uzantı

`extensions/whatsapp`, MV3. İzinler:
- `storage` ve yalnız `https://web.whatsapp.com/*`.
- Sunucu adresi eşleştirmede `optional_host_permissions` ile isteniyor.

Kimlik:
- Panelde tek kullanımlık kod alınır, `POST /v1/auth/whatsapp/pair` ile normal bir oturuma çevrilir.

Ne yapıyor:
- Gelen görsel ya da PDF'in altına kaydet düğmeleri koyuyor.
- Ofis özetini gösteriyor.
- Mesaj metni okunmuyor. MAIN dünyasından yalnız aktif sohbetin kimliği ve adı okunuyor (`src/chat.ts`).

### 2.2 Giden gönderim: hangi yöntem?

| Seçenek | Nasıl | Artı | Eksi |
|---|---|---|---|
| (A) Arka planda gönderim (OfisTakip yöntemi) | WhatsApp iç modülleriyle, kullanıcı dokunmadan | Tam otomatik, zamanlanabilir | WhatsApp şartlarıyla çatışma, hesap kapatılma riski. Bütün sohbetlere erişen kütüphane. "Mesaj metni okunmaz" sözüyle çelişki. Mağaza riski. |
| (B) **Yardımlı gönderim** | Uzantı sohbeti açar, metni yazı kutusuna koyar, belgeyi ekler; **Gönder'e kullanıcı basar** | İnsan son kararı verir. İç modül kütüphanesi gerekmez. Bugünkü izinler yeter. | Her mesaj bir tıklama ister. Toplu gönderimde yavaş. Yazı kutusu ve ek seçicileri kırılabilir. |
| (C) WhatsApp Business Platform (Cloud API) | Sunucudan, ofisin onaylı işletme numarasıyla, şablon mesajlarla | Resmî, arka planda ve zamanlanmış gönderim serbest, teslim raporu var | Meta işletme doğrulaması. Şablon onayı. Konuşma başına ücret. Ofisin numarası WhatsApp uygulamasından Cloud API'ye taşınır ya da ayrı numara gerekir. |
| (D) `wa.me` bağlantısı | Panelde "WhatsApp'ta aç" bağlantısı | Sıfır risk, uzantısız | Yalnız metin; belge eklenemez. |

**Öneri:**
- **Uzantıda (B).** Panelde "WhatsApp ile gönder" denen mesaj ve belgeler bir "gönderilecekler" listesine girer.
- WhatsApp Web açıkken uzantı listeyi gösterir. Kullanıcı bir satıra basınca sohbet açılır, metin ve belge hazır gelir. Kullanıcı kontrol edip Gönder'e basar.
- Uzantı WhatsApp'ın göndermeyi tamamladığını görünce satırı "gönderildi" yapar.
- **Otomasyon kurallarındaki WhatsApp kanalı için (C)** ayrıca değerlendirilir. Arka planda gönderim yalnız resmî kanalla yapılır.
- **(A) yapılmaz.**

**OfisTakip'ten kendi kodumuzla alınacak desenler** (kod değil, kural):
- Her satırın tek seferlik bir kimliği olur. Aynı satır iki kez "gönderildi" sayılmaz.
- Panelde seçilen gönderen numara ile WhatsApp'ta açık hesap farklıysa uyarı verilir.
- Gönderimin sonucu belirsizse satır otomatik yeniden denenmez; "konuşmayı kontrol edin" denir.
- Bir satırda en çok birkaç belge olur ve toplam boyut sınırlanır.
- Gizli mod sekmesinde çalışılmaz.

### 2.3 Hangi özellikler hangi uzantıda?

| Özellik | Yer | Not |
|---|---|---|
| Yardımlı giden gönderim | **WhatsApp uzantısı** | Aynı site, aynı izin, aynı oturum. |
| Gönderen numara kilidi | **WhatsApp uzantısı** | Bağlı numara MAIN dünyasından okunur. Bugünkü sohbet kimliği okuyucusunun genişletilmesidir; mesaj okumaz. |
| Luca VKN ↔ mükellef eşleme | **Ofis Yardımcısı (#938)** | OfisTakip bunu WhatsApp uzantısına koymuş, ama izni isteğe bağlı ve varsayılan kapalı. Bizim #931 gerekçemiz (farklı güven düzeyleri ayrı paket) geçerli. |
| TÜRMOB kontör bakiyesi | **Ofis Yardımcısı (#938'e bağlı yeni issue)** | Luca ekranından salt okuma. |

### 2.4 İzin modeli

- Yardımlı gönderim için **yeni izin gerekmez**: `storage` ve `web.whatsapp.com` yeter. Sohbet açma ve yazı kutusu doldurma içerik betiğinden yapılır. `scripting` gerekmez.
- Belgeyi eklemek için dosya, kullanıcının tıklamasıyla yazı kutusuna bırakılır ya da yapıştırılır. WhatsApp'ın iç modülü çağrılmaz.
- OfisTakip'teki gibi her yerel adrese içerik betiği koymayız. Bizim köprümüz HAKAN API'si üzerinden.

### 2.5 Kimlik doğrulama ve gönderilecekler listesi

- Bugünkü eşleştirme oturumu yeter. Yerel ajan gerekmez.
- Gönderilecekler HAKAN sunucusunda ofis kapsamlı bir liste olarak tutulur. Uzantı bu listeyi oturumla çeker ve her satırın sonucunu geri yazar.
- Yetki ofis rolüne bağlanır: kim gönderebilir, kim yalnız taslak hazırlar.
- Denetim izi panelde tutulur: kim hazırladı, kim gönderdi, ne zaman, hangi numaradan. Mesaj içeriği ofisin kendi kaydıdır; uzantı WhatsApp'tan başka bir şey okumaz.

### 2.6 Mağaza, güncelleme, sürüm

- OfisTakip, WhatsApp iç modüllerini kullanan bir uzantıyla mağazada yayında [R]. Bu, mağaza onayının mümkün olduğunu gösterir. Ama WhatsApp'ın izni anlamına gelmez; şartlar ihlalinin bedelini hesap sahibi öder.
- Yardımlı gönderim yalnız sayfa öğelerine dokunduğu için bizim bugünkü mağaza hazırlığımızla (`yerel2/whatsapp-magaza`) uyumlu. Yeni izin uyarısı çıkmaz.
- Kırılgan kısım yazı kutusu, ek düğmesi ve gönderim onayı seçicileridir. Bunlar `src/selectors.ts`'de toplanır, tanı betiğine ve fixture testlerine eklenir.

---

## 3. Masaüstü uygulamasında aynı yöntem

OfisTakip'in mimarisi bizim masaüstü yardımcımıza benziyor:
- Ofis bilgisayarında çalışan bir ajan sunucu kuyruğunu arka planda işliyor. Panel kapalıyken de çalışıyor [R].
- Ajan ile tarayıcı arasında uzantı aracı oluyor.

| OfisTakip'in işi | Masaüstündeki karşılığı | Değerlendirme |
|---|---|---|
| Ajan sunucu kuyruğunu çeker | **Var.** Sidecar görevi HAKAN'dan yoklar. | Aynı desen, bizde zaten hazır. |
| Ajan ↔ uzantı köprüsü (yerel HTTP, sabit portlar) | **#939: native messaging** | Native messaging'de bağlanan uzantı tarayıcı tarafından doğrulanır. Port açılmaz, başka program bağlanamaz. OfisTakip'in yönteminden daha güvenli. **#939 kararı korunur.** |
| WhatsApp'tan arka planda gönderim | Sidecar kendi profilinde ayrı bir WhatsApp Web oturumu açabilir (bağlı cihaz olarak, bir kez QR) | **Önerilmez.** Kullanıcı dokunmadan gönderim, uzantıdaki (A) ile aynı şart riskini taşır. Üstelik ikinci bir bağlı cihaz oturumu yönetmek gerekir. Arka planda gönderim gerekiyorsa yol resmî kanaldır (2.2-C). |
| Luca kontör bakiyesi | Sidecar Luca'da fiş aktarımı yaparken kontör penceresini görürse okuyabilir | **Mümkün, ikincil.** Asıl kaynak uzantıdaki salt okuma olmalı; masaüstü yalnız kendi Luca işleri sırasında görürse günceller. |
| Luca VKN ↔ firma eşleme | Sidecar Luca'da şirket seçerken aynı bilgiyi görüyor | Masaüstünün Luca haritası bu eşleşmeyi zaten kullanıyor. Uzantıdaki eşleme aynı sunucu kaydını besler. |

---

## 4. Captcha (güvenlik kodu)

**Uzantıda captcha çözme yok** [S]:
- GİB, SGK ya da başka bir portala dokunmuyor.
- Luca'da yalnız ekranda görünen yazıyı okuyor.
- Herhangi bir resmi bir yere göndermiyor.

Bu yüzden #931'in captcha kararını (kodu kullanıcı girer; otomatik çözme hukuk görüşü olmadan yapılmaz; resim üçüncü tarafa gitmez) etkileyen bir bulgu yok.

WhatsApp tarafında captcha yok. Ama otomatik gönderimin WhatsApp'ın kötüye kullanım algılamasını tetikleme riski captcha'ya benzer bir "insan mı" denetimidir. Bu risk 1.7 risk 2'de ve 6. bölümde ele alındı.

---

## 5. Ne kadar sağlıklı kurabiliriz? (asıl soru)

### 5.1 Web uzantısı

**Net cevap:**
- **Yardımlı giden gönderim** WhatsApp uzantımızda sağlıklı kurulur.
- **Luca VKN eşleme ve kontör takibi** Ofis Yardımcısı'nda sağlıklı kurulur.
- **Arka planda, kullanıcı dokunmadan WhatsApp gönderimi** sağlıklı değildir; yapılmamalı.

| Ölçüt | Yardımlı gönderim | Luca eşleme + kontör | Arka planda gönderim (yapılmaz) |
|---|---|---|---|
| Güvenilirlik | Orta. WhatsApp yazı kutusu ve ek akışı değişince kırılır. Seçiciler tek dosyada, tanı betiği ve fixture testleri var. | Orta–yüksek. Etiket metni ("Vergi No", "Kalan kontör sayısı") ve pencere başlığı biçimine dayanır; salt okuma, kırılınca yalnız güncelleme durur. | Orta. WA-JS her WhatsApp güncellemesinde uyarlama ister. |
| Bakım | Düşük–orta | Düşük | Yüksek (kütüphane sürüm takibi) |
| Güvenlik / KVKK | Düşük risk. Yeni izin yok, iç modül yok, insan basar. Denetim izi panelde. | Düşük risk. İsteğe bağlı Luca izni, VKN saklanmaz. | Yüksek: hesap kapatılma, bütün sohbetlere erişim. |
| Kullanıcı deneyimi | İyi. Mesaj başına bir tıklama; toplu gönderimde yorucu. | Çok iyi; kullanıcı hiçbir şey yapmaz. | En rahatı, ama hesap giderse en kötüsü. |
| Tahmini iş | Sunucuda gönderilecekler listesi, uçlar, yetki, denetim izi: 3–4 gün. Uzantıda liste, sohbeti açma, metin ve belge hazırlama, sonucu görme: 1–1,5 hafta. Panelde "WhatsApp ile gönder": 2–3 gün. Toplam yaklaşık 2–2,5 hafta. | #938 iskeleti üstüne: VKN eşleme 2–3 gün; kontör (sunucu kaydı, panelde sütun ve uyarı, uzantı okuyucu) 3–4 gün. | — |

### 5.2 Masaüstü yardımcısı

**Net cevap:**
- WhatsApp gönderimi için masaüstü uygun değil: ikinci oturum gerekir ve arka planda gönderim riski var.
- Luca kontörü masaüstünün kendi Luca işleri sırasında ek okuma olarak sağlıklı eklenir.
- Uzantı ile köprü native messaging ile kurulur (#939); yerel HTTP portu açılmaz.

| Ölçüt | Değerlendirme |
|---|---|
| Güvenilirlik | Luca haritası zaten var; kontör penceresi haritaya eklenir. |
| Bakım | Düşük; bir harita girdisi ve sahte Luca sayfasında test. |
| Güvenlik / KVKK | Değişmez; salt okuma. |
| Tahmini iş | Kontör okuma (masaüstü tarafı): 1–2 gün, yalnız uzantıdaki issue tamamlandıktan sonra. |

### 5.3 Birlikte

- Giden mesaj kullanıcının kendi WhatsApp sekmesinde ve kullanıcının onayıyla gider (uzantı).
- Arka planda ve zamanlanmış gönderim yalnız resmî kanalla yapılır (sunucu).
- Luca'dan salt okunan bilgiler (VKN eşleme, kontör) Ofis Yardımcısı'ndan sunucuya gider.
- Masaüstü kendi Luca işlerinde aynı kayıtları günceller.

---

## 6. Riskler

| Risk | Olasılık | Etki | Önlem |
|---|---|---|---|
| WhatsApp hesabının kısıtlanması / kapatılması | Arka planda gönderimde orta–yüksek; yardımlı gönderimde düşük | Yüksek (ofisin mükellef iletişimi) | Arka planda gönderim yok. İnsan basar. Hız sınırı. Toplu gönderimde uyarı. |
| WhatsApp arayüzü değişir | Yüksek | Orta | Seçiciler tek dosyada; tanı betiği; "beklenen öğe yok" sayacı |
| Yanlış hesaptan ya da yanlış kişiye gönderim | Orta | Yüksek | Gönderen numara kilidi. Alıcı numarası panelde gösterilir; kullanıcı Gönder'den önce görür. |
| Çift gönderim | Orta | Orta | Tek seferlik satır kimliği; belirsiz sonuçta otomatik tekrar yok |
| Kullanıcı OfisTakip'teki "tam otomatik"i bekler | Yüksek | Orta | Nedenini açıkla; resmî kanal yol haritası; toplu listede hızlı akış |
| Mali belgenin yanlış kişiye gitmesi (KVKK ihlali) | Düşük | Yüksek | Sohbet ↔ mükellef eşlemesi doğrulanmış olmalı; eşleme yoksa gönderim satırı açılmaz |
| Luca etiket metni değişir | Orta | Düşük | Salt okuma; kırılınca kontör güncellenmez, uyarı |
| Yerel köprü baskısı (native messaging zor gelirse port açmak) | Orta | Yüksek | #939 kararı: port açılmaz |

---

## 7. #931 kararıyla karşılaştırma

| #931 kararı | Bu uzantı ne gösteriyor? | Sonuç |
|---|---|---|
| Masaüstü motor ve kasa, dar izinli ayrı uzantı | OfisTakip de yerel ajan + dar izinli uzantı kullanıyor. Luca izni isteğe bağlı, kapatınca geri bırakılıyor. | **Güçleniyor.** İzni kapatınca geri bırakma #938'e eklenmeli. |
| Uzantı ↔ masaüstü native messaging; yerel port yok | OfisTakip sabit portlarda HTTP ajanı kullanıyor. Kimlik, gizli olmayan uzantı kimliğiyle. | **Güçleniyor.** Port yönteminin zayıflığı somut olarak görüldü. |
| Son düğmeye insan basar | OfisTakip WhatsApp'ta insan basmadan gönderiyor. | **Değişmiyor.** Aynı ilke WhatsApp gönderimine de uygulanır (yardımlı gönderim). |
| Captcha'yı kullanıcı girer | Captcha yok. | Etkisiz. |
| Şifre Luca'dan okunmaz | Şifre işlenmiyor. Luca'dan yalnız ekrandaki VKN ve kontör okunuyor. | **Uyumlu.** Salt okunur ekran bilgisi ile şifre okuma ayrı tutulur. |
| WhatsApp uzantısı ayrı kalır | OfisTakip Luca'yı WhatsApp uzantısına koymuş (isteğe bağlı izinle). | **Değişmiyor.** Gerekçe (farklı güven düzeyi, ayrı inceleme) geçerli. |

**Bizde olmayan değerli özellikler:** panelden WhatsApp'a mesaj ve belge gönderimi, gönderen numara kilidi, Luca VKN ↔ mükellef eşleme, TÜRMOB kontör bakiyesi takibi.

---

## Önerilen issue'lar

Kararla açılan ya da not düşülen issue'lar (#944 yorumunda özetlendi):

1. **#948: WhatsApp uzantısı: yardımlı giden gönderim (gönderilecekler listesi)** (`area:integrations`, `type:feature`)
   - Panelden "WhatsApp ile gönder" ile sunucuda ofis kapsamlı liste.
   - Uzantı sohbeti açar, metni ve belgeyi hazırlar, Gönder'e kullanıcı basar.
   - Gönderen numara kilidi ve tek seferlik satır kimliği. Belirsiz sonuçta tekrar yok.
   - Denetim izi. İç modül kütüphanesi yok, yeni izin yok.
2. **#949: Ofis Yardımcısı: TÜRMOB e-Belge kontör bakiyesi takibi** (`area:integrations`, `type:feature`, #938'e bağlı)
   - Luca'daki kontör penceresinden salt okuma.
   - Sunucuda mükellef başına son bakiye ve gözlem zamanı. Panelde sütun ve "az kaldı" uyarısı.
3. **Not: #938.** Luca'daki "Seçili Müşteri ve Dönem Bilgileri" ekranından VKN ↔ mükellef eşleme ve Luca firma numarasının mükellef kartına yazılması. Ayrıca Luca izni kapatılınca izni geri bırakma.
4. **Not: #939.** OfisTakip'in yerel HTTP ajanı, native messaging kararını destekleyen somut bir örnek. Port açılmaz.
5. **Not: #935.** Hukuk soru listesine WhatsApp kullanım şartları ve otomatik gönderim, ayrıca WhatsApp üzerinden mali belge gönderiminde yurt dışına aktarım soruları eklenir.

Otomasyon kurallarının WhatsApp kanalı için resmî Cloud API değerlendirmesi bu raporda öneri olarak kalır. Ayrı bir karar konusu olduğu için issue açılmadı.
