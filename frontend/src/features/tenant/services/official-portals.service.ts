import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

export type OfficePortals = components["schemas"]["OfficePortals"];
export type OfficePortal = components["schemas"]["OfficePortal"];

export const officePortalKeys = {
  list: (slug: string) =>
    ["tenant", slug.toLowerCase(), "official-portals"] as const,
};

export const officePortalService = {
  /** Mükelleflere gösterilebilecek resmi siteler (#957). */
  list(slug: string) {
    return tenantRequest<OfficePortals>(
      slug,
      "GET",
      "/v1/tenant/official-portals",
      { silent: true },
    );
  },
};
