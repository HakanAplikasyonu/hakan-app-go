// Package sgknotices keeps the SGK işe giriş / işten çıkış bildirgesi
// records of a taxpayer's employees (denetim-sgk A2): the date, whether and
// when the müşavir filed the notice in e-Bildirge, the SGK exit reason code
// and a note. It computes each notice's last day, warns about notices that
// are due soon or late, and about an exit date on the payroll without an
// exit notice record (warning engine, producer control:sgk_notice).
//
// Nothing is sent to SGK: the müşavir files the notice in e-Bildirge by hand
// and marks it here. The employee's national id is never stored here; the
// list shows the masked TCKN of the employees row.
package sgknotices

// ExitCode is one SGK işten ayrılış nedeni (e-Bildirge "İşten Ayrılış
// Nedeni" listesi).
type ExitCode struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// ExitCodes is the fixed catalog of SGK exit reason codes, in code order.
//
// Kaynak: SGK e-Bildirge işten ayrılış bildirgesindeki "İşten Ayrılış
// Nedeni" listesi (yaygın bilinen resmî liste). Repoda ve docs altında bu
// listenin bir kopyası yoktu; liste SGK'nın güncel ekranıyla doğrulanmalı
// (özellikle 06/07'nin listede olmadığı, 39–50 arası kodların adları ve
// 29'un 42–50'ye bölünmesinden sonra hâlâ seçilip seçilemediği).
var ExitCodes = []ExitCode{
	{"01", "Deneme süreli iş sözleşmesinin işverence feshi"},
	{"02", "Deneme süreli iş sözleşmesinin işçi tarafından feshi"},
	{"03", "Belirsiz süreli iş sözleşmesinin işçi tarafından feshi (istifa)"},
	{"04", "Belirsiz süreli iş sözleşmesinin işveren tarafından haklı sebep bildirilmeden feshi"},
	{"05", "Belirli süreli iş sözleşmesinin sona ermesi"},
	{"08", "Emeklilik (yaşlılık) veya toptan ödeme nedeniyle"},
	{"09", "Malulen emeklilik nedeniyle"},
	{"10", "Ölüm"},
	{"11", "İş kazası sonucu ölüm"},
	{"12", "Askerlik"},
	{"13", "Kadın işçinin evlenmesi"},
	{"14", "Emeklilik için yaş dışında diğer şartların tamamlanması"},
	{"15", "Toplu işçi çıkarma"},
	{"16", "Sözleşme sona ermeden sigortalının aynı işverene ait diğer işyerine nakli"},
	{"17", "İşyerinin kapanması"},
	{"18", "İşin sona ermesi"},
	{"19", "Mevsim bitimi (iş akdinin askıya alınması)"},
	{"20", "Kampanya bitimi (iş akdinin askıya alınması)"},
	{"21", "Statü değişikliği"},
	{"22", "Diğer nedenler"},
	{"23", "İşçi tarafından zorunlu nedenle fesih"},
	{"24", "İşçi tarafından sağlık nedeniyle fesih"},
	{"25", "İşçi tarafından işverenin ahlak ve iyi niyet kurallarına aykırı davranışı nedeniyle fesih"},
	{"26", "Disiplin kurulu kararı ile fesih"},
	{"27", "İşveren tarafından zorunlu nedenlerle ve tutukluluk nedeniyle fesih"},
	{"28", "İşveren tarafından sağlık nedeniyle fesih"},
	{"29", "İşveren tarafından ahlak ve iyi niyet kurallarına aykırı davranış nedeniyle fesih"},
	{"30", "Vize süresinin bitimi"},
	{"31", "Borçlar Kanunu, Sendikalar Kanunu, Grev ve Lokavt Kanunu kapsamında kendi istek ve kusuru dışında fesih"},
	{"32", "4046 sayılı Kanunun 21. maddesine göre özelleştirme nedeniyle fesih"},
	{"33", "Gazeteci tarafından sözleşmenin feshi"},
	{"34", "İşyerinin devri, işin veya işyerinin niteliğinin değişmesi nedeniyle fesih"},
	{"35", "6495 sayılı Kanun nedeniyle devlet memurluğuna geçenler"},
	{"36", "KHK ile işyerinin kapatılması"},
	{"37", "KHK ile kamu görevinden çıkarma"},
	{"38", "Doğum nedeniyle işten ayrılma"},
	{"39", "696 sayılı KHK ile kamu işçiliğine geçiş"},
	{"40", "696 sayılı KHK ile kamu işçiliğine geçilmemesi nedeniyle çıkış"},
	{"41", "Resmî ihale ile alınan işlerde işin devam etmesine rağmen ihale süresinin sona ermesi"},
	{"42", "4857 sayılı Kanunun 25/II-(a) bendi kapsamında işveren tarafından fesih"},
	{"43", "4857 sayılı Kanunun 25/II-(b) bendi kapsamında işveren tarafından fesih"},
	{"44", "4857 sayılı Kanunun 25/II-(c) bendi kapsamında işveren tarafından fesih"},
	{"45", "4857 sayılı Kanunun 25/II-(d) bendi kapsamında işveren tarafından fesih"},
	{"46", "4857 sayılı Kanunun 25/II-(e) bendi kapsamında işveren tarafından fesih"},
	{"47", "4857 sayılı Kanunun 25/II-(f) bendi kapsamında işveren tarafından fesih"},
	{"48", "4857 sayılı Kanunun 25/II-(g) bendi kapsamında işveren tarafından fesih"},
	{"49", "4857 sayılı Kanunun 25/II-(h) bendi kapsamında işveren tarafından fesih"},
	{"50", "4857 sayılı Kanunun 25/II-(ı) bendi kapsamında işveren tarafından fesih"},
}

var exitByCode = func() map[string]ExitCode {
	m := make(map[string]ExitCode, len(ExitCodes))
	for _, c := range ExitCodes {
		m[c.Code] = c
	}
	return m
}()

// LookupExitCode returns the catalog entry of code ("03").
func LookupExitCode(code string) (ExitCode, bool) {
	c, ok := exitByCode[code]
	return c, ok
}
