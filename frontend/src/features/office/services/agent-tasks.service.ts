import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

import { downloadFile } from "./download";

export type AgentTask = components["schemas"]["AgentTask"];
export type AgentTaskPage = components["schemas"]["AgentTaskPage"];
export type AgentTaskRun = components["schemas"]["AgentTaskRun"];
export type HiddenAgentTasks = components["schemas"]["HiddenAgentTasks"];
export type LucaCariNotice = components["schemas"]["LucaCariNotice"];
export type LucaCariDocument = components["schemas"]["LucaCariDocument"];
export type AgentTaskFile = components["schemas"]["AgentTaskFile"];
export type AgentTaskFileKind = components["schemas"]["AgentTaskFileKind"];
export type AgentTaskStatus = components["schemas"]["AgentTaskStatus"];
export type AgentTaskCounterparty =
  components["schemas"]["AgentTaskCounterparty"];
export type AgentTaskReportRow = components["schemas"]["AgentTaskReportRow"];
export type DesktopHelperSettings =
  components["schemas"]["DesktopHelperSettings"];
export type DesktopHelperSettingsInput =
  components["schemas"]["DesktopHelperSettingsInput"];
export type LucaExportInput = components["schemas"]["LucaExportInput"];
export type LucaPreflight = components["schemas"]["LucaPreflight"];
export type LucaAutoExport = components["schemas"]["LucaAutoExport"];
export type LucaAutoExports = components["schemas"]["LucaAutoExports"];
export type LucaPreflightCheck = components["schemas"]["LucaPreflightCheck"];

/** Ön kontrolün sorgusu: dönem, seçilen mükellefler ve dosya türleri. */
export type LucaPreflightQuery = {
  period: string;
  engagements: string[];
  kinds: AgentTaskFileKind[];
  /** "Yine de aktar": daha önce aktarılanlar da gidecek sayılır. */
  includeExported?: boolean;
};
export type LucaEdefterCheckInput =
  components["schemas"]["LucaEdefterCheckInput"];
export type AgentTaskEdefterResult =
  components["schemas"]["AgentTaskEdefterResult"];
export type LucaHelperConsent = components["schemas"]["LucaHelperConsent"];
export type LucaHelperRunner = components["schemas"]["LucaHelperRunner"];
export type LucaCompanyMatches = components["schemas"]["LucaCompanyMatches"];
export type LucaCompanyMatchItem =
  components["schemas"]["LucaCompanyMatchItem"];
export type LucaCompanyMatchInput =
  components["schemas"]["LucaCompanyMatchInput"];
export type LucaOnboarding = components["schemas"]["LucaOnboarding"];
export type LucaOnboardingFirm = components["schemas"]["LucaOnboardingFirm"];
export type LucaOnboardingTaxpayer =
  components["schemas"]["LucaOnboardingTaxpayer"];
export type LucaChartReadsInput = components["schemas"]["LucaChartReadsInput"];
export type LucaChartReadsResult =
  components["schemas"]["LucaChartReadsResult"];
export type LucaChartReadsCancel =
  components["schemas"]["LucaChartReadsCancel"];

/** Yükleme sırası: banka, Z, fatura, masraf, fiş (sunucuyla aynı). */
export const AGENT_FILE_KINDS: AgentTaskFileKind[] = [
  "bank",
  "z",
  "incoming_invoices",
  "outgoing_invoices",
  "expenses",
  "journals",
];

/**
 * "Luca'ya aktar" penceresinde işaretli gelen türler: onaylı fişler
 * (journals) seçilmeden gitmez, müşavir işaretlerse gider (sunucunun
 * varsayılanıyla aynı).
 */
export const DEFAULT_AGENT_FILE_KINDS: AgentTaskFileKind[] =
  AGENT_FILE_KINDS.filter((k) => k !== "journals");

/** Masaüstü yardımcısının henüz bitirmediği durumlar. */
export const OPEN_TASK_STATUSES = new Set<AgentTaskStatus>([
  "queued",
  "claimed",
  "waiting_user",
  "running",
]);

const root = "/v1/tenant/agent-tasks";
const task = (id: string) => `${root}/${encodeURIComponent(id)}`;

