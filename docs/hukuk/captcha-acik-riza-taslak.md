> **Hukuki görüş değildir; avukat onayı gerekir.** Bu metin, avukat incelemesi için hazırlanmış bir karar malzemesidir. Onaylanmadan hiçbir kullanıcıya gösterilmez, hiçbir hesapta kullanılmaz.

# Güvenlik kodunun otomatik çözülmesi için açık rıza ve yetkilendirme metni (taslak)

| | |
|---|---|
| Sürüm | taslak-0.1 |
| Tarih | 2026-11-29 |
| İlgili | #947 (karar sayfası), #935 (hukuk soruları), #931 (güvenlik kodu kararı) |
| Durum | Taslak. Çözücü kurulmadı, kod yazılmadı, gerçek portal görseli toplanmadı. |

Köşeli parantez içindeki yerler (ör. **[Ofis unvanı]**) onay ekranında doldurulur.

## 1. Amaç

Bu metin, **[Ofis unvanı]** ("Ofis") adına HAKAN yazılımını kullanan yetkili kişinin, aşağıda sayılan devlet portallarına giriş sırasında karşılaşılan **güvenlik kodunun (captcha) HAKAN tarafından otomatik okunmasına** açık rıza vermesi ve HAKAN'ı bu iş için yetkilendirmesi amacıyla hazırlanmıştır.

Tek amaç, kullanıcının kendisinin başlattığı bir portal girişinde güvenlik kodunu elle yazma adımını kısaltmaktır. Başka bir amaçla kullanılmaz.

## 2. Kapsam

- **Portallar:** **[Onay ekranında seçilir: GİB Dijital Vergi Dairesi, e-Arşiv Portal, SGK e-Bildirge, SGK İşveren Sistemi …]**. Listede olmayan portalda çalışmaz.
- **İşlemler:** Yalnız giriş ekranındaki güvenlik kodu. Beyanname gönderme, ödeme, onay gibi işlemlerde kod ya da düğme otomatik doldurulmaz.
- **Kim başlatır:** Yalnız kullanıcı, kendi eliyle başlattığı bir giriş için. Zamanlanmış, toplu ya da gece çalışan işlerde kullanılmaz.
- **Son düğme:** Giriş düğmesine yine kullanıcı basar.

## 3. Kimin adına

- **Ofis adına:** Ofis yöneticisi, ofisin kendi portal hesapları ve ofisin vekâleten işlem yaptığı mükellef hesapları için onay verir.
- **Mükellef adına (gerekiyorsa):** Mükellefin kendi şifresiyle girilen hesaplarda mükellefin ayrıca onayı alınır. Mükellef onay vermezse o mükellefin hesabında bugünkü akış (kodu kullanıcı yazar) sürer.
- Onaysız hiçbir hesapta otomatik çözme çalışmaz.

## 4. Verinin işlendiği yer

- Güvenlik kodu resmi **yalnız HAKAN altyapısında** işlenir.
- Resim üçüncü bir firmaya, yurt dışı bir servise ya da yapay zekâ sağlayıcısına **gönderilmez**.
- Portal şifresi bu işlemde HAKAN sunucusuna gitmez; şifre ofis bilgisayarındaki kasada kalır.

## 5. Saklama süresi

- Güvenlik kodu resmi ve çözüm sonucu **saklanmaz**; işlem bitince bellekten silinir, kayda ve günlüğe yazılmaz.
- Saklanan tek şey **onay kaydıdır**: onayı veren kişi, tarih ve saat, metnin sürümü, seçilen portallar, onayın geri alınma zamanı. Onay kaydı **[süre: avukat belirler]** boyunca tutulur.

## 6. Geri alma hakkı

- Onay, ofis ayarlarından her an tek tıkla geri alınabilir.
- Geri alındığı anda otomatik çözme **o anda** kapanır; sonraki girişlerde kodu kullanıcı yazar.
- Geri alma, önceki işlemlerin hukuka uygunluğunu etkilemez.
- Metin değişirse (yeni sürüm), eski onay yeni sürüm için geçerli sayılmaz; yeniden onay istenir.

## 7. Teknik sınırlar

1. Yalnız kullanıcının başlattığı işlemde çalışır.
2. Bir girişte en çok **3** deneme yapar; art arda yanlış kod gönderilmez.
3. Başaramazsa kod kullanıcının telefonuna düşer ve kullanıcı yazar.
4. Çözüm yalnız HAKAN'ın kendi sunucusunda yapılır.
5. Resimler saklanmaz.

## 8. Sorumluluk paylaşımı

- **Ofis:** Portal hesaplarını kullanma yetkisinin bulunduğunu, mükellef adına işlem yapılan hesaplarda gerekli vekâlet ve onayların alındığını beyan eder.
- **Mükellef (gerekiyorsa):** Kendi hesabında otomatik okumaya onay verdiğini beyan eder.
- **HAKAN:** Bu metindeki teknik sınırlara uyar; resmi saklamaz ve üçüncü tarafa vermez; onay kaydını tutar; onay geri alınınca özelliği anında kapatır.
- **[Avukat değerlendirmesi: portal kullanım koşullarına aykırılık hâlinde sorumluluk, hesap kilitlenmesi ve bundan doğan zararlar, kusur paylaşımı.]**

## 9. Onay kaydı

Onay ekranında şunlar gösterilir ve kaydedilir:

| Alan | Örnek |
|---|---|
| Onaylayan | Ad soyad, rol (ofis yöneticisi / mükellef) |
| Zaman | Tarih ve saat |
| Metin sürümü | taslak-0.1 |
| Portallar | Seçilen portallar |
| Geri alma | Tarih ve saat (varsa) |

## 10. Avukata sorular

1. GİB ve SGK portallarının kullanım koşulları, güvenlik kodunun yazılımla okunmasını yasaklıyor mu? Yasaklıyorsa açık rıza bu riski ortadan kaldırır mı?
2. Mükellef adına işlem yapılan hesaplarda ofisin onayı yeterli mi, mükellefin ayrıca onayı gerekir mi?
3. Güvenlik kodu resmi KVKK anlamında kişisel veri sayılır mı? Saklamadan işlemek için açık rıza mı, başka bir hukuki sebep mi uygundur?
4. Onay kaydının saklama süresi ne olmalı?
5. Hesap kilitlenmesi ya da portal erişiminin kısıtlanması hâlinde sorumluluk nasıl paylaşılmalı?
6. Metin kullanıcıya hangi biçimde sunulmalı (ayrı onay kutusu, imza, e-posta onayı)?
