# Luca'dan geçmiş verinin alınması (#1037, Luca tarafı)

07.12.2026'da pilot ofisin Luca hesabıyla, çok dönemli bir mükellefin bir önceki yılında **yalnız bakılarak** toplandı. Rapor üretilmedi, form gönderilmedi, düğmeye basılmadı. Burada yalnız yapı var; ad, numara ve tutar yok. Genel bilgi için `README.md`, ekran ayrıntıları için `eksik-ekranlar.md`.

## 1. Dönemler nereden öğrenilir

- `frm4.sirketDonem` (`TopFrameAction.do`) her şirketin bütün dönemlerini tutar: 5. sıradan itibaren dörtlüler (`dönem no`, `başlangıç`, `bitiş`, `sınıf`), **yeniden eskiye** sıralı. Tarih biçimi `gg/aa/yyyy`. Eski mükelleflerde on yılı aşan dönem listesi var.
- `sınıf` dönemden döneme değişebilir (1 bilanço, 2 işletme defteri); her dönem için ayrı okunmalı.

## 2. Dönem değiştirmenin oturuma etkisi

- Geçiş: `GET TopFrameAction.do?SIRKET_ID=<şirket no>&DONEM_ID=<dönem no>` (ekrandaki yeşil "Tamam" da bunu yapar).
- Şirket seçimi **korunur**; yalnız dönem değişir. `__SESSION` içinde `DONEM_ID`, `DONEM_BAS`, `DONEM_BIT` ve `CARI_DONEM_BAS` yeni döneme döner (geçmiş yılda `CARI_DONEM_BAS` da o yılın başı olur). `SIRKET_ID` aynı kalır.
- Geçişten sonra `frm4` yeniden yüklenir ve kendisi `frm1` (`headerFrame.do`), `frm2` (`menu.do`), `frm5`, `frm6` çerçevelerini de yeniden yükler. Açık çalışma ekranı (`frm3`) eski dönemin verisini gösteriyor olabilir; geçişten sonra ekran yeniden açılmalı ve `__SESSION.DONEM_ID` denetlenmeli.
- Seçim bütün oturum için geçerlidir (tek etkin şirket/dönem). Aynı oturumu kullanan öteki sekmeler de yeni döneme geçmiş olur.
- İş bitince dönem eski haline alınmalı; yoksa kullanıcı Luca'ya döndüğünde geçmiş yılda çalışır.
- `formSubmit` Ctrl/Alt ile çağrılınca `genel/tab_ile_ac.jq` üzerinden dönemi **ayrı sekmede** açar (yeni oturum belirteciyle). Denenmedi; program kullanmamalı.

## 3. Dönem değiştirmeden okuma

Bazı servisler dönemi gövdedeki `donem_id` ile alır ve **oturumdaki dönemi değiştirmeden** geçmiş yılı verir:

| Servis | Geçmiş `donem_id` ile | Not |
|---|---|---|
| `muhasebe/hesap_plani_listesi.jq` | çalıştı: o yılın hesap planı (farklı `totalRecords`) | En çok 100 satır; `hesap_kodu` önekiyle daraltılır. Alanlar: `id, hesap_kodu, hesap_adi, tipi` (`K` ana, `B` alt), `ust_hesap_id, sira_no, aktif, dovizkod, bakiye_sekli, birim_adi`. Borç/alacak yok |
| `muh/get_hesap_plani_window.jq` | çalıştı | `{data:{hesapPlani:{…, donem_ID}, fisList:[…]}, success}`; `params: {hesapKodu, basTarih, bitTarih}` |

- Hesap `id` değerlerinin çoğu iki yıl arasında aynıydı (aynı önekte 100 kaydın yaklaşık üçte ikisi). Hepsi aynı değil; yıllar arası eşleme `id` ile değil **hesap koduyla** yapılmalı.
- Sonuç: geçmiş verinin çoğu, kullanıcının çalıştığı dönemi hiç değiştirmeden alınabilir. Bu, dönem değiştirmenin yan etkisini (bölüm 2) ortadan kaldırdığı için tercih edilen yoldur. Öteki servislerin (`fis_getir`, `fis_detay_listesi`, raporlar) `donem_id` alanı da var; geçmiş dönemle denenmedi.

