import { resolveLogoSrc } from "@/lib/branding/logo-url";

import type { PublicOfficeSite } from "../services/office-site.service";

/** Sitenin logosu; yoksa kurumsal kimliğin logosu (#1167). */
export function publicSiteLogo(site: PublicOfficeSite): string | undefined {
  return resolveLogoSrc(
    site.logo_url ?? site.brand?.logo_light_url ?? site.brand?.logo_dark_url,
  );
}
