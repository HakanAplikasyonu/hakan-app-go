// Package pushtext holds the lock-screen-safe texts of mobile push
// notifications. In-app titles/bodies may carry personal data; a push is
// visible on a locked screen, so it only ever uses the fixed texts below plus
// a small whitelist of harmless variables. Add a catalog entry per
// notification kind (template code) that should get a dedicated push text.
package pushtext

import (
	"regexp"
	"strings"
)

// SafeVars are the only template variables a push text may contain. They are
// copied into the in-app notification payload under "push_vars".
// "reason" is only ever the label of a fixed reject reason (#780), never the
// office's own words.
var SafeVars = []string{"resource", "succeeded", "reason"}

// Text is one localized push.
type Text struct {
	Title string
	Body  string
}

type pair struct{ tr, en Text }

var catalog = map[string]pair{
	"exports.ready": {
		tr: Text{"Dışa aktarım hazır", "{{resource}} dışa aktarımınız indirilmeye hazır."},
		en: Text{"Export ready", "Your {{resource}} export is ready to download."},
	},
	"imports.applied": {
		tr: Text{"İçe aktarım tamamlandı", "{{resource}} içe aktarımı tamamlandı."},
		en: Text{"Import finished", "The {{resource}} import has finished."},
	},
	// SGK e-Borcu Yoktur (luca-ajan-sozlesme 1.7): kilit ekranında mükellef
	// adı ve kod görünmez; kod resmi uygulamada açılır.
	"sgk_captcha": {
		tr: Text{"SGK güvenlik kodu", "SGK borcu yoktur yazısı için güvenlik kodunu yazın."},
		en: Text{"SGK security code", "Type the security code for the SGK no-debt letter."},
	},
	"sgk_done": {
		tr: Text{"SGK yazısı hazır", "SGK borcu yoktur yazısı mükellef arşivine kaydedildi."},
		en: Text{"SGK letter ready", "The SGK no-debt letter was saved to the client archive."},
	},
	"sgk_failed": {
		tr: Text{"SGK yazısı alınamadı", "SGK borcu yoktur yazısı alınamadı; ayrıntı uygulamada."},
		en: Text{"SGK letter not taken", "The SGK no-debt letter could not be taken; see the app."},
	},
	"sgk_offline": {
		tr: Text{"Ofis bilgisayarı kapalı", "SGK isteği sırada; ofis bilgisayarı açılınca alınacak."},
		en: Text{"Office computer offline", "The SGK request is queued until the office computer is back."},
	},
	"bulk.completed": {
		tr: Text{"Toplu işlem tamamlandı", "{{succeeded}} kayıt üzerinde toplu işlem tamamlandı."},
		en: Text{"Bulk action finished", "The bulk action on {{succeeded}} records has finished."},
	},
	// Belge görevleri (#200, #240, #241). Kilit ekranında mükellef adı ya da
	// tutar görünmez.
	"doc_tasks": {
		tr: Text{"Belge talebi", "Mali müşavirinizin sizden beklediği belgeler var."},
		en: Text{"Document request", "Your accountant is waiting for documents."},
	},
	"doc_task": {
		tr: Text{"Yeni belge talebi", "Mali müşaviriniz sizden bir belge istiyor."},
		en: Text{"New document request", "Your accountant requests a document."},
	},
	"doc_task_submitted": {
		tr: Text{"Belge yüklendi", "Bir mükellef istediğiniz belgeyi yükledi."},
		en: Text{"Document uploaded", "A client uploaded the document you requested."},
	},
	// Mobil fiş kabulü (#780 Senaryo B): mükellefin gönderdiği fiş ofise,
	// ofisin kararı mükellefe. Kilit ekranında ad ya da tutar görünmez.
	"receipt_submitted": {
		tr: Text{"Yeni fiş geldi", "Bir mükellef fiş gönderdi; onayınızı bekliyor."},
		en: Text{"New receipt", "A client sent a receipt for your approval."},
	},
	"receipt_approved": {
		tr: Text{"Fişiniz onaylandı", "Müşaviriniz gönderdiğiniz fişi onayladı."},
		en: Text{"Receipt approved", "Your accountant approved the receipt you sent."},
	},
	"receipt_rejected": {
		tr: Text{"Fişiniz kabul edilmedi", "Müşaviriniz gönderdiğiniz fişi kabul etmedi; ayrıntı uygulamada."},
		en: Text{"Receipt not accepted", "Your accountant did not accept the receipt you sent; see the app."},
	},
	// With a fixed reason (#780): the reason's label only, no name or amount.
	"receipt_rejected" + withReason: {
		tr: Text{"Fişiniz kabul edilmedi", "Müşaviriniz gönderdiğiniz fişi kabul etmedi: {{reason}}."},
		en: Text{"Receipt not accepted", "Your accountant did not accept the receipt you sent: {{reason}}."},
	},
	"warnings_blocker": {
		tr: Text{"Kritik uyarı", "Bir mükellefinizde engelleyici uyarı açıldı."},
		en: Text{"Critical warning", "A blocking warning was raised for one of your clients."},
	},
	// Luca'dan mizan / bordro çekme (luca-ajan-sozlesme 1.6): isteyen
	// müşavire. Kilit ekranında mükellef adı ya da dönem görünmez.
	"luca_report_ready": {
		tr: Text{"Luca'dan rapor geldi", "İstediğiniz rapor Luca'dan alındı ve HAKAN'a aktarıldı."},
		en: Text{"Report from Luca", "The report you asked for was pulled from Luca and imported."},
	},
	"luca_report_failed": {
		tr: Text{"Luca'dan rapor alınamadı", "İstediğiniz rapor Luca'dan alınamadı; ayrıntı uygulamada."},
		en: Text{"Report from Luca failed", "The report you asked for could not be pulled from Luca; see the app."},
	},
	"bulk.failed": {
		tr: Text{"Toplu işlem başarısız", "Bir toplu işlem tamamlanamadı."},
		en: Text{"Bulk action failed", "A bulk action could not be completed."},
	},
	// Variable-less forms: used when the "resource" / "succeeded" value is
	// missing, so these kinds never drop to the generic text (#1074).
	"exports.ready" + withoutVars: {
		tr: Text{"Dışa aktarım hazır", "Dışa aktarımınız indirilmeye hazır."},
		en: Text{"Export ready", "Your export is ready to download."},
	},
	"imports.applied" + withoutVars: {
		tr: Text{"İçe aktarım tamamlandı", "İçe aktarımınız tamamlandı."},
		en: Text{"Import finished", "Your import has finished."},
	},
	"bulk.completed" + withoutVars: {
		tr: Text{"Toplu işlem tamamlandı", "Başlattığınız toplu işlem tamamlandı."},
		en: Text{"Bulk action finished", "The bulk action you started has finished."},
	},
	// KDV (#1074). The office hears about a finding or a finished report
	// run; these rows carry no kind, so they are found by their source
	// event. No taxpayer name or amount on the lock screen.
	"vat.threshold_exceeded": {
		tr: Text{"KDV eşiği aşıldı", "Bir mükellefinizde tahmini KDV ofis eşiğini aştı."},
		en: Text{"VAT threshold exceeded", "The estimated VAT of one of your clients passed the office threshold."},
	},
	"vat.status_changed": {
		tr: Text{"KDV durumu değişti", "Bir mükellefinizin KDV durumu, mükellefe bildirilenden farklı çıktı."},
		en: Text{"VAT status changed", "The VAT outcome of one of your clients differs from what the client was told."},
	},
	"vat.report_ready": {
		tr: Text{"KDV raporu hazır", "Mükelleflerinizin KDV durumu hazırlandı; ayrıntı uygulamada."},
		en: Text{"VAT report ready", "The VAT status of your clients is ready; see the app."},
	},
	// To the mükellef: the office's VAT information.
	"vat_notice": {
		tr: Text{"KDV bilgilendirmesi", "Mali müşaviriniz KDV durumunuzu bildirdi."},
		en: Text{"VAT update", "Your accountant sent your VAT status."},
	},
	"late_purchase_invoice": {
		tr: Text{"Geç gelen alış faturası işlendi", "Bir mükellefin geç gelen alış faturası başka bir ayın KDV beyanına alındı."},
		en: Text{"Late purchase invoice processed", "A client's late purchase invoice was moved to another month's VAT return."},
	},
	// e-Tebligat (#955) goes to the office and to the mükellef, so the text
	// names neither side. The rows share the kind "official_notice"; the
	// text is found by the template code.
	"official_notices.recorded": {
		tr: Text{"Yeni tebligat", "Yeni bir tebligat kaydedildi; ayrıntı uygulamada."},
		en: Text{"New official notice", "A new official notice was recorded; see the app."},
	},
	"official_notices.due": {
		tr: Text{"Tebligatın son günü yaklaşıyor", "Bir tebligatın cevap ya da dava süresi dolmak üzere."},
		en: Text{"Official notice deadline near", "The time to answer or sue for an official notice is about to end."},
	},
	// Desktop agent: found by the template code (the kind is "agents").
	"agents.offline": {
		tr: Text{"Masaüstü ajanı bağlantısı koptu", "Ofis bilgisayarındaki ajandan bir süredir haber alınamıyor."},
		en: Text{"Desktop agent went offline", "The agent on the office computer has been silent for a while."},
	},
	// Automation rule message to the mükellef; the rule's own words stay in
	// the app.
	"automation": {
		tr: Text{"Mali müşavirinizden mesaj", "Mali müşaviriniz size bir hatırlatma gönderdi."},
		en: Text{"Message from your accountant", "Your accountant sent you a reminder."},
	},
	"auth.welcome": {
		tr: Text{"Hoş geldiniz", "Hesabınız kullanıma hazır."},
		en: Text{"Welcome", "Your account is ready to use."},
	},
	"auth.profile_updated": {
		tr: Text{"Profiliniz güncellendi", "Hesap bilgileriniz değiştirildi."},
		en: Text{"Profile updated", "Your account details were changed."},
	},
	"customers.assigned": {
		tr: Text{"Müşteri atandı", "Size bir müşteri atandı."},
		en: Text{"Customer assigned", "A customer was assigned to you."},
	},
	"customers.status_blocked": {
		tr: Text{"Müşteri engellendi", "Size atanmış bir müşteri engellendi."},
		en: Text{"Customer blocked", "A customer assigned to you was blocked."},
	},
	"conversations.assigned": {
		tr: Text{"Konuşma atandı", "Bir konuşma size atandı."},
		en: Text{"Conversation assigned", "A conversation was assigned to you."},
	},
	"ai.pipeline.escalated": {
		tr: Text{"Konuşma ekibe iletildi", "Bir konuşma ekibinize iletildi."},
		en: Text{"Conversation handed over", "A conversation was handed over to your team."},
	},
	"ai.draft.pending": {
		tr: Text{"Yanıt taslağı bekliyor", "İncelemeniz için yeni bir yanıt taslağı var."},
		en: Text{"Draft awaiting review", "A new reply draft is waiting for your review."},
	},
	"notifications.test": {
		tr: Text{"Test bildirimi", "Bu bir test bildirimidir."},
		en: Text{"Test notification", "This is a test notification."},
	},
	// A message an administrator writes by hand; found by the source event.
	"notifications.send": {
		tr: Text{"Yönetici mesajı", "Yöneticinizden yeni bir mesaj var."},
		en: Text{"Message from your administrator", "You have a new message from your administrator."},
	},
}

