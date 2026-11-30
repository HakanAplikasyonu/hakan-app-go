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

## İkinci kayıt (30.11.2026, klasik arayüz) ve harita revision 5

Kayıt klasik arayüzden (`auygs.luca.com.tr/Luca/luca.do`) alındı; `jqMain.do` "Luca v2.1 beta"dır ve ana sayfadaki "Luca v2.1 betaya Giriş" bağlantısıyla açılır. Klasik arayüz varsayılan kabul edildi. Kayıttaki firma ve veri değerleri repoya alınmadı.

Klasik arayüz çerçeve (frame) düzenidir: ekran `frm3`, firma/dönem `frm4`, menü `frm2`, güvenli çıkış `frm5` içinde. Yardımcı seçicileri yalnız üst belgede aradığı için harita ekranları çerçevenin kendi adresiyle açar.

| Adım | Çerçeve adresi | Haritada | Doğrulanmadı / eksik |
|---|---|---|---|
| `accounts` | `listHesapPlaniFrame.do` | hazır işareti `HESAP_KODU` | satır, kod, ad, VKN hücreleri kayıtta yok |
| `import` | `listFisAktarimAction.do` | dosya `fisAktarim`, Fiş Kes `#fis-kes-btn` | "Yükle"nin id'si/adı yok; Fiş Kes penceresi ve sonuç alanı bilinmiyor |
| `plan_import` | `hesapPlaniAktarimAction.do` | dosya `formFile`, Yükle `#kaydetBtn` | `AYRAC` seçenek değerleri ve sonuç alanı bilinmiyor |
| `mizan` | `raporMizanHazirla.do` | `TARIH_ILK` / `TARIH_SON`, Rapor Türü "Excel Liste (xlsx)", "Rapor" | tarih biçimi; şema "Listele" istiyor, ekranda yok |
| `company` | `frm4` (`SirketCombo`) | yer tutucu | çerçeve içinde; VKN'nin yeri bilinmiyor |
| `logout` | `frm5` | yer tutucu | çerçeve içinde |

Masaüstü sürümü gerektiren eksikler: çerçeve içinde arama, düğmeyi yazısıyla seçme, arayüz algılama, "Bir daha gösterme" pencerelerini kapatma, rapor ekranında isteğe bağlı Listele, accounts/import/plan_import için menüden açma.
