# Luca: eksik ekranlar ve yeniden kayıt listesi

Kaynak: masaüstü beta.9 ile alınan "Luca ekranlarını tanıt" raporu (harita placeholder-4, 6 adım).
Bu rapordan çıkan taslak harita: `backend/internal/modules/agenttasks/helpermaps/taslak/luca-mizan.json` (yayında değil).

## Rapordan ne çıktı

| Adım | Durum |
|---|---|
| `home` | Ortak giriş sayfası (LUCASSO). Uygulamaya geçilmeden kaydedilmiş. |
| `company` | Uygulama sayfası (`auygs.luca.com.tr/Luca/jqMain.do`); "Firma Seç" sekmesi ve dönem seçimi görünüyor. |
| `accounts` | **Yanlış ekran**: Fiş Listesi tablosu (aşağıya bakın). |
| `import` | **Yanlış ekran**: `accounts` ile aynı Fiş Listesi tablosu. |
| `edefter` | **Yanlış ekran**: e-Defter değil, Yevmiye Defteri rapor formu. Taslakta "Yevmiye Defteri" adıyla ayrı tutuldu. |
| `mizan` | Doğru ekran: mizan formu (tarih, hesap aralığı, kırılım, bakiye tipi; Listele ve Rapor düğmeleri). |
| `plan_import`, `bordro`, `logout` | Kaydedilmemiş. |

## Oğuz'un yeniden kaydetmesi gerekenler

1. **Hesap Planı** (`accounts`): Muhasebe menüsünde "Hesap Plani". 120 ve 320 altındaki hesapların listelendiği tablo açıkken kaydedin.
2. **Fiş aktarma ekranı** (`import`): Muhasebe > Fiş İşlemleri > Excel Veri Aktarımı (başlık "FİŞ AKTARIMI"). Dosya seçmeden kaydedin.
3. **Hesap Planı aktarma** (`plan_import`): Muhasebe > Hesap Planı > Hesap Planı XML Aktar.
4. **Bordro** (`bordro`): Personel menüsünde bordro listesi / icmal; dönem seçimi ve Excel/PDF düğmesi görünürken.
5. **Çıkış** (`logout`): çıkış düğmesinin göründüğü üst şerit.
6. **Gerçek e-Defter ekranı** (`edefter`): Elektronik Defter İşlemleri > E-Defter Oluşturma ve İmzalama.
7. **Mizan, Listele'den sonra** (isteğe bağlı ama yararlı): mizan tablosu ekranda ve Excel/çıktı düğmesi görünürken. Taslakta Listele, Excel ve "tablo hazır" işaretleri bu yüzden eksik.

## accounts ve import neden yanlış

- Uygulama açılınca menüdeki "Fiş Listesi" kendiliğinden açılıyor (menü öğesinde `auto-open` sınıfı var). Tablonun sınıfı `luca_grid fis_listesi`.
- Kayıt en çok 600 öğe alıyor. Fiş Listesi tablosunun hücreleri bu sınırı dolduruyor; asıl açılmak istenen ekranın öğeleri kayda girmiyor. `accounts` ile `import` kayıtlarının 600 öğesinden 599'u aynı.
- `mizan` ve `edefter` kayıtları da 600'de kesilmiş; bu yüzden bazı düğmeler (ör. Excel) görünmemiş olabilir.

**İpucu:** kaydetmeden önce Fiş Listesi penceresini/sekmesini kapatın, yalnızca kaydedilecek ekran açık kalsın.

## jqMain.do içinde ekran açma

- Giriş sonrası tüm ekranlar tek sayfada (`jqMain.do`) açılır; adres değişmez. Bu yüzden haritada ekran adresi değil, **menü öğesi** kullanılır.
- Soldaki menü öğeleri `title` özniteliği taşır: ör. `div.menu-item-2[title='Mizan']`, `div.menu-item-2[title='Yevmiye Defteri']`, `div.menu-item-2[title='Hesap Plani']`, `div.menu-item-2[title='Fiş Listesi']`. Harita bunları kullanır.
- Form alanlarının `name` değeri sabittir (`tarih_ilk`, `tarih_son`, `hesap_bas`, `bakiye_tipi` …). jqx bileşenlerinin id'leri (`jqxWidget…`) her açılışta değişir; haritada kullanılmaz.
- Düğmelerin (Listele, Rapor) yalnızca rastgele id'si var; düz CSS seçici düğme metnine bakamaz. Yayına almadan önce ya keşif raporu düğmenin kapsayıcısını da kaydetmeli ya da haritaya düğme metniyle eşleme eklenmeli (ayrı iş).

## İkinci kayıt (30.11.2026, klasik arayüz) ve harita revision 5 (şema 2)

Kayıt klasik arayüzden (`auygs.luca.com.tr/Luca/luca.do`) alındı; bu arayüz varsayılan ve tek hedeftir. `jqMain.do` "Luca v2.1 beta"dır (ana sayfada "Luca v2.1 betaya Giriş"); yukarıdaki ilk kayıt o arayüzdendir. Kayıttaki firma ve veri değerleri repoya alınmadı.

Klasik arayüz çerçeve (frame) düzenidir: asıl ekran `frm3`, firma/dönem `frm4`, menü `frm2`, güvenli çıkış `frm5` içinde. Harita şema 2 (masaüstü beta.11) çerçeve içi seçici (`#frm3 >> …`), yazıyla seçme (`button:text('Yükle')`) ve yedek seçici (`A || B`) kullanır; ekranlar önce kayıttaki çerçeve adresi `frm3`'e yüklenerek, olmazsa sağ panel / menü bağlantısıyla açılır.

