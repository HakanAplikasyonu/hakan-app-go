import type { AppLocale } from "@/config/i18n";

import enAccess from "@/locales/en/access.json";
import enActivity from "@/locales/en/activity.json";
import enAuth from "@/locales/en/auth.json";
import enBranding from "@/locales/en/branding.json";
import enBulk from "@/locales/en/bulk.json";
import enChart from "@/locales/en/chart.json";
import enCms from "@/locales/en/cms.json";
import enCommon from "@/locales/en/common.json";
import enCommunication from "@/locales/en/communication.json";
import enSite from "@/locales/en/site.json";
import enLegislation from "@/locales/en/legislation.json";
import enBrandKit from "@/locales/en/brandkit.json";
import enDashboard from "@/locales/en/dashboard.json";
import enEditor from "@/locales/en/editor.json";
import enEntity from "@/locales/en/entity.json";
import enExports from "@/locales/en/exports.json";
import enForm from "@/locales/en/form.json";
import enImports from "@/locales/en/imports.json";
import enIntegrations from "@/locales/en/integrations.json";
import enLogs from "@/locales/en/logs.json";
import enLayout from "@/locales/en/layout.json";
import enHelp from "@/locales/en/help.json";
import enLegal from "@/locales/en/legal.json";
import enNotices from "@/locales/en/notices.json";
import enNotifications from "@/locales/en/notifications.json";
import enOffice from "@/locales/en/office.json";
import enSources from "@/locales/en/sources.json";
import enOnboarding from "@/locales/en/onboarding.json";
import enReconciliation from "@/locales/en/reconciliation.json";
import enOrganizations from "@/locales/en/organizations.json";
import enPermissions from "@/locales/en/permissions.json";
import enPetitions from "@/locales/en/petitions.json";
import enReports from "@/locales/en/reports.json";
import enRoles from "@/locales/en/roles.json";
import enSearch from "@/locales/en/search.json";
import enErrors from "@/locales/en/errors.json";
import enRealtime from "@/locales/en/realtime.json";
import enSettings from "@/locales/en/settings.json";
import enSetup from "@/locales/en/setup.json";
import enStepup from "@/locales/en/stepup.json";
import enStorage from "@/locales/en/storage.json";
import enTable from "@/locales/en/table.json";
import enTenant from "@/locales/en/tenant.json";
import enTaxpayer from "@/locales/en/taxpayer.json";
import enUsers from "@/locales/en/users.json";
import trAccess from "@/locales/tr/access.json";
import trActivity from "@/locales/tr/activity.json";
import trAuth from "@/locales/tr/auth.json";
import trBranding from "@/locales/tr/branding.json";
import trBulk from "@/locales/tr/bulk.json";
import trChart from "@/locales/tr/chart.json";
import trCms from "@/locales/tr/cms.json";
import trCommon from "@/locales/tr/common.json";
import trCommunication from "@/locales/tr/communication.json";
import trSite from "@/locales/tr/site.json";
import trLegislation from "@/locales/tr/legislation.json";
import trBrandKit from "@/locales/tr/brandkit.json";
import trDashboard from "@/locales/tr/dashboard.json";
import trEditor from "@/locales/tr/editor.json";
import trEntity from "@/locales/tr/entity.json";
import trExports from "@/locales/tr/exports.json";
import trForm from "@/locales/tr/form.json";
import trImports from "@/locales/tr/imports.json";
import trIntegrations from "@/locales/tr/integrations.json";
import trLogs from "@/locales/tr/logs.json";
import trLayout from "@/locales/tr/layout.json";
import trHelp from "@/locales/tr/help.json";
import trLegal from "@/locales/tr/legal.json";
import trNotices from "@/locales/tr/notices.json";
import trNotifications from "@/locales/tr/notifications.json";
import trOffice from "@/locales/tr/office.json";
import trSources from "@/locales/tr/sources.json";
import trOnboarding from "@/locales/tr/onboarding.json";
import trReconciliation from "@/locales/tr/reconciliation.json";
import trOrganizations from "@/locales/tr/organizations.json";
import trPermissions from "@/locales/tr/permissions.json";
import trPetitions from "@/locales/tr/petitions.json";
import trReports from "@/locales/tr/reports.json";
import trRoles from "@/locales/tr/roles.json";
import trSearch from "@/locales/tr/search.json";
import trErrors from "@/locales/tr/errors.json";
import trRealtime from "@/locales/tr/realtime.json";
import trSettings from "@/locales/tr/settings.json";
import trSetup from "@/locales/tr/setup.json";
import trStepup from "@/locales/tr/stepup.json";
import trStorage from "@/locales/tr/storage.json";
import trTable from "@/locales/tr/table.json";
import trTenant from "@/locales/tr/tenant.json";
import trTaxpayer from "@/locales/tr/taxpayer.json";
import trUsers from "@/locales/tr/users.json";

