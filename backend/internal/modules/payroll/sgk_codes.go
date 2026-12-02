package payroll

import "regexp"

// SGK hizmet listesi kod katalogları (APHB / MUHSGK hizmet bildirimi).
//
// Repoda resmî bir kaynak dosyası yoktur; listeler SGK'nın e-Bildirge ve
// MUHSGK ekranlarındaki bilinen kodlardır. KAYNAKLA DOĞRULANMALI: SGK
// listeyi genelgeyle değiştirebilir (ör. 28 / 29 pandemi kodları). Katalog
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

// DocumentTypes are the 4/a belge türleri.
var DocumentTypes = []Code{
	{"01", "Tüm sigorta kollarına tabi çalışanlar"},
	{"02", "Sosyal güvenlik destek primine tabi çalışanlar (SGDP)"},
	{"04", "Maden yer altı sürekli çalışanlar"},
	{"05", "Maden yer altı gruplar arası çalışanlar"},
	{"06", "Kısmi sigorta kollarına tabi yabancı uyruklu sigortalılar"},
	{"07", "Çıraklar"},
	{"12", "Uluslararası sözleşmesi olmayan yabancı uyruklu sigortalılar"},
	{"13", "Tüm sigorta kollarına tabi olup işsizlik sigortası primi kesilmeyenler"},
	{"14", "Cezaevi çalışanları"},
	{"19", "Stajyerler"},
}

// MissingDayReasons are the eksik gün nedenleri.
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
	{"13", "Diğer nedenler"},
	{"15", "Devamsızlık"},
	{"16", "Fesih tarihinde çalışmamış"},
	{"17", "Ev hizmetlerinde 30 günden az çalışma"},
	{"18", "Kısa çalışma ödeneği"},
	{"19", "Ücretsiz doğum izni"},
	{"20", "Ücretsiz yol izni"},
	{"21", "Diğer ücretsiz izin"},
	{"22", "5434 SK ek 76, GM 192"},
	{"23", "Yarım çalışma ödeneği"},
	{"24", "Yarım çalışma ödeneği ve diğer nedenler"},
	{"25", "Diğer belge / kanun türlerinden gün tamamlama"},
	{"26", "Kısmi istihdama izin verilen yabancı uyruklu sigortalı"},
	{"27", "Kısa çalışma ödeneği ve diğer nedenler"},
	{"28", "Pandemi ücretsiz izin"},
	{"29", "Pandemi ücretsiz izin ve diğer nedenler"},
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
