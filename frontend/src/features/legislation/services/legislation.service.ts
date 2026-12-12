import type { components } from "@/generated/api";
import { fetchTenantFile } from "@/features/brand-kit/services/brand-kit.service";
import { tenantRequest } from "@/lib/api/tenant-request";

export type LegislationItem = components["schemas"]["LegislationItem"];
export type LegislationPage = components["schemas"]["LegislationPage"];
export type LegislationSummary = components["schemas"]["LegislationSummary"];
export type LegislationPostInput =
  components["schemas"]["LegislationPostInput"];
export type LegislationPostRef = components["schemas"]["LegislationPostRef"];
export type LegislationPost = components["schemas"]["LegislationPost"];
export type LegislationPostPage = components["schemas"]["LegislationPostPage"];
export type LegislationPostUpdate =
  components["schemas"]["LegislationPostUpdate"];
export type PublicLegislationList =
  components["schemas"]["PublicLegislationList"];
export type PublicLegislationPostView =
  components["schemas"]["PublicLegislationPostView"];
export type ShareChannel =
  components["schemas"]["LegislationShareInput"]["channel"];
export type LegislationFilter = "relevant" | "all";

const BASE = "/v1/tenant/legislation";

export const legislationKeys = {
  all: (slug: string) => ["tenant", slug.toLowerCase(), "legislation"] as const,
  list: (slug: string, filter: LegislationFilter, offset: number) =>
    [...legislationKeys.all(slug), filter, offset] as const,
  posts: (slug: string, offset: number) =>
    [...legislationKeys.all(slug), "posts", offset] as const,
  post: (slug: string, post: string) =>
    [...legislationKeys.all(slug), "post", post] as const,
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
  posts(slug: string, limit: number, offset: number) {
    return tenantRequest<LegislationPostPage>(slug, "GET", `${BASE}/posts`, {
      query: { limit, offset },
      silent: true,
    });
  },
  updatePost(slug: string, post: string, body: LegislationPostUpdate) {
    return tenantRequest<LegislationPost>(
      slug,
      "PATCH",
      `${BASE}/posts/${encodeURIComponent(post)}`,
      { body },
    );
  },
  post(slug: string, post: string) {
    return tenantRequest<LegislationPost>(
      slug,
      "GET",
      `${BASE}/posts/${encodeURIComponent(post)}`,
      { silent: true },
    );
  },
  /** Paylaşım sayacı: düğmeye basıldı (hata kullanıcıya gösterilmez). */
  countShare(slug: string, posts: string[], channel: ShareChannel) {
    return tenantRequest<{ counted: number }>(slug, "POST", `${BASE}/shares`, {
      body: { posts, channel },
      silent: true,
    });
  },
  pdf(slug: string, post: string) {
    return fetchTenantFile(
      slug,
      `${BASE}/posts/${encodeURIComponent(post)}/pdf`,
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