| Adım | Haritada | Durum |
|---|---|---|
| giriş | üye no, kullanıcı adı, parola, GİRİŞ | 28.11'de doğrulandı |
| firma / dönem | `SirketCombo`, `DonemCombo` (frm4) | 05.12'de doğrulandı: seçenek yazısında **VKN yok**, yalnız şirket adı var; değer Luca'nın iç şirket numarası. VKN eşleştirmesi seçenek yazısıyla yapılamaz |
| "Bir daha gösterme" | frm3'teki düğmeler | kayıtla doğrulandı |
| hesap planı | `listHesapPlaniFrame.do`, `HESAP_KODU` | 05.12'de doğrulandı: satır `#TBL tr[id^=tr]`, kod `td[id^=hkTd]`, ad `td[id^=td]`. Listede VKN sütunu yok; VKN "Cari Hesap Tanımları" ekranında (aşağıda). 120/320 alt hesap satırı görülmedi (denenen şirkette alt hesap yok) |
| fiş aktarım | `listFisAktarimAction.do`, "Fiş Aktarım", `fisAktarim`, "Yükle", `#fis-kes-btn` | 05.12'de ekran yapısı doğrulandı (yönetici uyarısı çıkmadı). Bu ekranda `#fis-kes-btn` **yok**: "Fiş Kes" kimliksiz, `onclick=fisKes()`. Sonuç alanı kaynaktan okundu (aşağıda). Yükleme ve Fiş Kes denenmedi |
| hesap planı aktarımı | `hesapPlaniAktarimAction.do`, `formFile`, `#kaydetBtn` | 05.12: `#kaydetBtn` = "Yükle" doğrulandı. `AYRAC` tek seçenek: `;` ("; (Türkçe)"). Yükle, formu `uploadHesapPlaniAktarimAction.do` adresine gönderip sayfayı yeniler; sonucun yeri denenmedi |
| mizan | `raporMizanHazirla.do`, `TARIH_ILK`/`TARIH_SON`, Rapor Türü "Excel Liste (xlsx)", "Rapor" | 05.12: tarih biçimi `gg/aa/yyyy` doğrulandı. **`TARIH_ILK` eski ve gizli formdadır**; görünen yeni formda alanlar `tarih_ilk`/`tarih_son`, rapor türü `report_type=LIST`. Ekranda Listele/tablo yok: Rapor düğmesi Excel üretir (README §4 "Excel raporları") |
| bordro dökümü | `raporPersonelSonucAction.do`, `P_YIL`, `P_AY`, Rapor Türü "EXCEL", "Rapor" | 05.12: `P_AY` değerleri `1`…`12` (OCAK=1, başta sıfır yok). Yeni formda `ay` aynı değerler, yıl `yil` (metin). Bordro listesi/icmal görülmedi: denenen şirkette işyeri yok |
| çıkış | `#guvenli_cikis_table` (frm5) | 05.12 doğrulandı: tıklanacak öğe `#guvenli_cikis_table tr[onclick]` ("GÜVENLİ ÇIKIŞ"); `logout.do?guvenliCikis=true` adresine gider. Basılmadı |
| Fatura Aktarımı, e-Defter denetimi | yok | 05.12: e-Defter uyumsuz fiş listesi ve fatura listesi yapısı aşağıda |

Harita `placeholder=true` kalır: hesap planı satırları ve firma VKN'si canlı denemede doğrulanınca kaldırılır. 05.12 durumu için aşağıdaki "Üçüncü kayıt" bölümüne bakın.

## e-Defter uyumu kontrolü (`edefter_check`, salt okuma)

