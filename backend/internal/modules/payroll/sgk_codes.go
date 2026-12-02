package payroll

import "regexp"

// SGK hizmet listesi kod katalogları (APHB / MUHSGK hizmet bildirimi).
//
// Kaynaklar (kod ve ad resmî metinden):
//   - Belge türleri ve eksik gün nedenleri 01-21: Aylık Prim ve Hizmet
//     Belgesinin ... Tebliğde Değişiklik Yapılmasına Dair Tebliğ, Resmî
//     Gazete 18/8/2011 (madde 4 ve 6),
//     https://www.resmigazete.gov.tr/eskiler/2011/08/20110818-11.htm
//   - 21 adı ("Diğer Ücretsiz İzin") ve 25: SGK SPGM genel yazısı
//     12/11/2019, E.17519684.
//   - 26: SGK e-Bildirge duyurusu (TÜRMOB sirküleri 23/12/2019 181).
//   - 27, 28, 29: SGK SPGM yazısı 10/07/2020, E.8230373.
//   - 22, 23, 24: resmî metin bulunamadı; kod ve ad e-Bildirge'deki
//     bilinen liste, doğrulanmadı.
//   - 2011 sonrası eklenen belge türleri (46, 48, 49, 50, 51 ...) SGK
//     genel yazılarında numarayla geçer, adları resmî metinde
//     bulunamadığı için listede yoktur.
//
// SSİY md. 25/1: eksik gün kodlarını SGK belirler ve duyurur. Katalog
// dışı kod API'de reddedilir; eksik bir kod buraya eklenir.

// Code is one catalog entry.
type Code struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// DefaultDocumentType: 4/a, tüm sigorta kollarına tabi çalışan.
const DefaultDocumentType = "01"

// DefaultIncentiveLaw: teşviksiz bildirim.
const DefaultIncentiveLaw = "00000"

// DocumentTypes are the 4/a belge türleri (RG 18/8/2011, madde 6).
var DocumentTypes = []Code{
	{"01", "Hizmet Akdi İle Tüm Sigorta Kollarına Tabi Çalışanlar (Yabancı uyruklu sigortalılar dahil)"},
	{"02", "Sosyal Güvenlik Destek Primine Tabi Çalışanlar"},
	{"04", "Yer Altında Sürekli Çalışanlar (Maden işyerlerinde 1/10/2008 öncesi çalışması olanlar için)"},
	{"05", "Yer Altında Gruplu Çalışanlar (Maden işyerlerinde 1/10/2008 öncesi çalışması olanlar için)"},
	{"06", "Yer Üstü Gruplu Çalışanlar (Maden işyerlerinde 1/10/2008 öncesi çalışması olanlar için)"},
	{"07", "3308 Sayılı Kanunda Belirtilen Aday Çırak, Çırak ve İşletmelerde Mesleki Eğitim Gören Öğrenciler"},
	{"12", "Geçici 20 nci Maddeye Tabi Olanlar"},
	{"13", "Tüm Sigorta Kollarına Tabi Olup İşsizlik Sigortası Primi Kesilmeyenler"},
	{"14", "Libya'da Çalışanlar"},
	{"19", "Ceza İnfaz Kurumları İle Tutukevleri Bünyesinde Oluşturulan Tesis Atölye ve Benzeri Ünitelerde Çalıştırılan Hükümlü ve Tutuklular"},
	{"20", "İstisna Akdine İstinaden Almanya'ya Götürülen Türk İşçiler"},
	{"21", "Türk İşverenler Tarafından Sosyal Güvenlik Sözleşmesi İmzalanmamış Ülkelere Götürülerek Çalıştırılan Türk İşçileri"},
	{"22", "Meslek Liselerinde Okumakta İken veya Yüksek Öğrenimleri Sırasında Zorunlu Staja Tabi Tutulan Öğrenciler ile 2547 Sayılı Kanun Uyarınca Üniversitelerde Kısmi Zamanlı Çalıştırılan Öğrenciler"},
	{"23", "Harp Malulleri İle 3713 ve 2330 Sayılı Kanunlara Göre Vazife Malullüğü Aylığı Alanlardan Kısa Vadeli Sigorta Kollarına Tabi Olanlar"},
	{"24", "Harp Malulleri İle 3713 ve 2330 Sayılı Kanunlara Göre Vazife Malullüğü Aylığı Alanlardan Kısa ve Uzun Vadeli Sigorta Kollarına Tabi Olanlar"},
	{"25", "Türkiye İş Kurumu Tarafından Düzenlenen Eğitimlere Katılan Kursiyerler"},
	{"28", "4046 Sayılı Kanunun 21 inci Maddesi Kapsamında İş Kaybı Tazminatı Alanlar"},
	{"29", "Tüm Sigorta Kollarına Tabi Çalışıp 60 Gün Fiili Hizmet Süresi Zammına Tabi Çalışanlar"},
	{"30", "İşsizlik Sigortası Hariç 60 Gün Fiili Hizmet Süresi Zammına Tabi Çalışanlar"},
	{"31", "Harp Malulleri İle 3713 ve 2330 Sayılı Kanunlara Göre Vazife Malüllüğü Aylığı Alanlardan Kısa ve Uzun Vadeli Sigorta Kollarına Tabi Olup 60 Gün Fiili Hizmet Süresi Zammına Tabi Çalışanlar"},
	{"32", "Tüm Sigorta Kollarına Tabi Çalışıp 90 Gün Fiili Hizmet Süresi Zammına Tabi Çalışanlar"},
	{"33", "İşsizlik Sigortası Hariç 90 Gün Fiili Hizmet Süresi Zammına Tabi Çalışanlar"},
	{"34", "Harp Malulleri İle 3713 ve 2330 Sayılı Kanunlara Göre Vazife Malullüğü Aylığı Alanlardan Kısa ve Uzun Vadeli Sigorta Kollarına Tabi Olup 90 Gün Fiili Hizmet Süresi Zammına Tabi Çalışanlar"},
	{"35", "Tüm Sigorta Kollarına Tabi Çalışıp 180 Gün Fiili Hizmet Süresi Zammına Tabi Çalışanlar"},
	{"36", "İşsizlik Sigortası Hariç 180 Gün Fiili Hizmet Süresi Zammına Tabi Çalışanlar"},
	{"37", "Harp Malulleri İle 3713 ve 2330 Sayılı Kanunlara Göre Vazife Malullüğü Aylığı Alanlardan Kısa ve Uzun Vadeli Sigorta Kollarına Tabi Olup 180 Gün Fiili Hizmet Süresi Zammına Tabi Çalışanlar"},
	{"39", "Birleşik Krallıkta İkamet Edenler ve İsviçre Vatandaşı Olanlardan Uzun Vadeli Sigorta Kolunun Uygulanmasını Talep Etmeyenler"},
	{"41", "Kamu İdarelerinde İş Akdi Askıda Olanlar"},
	{"42", "3308 Sayılı Kanunda Belirtilen Aday Çırak, Çırak Ve İşletmelerde Mesleki Eğitim Gören Öğrencilerden Bakmakla Yükümlü Olunmayanlar"},
	{"43", "Meslek Liselerinde Okumakta İken Veya Yüksek Öğrenimleri Sırasında Staja Tabi Tutulan Öğrenciler İle 2547 Sayılı Kanun Uyarınca Üniversitelerde Kısmi Zamanlı Çalıştırılan Öğrencilerden Bakmakla Yükümlü Olunmayanlar"},
	{"44", "Türkiye İş Kurumu Tarafından Düzenlenen Eğitimlere Katılan Kursiyerlerden Bakmakla Yükümlü Olunmayanlar"},
	{"90", "İtibari Hizmet Süresine Tabi Olarak Çalışanlar"},
	{"91", "60 gün Fiili Hizmet Süresi Zammına Tabi Olanlardan İtibari Hizmet Süresine Tabi Olarak Çalışanlar"},
	{"92", "90 gün Fiili Hizmet Süresi Zammına Tabi Olanlardan İtibari Hizmet Süresine Tabi Olarak Çalışanlar"},
}

