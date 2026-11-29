import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

import type { AgentTaskPage } from "./agent-tasks.service";

export type SgkWorkplace = components["schemas"]["SgkWorkplace"];
export type SgkWorkplaceList = components["schemas"]["SgkWorkplaceList"];
export type SgkDebtRun = components["schemas"]["SgkDebtRun"];
export type SgkCaptchaImage = components["schemas"]["SgkCaptchaImage"];
export type SgkScreenMap = components["schemas"]["SgkScreenMap"];

const tasks = "/v1/tenant/agent-tasks";
const task = (id: string) => `${tasks}/${encodeURIComponent(id)}`;

export const sgkKeys = {
  all: (slug: string) => ["tenant", slug.toLowerCase(), "sgk"] as const,
  workplaces: (slug: string, engagement: string) =>
    [...sgkKeys.all(slug), "workplaces", engagement.toLowerCase()] as const,
  tasks: (slug: string, engagement: string) =>
    [...sgkKeys.all(slug), "tasks", engagement.toLowerCase()] as const,
  captcha: (slug: string, taskUuid: string, captchaUuid: string) =>
    [...sgkKeys.all(slug), "captcha", taskUuid, captchaUuid] as const,
};

/**
 * SGK e-Borcu Yoktur yazısı (#925 uçları): mobil ofisteki akışın web
 * karşılığı. Şifreler sunucuya gelmez; yalnız ofis bilgisayarındaki masaüstü
 * yardımcısında durur. Güvenlik kodu resmi ve yazılan kod günlüğe yazılmaz.
 */
export const sgkService = {
  workplaces(slug: string, engagement: string) {
    return tenantRequest<SgkWorkplaceList>(
      slug,
      "GET",
      "/v1/tenant/sgk-workplaces",
      { query: { engagement_uuid: engagement }, silent: true },
    );
  },
  /** Mükellefin SGK görevleri (son 20, yeniden eskiye). */
  tasks(slug: string, engagement: string) {
    return tenantRequest<AgentTaskPage>(slug, "GET", tasks, {
      query: {
        kind: "sgk_debt_clearance",
        engagement_uuid: engagement,
        limit: 20,
      },
      silent: true,
    });
  },
  /** "SGK borcu yoktur yazısı al": yalnız seçilen işyeri için görev. */
  request(slug: string, engagement: string, workplace: string) {
    return tenantRequest<SgkDebtRun>(
      slug,
      "POST",
      `${tasks}/sgk-debt-clearance`,
      {
        body: { engagement_uuids: [engagement], workplace_uuids: [workplace] },
        silent: true,
      },
    );
  },
  /** Bekleyen güvenlik kodu resmi (süreli; yanlış kodda yeni resim gelir). */
  captcha(slug: string, taskUuid: string) {
    return tenantRequest<SgkCaptchaImage>(
      slug,
      "GET",
      `${task(taskUuid)}/captcha`,
      { silent: true },
    );
  },
  /** Kullanıcının yazdığı kod; sunucu da günlüğe yazmaz. */
  answer(slug: string, taskUuid: string, captchaUuid: string, code: string) {
    return tenantRequest<{ status: string }>(
      slug,
      "POST",
      `${task(taskUuid)}/captcha/${encodeURIComponent(captchaUuid)}/answer`,
      { body: { code }, silent: true },
    );
  },
};
