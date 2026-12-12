import type { components } from "@/generated/api";
import { apiConfig } from "@/config/api";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

export type Brand = components["schemas"]["Brand"];
export type BrandKitView = components["schemas"]["BrandKitView"];
export type BrandKitInput = components["schemas"]["BrandKitInput"];
export type LogoVariant = "light" | "dark";

const KIT = "/v1/tenant/brand-kit";

export const brandKitKeys = {
  kit: (slug: string) => ["tenant", slug.toLowerCase(), "brand-kit"] as const,
};

function base() {
  return apiConfig.baseUrl.replace(/\/$/, "");
}

/** Oturumlu dosya indirme (PDF): yanıt gövdesi blob olarak döner. */
export async function fetchTenantFile(
  slug: string,
  path: string,
): Promise<Blob> {
  const response = await fetch(`${base()}${path}`, {
    credentials: "include",
    headers: { [ORGANIZATION_HEADER]: slug },
  });
  if (!response.ok) throw new Error(`download ${response.status}`);
  return response.blob();
}

/**
 * Kurumsal kimlik (#1167): logo, renkler, yazı tipi, slogan ve iletişim
 * satırı; antetli kağıt, paylaşım görselleri ve mevzuat sayfası bundan
 * üretilir.
 */
export const brandKitService = {
  get(slug: string) {
    return tenantRequest<BrandKitView>(slug, "GET", KIT, { silent: true });
  },
  save(slug: string, body: BrandKitInput) {
    return tenantRequest<BrandKitView>(slug, "PUT", KIT, { body });
  },
  /** Multipart; tarayıcı sınır başlığını kendisi koyar. */
  async uploadLogo(slug: string, variant: LogoVariant, file: File) {
    const form = new FormData();
    form.append("logo", file);
    const response = await fetch(`${base()}${KIT}/logo?variant=${variant}`, {
      method: "PUT",
      credentials: "include",
      headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
      body: form,
    });
    const payload = await response.json().catch(() => undefined);
    return unwrap<BrandKitView>({ data: payload, response });
  },
  deleteLogo(slug: string, variant: LogoVariant) {
    return tenantRequest<BrandKitView>(slug, "DELETE", `${KIT}/logo`, {
      query: { variant },
    });
  },
  letterhead(slug: string) {
    return fetchTenantFile(slug, `${KIT}/letterhead`);
  },
};
