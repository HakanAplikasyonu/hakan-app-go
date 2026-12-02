/**
 * Permission catalog aligned with platform RBAC seed permissions.
 */
export const Permission = {
  PlatformUsersRead: "platform.users.read",
  PlatformUsersWrite: "platform.users.write",
  PlatformUsersExport: "platform.users.export",
  PlatformUsersImport: "platform.users.import",
  PlatformRolesRead: "platform.roles.read",
  PlatformRolesWrite: "platform.roles.write",
  PlatformRolesExport: "platform.roles.export",
  PlatformRolesImport: "platform.roles.import",
  PlatformOrganizationsRead: "platform.organizations.read",
  PlatformTaxpayersRead: "platform.taxpayers.read",
  PlatformTaxpayersWrite: "platform.taxpayers.write",
  PlatformOrganizationsWrite: "platform.organizations.write",
  PlatformNotificationsRead: "platform.notifications.read",
  PlatformNotificationsReadAll: "platform.notifications.read_all",
  PlatformNotificationsExport: "platform.notifications.export",
  PlatformSettingsRead: "platform.settings.read",
  PlatformSettingsWrite: "platform.settings.write",
  PlatformActivityRead: "platform.activity.read",
  PlatformImportsRead: "platform.imports.read",
  PlatformExportsRead: "platform.exports.read",
  PlatformStorageRead: "platform.storage.read",
  PlatformStorageWrite: "platform.storage.write",
  PlatformLogsRead: "platform.logs.read",
  PlatformLogsWrite: "platform.logs.write",
  PlatformUsersBulkDisable: "platform.users.bulk.disable",
  PlatformUsersBulkEnable: "platform.users.bulk.enable",
  PlatformUsersImpersonate: "platform.users.impersonate",
  PlatformRolesBulkDelete: "platform.roles.bulk.delete",
  PlatformBulkRead: "platform.bulk.read",
  PlatformAccessRead: "platform.access.read",
  PlatformAccessWrite: "platform.access.write",
  PlatformIntegrationsGitHubRead: "platform.integrations.github.read",
  PlatformIntegrationsGitHubWrite: "platform.integrations.github.write",
  PlatformIntegrationsGoogleRead: "platform.integrations.google.read",
  PlatformIntegrationsGoogleWrite: "platform.integrations.google.write",
  PlatformIntegrationsFacebookRead: "platform.integrations.facebook.read",
  PlatformIntegrationsFacebookWrite: "platform.integrations.facebook.write",
  PlatformIntegrationsAppleRead: "platform.integrations.apple.read",
  PlatformIntegrationsAppleWrite: "platform.integrations.apple.write",
  PlatformAuthSettingsRead: "platform.auth.settings.read",
  PlatformAuthSettingsWrite: "platform.auth.settings.write",

  AuthSession: "auth.session",

  NotificationsRead: "notifications.read",
  NotificationsManage: "notifications.manage",

  TenantSettingsRead: "tenant.settings.read",
  TenantSettingsWrite: "tenant.settings.write",
  TenantMembersRead: "tenant.members.read",
  TenantMembersWrite: "tenant.members.write",
  TenantRolesRead: "tenant.roles.read",
  TenantRolesWrite: "tenant.roles.write",
  TenantEngagementsRead: "tenant.engagements.read",
  TenantEngagementsWrite: "tenant.engagements.write",
  TenantEngagementsReadAll: "tenant.engagements.read_all",
  TenantInvoicesRead: "tenant.invoices.read",
  TenantInvoicesWrite: "tenant.invoices.write",
  TenantBankRead: "tenant.bank.read",
  TenantBankWrite: "tenant.bank.write",
  /** Accept the data processing agreement for the office (issue #57). */
  TenantLegalAccept: "tenant.legal.accept",
  /** Journal drafts and accounting program exports (issue #143). */
  TenantJournalsRead: "tenant.journals.read",
  TenantJournalsWrite: "tenant.journals.write",
  TenantJournalsExport: "tenant.journals.export",
  TenantJournalsApprove: "tenant.journals.approve",
  /** Personel, bordro ve SGK (issue #382). */
  TenantPayrollRead: "tenant.payroll.read",
  TenantPayrollWrite: "tenant.payroll.write",
  /** SGK hizmet listesi dosyası (tam TCKN). */
  TenantPayrollSGKExport: "tenant.payroll.sgk_export",
  /** Mutabakat: mizan – kaynak ve cari mutabakat (#389). */
  TenantReconciliationRead: "tenant.reconciliation.read",
  TenantReconciliationWrite: "tenant.reconciliation.write",
  /** Beyanname önizlemesi ve beyan kayıtları (issue #390). */
  /** Dönem kilidi ve kilitli döneme gelen değişiklik talepleri (#32, #518). */
  TenantPeriodsRead: "tenant.periods.read",
  TenantChangeRequestsDecide: "tenant.change_requests.decide",
  TenantTaxReturnsRead: "tenant.tax_returns.read",
  TenantTaxReturnsWrite: "tenant.tax_returns.write",
  /** Beyan son kontrolü (#669): kontrol edildi / verildi yalnız sorumlu. */
  TenantTaxReturnsApprove: "tenant.tax_returns.approve",
  /** Belge arşivi ve İSG evrakları (issue #393). */
  TenantDocumentsRead: "tenant.documents.read",
  TenantDocumentsWrite: "tenant.documents.write",
  /** Review queue decisions (accept / correct / revert). */
  TenantReviewRead: "tenant.review.read",
  TenantReviewDecide: "tenant.review.decide",
  /** Auto-accept threshold of the office (#330, Ayarlar → Yapay zekâ ve onay). */
  TenantReviewSettingsWrite: "tenant.review.settings.write",
  /** Mizan hafızası (#30, #310): account plan and account rules. */
  TenantAccountPlanRead: "tenant.account_plan.read",
  TenantAccountPlanWrite: "tenant.account_plan.write",
  TenantAccountRulesRead: "tenant.account_rules.read",
  TenantAccountRulesWrite: "tenant.account_rules.write",
  /** Desktop agents of the office (issue #51, #285). */
  TenantAgentsRead: "tenant.agents.read",
  TenantAgentsWrite: "tenant.agents.write",
  /** Receipt capture; the WhatsApp Web extension uses it too (issue #388). */
  TenantReceiptsRead: "tenant.receipts.read",
  TenantReceiptsWrite: "tenant.receipts.write",
  TenantReceiptsApprove: "tenant.receipts.approve",
  TenantPrivacyRequest: "tenant.privacy.request",
  TenantPrivacyApprove: "tenant.privacy.approve",
  /** Backend'in kullandığı, katalogda eksik kalan izinler (#518 E1). */
  TenantPeriodsLock: "tenant.periods.lock",
  TenantWarningsRead: "tenant.warnings.read",
  TenantWarningsWrite: "tenant.warnings.write",
  TenantWarningRulesWrite: "tenant.warning_rules.write",
  TenantDocTasksRead: "tenant.doc_tasks.read",
  TenantDocTasksWrite: "tenant.doc_tasks.write",
  TenantVATRead: "tenant.vat.read",
  TenantVATWrite: "tenant.vat.write",
  TenantExcelImportsRead: "tenant.excel_imports.read",
  TenantExcelImportsWrite: "tenant.excel_imports.write",
  TenantExcelImportsCommit: "tenant.excel_imports.commit",
  TenantSummariesRead: "tenant.summaries.read",
  TenantSummariesWrite: "tenant.summaries.write",
  TenantSummariesApprove: "tenant.summaries.approve",
  TenantAIUsageRead: "tenant.ai.usage.read",
} as const;