export const agentTaskKeys = {
  all: (slug: string) => ["tenant", slug.toLowerCase(), "agent-tasks"] as const,
  edefter: (slug: string, engagement: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "agent-tasks",
      "edefter",
      engagement,
    ] as const,
  settings: (slug: string) =>
    ["tenant", slug.toLowerCase(), "desktop-helper-settings"] as const,
  preflight: (slug: string, q: LucaPreflightQuery) =>
    [
      "tenant",
      slug.toLowerCase(),
      "agent-tasks",
      "preflight",
      q.period,
      [...q.engagements].sort().join(","),
      q.kinds.join(","),
      q.includeExported ? "resend" : "",
    ] as const,
  /** Mükellefin bir aydaki Luca aktarımları (sayfa düğmesinin durumu). */
  month: (slug: string, engagement: string, period: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "agent-tasks",
      "month",
      engagement,
      period,
    ] as const,
  autoExports: (slug: string) =>
    ["tenant", slug.toLowerCase(), "luca-auto-exports"] as const,
  lucaMatches: (slug: string) =>
    ["tenant", slug.toLowerCase(), "luca-company-matches"] as const,
  lucaOnboarding: (slug: string) =>
    ["tenant", slug.toLowerCase(), "luca-onboarding"] as const,
};

/**
 * Masaüstü yardımcısı görevleri: kullanıcının kendi Luca oturumunda tek
 * tıkla aktarım (cari eşitleme + banka, Z, fatura, masraf, fiş dosyaları).
 */
