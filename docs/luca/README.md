# Luca bilgisi

Luca'nın gerçek ekranlarından çıkarılmış yapı bilgisi. 3 Aralık 2026'da, yönetici yetkisi olmayan bir hesapla, yalnız bakılarak toplandı.
Amaç: HAKAN ile Luca arasındaki ara katmanı (gateway) tahminle değil, bilinen adres ve alanlarla yazmak.

| Dosya | İçerik |
| --- | --- |
| `menu.txt` | Menüdeki 241 bağlantı: ad ve adres |
| `ekranlar.json` | 224 ekran: formlar, alanlar, seçenekler, düğmeler, pencereler, tablo sütunları |
| `servisler.json` | Luca ekranlarının kullandığı 288 arka plan servisi: yol, yöntem, gönderilen alan adları |
| `eksik-ekranlar.md` | Daha önceki eksik listesi |
| `gecmis-veri.md` | Geçmiş yılların verisi nasıl alınır: dönem geçişi, `donem_id` ile okuma, veri türüne göre yol |

**Burada olmayanlar.** Luca'nın sayfaları ve betikleri, şirket, kişi, vergi numarası, hesap hareketi, kayıt numarası. Depo herkese açık olduğu için bu dosyalara ham sayfa veya gerçek veri eklenmez.

`servisler.json` betiklerden otomatik çıkarıldı. Alan listeleri eksik olabilir. `tur` yalnız addan tahmindir ve bir servisin zararsız olduğunu göstermez. Bir servis, aşağıdaki "denendi" tablosuna girmeden kullanılmaz.

## 1. Giriş

1. `https://agiris.luca.com.tr/LUCASSO/giris.erp`: üye no, kullanıcı adı, parola.
2. Aynı adreste resimdeki kod istenir. Alan `#captcha-input` (`name=captcha`), resim `#captcha`, düğme "Tamam", yeni resim `i[title="Yenile"]`. Kodu her zaman insan yazar.
3. `/LUCASSO/main.erp`: ürün seçimi. "LUCA MALİ MÜŞAVİR PAKETİ" yeni pencere açar.
4. `https://auygs.luca.com.tr/Luca/luca.do`: program.

**Süre.** Oturum, işlem yapılmazsa yaklaşık 30 dakikada biter. Son iki dakikada `#yenile_window` ("Zaman Aşımı", "Yenile" düğmesi) çıkar. Süre bitince `#parola_yenile_window` parolayı ister (`#timeoutParola`).

- İki pencere de üst sayfada değil, iş çerçevesinin (`frm3`) içinde açılır. Yalnız üst sayfaya bakan kod pencereyi görmez.
- Ölçülen süre 1.790.000 ms, uyarı bitişten 120.000 ms önce gelir.
- Aynı oturumda `luca.do` ikinci kez açılamaz ("Lütfen sayfayı yenilemeyin."); çerçeve içi adresler tek başına açılabilir, ama zaman aşımı pencereleri yalnız ana çerçeve varken çıkar (07.12).
- Süre bittikten sonra servisler yine 200 döner, gövdede `"session":"err"` bulunur. Ekran adresleri ise `giris.do` adresine yönlendiren kısa bir sayfa verir. Yani HTTP durumu oturumun açık olduğunu göstermez.

## 2. Çerçeveler

| Çerçeve | Adres | Görevi |
| --- | --- | --- |
| `#frm1` | `headerFrame.do` | üst şerit |
| `#frm2` | `menu.do` | menü. `menuItems` bütün ekranları tutar, `aktar(adres)` ekranı `frm3`'e açar |
| `#frm3` | değişir | çalışma ekranı |
| `#frm4` | `TopFrameAction.do` | şirket ve dönem seçimi |
| `#frm5`, `#frm6`, `#frm7` | `YMFrameAction.do`, `listAltHesapTempAction.do`, `listMalHizmetlerAction.do` | yardımcı listeler |

`frm3` sayfalarının çoğunda `__SESSION` bulunur: `SIRKET_ID`, `DONEM_ID`, `DONEM_BAS`, `DONEM_BIT`, `CARI_DONEM_BAS`, `SINIF`, `KULLANICI_HAK`. `SINIF` 1 bilanço, 2 işletme defteridir. Hangi şirkette ve dönemde olunduğu için en güvenilir kaynak budur.

