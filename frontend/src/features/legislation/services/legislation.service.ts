import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

export type LegislationItem = components["schemas"]["LegislationItem"];
export type LegislationPage = components["schemas"]["LegislationPage"];
export type LegislationSummary = components["schemas"]["LegislationSummary"];
export type LegislationPostInput =
  components["schemas"]["LegislationPostInput"];
export type LegislationPostRef = components["schemas"]["LegislationPostRef"];
export type LegislationFilter = "relevant" | "all";

const BASE = "/v1/tenant/legislation";

export const legislationKeys = {
  all: (slug: string) => ["tenant", slug.toLowerCase(), "legislation"] as const,
  list: (slug: string, filter: LegislationFilter, offset: number) =>
    [...legislationKeys.all(slug), filter, offset] as const,
};

/**
 * Mevzuat akışı (#1167): Resmî Gazete maddeleri (worker çeker), ilgili
 * olanlar etiketli; ofis onaylayıp kendi başlığı ve notuyla hazırlar.
 */
export const legislationService = {
  list(slug: string, filter: LegislationFilter, limit: number, offset: number) {
    return tenantRequest<LegislationPage>(slug, "GET", BASE, {
      query: { filter, limit, offset },
      silent: true,
    });
  },
  /** Kullanıcı sayfayı açtı: bundan önceki maddeler artık "yeni" değil. */
  markSeen(slug: string) {
    return tenantRequest<void>(slug, "POST", `${BASE}/seen`, { silent: true });
  },
  summary(slug: string, item: string) {
    return tenantRequest<LegislationSummary>(
      slug,
      "POST",
      `${BASE}/items/${encodeURIComponent(item)}/summary`,
      { silent: true },
    );
  },
  /** 409 ALREADY_APPROVED: ofis bu maddeyi zaten onayladı. */
  approve(slug: string, item: string, body: LegislationPostInput) {
    return tenantRequest<LegislationPostRef>(
      slug,
      "POST",
      `${BASE}/items/${encodeURIComponent(item)}/approve`,
      { body },
    );
  },
};