export type PermissionSlug = (typeof Permission)[keyof typeof Permission];

export const ALL_PERMISSIONS: readonly PermissionSlug[] = Object.values(
  Permission,
).sort((a, b) => a.localeCompare(b));

const knownPermissionSet = new Set<string>(ALL_PERMISSIONS);

export function isKnownPermission(slug: string): slug is PermissionSlug {
  return knownPermissionSet.has(slug);
}

export const permissions = {
  users: {
    read: Permission.PlatformUsersRead,
    write: Permission.PlatformUsersWrite,
    export: Permission.PlatformUsersExport,
    import: Permission.PlatformUsersImport,
    bulkDisable: Permission.PlatformUsersBulkDisable,
    bulkEnable: Permission.PlatformUsersBulkEnable,
    impersonate: Permission.PlatformUsersImpersonate,
  },
  roles: {
    read: Permission.PlatformRolesRead,
    write: Permission.PlatformRolesWrite,
    export: Permission.PlatformRolesExport,
    import: Permission.PlatformRolesImport,
    bulkDelete: Permission.PlatformRolesBulkDelete,
  },
  organizations: {
    read: Permission.PlatformOrganizationsRead,
    write: Permission.PlatformOrganizationsWrite,
  },
  notifications: {
    read: Permission.NotificationsRead,
    manage: Permission.NotificationsManage,
    platformRead: Permission.PlatformNotificationsRead,
    platformReadAll: Permission.PlatformNotificationsReadAll,
    export: Permission.PlatformNotificationsExport,
  },
  settings: {
    read: Permission.PlatformSettingsRead,
    write: Permission.PlatformSettingsWrite,
  },
  activity: {
    read: Permission.PlatformActivityRead,
  },
  imports: {
    read: Permission.PlatformImportsRead,
  },
  exports: {
    read: Permission.PlatformExportsRead,
  },
  storage: {
    read: Permission.PlatformStorageRead,
    write: Permission.PlatformStorageWrite,
  },
  logs: {
    read: Permission.PlatformLogsRead,
    write: Permission.PlatformLogsWrite,
  },
  bulk: {
    read: Permission.PlatformBulkRead,
  },
  access: {
    read: Permission.PlatformAccessRead,
    write: Permission.PlatformAccessWrite,
  },
  integrations: {
    github: {
      read: Permission.PlatformIntegrationsGitHubRead,
      write: Permission.PlatformIntegrationsGitHubWrite,
    },
    google: {
      read: Permission.PlatformIntegrationsGoogleRead,
      write: Permission.PlatformIntegrationsGoogleWrite,
    },
    facebook: {
      read: Permission.PlatformIntegrationsFacebookRead,
      write: Permission.PlatformIntegrationsFacebookWrite,
    },
    apple: {
      read: Permission.PlatformIntegrationsAppleRead,
      write: Permission.PlatformIntegrationsAppleWrite,
    },
  },
  authSettings: {
    read: Permission.PlatformAuthSettingsRead,
    write: Permission.PlatformAuthSettingsWrite,
  },
  auth: {
    session: Permission.AuthSession,
  },
  tenant: {
    settings: {
      read: Permission.TenantSettingsRead,
      write: Permission.TenantSettingsWrite,
    },
    members: {
      read: Permission.TenantMembersRead,
      write: Permission.TenantMembersWrite,
    },
    roles: {
      read: Permission.TenantRolesRead,
      write: Permission.TenantRolesWrite,
    },
    engagements: {
      read: Permission.TenantEngagementsRead,
      write: Permission.TenantEngagementsWrite,
    },
    legal: {
      accept: Permission.TenantLegalAccept,
    },
    journals: {
      read: Permission.TenantJournalsRead,
      write: Permission.TenantJournalsWrite,
      export: Permission.TenantJournalsExport,
      approve: Permission.TenantJournalsApprove,
    },
    review: {
      read: Permission.TenantReviewRead,
      decide: Permission.TenantReviewDecide,
      settingsWrite: Permission.TenantReviewSettingsWrite,
    },
    accountPlan: {
      read: Permission.TenantAccountPlanRead,
      write: Permission.TenantAccountPlanWrite,
    },
    accountRules: {
      read: Permission.TenantAccountRulesRead,
      write: Permission.TenantAccountRulesWrite,
    },
    agents: {
      read: Permission.TenantAgentsRead,
      write: Permission.TenantAgentsWrite,
    },
    reconciliation: {
      read: Permission.TenantReconciliationRead,
      write: Permission.TenantReconciliationWrite,
    },
    receipts: {
      read: Permission.TenantReceiptsRead,
      write: Permission.TenantReceiptsWrite,
      approve: Permission.TenantReceiptsApprove,
    },
    privacy: {
      request: Permission.TenantPrivacyRequest,
      approve: Permission.TenantPrivacyApprove,
    },
    invoices: {
      read: Permission.TenantInvoicesRead,
      write: Permission.TenantInvoicesWrite,
    },
    bank: {
      read: Permission.TenantBankRead,
      write: Permission.TenantBankWrite,
    },
    documents: {
      read: Permission.TenantDocumentsRead,
      write: Permission.TenantDocumentsWrite,
    },
    periods: {
      read: Permission.TenantPeriodsRead,
      lock: Permission.TenantPeriodsLock,
    },
    warnings: {
      read: Permission.TenantWarningsRead,
      write: Permission.TenantWarningsWrite,
      rulesWrite: Permission.TenantWarningRulesWrite,
    },
    docTasks: {
      read: Permission.TenantDocTasksRead,
      write: Permission.TenantDocTasksWrite,
    },
    vat: {
      read: Permission.TenantVATRead,
      write: Permission.TenantVATWrite,
    },
    excelImports: {
      read: Permission.TenantExcelImportsRead,
      write: Permission.TenantExcelImportsWrite,
      commit: Permission.TenantExcelImportsCommit,
    },
    summaries: {
      read: Permission.TenantSummariesRead,
      write: Permission.TenantSummariesWrite,
      approve: Permission.TenantSummariesApprove,
    },
    ai: {
      usageRead: Permission.TenantAIUsageRead,
    },
  },
} as const;