export const agentTaskService = {
  settings(slug: string) {
    return tenantRequest<DesktopHelperSettings>(
      slug,
      "GET",
      "/v1/tenant/desktop-helper-settings",
    );
  },
  saveSettings(slug: string, input: DesktopHelperSettingsInput) {
    return tenantRequest<DesktopHelperSettings>(
      slug,
      "PUT",
      "/v1/tenant/desktop-helper-settings",
      { body: input },
    );
  },
  list(slug: string) {
    return tenantRequest<AgentTaskPage>(slug, "GET", root, {
      query: { limit: 100 },
    });
  },
  /**
   * Ofisin bir aydaki "Luca'ya aktar" görevleri, bütün mükellefler (#1167
   * Aktarımlar özeti); en çok 200 (sunucunun sayfa sınırı).
   */
  listPeriod(slug: string, period: string) {
    return tenantRequest<AgentTaskPage>(slug, "GET", root, {
      query: { kind: "luca_bulk_export", period, limit: 200 },
      silent: true,
    });
  },
  /** Mükellefin bir aydaki "Luca'ya aktar" görevleri (en yenisi önce). */
  listMonth(slug: string, engagement: string, period: string) {
    return tenantRequest<AgentTaskPage>(slug, "GET", root, {
      query: {
        kind: "luca_bulk_export",
        engagement_uuid: engagement,
        period,
        limit: 50,
      },
      silent: true,
    });
  },
  /** Mükellefin e-Defter uyumu kontrolleri (en yenisi önce). */
  listEdefterChecks(slug: string, engagement: string) {
    return tenantRequest<AgentTaskPage>(slug, "GET", root, {
      query: {
        kind: "luca_edefter_check",
        engagement_uuid: engagement,
        limit: 20,
      },
    });
  },
  /** Luca'da e-Defter uyumu kontrolü (salt okuma; Luca'da hiçbir şey yazılmaz). */
  startEdefterCheck(slug: string, input: LucaEdefterCheckInput) {
    return tenantRequest<AgentTask>(
      slug,
      "POST",
      `${root}/luca-edefter-check`,
      { body: input },
    );
  },
  /**
   * "Luca'ya aktar" ön kontrolü: yardımcı, ekran tanıtma, hesap planı ve
   * mükellef başına firma, belge türü, belge sayısı. Görev oluşturmaz.
   */
  lucaPreflight(slug: string, q: LucaPreflightQuery) {
    return tenantRequest<LucaPreflight>(
      slug,
      "GET",
      `${root}/luca-export/preflight`,
      {
        query: {
          period: q.period,
          engagement_uuid: q.engagements.join(","),
          kinds: q.kinds.join(","),
          include_exported: q.includeExported ? "true" : undefined,
        },
        silent: true,
      },
    );
  },
  startLucaExport(slug: string, input: LucaExportInput) {
    return tenantRequest<AgentTaskRun>(slug, "POST", `${root}/luca-export`, {
      body: input,
    });
  },
  approve(slug: string, id: string) {
    return tenantRequest<AgentTask>(slug, "POST", `${task(id)}/approve`);
  },
  cancel(slug: string, id: string) {
    return tenantRequest<AgentTask>(slug, "POST", `${task(id)}/cancel`);
  },
  /** Mükelleflerin Luca'daki firma adları ve yardımcının okuduğu adlar. */
  lucaCompanyMatches(slug: string) {
    return tenantRequest<LucaCompanyMatches>(
      slug,
      "GET",
      "/v1/tenant/luca-companies/matches",
    );
  },
  saveLucaCompanyMatches(slug: string, input: LucaCompanyMatchInput) {
    return tenantRequest<LucaCompanyMatches>(
      slug,
      "PUT",
      "/v1/tenant/luca-companies/matches",
      { body: input },
    );
  },
  /** Luca'dan kurulum: bağlanmamış Luca firmaları ve hesap planı okumaları. */
  lucaOnboarding(slug: string) {
    return tenantRequest<LucaOnboarding>(
      slug,
      "GET",
      "/v1/tenant/luca-onboarding",
    );
  },
  /** "Hesap planlarını Luca'dan çek": bağlı mükellefler için okuma sırası. */
  startChartReads(slug: string, input: LucaChartReadsInput) {
    return tenantRequest<LucaChartReadsResult>(
      slug,
      "POST",
      "/v1/tenant/luca-onboarding/chart-reads",
      { body: input },
    );
  },
  /** Sırayı durdur: alınmamış okumalar iptal edilir. */
  cancelChartReads(slug: string) {
    return tenantRequest<LucaChartReadsCancel>(
      slug,
      "POST",
      "/v1/tenant/luca-onboarding/chart-reads/cancel",
    );
  },
  /**
   * Arka planda otomatik aktarım ayarları (mükellef başına; satırı olmayan
   * mükellefte kapalı): askı nedeni ve "Yapılacak: …".
   */
  lucaAutoExports(slug: string) {
    return tenantRequest<LucaAutoExports>(
      slug,
      "GET",
      "/v1/tenant/luca-auto-exports",
    );
  },
  /** Otomatik aktarımı açar / kapatır (yalnız yönetici); açmak askıyı kaldırır. */
  setLucaAutoExport(slug: string, engagement: string, enabled: boolean) {
    return tenantRequest<LucaAutoExport>(
      slug,
      "PUT",
      `/v1/tenant/luca-auto-exports/${encodeURIComponent(engagement)}`,
      { body: { enabled } },
    );
  },
  /** "Eskileri temizle": başarısız, iptal ve belgesiz eski satırları gizler; silmez. */
  hideOld(slug: string) {
    return tenantRequest<HiddenAgentTasks>(slug, "POST", `${root}/hide-old`);
  },
  /** "Tekrar dene": yalnız Luca'nın almadığı dosyalar yeniden gider. */
  retry(slug: string, id: string) {
    return tenantRequest<AgentTask>(slug, "POST", `${task(id)}/retry`);
  },
  /** "Elle tamamlandı": dosyalar Luca'ya elle yüklendi; bir daha gönderilmez. */
  manualComplete(slug: string, id: string) {
    return tenantRequest<AgentTask>(
      slug,
      "POST",
      `${task(id)}/manual-complete`,
    );
  },
  /** Bekleyen aktarımın dosyalarını elle yükleme için hazırlar. */
  prepareManual(slug: string, id: string) {
    return tenantRequest<AgentTask>(slug, "POST", `${task(id)}/manual-files`);
  },
  /** "Elle yap": yardımcının yükleyeceği dosyanın aynısı. */
  downloadFile(slug: string, id: string, fileId: string, name: string) {
    return downloadFile(
      slug,
      `${task(id)}/files/${encodeURIComponent(fileId)}/download`,
      {},
      name,
    );
  },
  resolve(slug: string, id: string, imported: boolean) {
    return tenantRequest<AgentTask>(slug, "POST", `${task(id)}/resolve`, {
      body: { imported },
    });
  },
};