## 4. Veri türüne göre en kolay yol

| Veri | Önerilen yol | Yedek | Sayfalama ve süzgeç |
|---|---|---|---|
| Hesap planı (kod, ad, tip) | `hesap_plani_listesi.jq`, `donem_id` ile | `hesap_plani_listesi` Excel raporu | 100 satır sınırı; önekle (ör. sınıf ya da 3 haneli ana hesap) parça parça istenir |
| Hesap planı + borç, alacak, bakiye | `listHesapPlaniFrame.do` ekran tablosu (`#HTBL` başlık, `#TBL` veri) | mizan Excel'i | Sınıf seçimi `#hkTekSecili` (1–9); sayfa `sayfaNo`, sayfa başına `sayfaBasinaKayitSayisi=150`. Dönem değiştirmek gerekir |
| Cari kartlar (VKN, TCKN) | `listHesapPlaniBaBs.do` ekran tablosu | `cari_hesap_plani_listesi` Excel raporu | Süzgeç yalnız `HKTEKSECILI` (hesap sınıfı). **Sayfalama yok**: bir sınıfın bütün satırları tek sayfada gelir (binden fazla satır görüldü). Dönem değiştirmek gerekir |
| Bir hesabın hareketleri | `listHesapPlaniFisAction.do?basTarihi=…&bitTarihi=…&hkod=…` | `get_hesap_plani_window.jq`, muavin Excel'i | Form alanları: `basTarihi`, `bitTarihi`, `evrakBasTarihi`, `evrakBitTarihi`, `ilkFisNo`, `sonFisNo`, `fisTipi`, `fisDurumu`, `siralamaTipi`, `aciklamaTipi`, `aciklama`, `dovizGoster`, `miktarGoster`, `sayfaNo`, `sayfaBasinaKayitSayisi`, gizli `DONEM_ID`, `hesapPlaniId` |
| Mizan | Excel raporu (`rapor_tur=mizan`, `tarih_ilk`/`tarih_son`) | hesap planı ekranındaki bakiyeler | Tarih aralığı dönemin içinde olmalı. Rapor formunda `DONEM_ID`/`P_DONEM_ID` gizli alanı var |
| Fişler (başlık + satır) | `listFisParametreAction.do` (liste) + `fis_detay_listesi.jq` (satır) | detay fiş listesi Excel'i | README §4 |

Geçmiş yılda ekran başlıkları güncel yılla **aynı**:

- Hesap planı listesi: Hesap Kodu, Hesap Adı, Tipi, Borç, Alacak, Borç Bakiyesi, Alacak Bakiyesi, B/A; dövizli mükellefte ek olarak Borç/Alacak/Bakiye (USD), B/A, Borç/Alacak/Bakiye (Hesap), B/A, Döviz; sonda Birim.
- Cari hesap tanımları: Hesap Kodu, Hesap Adı, KDV H.K., KDV Or., Cari H.K., Vergi No, TC Kimlik No, Ülke.
- Hesap hareketleri: Tarih, Tip, Fiş No, Evrak No, Evrak Tarihi, Fiş Açıklama, Borç (TL), Alacak (TL), Bakiye (TL), `.miktar-sutun` (Giren, Çıkan, Kalan), `.doviz-sutun` (Borç, Alacak, Bakiye).
- Rapor formları geçmiş yılda da tarih alanları **boş** açılır (`TARIH_ILK`/`TARIH_SON`, `P_FIS_TARIHI_ILK`/`P_FIS_TARIHI_SON`); tarihi program vermeli.

## 5. Açık kalanlar

- Detay fiş listesi, yevmiye ve muavin Excel'lerinin sütun başlıkları (fişi olan mükellefte rapor üretmek gerekiyor; yapılmadı).
- Raporların ve fiş servislerinin oturumdan farklı bir `donem_id` ile çalışıp çalışmadığı.
- Kapanmış (kesinleşmiş) dönemlerde okuma kısıtı olup olmadığı. Bakılan yılda ekranlar kısıtsız açıldı.
- Çok büyük mükelleflerde süre ve bellek: cari ekranı sayfalamadığı için tek yanıt büyük olabilir.