// MissingDayReasons are the eksik gün nedenleri (02 mülga).
var MissingDayReasons = []Code{
	{"01", "İstirahat"},
	{"03", "Disiplin cezası"},
	{"04", "Gözaltına alınma"},
	{"05", "Tutukluluk"},
	{"06", "Kısmi istihdam"},
	{"07", "Puantaj kayıtları"},
	{"08", "Grev"},
	{"09", "Lokavt"},
	{"10", "Genel hayatı etkileyen olaylar"},
	{"11", "Doğal afet"},
	{"12", "Birden fazla"},
	{"13", "Diğer"},
	{"15", "Devamsızlık"},
	{"16", "Fesih tarihinde çalışmamış"},
	{"17", "Ev hizmetlerinde 30 günden az çalışma"},
	{"18", "Kısa çalışma ödeneği"},
	{"19", "Ücretsiz doğum izni"},
	{"20", "Ücretsiz yol izni"},
	{"21", "Diğer Ücretsiz İzin"},
	{"22", "5434 SK ek 76, GM 192"},                   // resmî metin bulunamadı
	{"23", "Yarım çalışma ödeneği"},                   // resmî metin bulunamadı
	{"24", "Yarım çalışma ödeneği ve diğer nedenler"}, // resmî metin bulunamadı
	{"25", "Diğer belge/kanun türlerinden gün tamamlama"},
	{"26", "Kısmi istihdama izin verilen yabancı uyruklu sigortalı"},
	{"27", "Kısa Çalışma Ödeneği ve Diğer Nedenler"},
	{"28", "Pandemi Ücretsiz İzin"},
	{"29", "Pandemi Ücretsiz İzin ve Diğer"},
}

// Free-form codes: format only (their catalogs are long or belong to
// another flow: çıkış kodu, işe giriş / işten çıkış bildirgesi).
var (
	occupationCodeRe = regexp.MustCompile(`^[0-9]{4}\.[0-9]{2,3}$`)
	incentiveLawRe   = regexp.MustCompile(`^[0-9]{5}$`)
	exitCodeRe       = regexp.MustCompile(`^[0-9]{2}$`)
)

func inCatalog(list []Code, code string) bool {
	for _, c := range list {
		if c.Code == code {
			return true
		}
	}
	return false
}

// Catalog is the API view of the code lists (the panel's select options).
type Catalog struct {
	DocumentTypes       []Code `json:"document_types"`
	MissingDayReasons   []Code `json:"missing_day_reasons"`
	DefaultDocumentType string `json:"default_document_type"`
	DefaultIncentiveLaw string `json:"default_incentive_law"`
}

// SGKCatalog returns the catalogs.
func SGKCatalog() Catalog {
	return Catalog{
		DocumentTypes: DocumentTypes, MissingDayReasons: MissingDayReasons,
		DefaultDocumentType: DefaultDocumentType, DefaultIncentiveLaw: DefaultIncentiveLaw,
	}
}
