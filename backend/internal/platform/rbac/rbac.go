package rbac

// Role slugs (seeded).
const (
	RoleSuperAdmin = "super_admin"
	RoleCMSUser    = "cms_user"
)

// Permission slugs (seeded).
const (
	PermPlatformUsersRead                 = "platform.users.read"
	PermPlatformLegalManage               = "platform.legal.manage"
	PermPlatformUsersWrite                = "platform.users.write"
	PermPlatformUsersExport               = "platform.users.export"
	PermPlatformUsersImport               = "platform.users.import"
	PermPlatformUsersBulkDisable          = "platform.users.bulk.disable"
	PermPlatformUsersBulkEnable           = "platform.users.bulk.enable"
	PermPlatformUsersImpersonate          = "platform.users.impersonate"
	PermPlatformRolesRead                 = "platform.roles.read"
	PermPlatformRolesWrite                = "platform.roles.write"
	PermPlatformRolesExport               = "platform.roles.export"
	PermPlatformRolesImport               = "platform.roles.import"
	PermPlatformRolesBulkDelete           = "platform.roles.bulk.delete"
	PermPlatformOrganizationsRead         = "platform.organizations.read"
	PermPlatformOrganizationsWrite        = "platform.organizations.write"
	PermPlatformTaxpayersRead             = "platform.taxpayers.read"
	PermPlatformTaxpayersWrite            = "platform.taxpayers.write"
	PermPlatformBulkRead                  = "platform.bulk.read"
	PermPlatformNotificationsRead         = "platform.notifications.read"
	PermPlatformNotificationsReadAll      = "platform.notifications.read_all"
	PermPlatformNotificationsExport       = "platform.notifications.export"
	PermPlatformSettingsRead              = "platform.settings.read"
	PermPlatformSettingsWrite             = "platform.settings.write"
	PermPlatformActivityRead              = "platform.activity.read"
	PermPlatformImportsRead               = "platform.imports.read"
	PermPlatformExportsRead               = "platform.exports.read"
	PermPlatformStorageRead               = "platform.storage.read"
	PermPlatformStorageWrite              = "platform.storage.write"
	PermPlatformLogsRead                  = "platform.logs.read"
	PermPlatformLogsWrite                 = "platform.logs.write"
	PermPlatformAccessRead                = "platform.access.read"
	PermPlatformAccessWrite               = "platform.access.write"
	PermPlatformIntegrationsGitHubRead    = "platform.integrations.github.read"
	PermPlatformIntegrationsGitHubWrite   = "platform.integrations.github.write"
	PermPlatformIntegrationsGoogleRead    = "platform.integrations.google.read"
	PermPlatformIntegrationsGoogleWrite   = "platform.integrations.google.write"
	PermPlatformIntegrationsFacebookRead  = "platform.integrations.facebook.read"
	PermPlatformIntegrationsFacebookWrite = "platform.integrations.facebook.write"
	PermPlatformIntegrationsAppleRead     = "platform.integrations.apple.read"
	PermPlatformIntegrationsAppleWrite    = "platform.integrations.apple.write"
	PermPlatformAuthSettingsRead          = "platform.auth.settings.read"
	PermPlatformAuthSettingsWrite         = "platform.auth.settings.write"
	PermAuthSession                       = "auth.session"
	PermNotificationsRead                 = "notifications.read"
	PermNotificationsManage               = "notifications.manage"
	PermTenantSettingsRead                = "tenant.settings.read"
	PermTenantSettingsWrite               = "tenant.settings.write"
	PermTenantMembersRead                 = "tenant.members.read"
	PermTenantMembersWrite                = "tenant.members.write"
	PermTenantRolesRead                   = "tenant.roles.read"
	PermTenantRolesWrite                  = "tenant.roles.write"
	PermTenantEngagementsRead             = "tenant.engagements.read"
	PermTenantEngagementsWrite            = "tenant.engagements.write"
	// PermTenantEngagementsReadAll reaches every engagement of the office
	// without an assignment (issue #2).
	PermTenantEngagementsReadAll = "tenant.engagements.read_all"
	PermTenantAIUsageRead        = "tenant.ai.usage.read"
	PermTenantWarningsRead       = "tenant.warnings.read"
	PermTenantWarningsWrite      = "tenant.warnings.write"
	PermTenantWarningRulesWrite  = "tenant.warning_rules.write"
	// Fatura okuma ve UBL yükleme (issue #11).
	PermTenantInvoicesRead        = "tenant.invoices.read"
	PermTenantInvoicesWrite       = "tenant.invoices.write"
	PermTenantReviewRead          = "tenant.review.read"
	PermTenantReviewDecide        = "tenant.review.decide"
	PermTenantReviewSettingsWrite = "tenant.review.settings.write"
	// Excel içe aktarma (issue #22).
	PermTenantExcelImportsRead   = "tenant.excel_imports.read"
	PermTenantExcelImportsWrite  = "tenant.excel_imports.write"
	PermTenantExcelImportsCommit = "tenant.excel_imports.commit"
	// Fiş yakalama (issue #23).
	PermTenantReceiptsRead    = "tenant.receipts.read"
	PermTenantReceiptsWrite   = "tenant.receipts.write"
	PermTenantReceiptsApprove = "tenant.receipts.approve"
	// AI dönem özeti (issue #35).
	PermTenantSummariesRead    = "tenant.summaries.read"
	PermTenantSummariesWrite   = "tenant.summaries.write"
	PermTenantSummariesApprove = "tenant.summaries.approve"
	// Bank statements and movements (#19, #20).
	PermTenantBankRead  = "tenant.bank.read"
	PermTenantBankWrite = "tenant.bank.write"
	// Hedef hesap planı (issue #30).
	PermTenantAccountPlanRead  = "tenant.account_plan.read"
	PermTenantAccountPlanWrite = "tenant.account_plan.write"
	// Dönem yönetimi (issue #32): hazırlık durumu ve kilit, değişiklik talebi kararı.
	PermTenantPeriodsRead          = "tenant.periods.read"
	PermTenantPeriodsLock          = "tenant.periods.lock"
	PermTenantChangeRequestsDecide = "tenant.change_requests.decide"
	// Eksik belge görevleri (issue #36).
	PermTenantDocTasksRead  = "tenant.doc_tasks.read"
	PermTenantDocTasksWrite = "tenant.doc_tasks.write"
	// Hesap kodu kuralları (issue #25).
	PermTenantAccountRulesRead  = "tenant.account_rules.read"
	PermTenantAccountRulesWrite = "tenant.account_rules.write"
	// KDV erken uyarı (issue #33): tahmini okuma; uyarıyı çalıştırma ve
	// açılış devreden KDV'si girme.
	PermTenantVATRead  = "tenant.vat.read"
	PermTenantVATWrite = "tenant.vat.write"
	// Masaüstü yerel ajanı (issue #51): kayıt, heartbeat ve liste.
	PermTenantAgentsRead  = "tenant.agents.read"
	PermTenantAgentsWrite = "tenant.agents.write"
	// KVKK (issue #57): veri işleyen sözleşmesini ofis adına kabul.
	PermTenantLegalAccept = "tenant.legal.accept"
	// Yevmiye taslağı ve muhasebe programı çıktısı (issue #143, #26).
	PermTenantJournalsRead   = "tenant.journals.read"
	PermTenantJournalsWrite  = "tenant.journals.write"
	PermTenantJournalsExport = "tenant.journals.export"
	// PermTenantJournalsApprove: the final check of a draft (#566); a
	// stajyer prepares drafts with write, the müşavir approves.
	PermTenantJournalsApprove = "tenant.journals.approve"
	// Personel, bordro ve SGK (issue #382).
	PermTenantPayrollRead  = "tenant.payroll.read"
	PermTenantPayrollWrite = "tenant.payroll.write"
	// PermTenantPayrollSGKExport: the SGK service list file (APHB / MUHSGK),
	// the only place the full TCKN is opened.
	PermTenantPayrollSGKExport = "tenant.payroll.sgk_export"
	// Beyanname önizlemesi ve beyan kayıtları (issue #390).
	PermTenantTaxReturnsRead  = "tenant.tax_returns.read"
	PermTenantTaxReturnsWrite = "tenant.tax_returns.write"
	// PermTenantTaxReturnsApprove: the final check (#669): "kontrol edildi"
	// and "verildi" are marked only by the responsible person (owner, admin);
	// everyone with write prepares returns.
	PermTenantTaxReturnsApprove = "tenant.tax_returns.approve"
	// Belge arşivi ve İSG evrakları (issue #393).
	PermTenantDocumentsRead  = "tenant.documents.read"
	PermTenantDocumentsWrite = "tenant.documents.write"
	// Mutabakat: mizan – kaynak ve cari mutabakat (issue #389).
	PermTenantReconciliationRead  = "tenant.reconciliation.read"
	PermTenantReconciliationWrite = "tenant.reconciliation.write"

	// KVKK data subject requests (issue #193).
	PermTenantPrivacyRequest = "tenant.privacy.request"
	PermTenantPrivacyApprove = "tenant.privacy.approve"
)

// IsSystemRole reports whether slug is a protected system role.
func IsSystemRole(slug string) bool {
	return slug == RoleSuperAdmin
}
