import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

export type SgkNotice = components["schemas"]["SgkNotice"];
export type SgkNoticeInput = components["schemas"]["SgkNoticeInput"];
export type SgkNoticePage = components["schemas"]["SgkNoticePage"];
export type SgkMissingExit = components["schemas"]["SgkMissingExit"];
export type SgkExitCode = components["schemas"]["SgkExitCode"];
export type SgkExitCodeList = components["schemas"]["SgkExitCodeList"];

const root = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}/payroll/sgk-notices`;

export const sgkNoticeKeys = {
  all: (slug: string, engagement: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "sgk-notices",
    ] as const,
  list: (slug: string, engagement: string) =>
    [...sgkNoticeKeys.all(slug, engagement), "list"] as const,
  exitCodes: (slug: string) =>
    ["tenant", slug.toLowerCase(), "sgk-exit-codes"] as const,
};

/**
 * SGK işe giriş / işten çıkış bildirgeleri (denetim-sgk A2). Bildirge
 * e-Bildirge'de elle verilir; burada yalnız kayıt ve "verildi" işareti
 * tutulur. TC kimlik no her zaman maskeli gelir.
 */
export const sgkNoticesService = {
  list(slug: string, engagement: string) {
    return tenantRequest<SgkNoticePage>(slug, "GET", root(engagement), {
      query: { limit: 200 },
      silent: true,
    });
  },
  exitCodes(slug: string, engagement: string) {
    return tenantRequest<SgkExitCodeList>(
      slug,
      "GET",
      `${root(engagement)}/exit-codes`,
      { silent: true },
    );
  },
  create(slug: string, engagement: string, body: SgkNoticeInput) {
    return tenantRequest<SgkNotice>(slug, "POST", root(engagement), {
      body,
      silent: true,
    });
  },
  /** Gönderilmeyen alan aynı kalır; boş filed_at "verilmedi"ye döndürür. */
  update(
    slug: string,
    engagement: string,
    notice: string,
    body: SgkNoticeInput,
  ) {
    return tenantRequest<SgkNotice>(
      slug,
      "PATCH",
      `${root(engagement)}/${encodeURIComponent(notice)}`,
      { body, silent: true },
    );
  },
};
