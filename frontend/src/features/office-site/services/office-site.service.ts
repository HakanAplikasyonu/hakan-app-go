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
export type OfficeSiteImage = components["schemas"]["OfficeSiteImage"];
export type OfficeSiteApplyInput =
  components["schemas"]["OfficeSiteApplyInput"];
export type OfficeSiteApplication =
  components["schemas"]["OfficeSiteApplication"];
export type OfficeSiteApplicationPage =
  components["schemas"]["OfficeSiteApplicationPage"];
export type ApplicationStatus = OfficeSiteApplication["status"];
export type PublicLegislationPostRef =
  components["schemas"]["PublicLegislationPostRef"];
export type SiteTemplate = NonNullable<OfficeSite["template"]>;
export type BlockKind = OfficeSiteBlock["kind"];

const SITE = "/v1/tenant/site";

const base = () => apiConfig.baseUrl.replace(/\/$/, "");

export const officeSiteKeys = {
  site: (slug: string) => ["tenant", slug.toLowerCase(), "site"] as const,
  image: (slug: string, id: string) =>
    ["tenant", slug.toLowerCase(), "site", "image", id] as const,
  applications: (slug: string, offset: number) =>
    ["tenant", slug.toLowerCase(), "site", "applications", offset] as const,
  applicationsAll: (slug: string) =>
    ["tenant", slug.toLowerCase(), "site", "applications"] as const,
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
    const form = new FormData();
    form.append("logo", file);
    const response = await fetch(`${base()}${SITE}/logo`, {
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
  /** Üst bant ya da "Hakkımızda" görseli (#1167): PNG, JPEG, WEBP; 5 MB. */
  async uploadImage(slug: string, file: File) {
    const form = new FormData();
    form.append("image", file);
    const response = await fetch(`${base()}${SITE}/images`, {
      method: "POST",
      credentials: "include",
      headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
      body: form,
    });
    const payload = await response.json().catch(() => undefined);
    return unwrap<OfficeSiteImage>({ data: payload, response });
  },
  /** Paneldeki önizleme için görsel (ofis başlığıyla; img etiketi gönderemez). */
  async imageBlob(slug: string, id: string) {
    const response = await fetch(
      `${base()}${SITE}/images/${encodeURIComponent(id)}`,
      { credentials: "include", headers: { [ORGANIZATION_HEADER]: slug } },
    );
    if (!response.ok) throw new Error(`site image ${response.status}`);
    return response.blob();
  },
  applications(slug: string, offset: number, limit = 20) {
    return tenantRequest<OfficeSiteApplicationPage>(
      slug,
      "GET",
      `${SITE}/applications?limit=${limit}&offset=${offset}`,
      { silent: true },
    );
  },
  setApplicationStatus(slug: string, id: string, status: ApplicationStatus) {
    return tenantRequest<OfficeSiteApplication>(
      slug,
      "PATCH",
      `${SITE}/applications/${encodeURIComponent(id)}`,
      { body: { status } },
    );
  },
};

/** Yayındaki sitenin görseli (oturumsuz, aynı köken üzerinden). */
export function publicImageSrc(subdomain: string, id: string): string {
  return `/api/v1/public/sites/${encodeURIComponent(subdomain)}/images/${encodeURIComponent(id)}`;
}

/**
 * "Mükellefimiz olun" formu (oturumsuz). 202: alındı; 400 doğrulama,
 * 429 çok sık gönderim.
 */
export async function applyToSite(
  subdomain: string,
  input: OfficeSiteApplyInput,
): Promise<void> {
  const response = await fetch(
    `${base()}/v1/public/sites/${encodeURIComponent(subdomain)}/applications`,
    {
      method: "POST",
      credentials: "omit",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
      },
      body: JSON.stringify(input),
    },
  );
  if (response.status === 202) return;
  const payload = await response.json().catch(() => undefined);
  // Hata gövdesi ApiError olur (mesaj formda gösterilir).
  await unwrap<unknown>({ data: payload, response }, { silent: true });
  throw new Error(`apply ${response.status}`);
}
