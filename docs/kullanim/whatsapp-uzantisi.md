---
roles: [owner, admin, accountant, intern, member]
---

# WhatsApp Web uzantısı kılavuzu

> Mükelleften WhatsApp'la gelen fiş, fatura ve belgeleri tek tıkla gider, Z raporu ya da belge olarak kaydedin: kurulum, eşleştirme, kullanım ve gizlilik.

Uzantı Chrome ve Edge'de çalışır. WhatsApp Web'de gelen her görselin ve
PDF'in altına dört düğme ekler:

- **Gider olarak kaydet**: Fiş okunur ve onay bekleyen bir gider taslağı oluşur.
- **Z raporu olarak kaydet**: Görsel Z raporu olarak okunur ve bir satış (Z raporu)
  taslağı oluşur. Panelde türü **Z raporu** olarak görünür.
- **Belge olarak kaydet**: Dosya mükellefin açık belge talebine eklenir. Talep yoksa mükellefin belgesi olarak saklanır.
- **Yabancı fatura olarak kaydet**: Google Ads, AWS, yurt dışı yazılım lisansı gibi bir yurt dışı hizmet faturası, mükellefin **Yabancı faturalar / KDV2** sekmesine taslak olarak düşer. Fotoğrafsa satıcı, ülke, tutar ve döviz önerilir; ofis kontrol edip onaylar. Ofis yabancı faturaları ayarlardan kapattıysa kaydedilmez.
- **Banka ekstresi olarak kaydet**: PDF, Excel (.xlsx, .xls) ya da CSV banka ekstresi, paneldeki ekstre yüklemesiyle aynı şekilde mükellefin banka hareketlerine aktarılır. Önce hangi banka hesabının ekstresi olduğu sorulur; mükellefin tek hesabı varsa o seçili gelir. Dosyada IBAN varsa hesap dosyadan bulunur. Sonuç bildirimde ve düğmelerin yanında görünür: "12 satır içe aktarıldı". Aynı ekstre ikinci kez gönderilirse yeni satır eklenmez.
  - Kâğıt ekstrenin **fotoğrafı** (JPEG, PNG, WebP) ya da **taranmış PDF** de olur. Sayfalar okunur ve bakiyeler satır satır denetlenir. Bakiyeler tutar ve hesap bulunursa ekstre hemen aktarılır: "Ekstre alındı, 3 hareket aktarıldı". Bakiye tutmuyorsa, bakiye bilgisi yoksa ya da hesap bulunamazsa hiçbir hareket aktarılmaz: "Ekstre alındı, kontrol bekliyor". Ekstre panelde mükellefin Banka sayfasında ve Gelen kutusunda "kontrol bekliyor" olarak görünür; **Kontrol et** ile "Ekstre fotoğrafını kontrol edin" penceresi okunan sayfalarla dolu açılır, düzeltip kaydedersiniz.
  - Aynı sohbetten arka arkaya gönderilen fotoğraflar (bekleyen ekstreden sonraki 10 dakika içinde) aynı ekstrenin sonraki sayfaları sayılır; geliş sırasıyla birleşir.
  - Fotoğraf hiç okunamazsa da kaybolmaz: "Fotoğraf okunamadı" nedeniyle kontrol bekler; **Kontrol et** saklanan fotoğrafı panelde yeniden okutur.
  - Aynı fotoğraf ikinci kez gönderilirse yeniden okunmaz ve aktarılmaz.

Gider ve Z raporu fotoğraftan okunur. PDF dosyalarda **Belge olarak kaydet**,
**Yabancı fatura olarak kaydet** ve **Banka ekstresi olarak kaydet**
düğmeleri görünür. Excel ve CSV dosyalarda yalnızca **Banka ekstresi olarak
kaydet** vardır.

Banka ekstresi için banka yazma yetkisi gerekir. Uzantı yalnızca ofisin
tanıdığı biçimleri okur. Bir bankanın ekstresi ilk kez geliyorsa ve biçimi
tanınmazsa uzantı "Bu ekstrenin biçimi tanınmadı" der; dosyayı bir kez
panelden (**Banka → Ekstre yükle**) yükleyip sütunları eşleyin. Aynı bankanın
sonraki ekstreleri uzantıdan da okunur.

