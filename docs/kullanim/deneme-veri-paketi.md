---
roles: []
internal: true
---

# Deneme veri paketi

> Canlı deneme için tek mükellefe bir aylık uydurma veri: faturalar, masraf fişleri, Z raporları ve banka ekstresi. Ofis bunları HAKAN'a normal ekranlardan yükler, Luca'ya aktarır ve sonucu pakete göre denetler.

Paket bir klasördür. İçinde HAKAN'ın kendi içe aktarma ekranlarının aldığı
dosyalar ve hangi dosyanın hangi sayfaya yükleneceğini, Luca'da ne
görüneceğini anlatan bir `README.txt` vardır. Komut veritabanına ya da
sunucuya dokunmaz, yalnızca dosya yazar.

Bütün cariler, vergi numaraları, IBAN, yazarkasa seri numarası ve tutarlar
uydurmadır. Yalnızca deneme mükellefinin VKN'si ve unvanı sizin verdiğiniz
değerdir; bunlar depoya yazılmaz.

## Paketi üretmek

`backend` klasöründe:

```bash
go run ./cmd/deneme-veri -out ~/Desktop/deneme-paketi -vkn <VKN> -unvan "<UNVAN>"
```

| Seçenek | Anlamı |
|---|---|
| `-out` | Dosyaların yazılacağı klasör (zorunlu). İçinde aynı adlı dosya varsa komut durur, hiçbir şeyi ezmez. |
| `-vkn` | Deneme mükellefinin VKN'si (zorunlu, 10 hane, geçerli olmalı). |
| `-unvan` | Deneme mükellefinin unvanı (zorunlu). |
| `-ay` | Ay, `YYYY-AA` biçiminde. Varsayılan `2026-11`. |
| `-seed` | Aynı seed aynı dosyaları üretir. Varsayılan `1`. |

## Paketin içi

| Dosya | Ne | HAKAN'da nereye |
|---|---|---|
| `1-faturalar.zip` | 8 satış, 8 alış faturası (UBL-TR XML; e-Fatura ve e-Arşiv), 6 cari, karışık %1 / %10 / %20 KDV | Faturalar > **e-Fatura yükle** |
| `faturalar/` | Aynı faturalar tek tek; ZIP'i yüklediyseniz bunları yüklemeyin | |
| `2-masraf-fisleri.xlsx` | 10 masraf fişi (akaryakıt, kırtasiye, yemek), kategorisiyle | Masraflar > **Excel'den yükle** |
| `3-z-raporlari.xlsx` | Ayın her günü için bir Z raporu, tek yazarkasa | Z raporları > **Excel'den yükle** |
| `4-banka-ekstresi.xlsx` | Tek TL hesabın ekstresi: tahsilat ve ödemeler faturalarla, POS girişleri Z raporlarının kart tutarıyla aynı; masraf, BSMV, vergi ödemeleri | Banka hareketleri > **Ekstre yükle** |
| `README.txt` | Yükleme sırası, fatura fatura kalemler, tür tür adet ve toplamlar | |

Faturaları önce yükleyin: cariler faturalardan açılır, banka hareketleri de
faturalarla eşleşir. Ekstrenin hesabı listede yoksa HAKAN **Listeye ekle**
önerir. Masraf ve Z raporlarını Luca'ya göndermeden önce onaylayın.

Pakette bilerek olmayanlar: döviz, iade, tevkifat, istisna ve özel matrahlı
faturalar. Fatura fişi bunları henüz kesmez; paketteki faturaların hepsi TL ve
düz satış ya da alıştır.

## Luca'da denetim

`README.txt`'deki **Luca'da ne görmelisiniz** bölümü tür tür fiş adedini,
matrahı, KDV'yi ve genel toplamı verir. Faturaların Luca'ya aktarma düzeni
**Fişler ve aktarım** sayfasında seçilir: *KDV oranına göre tek satır*
düzeninde matrah satırı sayısı faturalardaki farklı KDV oranı sayısıdır,
*kalem kalem* düzeninde kalem sayısıdır; README ikisini de yazar.