## 3. Şirket ve dönem

- `frm4.sirketDonem`, hesabın görebildiği bütün şirketleri bütün dönemleriyle tutar. Her satırda 0: şirket no, 1: ad. 5. sıradan itibaren dörtlü gruplar gelir: dönem no, başlangıç, bitiş, sınıf.
- Seçim kutusunu değiştirmek **yetmez**. Geçiş `#SirName` içindeki yeşil "Tamam" düğmesiyle olur ve `TopFrameAction.do` yeniden yüklenir. Geçişten sonra `__SESSION` kontrol edilir.
- Bir oturumda tek etkin şirket vardır. Diğer sekmelerde "Şirket Değişikliği" penceresi (`oturum_sirket_window`) çıkar.
- Tarih biçimi her yerde `gg/aa/yyyy`.
- `SirketCombo` seçeneklerinin yazısı yalnız şirket adıdır, **VKN içermez**; değer Luca'nın iç şirket numarasıdır (05.12 doğrulandı). Şirketi VKN ile eşleştirmek için başka kaynak gerekir (ör. HAKAN'da öğrenilen Luca adı).

## 4. Ekran açmadan okuma (denendi)

İstekler açık oturumun içinden, aynı adrese (`/Luca/…`) gönderilir. Ekran değişmez. Aksi yazılmadıkça yöntem POST, tür `application/json`.

