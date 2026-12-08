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
| firma / dönem | `SirketCombo`, `DonemCombo` (frm4) | kutular kayıtla doğrulandı; VKN'nin seçenek yazısında geçtiği tahmin |
| "Bir daha gösterme" | frm3'teki düğmeler | kayıtla doğrulandı |
| hesap planı | `listHesapPlaniFrame.do`, `HESAP_KODU` | satır, kod, ad, VKN hücreleri bilinmiyor |
| fiş aktarım | `listFisAktarimAction.do`, "Fiş Aktarım", `fisAktarim`, "Yükle", `#fis-kes-btn` | sonuç alanı bilinmiyor; Fiş Kes davranışı tahmin |
| hesap planı aktarımı | `hesapPlaniAktarimAction.do`, `formFile`, `#kaydetBtn` | `AYRAC` değerleri ve sonuç alanı bilinmiyor |
| mizan | `raporMizanHazirla.do`, `TARIH_ILK`/`TARIH_SON`, Rapor Türü "Excel Liste (xlsx)", "Rapor" | tarih biçimi tahmin |
| bordro dökümü | `raporPersonelSonucAction.do`, `P_YIL`, `P_AY`, Rapor Türü "EXCEL", "Rapor" | ay seçeneğinin değeri tahmin |
| çıkış | `#guvenli_cikis_table` (frm5) | tıklanacak öğe tahmin |
| Fatura Aktarımı, e-Defter denetimi | yok | kayıtta ekran yok |

Harita `placeholder=true` kalır: hesap planı satırları ve firma VKN'si canlı denemede doğrulanınca kaldırılır.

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

## Canlıda okunan yapı (2026-12-08, deneme şirketi, yalnız okuma)

**Hesap Planı Listesi** (`listHesapPlaniFrame.do`, `#frm3` içinde; süzünce adres `hesapPlaniSearchAction.do`):

- Form `hesapPlaniSearchForm`. Sınıf seçimi `#hkTekSecili` (1–9; değişince liste kendiliğinden yenilenir). Ek süzgeçler: `#kebirDeger`, `#hesapKodu`, `#hesapAdi`, `#tcNo`, `#vergiNo`, `#hesapKodu1`, `#hesapKodu2`, `#calismayanHesap`.
- Tablo `#TBL`, satır `tr[id^='tr']`. Hücreler: 1 hesap kodu, 2 hesap adı, 3 tür (`Ana` / `Alt`), sonrakiler borç, alacak, bakiyeler.
- Sayfa başına 150 kayıt (`#sayfaBasinaKayitSayisi`, gizli). Tek sayfada `div.alert.alert-info` içinde "N. sayfada M adet kayıt listeleniyor." yazar. Sayfa gezme: `onceki()` ve `sonraki()` çağıran "Önceki Sayfa" / "Sonraki Sayfa" denetimleri, gizli `sayfaNo` alanı. Yardımcı dolu sayfada `[onclick*='sonraki()']` ile ilerler; liste değişmezse son sayfa sayar. 150'den uzun gerçek listede henüz denenmedi; sınıf değişince `sayfaNo` sıfırlanıyor mu bilinmiyor.
- Liste son seçilen sınıfı hatırlar.
- Luca fişi yalnız türü `Alt` olan hesaba keser. Planda olmayan ya da `Ana` kalan koda "<kod> alt hesap değildir" der; bu yanıt "altında hesap var" anlamına gelmez.

**Hesap Planı CSV Dosya Girişi** (`hesapPlaniAktarimAction.do`):

- Form `hesapPlaniAktarimForm`, `multipart/form-data`, yükleme `uploadHesapPlaniAktarimAction.do`. Alanlar: `#AYRAC` (tek seçenek `;`), `input[name='formFile']`, `#kaydetBtn` (Yükle), "Şablon İndir" (`hesapPlaniDosyaIndirAction.do`), "XML" (`hesapplaniXMLTransfer.do`).
- Şablonun başlık satırı: `Hesap Kodu*;Hesap Adı*;Vergi No;Vergi Dairesi;T.C. Kimlik No;Adres;Döviz;E-Posta;Kdv Oran;Kdv Hesap Kodu`. Zorunlu: Hesap Kodu, Hesap Adı.
- Yükleme sonrası sonuç alanı hâlâ okunmadı; yardımcı sonucu hesapları yeniden okuyarak doğrular.