// withReason suffixes the catalog entry of a kind used when the "reason"
// variable is set.
const withReason = "+reason"

// withoutVars suffixes the catalog entry of a kind used when a variable of
// its main text is missing.
const withoutVars = "+plain"

var fallback = pair{
	tr: Text{"Bildirim", "Yeni bir bildiriminiz var."},
	en: Text{"Notification", "You have a new notification."},
}

var placeholderRE = regexp.MustCompile(`\{\{\s*\.?([a-zA-Z0-9_]+)\s*\}\}`)

// For renders the push for a notification kind (e.g. "exports.ready") in
// locale ("tr" | "en"; anything else → "tr"). Unknown kinds get a generic
// text. Only SafeVars are substituted; a text whose variables are missing
// falls back to the kind's variable-less text (the generic one when it has
// none), so no "{{…}}" or empty gap leaks.
func For(kind, locale string, vars map[string]string) Text {
	// A kind with a reason variant uses it when a reason is given (#780).
	if strings.TrimSpace(vars["reason"]) != "" {
		if _, ok := catalog[kind+withReason]; ok {
			kind += withReason
		}
	}
	p, ok := catalog[kind]
	if !ok {
		p = fallback
	}
	t := p.tr
	fb := fallback.tr
	if strings.EqualFold(strings.TrimSpace(locale), "en") {
		t = p.en
		fb = fallback.en
	}
	safe := map[string]string{}
	for _, k := range SafeVars {
		if v := strings.TrimSpace(vars[k]); v != "" {
			safe[k] = v
		}
	}
	title := render(t.Title, safe)
	body := render(t.Body, safe)
	if plain, ok := catalog[kind+withoutVars]; ok && (title == "" || body == "") {
		// A variable is missing: the kind's own variable-less text.
		pt := plain.tr
		if strings.EqualFold(strings.TrimSpace(locale), "en") {
			pt = plain.en
		}
		if title == "" {
			title = pt.Title
		}
		if body == "" {
			body = pt.Body
		}
	}
	if title == "" {
		title = fb.Title
	}
	if body == "" {
		body = fb.Body
	}
	return Text{Title: title, Body: body}
}

// render substitutes vars; returns "" when any placeholder has no value.
func render(tpl string, vars map[string]string) string {
	missing := false
	out := placeholderRE.ReplaceAllStringFunc(tpl, func(m string) string {
		v := vars[strings.ToLower(placeholderRE.FindStringSubmatch(m)[1])]
		if v == "" {
			missing = true
		}
		return v
	})
	if missing {
		return ""
	}
	return strings.TrimSpace(out)
}

// Known reports whether kind has a dedicated text.
func Known(kind string) bool {
	_, ok := catalog[kind]
	return ok
}

// Resolve picks the catalog key of a notification from its identifiers, in
// order: payload kind, template code, source event. The first one with a
// dedicated text wins; with none, the first non-empty one is returned (it
// gets the generic text).
func Resolve(candidates ...string) string {
	first := ""
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if Known(c) {
			return c
		}
		if first == "" {
			first = c
		}
	}
	return first
}