| Servis | Gönderilen | Dönen |
| --- | --- | --- |
| `genel/sirket_listesi.jq` | `{params:{sinif,menuId}}` | `[{value,label}]` |
| `genel/donem_getir.jq` | `{donem_id,sirket_id}` | dönem başı ve sonu, sınıf, e-defter, kesinleşme tarihi, şirket adları |
| `muhasebe/hesap_plani_listesi.jq` | `{donem_id,hesap_kodu,hesap_tipi,detaysiz}` | `{totalRecords,value:[…]}`: kod, ad, tip (07.12'de yanıtta borç/alacak alanı görülmedi). `donem_id` geçmiş bir dönem olabilir (`gecmis-veri.md`). **En çok 100 satır** döner, sayfa parametresi bulunamadı. `hesap_kodu` baş harflere göre daraltır |
| `muhasebe/fis_getir.jq` (GET) | `sirket_id,donem_id,fis_id` | fiş başlığı. `unique_id` içerir |
| `muhasebe/fis_detay_listesi.jq` (form) | `sirket_id,donem_id,fis_id` | fiş satırları |
| `muh/get_hesap_plani_window.jq` | `{donem_id,params:{hesapKodu,basTarih,bitTarih}}` | `{data:{hesapPlani,fisList}}` |
| `musteri/turmob_get_kontor.jq` (form) | `sirket_id` | `{kontor}`: TÜRMOB e-Belge kalan kontör (07.12) |
| `gib530/fatura_list.jq` | düz JSON: `baslangic,bitis,vkn,belgeNo,unvan,entegrasyonTur,muhasebelesmis,belgeTuru,sayfaNo,tur,gelirGider,sinif,sirket_id` | dizi: `belge_turu, belge_numarasi, alici_vkn_tckn, alici_unvan_ad_soyad, belge_tarihi, onay_durumu, entegrasyon_tur, fis_id, fis_no, mukerrer_sayisi, iptal_itiraz…` (betikten; ayrıntı `eksik-ekranlar.md`) |
| `listFisParametreAction.do` (form) | `ilkFisTarihi,sonFisTarihi,fisKategori,sayfaNo,…` | HTML. Satırlar `input.fis-sec-check[name=C_FIS_ID]` özelliklerinde: `fis_id, fis_no, fis_tarihi, fis_tipi, fis_durum, dengeli, fis_kategori, fis_kodu, fis_aciklama` |

Tanımsız servis 200 ve `{"error":"jq_… query tanımlı değil."}` döner. HTTP kodu başarı göstergesi değildir.

### Excel raporları

1. `POST jasper.jq?rapor_tur=<tür>` gövdesi `{donem: "<JSON>", form: "<JSON>", donem_id}`. `donem`, `donem_getir.jq` yanıtıdır. `form`, rapor ekranındaki yeni alanlardır; `report_type: "LIST"` düz Excel listesi verir.
2. `POST genel/rapor_takip.jq` gövdesi `{donem_id, params:{raporTur}}`. `durum` 100 hazırlanıyor, 150 hazır.
3. `POST genel/rapor_indir.jq` (form) `donem_id, raporTur, filename`. Yanıt `.xlsx`.

| `rapor_tur` | Tarih alanları | Sütunlar |
| --- | --- | --- |
| `mizan` | `tarih_ilk`, `tarih_son` | Hesap Kodu, Hesap Adı, Borç, Alacak, Borç Bakiyesi, Alacak Bakiyesi |
| `cari_hesap_plani_listesi` | yok. `HKTEKSECILI` 1–9 zorunlu | Hesap Kodu, Hesap Adı, KDV Hesap Kodu, KDV Oranı, Cari Hesap Kodu, Vergi No, Vergi Dairesi, T.C. Kimlik Numarası, iletişim |
| `hesap_plani_listesi` | yok | kod, ad, döviz, tip, borç, alacak. `dil` verilmezse başlıklar İngilizce gelir |
| `ozet_fis_listesi` | ekrandaki alanlar | Tarih, Tipi, Fiş No, Madde No, Açıklama, Dengeli, Aktif, Borç, Alacak |
| `detay_fis_listesi` | `fis_tarihi_ilk`, `fis_tarihi_son` | fiş başına blok: Hesap Kodu, Hesap Adı, Açıklama, Borç, Alacak (`eksik-ekranlar.md`, beşinci kayıt) |
| `yevmiye_defteri` | `tarih_bas`, `tarih_bit` | fiş başına blok: Hesap Kodu, Hesap Adı, Açıklama, Detay, Borç, Alacak |
| `muavin` | `tarih_ilk`, `tarih_son` | hesap başına blok: Tarih, Tip, Fiş No, Açıklama, Borç, Alacak, Bakiye, B/A |

Çoğu rapor ekranında iki form vardır: gizli eski (`.eski-rapor-paremetreleri`) ve görünen yeni (`.yeni-rapor-paremetreleri`, yazım Luca'nın). Eski formu doldurmak bir işe yaramaz.

## 5. Yazma (denenmedi)

| İş | Yol |
| --- | --- |
| Hesap planı yükleme | `hesapPlaniAktarimAction.do`: dosya `formFile`, ayraç `AYRAC`. Zorunlu sütunlar Hesap Kodu ve Hesap Adı |
| Excel Veri Aktarımı | `listFisAktarimAction.do`: yönetici olmayan hesapta kapalıydı; 05.12'de ofis hesabında uyarısız açıldı. İki adım: Yükle (`genel/excel_parser.jq?parseType=3`, yalnız önizleme) ve Fiş Kes (`muhasebe/fis_kes.jq`, fiş başına). Sonuç `.fis-aktarim .message-div` içinde (`eksik-ekranlar.md`, dördüncü kayıt) |
| QR ile fatura | `qrFaturaAction.do` penceresi: `#qr-reader`, `#gonderBtn` → `qr/fatura_kaydet.jq` |
| Belgeden fiş | `gib530.do?tur=…`: belge listesi, `#muhasebelestir-btn`, taslakta `#fis-kes-btn` |
| Elle fiş | `addFis.do` → `addFisAction.do` (başlık kaydedilir) → `islemFisDetayAction.do` (satırlar). Satırda alt hesap zorunlu. 07.12'de deneme şirketinde doğrulandı (`eksik-ekranlar.md`, beşinci kayıt) |

Yazma yolları gerçek mükellefte denenmez. Önce boş bir deneme şirketinde, kullanıcının onayıyla doğrulanır.

## 6. Uyarılar ve yetki

- Uyarı kutusu: `.alert-container .alert.alert-{error,success,info,warning}`. Pencere: `.luca-open-window` (`.header`, `.content`, `.buttons`). Onay: `#confirm_window`.
- Servis yanıtlarında `success`, `warning`, `info`, `error`, `window` alanları mesaj taşır.
- "LUCA HATA": "Bu modülü sadece Admin kullanıcıları kullanabilir".
- "ERİŞİM ENGELLENDİ": yetki yok veya çalışma saati kısıtlı.
