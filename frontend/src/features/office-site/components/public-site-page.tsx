"use client";

import { routes } from "@/config/routes";
import { resolveLogoSrc } from "@/lib/branding/logo-url";

import type { PublicOfficeSite } from "../services/office-site.service";
import { SiteView } from "./site-view";

/**
 * Herkese açık ofis sitesi (O1c). "Mükellef girişi" uygulamanın giriş
 * sayfasına gider; ofis markalı giriş O2'de gelir.
 */
export function PublicSitePage({ site }: { site: PublicOfficeSite }) {
  return (
    <SiteView
      site={site.site}
      name={site.name}
      logoSrc={resolveLogoSrc(site.logo_url)}
      loginHref={routes.guest.login}
    />
  );
}