Görev türü `luca_edefter_check` sunucuda, ofis panelinde ve yardımcıda hazır;
haritada `edefter_check` ekranı yokken yardımcı görevi Luca'ya gitmeden
`MAP_UNSUPPORTED` ("harita desteklemiyor") ile bitirir. Seçiciler, harita
değişikliği (PR #989) birleştikten sonra ayrı bir değişiklikle eklenecek.

Bilinen yollar (doğrulanmadı):

- Ana yol: **E-DEFTER UYUMSUZ FİŞLERİ DÜZENLEME** (`parameterBelgeTuruDuzenlemeAction`
  → Listele → `listBelgeTuruDuzenlemeAction`). Yardımcı yalnızca ayı yazar ve
  Listele'ye basar; ekrandaki düzenleme / kaydetme düğmelerine basmaz.
- Yedek: Fiş Listesi'ndeki "e-Defter kapsamında uyumsuz" süzgeci.

Harita biçimi: `edefter_check.uncompliant` (zorunlu) ve isteğe bağlı
`edefter_check.duplicate`; her biri `url`, `menu`, `ready`, `fields`,
`list_button`, `list_ready`, `row`, isteğe bağlı `total` + `total_pattern`
ve satır hücreleri (`document_no`, `document_date`, `reason`). Şema 2'de `open`
(birincil + yedek yol) ve sabit `selects` de kullanılabilir; `row` ve `total`
çerçeve içi seçici (`#frm3 >> …`) olabilir. Klasik arayüzde ekran `frm3`'e
yüklenir.

## Üçüncü kayıt (05.12.2026, #1070): gerçek müşavir hesabı, sanal deneme mükellefi, salt okuma

Pilot ofisin gerçek Luca hesabıyla önce ofisin sanal deneme mükellefinde (tek dönem, fişsiz, alt hesapsız yeni hesap planı) bakıldı. Orada görülemeyenler (alt hesaplar, dolu cari ve bordro ekranı) kullanıcının izniyle verisi dolu bir mükellefte **yalnız bakılarak** tamamlandı: rapor üretilmedi, form gönderilmedi, hiçbir yazan düğmeye basılmadı. Değerler maskelendi; burada yalnız yapı var.

| # | Madde | Sonuç |
|---|---|---|
| 1 | Hesap planı | Doğrulandı (aşağıda). Alt hesap satırları dolu mükellefte görüldü |
| 2 | Firma ve dönem | Doğrulandı: `SirketCombo` seçenek yazısında VKN yok |
| 3 | Satırlı fiş raporları | Deneme mükellefinde Excel üretildi ama fiş olmadığı için sütun başlıkları görülmedi. Dolu mükellefte rapor üretilmedi; aynı bilgiyi veren ekrandaki hesap hareketi listesinin sütunları aşağıda. Excel başlıkları hâlâ açık |
| 4 | Mizan | Doğrulandı: Excel düzeni aşağıda |
| 5 | Bordro | `P_AY` doğrulandı. Bordro İşlemleri ekranı dolu mükellefte görüldü (aşağıda). İcmal raporu üretilmedi |
| 6 | e-Defter | Oluşturma ekranı ve uyumsuz fiş listesi doğrulandı |
| 7 | Fatura listesi | İstek ve yanıt alanları Luca'nın sayfa betiğinden okundu; canlı yanıt boş (`[]`) |
| 8 | Fiş ve hesap planı aktarımı | Ekran yapısı ve sonuç alanı doğrulandı; yükleme denenmedi. Yönetici uyarısı çıkmadı |
| 9 | Çıkış | Doğrulandı, basılmadı |
| 10 | Oturum 30 dk | Bu kayıtta yeniden ölçülmedi (aşağıda) |
| 11 | Geçmiş yıllar | `sirketDonem` üzerinden doğrulandı (aşağıda); geçmiş yılda ekran açılmadı |

### Hesap planı listesi (`listHesapPlaniFrame.do`)

- Başlık tablosu `#HTBL.table-header`: Hesap Kodu, Hesap Adı, Tipi, Borç, Alacak, Borç Bakiyesi, Alacak Bakiyesi, B/A, Birim.
- Veri tablosu `#TBL.data-table`; satır `tr#tr<n>` (`onclick="sec(this, …)"`, çift tık `gonder('<kod>', 'detay')`). Hücreler: kod `td#hkTd<n>`, ad `td#td<n>`, tip `td.hidden-k2`, tutarlar `td.tl.right` (`0,00` biçimi).
- Sınıf seçimi `#hkTekSecili` (1–9) + `gonder(null,'liste')`; arama formu `form[name=hesapPlaniSearchForm]` → `POST hesapPlaniSearchAction.do`. Arama alanları: `hesapKodu`, `hesapAdi`, **`tcNo`, `vergiNo`**, `vergiDairesi`, `hesapKodu1`, `hesapKodu2`, `yil`, `ay`, `tarih1`, `tarih2`, `calismayanHesap`. Sayfa başına `sayfaBasinaKayitSayisi=150`.
- "Detay" (`open_yan_div`) yan pencerede `listHesapPlaniFisAction.do?hkod=…` açar (hesabın fişleri).
- Yazan düğmeler (basılmaz): Yeni Hesap, Hesap Düzenle, Sil, Kaydet.

### Cari Hesap Tanımları (`listHesapPlaniBaBs.do`): VKN'nin yeri

- Başlık (`.table-header`): Hesap Kodu, Hesap Adı, KDV H.K., KDV Or., Cari H.K., Vergi No, TC Kimlik No, Ülke.
- Veri tablosu `table.zebra.bordered.hover.data-table`; satır `tr[hesapid][tip]`: `tip=K` ana hesap, `tip=B` alt hesap. Detay yalnız `tip=B` satırında açılır (`selectHesapPlaniBaBsAction.do?hesap_id=…`).
- Hücreler: `td.kdv-hesap-kodu`, `td.kdv-oran`, `td.cari-hesap-kodu`, **`td.vergi-no`**, **`td.tck-no`**, `td.ulke-ad`.
- Aynı bilgi Excel olarak `cari_hesap_plani_listesi` raporuyla da alınır (README §4).
- Dolu mükellefte görülen: `tip` üç değer alır: `K` ana hesap, `A` ara hesap, `B` alt hesap. Alt hesap kodları iki biçimde geliyor: `120.X001` ve `120.001.X01` (harf ve hane sayısı ofise göre değişir; program biçimi varsaymamalı, kodu hücreden okumalı).
- `td.vergi-no` 10 haneli, `td.tck-no` 11 haneli sayı taşır; bir satırda genelde yalnız biri doludur. `td.cari-hesap-kodu` dolu mükellefte de boştu.
- Hesap planı listesinde (`listHesapPlaniFrame.do`) kod hücresinin kimliği kodun kendisini taşır (`td#hkTd<kod>`); 320 alt hesapları da aynı biçimde (`320.X001`). Dövizli mükellefte döviz sütunları ek olarak gelir.

### Hesap hareketleri (`listHesapPlaniFisAction.do?basTarihi=…&bitTarihi=…&hkod=<kod>`)

Hesap planındaki "Detay" yan penceresi. Satırlı fiş raporlarının (madde 3) ekrandaki karşılığı.

- Başlık `table.table-header.p-td-2`: Tarih, Tip, Fiş No, Evrak No, Evrak Tarihi, Fiş Açıklama, Borç (TL), Alacak (TL), Bakiye (TL); miktarlı hesapta `.miktar-sutun` (Giren, Çıkan, Kalan), dövizli hesapta `.doviz-sutun` (Borç, Alacak, Bakiye, para birimiyle).
- Veri `table.p-td-2`; satır çift tıkta `gonder('detay', …)` ile fişi açar. Bazı satırlar `hatali` sınıfı alır.
- Bakiye hücresi yön harfiyle biter: `9,99B` / `9,99A`.
- Pencerede **Hesap Kodunu Değiştir** ve **Fişlerde Hesap Kodu Değiştir** düğmeleri var; basılmaz.

### Mizan Excel'i (`rapor_tur=mizan`, `report_type=LIST`)

- 1. satır "MİZAN", 2. satır şirket adı, 3. satır dönem, 4. satır `Tarih Aralığı : gg/aa/yyyy-gg/aa/yyyy`.
- 6. satır başlık; sütunlar A HESAP KODU, B HESAP ADI, D BORÇ, E ALACAK, F BORÇ BAKİYESİ, G ALACAK BAKİYESİ (C boş). Bölme `A7`'de donuk.
- Veri 7. satırdan başlar, son satır `GENEL TOPLAM :`.
- Yevmiye ve muavin Excel'lerinde de ilk 4 satır aynı düzende; fiş yokken yevmiyede yalnız `TOPLAM :` satırı gelir.

### Bordro

- `raporPersonelSonucAction.do`: `P_AY`/`ay` değerleri `1`…`12`. İşyeri yoksa `P_ISYERI_ID` boş gelir.
- `listBolumBordro.do` işyeri yokken form yerine yalnız şu uyarıyı gösterir: "Bu müsteriye ait bir İŞYERİ bulunmadığı için BORDRO işlemlerine giremezsiniz…". Program bunu "işyeri yok" diye tanımalı.
- `raporPersonelIcmalAction.do?type=bolumsuz` (Aylık Bordro İcmal): `P_ISYERI_ID`, `P_BOLUM_ID`, `P_AY`, `P_BORDRO_ID`, `P_SIGORTA_GRUP_ID`; yeni formda `isyeri_id`, `bolum_id`, `ay`, `yil`, `report_type` (Excel (xlsx) dahil).
- İşyeri olan mükellefte `listBolumBordro.do`: üstte `yil`, `isyeriId` (işyeri sayısı kadar seçenek), `bolumId`. Ay tablosu `table.form_table.table-header` başlıkları: Bordro Ayı, Personel, Bordro, Puantaj G., İ. Gün, Yemek, F.M.Gün, F.M.Saat, N. Gün, H.Tatil, G.Tatil, Ü.İzin, Rapor, E. Gün, E. Gün Nedeni. Satırlar OCAK…ARALIK (12 satır); sayılar `0` / `0,00` biçiminde.
- Ay satırındaki puantaj alanları: `isGunu`, `yemek`, `fazlaMesaiGun`, `fazlaMesaiSaat`, `normalGun`, `haftaTatili`, `genelTatil`, `ucretliIzin`, `raporGun`, `eksikGun`, `eksikGunNeden` (29 seçenek). Gizli alanlar: `ISTIRAHAT_CALISMA`, `ISYERI_PUANTAJI`, `seciliAy`, `puantajAy`.
- Bu ekranda **Bordro Hesapla, Aydan Hesapla, Bordroları Sil, Puantaj Kaydet, Puantajları Sil, Takvimleri Sil, E-Bildirge, Vergi Mahsup** düğmeleri var. Hepsi yazar ya da gönderir; program bu ekranı yalnız okumak için açabilir.
- Bordro Dökümü ekranında **"E-Postaları Gönder"**, "E-Posta Adreslerini Kaydet", "Rapor Düzen Kaydet" düğmeleri var; program bunlara dokunmamalı.

### e-Defter

- **E-Defter Oluşturma ve İmzalama** (`eDefterNetteArsivIsteDefterimAction.do`): `ay`, `yil` (22 yıl), `eDefterGonderilmeDurumu`, `eDefterPaketYuklemeTercihi`, `defterGonderimTercihi`, `seciliSirketlerParam`. Düğmeler: Yenile, Filtre, Listele (`filtreKaydet(); sirketListesiGetir();`: filtreyi kaydeder ve **bütün şirketleri** listeler), E-Defter Durum Kontrol, **E-Defter İndir, E-Defter Gönder, GİB e-Defter Paket Sil**. Program yalnız görüntüler; Listele dahil hiçbirine basmaz.
- **E-DEFTER UYUMSUZ FİŞLERİ DÜZENLEME** (`parameterBelgeTuruDuzenlemeAction.do`): form `POST listBelgeTuruDuzenlemeAction.do`; alanlar `FIS_TARIHI_BAS`, `FIS_TARIHI_BIT` (zorunlu, `gg/aa/yyyy`), `EDEFTER_UYUMSUZ` (onay kutusu), `EDEFTER_UYUMSUZ_FISLER` (7 hata türü), `HESAP_KODU`, `SAYFA_NO`, `SAYFADAKI_KAYIT_SAYISI`. "Listele" = `gonder()` = formu gönderir.
- Sonuç ekranı: başlık tablosu `#btDuzenleme.table-header` (Sıra, Fiş No, Değişmeyen Fiş No, Fiş Tarihi, Hesap Kodu, Borç, Alacak, Açıklama, Evrak No, Evrak Tarihi, BT, Ödeme Türü, Durum). Kayıt yoksa `.alert-container .alert.alert-warning` içinde "Kayıt bulunamadı.". Sonuç ekranında **Kaydet, Toplu Değer Ata, Aktar** düğmeleri var; basılmaz.

### Fatura listesi (`gib530.do?tur=ortak_fatura_alis`)

- Liste `POST gib530/fatura_list.jq`, gövde düz JSON: arama penceresinden (`#arama-window-div`) `baslangic`, `bitis`, `vkn` (sayı), `belgeNo`, `unvan`, `entegrasyonTur`, `muhasebelesmis`, `belgeTuru`, `sayfaNo`; ayrıca `tur` (menü türü), `gelirGider`, `sinif`, `sirket_id`.
- Yanıt dizi; satır alanları (betikten): `belge_turu`, `belge_numarasi`, `alici_vkn_tckn` (sayı; 10 haneye sıfırla doldurulur), `alici_unvan_ad_soyad`, `belge_tarihi`, `onay_durumu`, `entegrasyon_tur`, `fis_id`, `fis_no`, `mukerrer_sayisi`, `iptal_itiraz`, `iptal_itiraz_durumu`, `turmob_iptal_itiraz`, `turmob_iptal_itiraz_durum`. Boş sonuç `[]`.
- Liste tablosu `.tab-1 .data-table` (`table.faturaList`); satır hücreleri: seçim, belge türü, (ortak ekranda entegrasyon), belge no, `td.vknTckn`, `td.unvan`, tarih, onay durumu. Mükerrer ya da olumsuz satır `red-bg muhasebelestirme-kapali` alır.
- Ekranda **Belge Sil, Muhasebeleştir, Seçilenleri İndir** ve GİB/entegratör şifre alanları var; program yalnız listeyi okur.
- Açılışta ayrıca `isletme/defter_beyan_json.jq` (belge türü, kayıt türü, KDV oranı sözlükleri), `genel/sozluk.jq`, `gib530/son_belge_tarihi.jq` çağrılır.

### Fiş aktarımı (`listFisAktarimAction.do`)

- Dosya alanı `input[name=fisAktarim]`; "Yükle" = `fisAktarimExcelYukle()` (kimliksiz). Excel sütunları sırasıyla: Fiş No, Fiş Tarihi, Fiş Açıklama, Hesap Kodu, Evrak No, Evrak Tarihi, Detay Açıklama, Borç, Alacak, Miktar, Belge Türü, Para Birimi, Kur, Döviz Tutar, TC/Vergi No.
- Dosya tarayıcıda ayrıştırılır, her fiş bir `.fis-aktarim` bloğu olur (seçim `.secim`, satırlar `.detaylar tr`, toplamlar `.toplam_borc`/`.toplam_alacak`).
- "Fiş Kes" = `fisKes()`: seçili her blok için `POST muhasebe/fis_kes.jq` `{donem_id, params:{fisNo, fisTarihi, fisAciklama, fisTipi, borc, alacak, taslakId, detaylar:[…]}}`. Yanıt `success` / `error` / `warning` metni taşır; metin o bloğun **`.message-div`** alanına `span.success|.error|.warning` olarak yazılır, başarılı blok ekrandan kaldırılır, sonda toplam mesaj (`hataliBasariliMesajBas`) çıkar.
- Diğer yazan düğmeler: Taslak Kaydet, Taslak Sil, Fişi Kaldır.

### Geçmiş yıllar

- `frm4.sirketDonem` her şirket için bütün dönemleri tutar (README §3); birden çok dönemi olan şirketlerde dönemler yeniden eskiye sıralı.
- Geçmiş yıla geçiş şirket geçişiyle aynı: `DonemCombo` seçilir, `formSubmit(null,0)` → `TopFrameAction.do?SIRKET_ID=…&DONEM_ID=…`. Sonra `__SESSION.DONEM_ID`/`DONEM_BAS` kontrol edilir.
- Geçmiş yılda ekran açılıp bakılmadı.

### Oturum (#1058)

Bu kayıtta yeniden ölçülmedi: oturumu 30 dakika boş bırakma denemesi, kullanıcı mükellef değiştirdiği için yarıda kaldı. README §1'deki önceki ölçüm (1.790.000 ms, `frm3` içinde `#yenile_window`) geçerli.

### Haritada `placeholder` kaldırılabilecek ekranlar (ayrı PR)

| Ekran | Durum |
|---|---|
| çıkış | hazır: `#guvenli_cikis_table tr[onclick]` |
| bordro dökümü | hazır: `P_AY` 1–12. Bordro İşlemleri ekranı yalnız okunur |
| hesap planı aktarımı | ekran hazır (`formFile`, `AYRAC=;`, `#kaydetBtn`); yükleme sonucu denenmedi |
| mizan | haritadaki `TARIH_ILK`/`TARIH_SON` gizli eski formda; yeni formun `tarih_ilk`/`tarih_son` + `report_type=LIST` alanlarına geçilmeli. Excel düzeni doğrulandı |
| firma / dönem | seçici hazır; ama VKN seçenek yazısında olmadığı için firma doğrulaması seçenek yazısına dayanamaz |
| hesap planı | liste seçicileri hazır; cari VKN'si `listHesapPlaniBaBs.do` `td.vergi-no` hücresinden okunmalı. Alt hesap satırları dolu mükellefte görüldü; kod biçimi ofise göre değişir |
| fiş aktarım | seçiciler ve sonuç alanı hazır (`.message-div`); `#fis-kes-btn` bu ekranda yok, `fisKes()` düğmesi kullanılmalı. Yazma denenmedi |

## Dördüncü kayıt (07.12.2026, #1073): devam listesi, salt okuma

Pilot ofisin Luca hesabıyla, sanal deneme mükellefinde bakıldı. Ekranlar kendi adresleriyle açılıp okundu; hiçbir düğmeye basılmadı, form gönderilmedi, dosya seçilmedi. Not: `luca.do` ana çerçevesi aynı oturumda ikinci kez açılınca "LUCA HATA: Lütfen sayfayı yenilemeyin." verir; çerçeve içi adresler (`TopFrameAction.do`, `menu.do`, ekran adresleri) tek başına açılabilir.

### Fiş Kes ve Yükle akışı (`listFisAktarimAction.do`, betik `javascript/fisAktarim2.js`), #1031

Düzeltme: üçüncü kayıtta "dosya tarayıcıda ayrıştırılır" yazılmıştı; doğrusu **sunucuda** ayrıştırılır.

**Yükle (`fisAktarimExcelYukle()`):**

1. Dosya `input[name=fisAktarim]` alanından alınır; yoksa uyarı: "Lütfen yüklenecek excel dosyasını seçiniz."
2. `POST genel/excel_parser.jq?parseType=3`, gövde `multipart/form-data`: `excelFile`, `columns` (15 sütun başlığı), `jsonProperties` (`fisNo, fisTarihi, fisAciklama, hesapKodu, evrakNo, evrakTarihi, detayAciklama, borc, alacak, miktar, belgeTuru, doviz, kur, dovizTutar, tcVergiNo`).
3. Yanıt `res.data.json` satır dizisidir. Bu adım Luca'ya **fiş yazmaz**; yalnız önizleme üretir. Hata: "Dosya okunurken hata oluştu." (genel uyarı kutusu).
4. Satırlar fiş no ve tarihe göre fişlere toplanır, `#scroll` içine her fiş bir `.fis-aktarim` bloğu olarak çizilir. Bir dosyadan en çok **50 fiş** alınır (fazlası atılır, uyarı çıkar).
5. İlerleme ve özet metinleri `.luca_board_div` kutusuna yazılır (kapatma `button.kapat-btn`): "Excelde N adet satır bulundu." vb.

**Önizleme bloğu (ara kontrol noktası):**

| Bilgi | Seçici (`.fis-aktarim` içinde) |
|---|---|
| seçim kutusu | `input.secim` |
| fiş no / tarih / tip / açıklama | `#fisNo` (metin), `#fisTarihi`, `#fisTipi` (3 Mahsup, 1 Tahsil, 2 Tediye, 0 Açılış, 4 Kapanış), `#fisAciklama` |
| satırlar | `tbody.detaylar tr` (kimlik `detaylar_<sıra>`) |
| satır alanları | `.hesapKodu`, `.evrakNo`, `.evrakTarihi`, `.belgeturkod`, `.tcVergiNo`, `.aciklama`, `.borcTutar`, `.alacakTutar`, `.miktarTutar`, `.paraBirimi`, `.kur`, `.dovizTutar` |
| toplamlar | `.toplam_borc`, `.toplam_alacak` |
| fiş başına sonuç ve hata | `.message-div` içinde `span.success` / `span.error` / `span.warning` |
| taslaktan gelen fiş | bloğun `taslakid` özelliği |

Aynı kimlikler (`#fisNo` vb.) her blokta yinelenir; seçici her zaman blok içinde aranmalı.

**Yükleme sonrası kendiliğinden doğrulama (`validateFis()`):** her blok için `.message-div` temizlenir, hata varsa bloğun seçimi kaldırılır ve şu metinlerden biri yazılır:

- "Lütfen N. detay satırında belge türünü giriniz." (evrak no ya da tarihi var, belge türü yok)
- "Lütfen N. detay satırında evrak tarihi yada evrak numarasını giriniz." (belge türü var, ikisi de yok)
- TC/Vergi No dolu ama şirket ayarı kapalıysa (`genel/sirket_prop_getir.jq`, `prop=muh.fis.ozellik`): "TC/Vergi No bilgilerinin aktarılabilmesi için … 'TC/Vergi No' sütununu göster seçeneği aktif olmalıdır."

**Fiş Kes (`fisKes()`):**

1. Önce `validateFis()`; seçili blok yoksa "Lütfen muhasebeleşecek fişleri seçiniz."
2. Seçili bloklar **sırayla, tek tek** gönderilir: `POST muhasebe/fis_kes.jq`, `application/json`, gövde `{donem_id, params:{fisNo, fisTarihi, fisAciklama, fisTipi, borc, alacak, taslakId, detaylar:[{hesapKodu, evrakNo, evrakTarihi, borc, alacak, miktar, belgeTuru, doviz, kur, dovizTutar, detayAciklama, tcVergiNo}]}}`.
3. İstek atılmadan durduran denetimler (metin `.message-div`'e yazılır): satırsız fiş ("Fişe ait detay bulunmadığı için fiş kesilemez."), Mahsup/Tahsil/Tediye fişinde 400'den fazla satır ("Fişe ait 400 den fazla detay bulunduğu için fiş kesilemez."), geçersiz belge türü.
4. Yanıt: `res.success` → blok ekrandan **kaldırılır**; `res.error` / `res.warning` → blok kalır, metin `.message-div`'e yazılır. Yani işlem sonunda ekranda kalan bloklar kesilemeyenlerdir.
5. Sonda toplam: "N adet fiş kesildi." / "N adet fiş kesilirken hata alındı." (genel uyarı ve `.luca_board_div`).

**Öteki yazan uçlar (basılmaz):** `muhasebe/fis_aktarim_taslak_kaydet.jq`, `muhasebe/fis_aktarim_taslak_sil.jq`.

**Ara kontrolcü için sonuç:** yükleme ile fiş kesme iki ayrı adımdır. Yüklemeden sonra blok sayısı, blok başına satır sayısı, toplamlar ve `.message-div` hataları okunup HAKAN'daki beklenen değerlerle karşılaştırılabilir; uyuşmazsa "Fiş Kes" hiç çalıştırılmaz. Kesmeden sonra kalan blok sayısı = hatalı fiş sayısı. Yükleme ve kesme denenmedi.

### Mükellef kartı (#952)

- **Bütün şirketleri VKN'siyle veren tek ekran ya da servis bulunamadı.** `genel/sirket_list.jq` ve `genel/sirket_listesi.jq` yalnız `[{value, label}]` döner (iç şirket no, kısa ad); `sirket_listesi.jq` en çok 200 satır verir, `sirket_list.jq` hepsini. `frm4.sirketDonem` satırında da VKN yok (0: şirket no, 1: kısa ad, 2: tek haneli kod, 3–4: boş, sonra dönem dörtlüleri).
- Kart bilgisi **seçili şirket için** `menuSelectSirketAction.do` ("MÜŞTERİ BİLGİLERİ") ekranından okunur. Yani her mükellef için önce şirket seçilir (README §3), sonra bu ekran açılır.
- Değerler giriş alanında değil, düz hücrede durur: `table.form_table` içinde etiket hücresi, hemen sağında değer hücresi. Etiketler: Kısa Ad*, Vergi No (10 hane), Uzun Ad*, Vergi Dairesi, TC Kimlik No, Açıklama, Hukuki Statü (`select[name=HUKUKI_STATU]`, kapalı), Faaliyet Kodu, Sosyal Güvenlik Kurumu (`select[name=SOSYAL_GUVENLIK_KURUMU]`, kapalı), Sicil Numarası, Mesleki Teşekkül, Mesleki Teşekkül Üye No. Altta "GEÇMİŞ YIL ZARARLARI" tablosu (Yıl, Diğer Zarar, İstisna Zarar; 5 satır). Hücrelerin sınıfı ve kimliği yok; **etiket metniyle** eşleştirilmeli.
- Gizli alanlar: `ID` (şirket no), `AKTIF`, `VERGI_DAIRESI`, `FAALIYET_ID`.
- Üst sekmeler: Dönem (`menuListDonemAction.do`), Ortaklar (`menuListSirketOrtakAction.do`), Adres (`menuAddSirketAdres.do`), İletişim (`menuAddSirketIletisim.do`), Kontak (`menuListSirketKontakAction.do`).
- İletişim ekranı düzenleme formudur; değerler giriş alanlarının `value` özelliğinden okunur: `TEL1`, `CEP`, `FAX`, `EMAIL`, `WEB`, `ACIKLAMA`. Adres: `ADRES`, `CADDE`, `SOKAK`, `SEMT`, `POSTA_KODU`, `IL_KODU`, `ILCE_KODU`, `ADRES_NO`. İki ekranda da **Kaydet** düğmesi var; basılmaz.
- Kuruluş ve kapanış tarihi bu ekranlarda yok; dönem başlangıç/bitişleri `sirketDonem` ya da Dönem sekmesinden alınabilir (Dönem sekmesi açılmadı).

### TÜRMOB e-Belge kontör bakiyesi (#949)

- Servis: `POST musteri/turmob_get_kontor.jq`, form gövdesi `sirket_id=<şirket no>`. Yanıt `{"kontor": <sayı>}`. Sanal mükellefte denendi, 200 döndü. Sayı eksiye düşebilir (betik `-20` altını ayrıca ele alıyor).
- Ekranda: `gib530.do?tur=turmob_satis` / `turmob_alis` ekranında fatura getirme (`gonder(...)`) sırasında `kontor_kontrol_et()` çağrılır ve genel uyarı kutusuna (`.alert-container .alert.alert-info`) "Kalan kontör sayısı: N" yazar. Kontör `-20` altındaysa "Kontör kalmayan firmalar için sorgulama yapılamaz" hatası çıkar.
- En kolay yol servisi doğrudan çağırmak: ekran açmaya ve düğmeye basmaya gerek yok, yalnız `sirket_id` gerekir (şirket değiştirmeden başka şirket için denenmedi).
- Aynı betikte GİB kullanıcı bilgisini döndüren bir uç var (`genel/gib_sifre_getir.jq`). **Program bunu hiçbir zaman çağırmamalı.**

### QR Fatura (#958)

- Yol: `gib530.do?tur=qr_satis` / `qr_alis` → `#qr-tarama-btn` ("QR İle Fatura Yükle", `gonder('qr-tarama')`) → açılır pencere `qrFaturaAction.do?type=desktop` (pencere adı `qrWindow`). Betik `javascript/qrFatura.js`.
- Pencerede tek giriş alanı: `textarea#qr-reader`. Karekod okuyucu metni buraya "yazar"; yazma bitince (500 ms) metin JSON olarak ayrıştırılır. Enter, Tab, Shift, Alt ve Caps Lock tuşları sayfada engelli.
- Beklenen JSON anahtarları (küçük harfe çevrilir): `vkntckn` (satıcı), `avkntckn` (alıcı), `senaryo`, `tip`, `tarih`, `no`, `ettn`, `parabirimi`, `malhizmettoplam`, `kdvmatrah(0|1|8|10|18|20)`, `hesaplanankdv(1|8|10|18|20)`, `vergidahil`, `odenecek`; serbest meslek için `brutucret`, `tahsilkdv`, `kdvtevkifat`, `gvstopaj`, `kdvtutari`, `netucret`, `tahsilat`.
- Veri tipi: `netucret`/`brutucret`/`kdvtevkifat` varsa 2 (serbest meslek), `yakit` varsa 3 (akaryakıt fişi), yoksa 1 (fatura).
- Zorunlu alanlar: `ettn`, `vkntckn`, `avkntckn`, `tarih`, `no` (tip 3'te ayrıca `senaryo`, `tip`). Eksikse "Hatalı fatura verisi! … boş olamaz!!" uyarısı. Aynı `ettn` ikinci kez eklenmez.
- Her okunan belge `#faturaBilgi` içine bir `.faturaDiv` olur: `data` özelliği gönderilecek JSON'dur, satırlar `.row.<anahtar> .value`, sonuç alanı `.resultDiv`.
- Düğmeler: Temizle (`temizle()`), Yenile (`yenile()`), **Faturaları Gönder** (`#gonderBtn`, `gonder()`). Gönder her `.faturaDiv` için sırayla `POST qr/fatura_kaydet.jq` (`application/json`; belge JSON'u + `sirket_id`, `dataTip`) atar; `res.success` → blok `basarili` sınıfı alır, `res.error` → `basarisiz`; metin `.resultDiv`'e yazılır. Bitince `#gonderBtn` kapanır.
- Program yalnız `#qr-reader` alanını doldurup önizlemeyi okuyabilir; **Gönder'e kullanıcı basar**. Doldurma ve gönderme denenmedi.

### e-Defter uyum kontrolü: `edefter_check.uncompliant` seçicileri

Giriş ekranı sanal mükellefte yeniden okundu. "Listele" bu kayıtta **basılmadı** (kullanıcı onayı yok); sonuç tablosunun başlıkları üçüncü kayıttan (boş sonuç) biliniyor, satır hücreleri hâlâ görülmedi.

| Harita alanı | Değer | Durum |
|---|---|---|
| `url` | `parameterBelgeTuruDuzenlemeAction.do` (ekran başlığı "BELGE TÜRÜ DÜZENLEME") | doğrulandı |
| `menu` | "E-DEFTER UYUMSUZ FİŞLERİ DÜZENLEME" | menüden |
| `ready` | `form#belgeTuruDuzenlemeForm` (`name` aynı) | doğrulandı |
| `fields` | `#FIS_TARIHI_BAS`, `#FIS_TARIHI_BIT` (`gg/aa/yyyy`, açılışta boş), `#EDEFTER_UYUMSUZ` (onay kutusu, `onclick=edefterUyumsuz()`), `select[name=EDEFTER_UYUMSUZ_FISLER]`, `#HESAP_KODU`, `select[name=SAYFA_NO]` (1–100), `select[name=SAYFADAKI_KAYIT_SAYISI]` (10…250, 1000) | doğrulandı |
| `list_button` | sınıfsız, kimliksiz `button` ("Listele", `onclick="gonder(); return false;"`); metinle bulunmalı | doğrulandı |
| gönderim | `gonder()` = `document.forms[0].submit()` → `POST listBelgeTuruDuzenlemeAction.do`, `target=_self` (aynı çerçeve yeniden yüklenir) | betikten |
| `list_ready` | `#btDuzenleme.table-header` ya da `.alert-container .alert.alert-warning` ("Kayıt bulunamadı.") | üçüncü kayıttan |
| `row`, `document_no`, `document_date`, `reason` | sütun sırası başlıktan biliniyor (Sıra, Fiş No, Değişmeyen Fiş No, Fiş Tarihi, Hesap Kodu, Borç, Alacak, Açıklama, Evrak No, Evrak Tarihi, BT, Ödeme Türü, Durum); satır ve hücre seçicileri **görülmedi** | açık |
| `total` | sayfa seçimi var, toplam kayıt alanı görülmedi | açık |

Dikkat edilecekler:

- `#EDEFTER_UYUMSUZ` işaretlenince `.ss` sınıflı süzgeçler (`EVRAK_NO_DOLU`, `EVRAK_TARIHI_DOLU`, `EVRAK_TARIHI_BOS`, `BELGE_TURU_BOS`, `ODEME_TURU_BOS`, `ENTEGRASYON_FISLERI`, `HESAP_KODU`) kapanır ve `tr#EDEFTER_UYUMSUZ_FISLER_TR` görünür.
- `EDEFTER_UYUMSUZ_FISLER` seçiminin `id` özelliği yok, yalnız `name` var; seçici `name` ile yazılmalı. Seçenek değerleri hata kodlarıdır: `20041` belge türü tanımı yok, `20042` evrak no ve tarihi girilmeli, `20044` birden fazla belge, `20045` birden fazla belge türü, `20046` 100'den fazla fatura, `20047` birden fazla ödeme yöntemi, `20048` belge türü fatura olan birden fazla belge. İşaret kaldırılınca değer `0` olur.
- **Liste her seferinde tek hata kodu için gelir.** Bütün uyumsuzluklar için 7 kod sırayla listelenmeli.
- Ayrı bir "mükerrer" (`duplicate`) ekranı yok. Ona en yakın olanlar bu seçimin `20044` ve `20048` kodlarıdır; `edefter_check.duplicate` aynı ekranın bu kodlarla çağrılması olarak tanımlanabilir.
- Sonuç ekranındaki Kaydet, Toplu Değer Ata, Aktar düğmelerine basılmaz.

### Oturum süresi (yeniden ölçüm)

Sanal mükellefte bir ekran açılıp 32 dakika hiç dokunulmadan bırakıldı, sonra tek bir yoklama yapıldı.

- 32. dakikada oturum **düşmüştü**. Sayfadaki sayaç değeri yine `timeout = 1790000` ms (29 dk 50 sn). Yani sunucu süresi 30 dakika dolayında; tam dakika tek yoklamayla ölçülemez (her yoklama süreyi sıfırlar).
- Düşmüş oturumda servis: HTTP 200, gövde `{"online": "ok", "session": "err", "kullanici_id": null, "musteri_id": null}`.
- Düşmüş oturumda ekran adresi: HTTP 200, 385 baytlık sayfa; tek işi `top.location = "giris.do"` (başlık `_/\_/\_/\_`). Yönlendirme HTTP düzeyinde değil, betikle.
- Sayaç: `StartSessionTimerToDisplay()` iki zamanlayıcı kurar: `timeout - alertBeforeSeconds` anında `displayOverlay(); displayTextActive();` (uyarı, "Yenile"), `timeout` anında `displayOverlay(); displayTextTimedOut();` (parola penceresi). `TOPLU_BEYAN` ya da `top.MOBILE` açıkken kurulmaz.
- Ekran ana çerçevenin (`luca.do`) dışında tek başına açıldığında pencereler (`#yenile_window`, `#parola_yenile_window`) **çıkmadı**; yalnız perde göründü. Pencereler `frm3` içinde, ana çerçeve varken oluşuyor (README §1). Program oturumun bittiğini pencereye değil, yukarıdaki servis yanıtına bakarak anlamalı.

## Beşinci kayıt (07.12.2026 öğleden sonra, #1073 kalan iki madde)

Boş deneme şirketinde, kullanıcının açık onayıyla 2 alt hesap ve 2 mahsup fişi (ikişer satır) açıldı; aşağıdakiler bu deneme verisiyle okundu. Gerçek mükellefte hiçbir düğmeye basılmadı.

### Elle fiş girişi (yan bulgu, deneme şirketinde doğrulandı)

- **Alt hesap zorunlu.** Fiş satırına ana (kebir) hesap yazılamaz: "Seçmiş olduğunuz hesap alt hesap değildir!". `muhasebe/hesap_plani_listesi.jq` yanıtındaki `tipi` ana hesapta `K`, alt hesapta `B`. Yeni açılan şirkette hiç `B` hesap olmayabilir.
- **Alt hesap açma:** `listHesapPlaniFrame.do` → "Yeni Hesap" (`#hesapDiv`: `UST_HESAP_KODU`, `islem=yeni`, `HESAP_KODU`, `HESAP_ADI`, `BIRIM`, `BAKIYE_SEKLI`, `AKTIF`) → Kaydet = `POST addHesapPlaniAction.do` (form; `json=1`, kodda nokta varsa `N=B`, yoksa `N=K`). Yanıt `{success|error, result}`.
- **Fiş başlığı:** `addFis.do` → Kaydet = `POST addFisAction.do` (`FIS_TARIHI`, `TIP_ID`, `AKTIF`, `ACIKLAMA`, `GIRIS_SEKLI`, `FIS_KODU`). **Başlık bu adımda kaydedilir** (fiş numarası verilir, satırsız fiş listede görünür); yanıt satır ekranıdır.
- **Fiş satırları:** form `fisDetayFormArray` → `POST islemFisDetayAction.do`. Satırlar `table#TBL` içinde, `tr#tr<N>`; alanlar `HESAP_KODU` (`#hk<N>`), `HESAP_ADI` (`#ha<N>`, salt okunur), `EVRAK_NO`, `EVRAK_TARIHI`, `BELGE_TUR_KOD`, `VERGI_NO`, `ACIKLAMA` (`#ac<N>`), `BORC` (`#Borc<N>`), `ALACAK` (`#Alacak<N>`), `MIKTAR`, gizli `ID`, `HESAP_ID`. Yeni satır `addRow(byId('TBL'))`. Kaydet = `gonder('kaydet')`; fiş dengesizse `confirm` sorar (`FIS_DENGELI=0`).
- Hesap adı, kod alanının `blur` olayında `frm6` çerçevesindeki listeden (`listAltHesapTempAction.do`, `hp2.getTextHesapAd`) doldurulur. Yeni açılan alt hesap bu çerçeve yenilenmeden tanınmaz.
- Fiş ekranları `parent.frames['frm4'].dOBJ` (dönem denetimi) ve `frm6` olmadan çalışmaz; ana çerçevenin dışında açılırsa Kaydet hata verir.

### Excel raporları (`report_type=LIST`), sütun başlıkları

İstek gövdesindeki `form`, ekrandaki `.yeni-rapor-paremetreleri` alanlarının tamamıdır (`form2json`), üstüne `donem_id`, `sirket_id`, `tur` eklenir. "Tümü" seçili çoklu seçimler `null`, `doviz` `["tl"]` gönderilir. Üçünde de `Content-Type: application/xlsx`, bölme dondurma yok, tarih hücreleri Excel seri numarasıdır (metin değil).

| `rapor_tur` | Ekran | Tarih alanları | Düzen |
| --- | --- | --- | --- |
| `detay_fis_listesi` | `raporFisDokumu.do` | `fis_tarihi_ilk`, `fis_tarihi_son` | Üst bilgi satırları **yok**. Her fiş bir blok: 1. satır A `Fiş Tipi /Fiş No :   <tip> / <no> …` (tek hücre), D para birimi. 2. satır başlık: A HESAP KODU, B HESAP ADI, C AÇIKLAMA, D BORÇ, E ALACAK (F başlıksız, satırlarda para birimi). Sonra satırlar, sonra `GENEL TOPLAM :`, sonra boş satır |
| `yevmiye_defteri` | `raporYevmiye.do` | `tarih_bas`, `tarih_bit` | İlk 4 satır mizandaki gibi (ad, şirket, `Dönem :`, `Tarih Aralığı :`). Her fiş bir blok: A `<no>-----<no>-----<TİP>-----<tarih>…` (tek hücre), D para birimi. Başlık: A HESAP KODU, B HESAP ADI, C AÇIKLAMA, D DETAY, E BORÇ, F ALACAK. Ana hesap satırında tutar E/F'de; alt hesap satırı girintili (`   100.01`) ve tutarı D (DETAY) sütununda. Blok sonu: `FİŞ AÇIKLAMA :` (B'de açıklama), `TOPLAM :`, boş satır |
| `muavin` | `raporMizanDetayHazirla.do` | `tarih_ilk`, `tarih_son` | İlk 4 satır aynı. Her hesap bir blok: A `<kod> <ad>` (tek hücre), E para birimi. Başlık: A TARİH, B TİP, C FİŞ NO, D AÇIKLAMA, E BORÇ, F ALACAK, G BAKİYE, H B/A. Blok sonu: `Nakli Yekün Hariç :`, `Genel Toplam :`, boş satır |

- Dövizli/miktarlı seçeneklerde rapor türü değişir: `yevmiye_dovizli`, `muavin_dovizli`, `muavin_dovizli_miktarli`.
- Yevmiye ekranında `report_type` seçenekleri: PDF, DOCX, ODT, LIST, RTF (XLSX yok). Detay fiş ve muavinde XLSX de var.
- LIST çıktısında toplam satırlarının sayısal hücreleri `0` geldi (detay fiş `GENEL TOPLAM`, muavin `Genel Toplam`/`Nakli Yekün`, muavin BAKİYE ve B/A sütunları). Toplam ve bakiye bu dosyadan okunmamalı; satırlardan hesaplanmalı.

### e-Defter uyumsuz fiş listesi (#964), satır seçicileri

- Parametre ekranı `parameterBelgeTuruDuzenlemeAction.do` ana çerçeve dışında açılınca `top.location = "giris.do"` döndürüyor (oturum açıkken bile). Liste doğrudan istenebilir.
- `POST listBelgeTuruDuzenlemeAction.do` (form): `FIS_TARIHI_BAS`, `FIS_TARIHI_BIT`, `HESAP_KODU`, `SAYFA_NO`, `SAYFADAKI_KAYIT_SAYISI`, `EDEFTER_UYUMSUZ=1`, `EDEFTER_UYUMSUZ_FISLER=1`. **`EDEFTER_UYUMSUZ` gönderilmezse başlık gelir ama satır gelmez.** Diğer süzgeçler: `EVRAK_NO_DOLU`, `EVRAK_TARIHI_DOLU`, `BELGE_TURU_BOS`, `ENTEGRASYON_FISLERI`, `ODEME_TURU_BOS`.
- Sayfada `id="btDuzenleme"` **iki kez** var: başlık tablosu (`table#btDuzenleme.table-header`) ve veri tablosu (`div#scroll > table#btDuzenleme.data-table`). Veri için `#scroll table` kullanılmalı.
- Satır: `tr[kod]` (`kod` 1'den başlayan sıra; sınıf `pasif hand`). Bir fiş satırı (bacak) = bir `tr`.

| Hücre | İçerik | Seçici |
| --- | --- | --- |
| 0 | seçim kutusu | `input.ss[name=item]#check_<i>` |
| 1 | Sıra | gizli `input[name=FIS_ID]`, `input[name=FIS_DETAY_ID]` aynı hücrede |
| 2 | Fiş No | metin |
| 3 | Değişmeyen Fiş No | metin (fişin `uniqueFisId` değeri, `#` olmadan) |
| 4 | Fiş Tarihi | `gg/aa/yyyy` |
| 5 | Hesap Kodu | `<kod> <ad>` tek hücrede |
| 6, 7 | Borç, Alacak | `9,99` biçimi |
| 8 | Açıklama | metin |
| 9 | Evrak No | `input.i2[name=EVRAK_NO]#EVRAK_NO_<i>` |
| 10 | Evrak Tarihi | `input.i2[name=EVRAK_TARIHI]#EVRAK_TARIHI_<i>` |
| 11 | BT | `input.i2[name=BELGE_TURU]#BELGE_TURU_<i>` (`maxlength=2`, tıklanınca `belgeTurAc(this)`) |
| 12 | Ödeme Türü | `input.i2[name=ODEME_YONTEMI]#ODEME_YONTEMI_<i>` |
| 13 | Durum | `td#durum_<i>`; örnek metin "Belge Türü , Evrak No, Evrak Tarihi boş olamaz." |

- `<i>` 0'dan, `kod` 1'den başlar. Sayfalama: "Sayfa No: N", `oncekiSayfa()`, `sonrakiSayfa()`. Toplam satırı ya da kayıt sayısı yazısı yok.
- Kaydet = `gonder('Kaydet')` → `updateFisDetay()` → satır başına `BelgeTurDWR.kaydet(FIS_ID, FIS_DETAY_ID, EVRAK_NO, EVRAK_TARIHI, BELGE_TURU, ODEME_YONTEMI)`. Hata metni aynı satırın `#durum_<i>` hücresine kırmızı yazılır; `ORA-20999:` ile başlayan yanıt "E-Defter Verileri Değiştirilemez." olarak gösterilir. Bitince "Kaydetme işlemi tamamlandı." (basılmadı).
