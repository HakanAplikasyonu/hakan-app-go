package i18n

import "strings"

// Locale is a supported BCP-47 short code.
type Locale string

const (
	LocaleTR Locale = "tr"
	LocaleEN Locale = "en"
)

// JobFailed is the text stored on a failed background job (bulk action,
// import, export) and shown to its user. The cause (database, storage or
// Go error text) goes to the server log only.
func JobFailed(locale Locale) string {
	if locale == LocaleEN {
		return "The job could not be completed. The cause is in the server log."
	}
	return "İş tamamlanamadı. Nedeni sunucu günlüğüne yazıldı."
}

// Normalize returns a supported locale or the fallback.
func Normalize(locale string) Locale {
	switch strings.ToLower(strings.TrimSpace(locale)) {
	case "en":
		return LocaleEN
	default:
		return LocaleTR
	}
}

var catalogs = map[Locale]map[string]string{
	LocaleTR: trCatalog,
	LocaleEN: enCatalog,
}

// Translate resolves a dotted key for the locale with en fallback.
func Translate(locale Locale, key string) string {
	if v, ok := catalogs[locale][key]; ok && v != "" {
		return v
	}
	if locale != LocaleEN {
		if v, ok := catalogs[LocaleEN][key]; ok {
			return v
		}
	}
	return key
}

var trCatalog = map[string]string{
	"users.uuid": "UUID", "users.email": "E-posta", "users.name": "Ad",
	"users.surname": "Soyad", "users.status": "Durum", "users.created_at": "Oluşturulma",
	"users.locale": "Dil", "users.role_slugs": "Roller", "users.role": "Rol",
	"roles.uuid": "UUID", "roles.name": "Ad", "roles.slug": "Slug",
	"roles.is_system": "Sistem rolü", "roles.created_at": "Oluşturulma",
	"roles.description": "Açıklama", "roles.permission_slugs": "İzinler",
	"organizations.uuid": "UUID", "organizations.name": "Ad", "organizations.slug": "Slug",
	"organizations.status": "Durum", "organizations.access_ends_at": "Erişim bitişi", "organizations.created_at": "Oluşturulma",
	"notifications.uuid": "UUID", "notifications.channel": "Kanal",
	"notifications.status": "Durum", "notifications.priority": "Öncelik",
	"notifications.title": "Başlık", "notifications.created_at": "Oluşturulma",
	"notifications.read_at": "Okunma", "notifications.unread": "Okunmamış",
	"activity.action": "İşlem", "activity.resource": "Kaynak",
	"activity.actor": "Kullanıcı", "activity.created_at": "Tarih",
	"common.yes": "Evet", "common.no": "Hayır",
	"users.status.active": "Aktif", "users.status.disabled": "Pasif", "users.status.pending": "Beklemede",
	"export.document":                     "Dışa aktarma",
	"export.generated_at":                 "Oluşturulma",
	"export.title.platform.users":         "Kullanıcılar dışa aktarma",
	"export.title.platform.roles":         "Roller dışa aktarma",
	"export.title.platform.notifications": "Bildirimler dışa aktarma",
	"export.title.platform.activity":      "Etkinlik günlüğü dışa aktarma",
	"resources.platform.users":            "Kullanıcılar",
	"resources.platform.roles":            "Roller",
	"resources.platform.notifications":    "Bildirimler",
	"resources.platform.activity":         "Etkinlik günlüğü",
	"resources.platform.organizations":    "Organizasyonlar",
	"export.format.pdf":                   "PDF",
	"export.format.xlsx":                  "Excel",
	"export.format.csv":                   "CSV",
	"export.format.json":                  "JSON",
	// Mizan dışa aktarımı (#669 E).
	"trial_balance.title": "Mizan", "trial_balance.live_title": "Canlı mizan", "trial_balance.code": "Hesap kodu", "trial_balance.name": "Hesap adı",
	"trial_balance.debit": "Borç", "trial_balance.credit": "Alacak",
	"trial_balance.debit_balance": "Borç bakiyesi", "trial_balance.credit_balance": "Alacak bakiyesi",
	"trial_balance.previous_balance": "Önceki bakiye", "trial_balance.change": "Değişim",
}

var enCatalog = map[string]string{
	"users.uuid": "UUID", "users.email": "Email", "users.name": "First name",
	"users.surname": "Last name", "users.status": "Status", "users.created_at": "Created",
	"users.locale": "Locale", "users.role_slugs": "Roles", "users.role": "Role",
	"roles.uuid": "UUID", "roles.name": "Name", "roles.slug": "Slug",
	"roles.is_system": "System role", "roles.created_at": "Created",
	"roles.description": "Description", "roles.permission_slugs": "Permissions",
	"organizations.uuid": "UUID", "organizations.name": "Name", "organizations.slug": "Slug",
	"organizations.status": "Status", "organizations.access_ends_at": "Access ends", "organizations.created_at": "Created",
	"notifications.uuid": "UUID", "notifications.channel": "Channel",
	"notifications.status": "Status", "notifications.priority": "Priority",
	"notifications.title": "Title", "notifications.created_at": "Created",
	"notifications.read_at": "Read at", "notifications.unread": "Unread",
	"activity.action": "Action", "activity.resource": "Resource",
	"activity.actor": "User", "activity.created_at": "Date",
	"common.yes": "Yes", "common.no": "No",
	"users.status.active": "Active", "users.status.disabled": "Disabled", "users.status.pending": "Pending",
	"export.document":                     "Export",
	"export.generated_at":                 "Generated",
	"export.title.platform.users":         "Users export",
	"export.title.platform.roles":         "Roles export",
	"export.title.platform.notifications": "Notifications export",
	"export.title.platform.activity":      "Activity log export",
	"resources.platform.users":            "Users",
	"resources.platform.roles":            "Roles",
	"resources.platform.notifications":    "Notifications",
	"resources.platform.activity":         "Activity log",
	"resources.platform.organizations":    "Organizations",
	"export.format.pdf":                   "PDF",
	"export.format.xlsx":                  "Excel",
	"export.format.csv":                   "CSV",
	"export.format.json":                  "JSON",
	// Trial balance export (#669 E).
	"trial_balance.title": "Trial balance", "trial_balance.live_title": "Live trial balance", "trial_balance.code": "Account code", "trial_balance.name": "Account name",
	"trial_balance.debit": "Debit", "trial_balance.credit": "Credit",
	"trial_balance.debit_balance": "Debit balance", "trial_balance.credit_balance": "Credit balance",
	"trial_balance.previous_balance": "Previous balance", "trial_balance.change": "Change",
}