![WhatsApp Web'de fişin altındaki düğmeler](../../frontend/public/yardim/img/whatsapp-dugmeler.png)

## Gizlilik

- Yalnızca düğmesine bastığınız dosya gönderilir.
- Mesajlar okunmaz ve hiçbir yere gönderilmez.
- Sunucuya giden bilgiler: dosya, dosyanın adı, sohbetin numarası ve
  sohbetin adı. Sohbetin adı, eşlemeler listesinde gösterilmek için gönderilir.
- Uzantı yalnızca `web.whatsapp.com` adresinde ve ofisinizin sunucusunda
  (pakete gömülü adres) çalışır.
- Ayrıntılar (tarayıcıda ne saklanır, bağlantı nasıl kesilir):
  [WhatsApp uzantısı gizlilik bildirimi](/gizlilik/whatsapp-uzantisi).

## Kurulum (4 adım)

Panelde **WhatsApp** sayfasını açın (kenar menüde **Ofis** altında). Sayfanın
üstündeki kurulum kartı sizi adım adım götürür ve kaldığınız adımı hatırlar.
Kartın en üstünde uzantının durumu görünür: eşleşmemişse **Bekleniyor**,
eşleşince yeşil **Bağlandı ✓ (son görülme …)**.

Uzantı Chrome Web Store'da yayımlandıysa kartta zip yerine **Chrome'a ekle**
düğmesi görünür. Ona basın, mağaza sayfasında **Chrome'a ekle**'yi onaylayın
ve doğrudan **3. Eşleştir** adımına geçin: zip indirmek, klasöre çıkarmak ve
geliştirici modu gerekmez, yeni sürümler de kendiliğinden gelir. Düğme
yoksa aşağıdaki 1. ve 2. adımlarla zip'ten kurun.

### 1. İndir

1. **Uzantıyı indir**'e basın. `easytrade-whatsapp.zip` dosyası İndirilenler
   klasörüne iner. Düğmenin yanında paketin sürümü ve boyutu yazar.
2. Zip dosyasını bir klasöre çıkarın: Windows'ta sağ tıklayıp **Tümünü
   ayıkla**, Mac'te çift tıklayın. Uzantı bu klasörden çalışır; klasörü
   silmeyin.

Paket her zaman aynı adresten iner: `/indir/easytrade-whatsapp.zip`. Sunucu
adresi pakete gömülüdür; ayrıca yazmanız gerekmez.

### 2. Chrome'a ekle

1. Panelde `chrome://extensions` adresinin yanındaki **Kopyala**'ya basın.
   Yeni bir sekmede adres çubuğuna yapıştırıp Enter'a basın. Bu adres
   güvenlik nedeniyle bağlantı olarak açılamaz. Edge'de adres
   `edge://extensions`'tır.
2. Sağ üstteki **Geliştirici modu** anahtarını açın.
3. Sol üstte çıkan **Paketlenmemiş öğe yükle**'ye basın ve 1. adımda
   çıkardığınız klasörü seçin.
4. Araç çubuğundaki yapboz simgesine basın ve **Easytrade Müşavirim Ofis ·
   WhatsApp**'ı raptiyeyle sabitleyin.

### 3. Eşleştir

Uzantı ofis panelindeki hesabınızla çalışır; şifre uzantıya yazılmaz.

1. Paneldeki kurulum kartında **3. Eşleştir**'e geçin ve **Eşleştirme kodu
   al**'a basın. Kod `XXXX-XXXX` biçimindedir, tek kullanımlıktır ve 10
   dakika geçerlidir.
2. Araç çubuğunda Easytrade simgesine tıklayın. Pencerede yalnızca
   **Eşleştirme kodu** alanı ve **Eşleştir** düğmesi vardır; sunucu adresi
   pakete gömülü olduğu için sorulmaz. Kodu yazın ve **Eşleştir**'e basın.
3. Tarayıcı ofisinizin sunucusuna erişim izni ister; **İzin ver**'e basın.
   Bu izin yalnızca o adres içindir. İzni vermezseniz pencerede "Sunucu
   adresine erişim izni verilmedi" yazar; **Eşleştir**'e yeniden basıp izin
   verin.

![Eşleştirme penceresi: kod alanı ve Eşleştir düğmesi](../../frontend/public/yardim/img/whatsapp-eslestirme.png)

Eşleşince panelde durum yeşil **Bağlandı ✓** olur ve kart **4. Dene**
adımına geçer.

### 4. Dene

1. Uzantı penceresinde **Bağlantıyı test et**'e basın. Uzantı sunucuya
   ulaşabildiğini ve WhatsApp Web'in açık olduğunu denetler.
2. **WhatsApp Web'i aç** ile WhatsApp Web'i açın ve telefonunuzla giriş
   yapın.
3. Bir mükellef sohbetinde görselin altındaki düğmelerle kaydedin.

![Bağlı uzantı: Bağlandı ✓, Gelen kutusu sayısı, KDV uyarıları ve açık belge istekleri](../../frontend/public/yardim/img/whatsapp-bagli.png)

Bağlı pencerede ofisin özeti de görünür: **Gelen kutusu**nda bekleyen iş
sayısı, son KDV uyarıları ve açık belge isteği olan mükellefler. Bir satıra
tıklayınca paneldeki ilgili ekran yeni sekmede açılır. Gelen kutusu sayısı
araç çubuğundaki simgenin üstünde de yazar. Yetkiniz olmayan bölüm
görünmez.

Uzantının oturumu, panelde **Hesap → Oturumlar** listesinde "HAKAN WhatsApp
Web uzantısı" adıyla görünür. Oturumu iki yerden kapatabilirsiniz: o
listeden ya da uzantı penceresindeki **Bağlantıyı kes** düğmesinden.

### Yeni sürüm

Chrome Web Store'dan kurduysanız yeni sürüm kendiliğinden gelir. Zip'ten
kurduysanız panelden yeni zip'i indirin ve aynı klasörün içeriğini yenisiyle değiştirin.
Ardından uzantılar sayfasında uzantının **Yeniden yükle** düğmesine basın.
Eşleştirme korunur.

## Kullanım

1. WhatsApp Web'de mükellefin sohbetini açın.
2. Görselin ya da PDF'in altındaki düğmelerden birine basın.
3. Mükellef kendiliğinden bulunur: sohbetin numarası tek bir mükellefin
   telefonlarından biriyle eşleşiyorsa uzantı sormaz, bildirimde "Mükellef
   telefondan bulundu" yazar. Bir mükellefin birden çok numarası olabilir
   (sahibi, muhasebecisi, çalışanı); mükellef sayfasındaki "Telefon
   numaraları" bölümünde WhatsApp'ı açık numaraların hepsi eşleşir.
   Eşleşme yoksa ya da aynı numara ofiste birden çok mükellefte kayıtlıysa
   (erişiminiz olmayan mükellefler de sayılır) uzantı tahmin etmez,
   mükellefi sorar:
   - Numarası eşleşen mükellefler üstte, "telefon eşleşti" etiketiyle görünür.
   - Başka bir mükellef için unvan ya da VKN / TCKN ile arayın.
   - **Bu numarayı mükellefin telefonu olarak kaydet** (varsayılan işaretli):
     numara seçtiğiniz mükellefin telefon listesine eklenir (var olan
     numaraları silinmez), bir dahaki sefere sorulmaz. Değişiklik
     mükellefin etkinlik kaydına düşer. Grup
     sohbetlerinde bu kutu çıkmaz.
   - **Bu sohbet için hatırla** işaretliyse, bu sohbetten sonraki kayıtlarda
     mükellef sorulmaz. Eşleme ofisteki herkes için geçerlidir.

   ![Mükellef seçimi](../../frontend/public/yardim/img/whatsapp-mukellef-secimi.png)

4. Belge kaydederken mükellefin açık belge talebi varsa uzantı belgenin
   hangi talebe ait olduğunu sorar. **Talepsiz kaydet** ile talebe
   bağlamadan da kaydedebilirsiniz.
5. Sonuç ekranın altında bildirilir.

![Kaydedildi bildirimi](../../frontend/public/yardim/img/whatsapp-kaydedildi.png)

### Durum rozeti

Kaydedilen fişin altında bir rozet durumu gösterir:

| Rozet | Anlamı |
| --- | --- |
| Okunuyor… | Fiş sunucuya gidiyor, okunuyor. |
| Kaydedildi · onay bekliyor | Taslak oluştu, ofiste onay bekliyor. |
| Onaylandı ✓ | Ofis onayladı. |
| Reddedildi | Ofis reddetti; nedenine panelden bakın. |
| Okunamadı | Fotoğraf okunamadı; panelde elle girin. |
| Mükerrer | Aynı fiş daha önce kayıtlı. |
| Kaydedildi | Belge ya da yabancı fatura saklandı. |

Rozet sohbeti yeniden açtığınızda da görünür (uzantı dosyayı tanır).
Onay bekleyen rozetler sekme açıkken kendiliğinden güncellenir.

Aynı dosyayı aynı tür için ikinci kez kaydetmek isterseniz hiçbir şey
gönderilmez; uzantı "Bu fiş zaten kaydedildi" der.

Görsel henüz indirilmediyse (bulanık görünüyorsa) önce görsele bir kez
tıklayın, sonra yeniden deneyin. Görseli tam ekran açtığınızda da
düğmeler üst çubukta görünür.

## Panelde

**WhatsApp** sayfasında üç bölüm vardır:

- **Kurulum**: 4 adımlı kurulum (İndir · Chrome'a ekle · Eşleştir · Dene), uzantının durumu ve eşleştirme kodu.
- **WhatsApp'tan kaydedilenler**: Uzantıyla yapılan bütün kayıtlar. Her
  kaydın mükellefi, türü, sonucu (taslak, mükerrer, talebe eklendi…) ve
  kaydedeni görünür. Talepsiz saklanan belgeler buradan indirilir.
- **Hatırlanan sohbetler**: Sohbet → mükellef eşlemeleri. Yanlış eşlemeyi
  **Eşlemeyi kaldır** ile silin; o sohbetten sonraki kayıtta mükellef
  yeniden sorulur.

Gider ve Z raporu taslakları her zamanki gibi inceleme kuyruğunda onaylanır.

Gereken yetki: kayıt için **fiş yükleme** (`tenant.receipts.write`). Belgeyi
bir belge talebine eklemek için **belge görevi yazma** yetkisi de gerekir.

## Sorun giderme

| Belirti | Ne yapmalı |
|---|---|
| Düğmeler görünmüyor | Sayfayı yenileyin. Uzantılar sayfasında uzantının açık olduğundan emin olun (sürüm 0.2.0 ya da üstü). WhatsApp Web güncellendiyse yöneticinize haber verin; uzantının yeni sürümü gerekebilir. Yöneticiniz isterse tanı özeti gönderin (aşağıya bakın). |
| "Sohbet ya da dosya tanınamadı" | Sohbeti kapatıp yeniden açın ve sayfayı yenileyin. Sürerse tanı özeti gönderin: WhatsApp'ın yeni sürümü sohbet kimliğini farklı bir yerde tutuyor olabilir. |
| "Belgenin indirme düğmesi bulunamadı" / belge inmiyor | Belgeye WhatsApp'ta bir kez tıklayıp indirin, sonra yeniden deneyin. Sürerse tanı özeti gönderin. |
| Tanı özeti nasıl alınır? | Uzantının deposundaki `extensions/whatsapp/scripts/tani.js` dosyasını yöneticinizden alın. WhatsApp Web'de içinde bir görsel ve bir PDF olan sohbeti açın, F12 ile geliştirici araçlarını açıp **Konsol** sekmesine betiğin tamamını yapıştırın ve Enter'a basın. Özet panoya kopyalanır. Betik mesaj metinlerini okumaz, numaraları maskeler; yalnızca sayfa yapısını ve sohbet kimliğinin türünü (`@c.us`, `@lid`, `@g.us`) yazar. |
| "Uzantı eşleştirilmemiş" | Panelden yeni kod alıp eşleştirin. |
| "Kod hatalı yazılmış" / "Kod 8 karakterdir" | Kodu paneldekiyle karşılaştırın. Kodda 0, O, 1, I ve L bulunmaz. |
| "Kod tutmadı" | Kod yanlış, süresi dolmuş (10 dakika) ya da daha önce kullanılmış. Panelden yeni kod alın. |
| "Sunucuya ulaşılamadı" | İnternet bağlantınızı kontrol edin; sürerse yöneticinize haber verin. |
| "Bu adreste Easytrade sunucusu yanıt vermedi" / "Sunucu adresi eksik" | Paketi paneldeki WhatsApp sayfasından yeniden indirip klasörün içeriğini değiştirin. |
| "Açık bir WhatsApp Web sekmesi yok" | Uzantıdaki **WhatsApp Web'i aç** ile açıp telefonunuzla giriş yapın. |
| Panelde durum "Bekleniyor" kalıyor | Eşleştirmeyi aynı hesapla yaptığınızdan emin olun. Durum birkaç saniyede bir yenilenir. |
| "Uzantının oturumu kapandı" | Oturum panelden kapatılmış ya da süresi dolmuş. Yeniden eşleştirin. |
| "Eşleştirme kodunun süresi dolmuş" | Kod 10 dakika geçerlidir ve bir kez kullanılır. Yeni kod alın. |
| "Gider ve Z raporu fotoğraftan okunur" | PDF'i **Belge olarak kaydet** ile kaydedin. |
| "Bu ekstrenin biçimi tanınmadı" | Ekstreyi bir kez panelden (**Banka → Ekstre yükle**) yükleyip sütunları eşleyin; sonraki ekstreler uzantıdan da okunur. |
| "Dosyada hesap bilgisi yok" | Seçicide mükellefin banka hesabını seçip yeniden deneyin. |
| "Dosyadaki hesap bu mükellefin banka hesaplarında yok" | Hesabı panelde mükellefin banka hesaplarına ekleyip yeniden deneyin. |
| "Belge alınamadı" | PDF'i WhatsApp'tan indirin ve panelde mükellefin belge sayfasından yükleyin. |
| "Bu sohbet göremediğiniz bir mükellefe eşlenmiş" | Sohbet, size atanmamış bir mükellefe eşli. Ofis yöneticinize danışın. |