export type MessageDictionary = Record<string, string>;

const catalogs: Record<AppLocale, Record<string, MessageDictionary>> = {
  tr: {
    common: trCommon,
    layout: trLayout,
    editor: trEditor,
    table: trTable,
    form: trForm,
    chart: trChart,
    auth: trAuth,
    branding: trBranding,
    bulk: trBulk,
    entity: trEntity,
    permissions: trPermissions,
    realtime: trRealtime,
    cms: trCms,
    roles: trRoles,
    search: trSearch,
    errors: trErrors,
    users: trUsers,
    notices: trNotices,
    notifications: trNotifications,
    dashboard: trDashboard,
    activity: trActivity,
    exports: trExports,
    imports: trImports,
    logs: trLogs,
    settings: trSettings,
    storage: trStorage,
    access: trAccess,
    integrations: trIntegrations,
    stepup: trStepup,
    tenant: trTenant,
    taxpayer: trTaxpayer,
    organizations: trOrganizations,
    office: trOffice,
    sources: trSources,
    onboarding: trOnboarding,
    reconciliation: trReconciliation,
    help: trHelp,
    legal: trLegal,
    petitions: trPetitions,
    communication: trCommunication,
    site: trSite,
    legislation: trLegislation,
    brandkit: trBrandKit,
    reports: trReports,
    setup: trSetup,
  },
  en: {
    common: enCommon,
    layout: enLayout,
    editor: enEditor,
    table: enTable,
    form: enForm,
    chart: enChart,
    auth: enAuth,
    branding: enBranding,
    bulk: enBulk,
    entity: enEntity,
    permissions: enPermissions,
    realtime: enRealtime,
    cms: enCms,
    roles: enRoles,
    search: enSearch,
    errors: enErrors,
    users: enUsers,
    notices: enNotices,
    notifications: enNotifications,
    dashboard: enDashboard,
    activity: enActivity,
    exports: enExports,
    imports: enImports,
    logs: enLogs,
    settings: enSettings,
    storage: enStorage,
    access: enAccess,
    integrations: enIntegrations,
    stepup: enStepup,
    tenant: enTenant,
    taxpayer: enTaxpayer,
    organizations: enOrganizations,
    office: enOffice,
    sources: enSources,
    onboarding: enOnboarding,
    reconciliation: enReconciliation,
    help: enHelp,
    legal: enLegal,
    petitions: enPetitions,
    communication: enCommunication,
    site: enSite,
    legislation: enLegislation,
    brandkit: enBrandKit,
    reports: enReports,
    setup: enSetup,
  },
};
export function loadMessages(locale: AppLocale) {
  return catalogs[locale];
}

export function translate(
  locale: AppLocale,
  key: string,
  params?: Record<string, string | number>,
  fallbackLocale: AppLocale = "en",
): string {
  const [ns, ...rest] = key.split(".");
  const path = rest.join(".");
  const primary = catalogs[locale]?.[ns]?.[path];
  const fallback = catalogs[fallbackLocale]?.[ns]?.[path];
  if (primary === undefined)
    recordMissingKey(locale, key, fallback !== undefined);
  let text = primary ?? fallback ?? key;

  if (params) {
    for (const [k, v] of Object.entries(params)) {
      text = text.replace(new RegExp(`{{\\s*${k}\\s*}}`, "g"), String(v));
    }
  }

  return text;
}

/** Simple plural helper: key_one / key_other */
export function translatePlural(
  locale: AppLocale,
  key: string,
  count: number,
  params?: Record<string, string | number>,
) {
  const suffix = count === 1 ? "one" : "other";
  return translate(locale, `${key}_${suffix}`, { count, ...params });
}

/**
 * Development aid: remembers keys the active locale could not resolve so a
 * crawler (or `window.__i18nMissing` in devtools) can list them. No-op in
 * production builds.
 */
function recordMissingKey(
  locale: AppLocale,
  key: string,
  hasFallback: boolean,
) {
  if (process.env.NODE_ENV === "production" || typeof window === "undefined")
    return;
  const w = window as unknown as { __i18nMissing?: Record<string, string> };
  w.__i18nMissing ??= {};
  w.__i18nMissing[`${locale}:${key}`] = hasFallback ? "fallback" : "missing";
}
