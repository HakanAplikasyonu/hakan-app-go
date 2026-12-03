import type { components } from "@/generated/api";
import { apiConfig } from "@/config/api";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

export type OfficeSite = components["schemas"]["OfficeSite"];
export type OfficeSiteBlock = components["schemas"]["OfficeSiteBlock"];
export type OfficeSiteItem = components["schemas"]["OfficeSiteItem"];
export type OfficeSiteContact = components["schemas"]["OfficeSiteContact"];
export type OfficeSiteView = components["schemas"]["OfficeSiteView"];
export type OfficeSiteSaveInput = components["schemas"]["OfficeSiteSaveInput"];
export type PublicOfficeSite = components["schemas"]["PublicOfficeSite"];
export type BlockKind = OfficeSiteBlock["kind"];

const SITE = "/v1/tenant/site";

export const officeSiteKeys = {
  site: (slug: string) => ["tenant", slug.toLowerCase(), "site"] as const,
};

/**
 * Ofis web sitesi (O1): taslak panelde düzenlenir, "Yayınla" ile
 * <alt alan>.<site alanı> adresinde (alan yoksa /site/<alt alan>) açılır.
 */
export const officeSiteService = {
  get(slug: string) {
    return tenantRequest<OfficeSiteView>(slug, "GET", SITE, { silent: true });
  },
  /** 400: doğrulama; 409 SUBDOMAIN_TAKEN: alt alan adı başka ofiste. */
  save(slug: string, body: OfficeSiteSaveInput) {
    return tenantRequest<OfficeSiteView>(slug, "PUT", SITE, { body });
  },
  publish(slug: string) {
    return tenantRequest<OfficeSiteView>(slug, "POST", `${SITE}/publish`);
  },
  unpublish(slug: string) {
    return tenantRequest<OfficeSiteView>(slug, "DELETE", `${SITE}/publish`);
  },
  /** Multipart; tarayıcı sınır başlığını kendisi koyar. */
  async uploadLogo(slug: string, file: File) {
    const base = apiConfig.baseUrl.replace(/\/$/, "");
    const form = new FormData();
    form.append("logo", file);
    const response = await fetch(`${base}${SITE}/logo`, {
      method: "PUT",
      credentials: "include",
      headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
      body: form,
    });
    const payload = await response.json().catch(() => undefined);
    return unwrap<OfficeSiteView>({ data: payload, response });
  },
  deleteLogo(slug: string) {
    return tenantRequest<OfficeSiteView>(slug, "DELETE", `${SITE}/logo`);
  },
};
