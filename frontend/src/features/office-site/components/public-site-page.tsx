"use client";

import { routes } from "@/config/routes";

import { publicSiteLogo } from "../lib/site-logo";
import {
  publicImageSrc,
  type PublicOfficeSite,
} from "../services/office-site.service";
import { SiteView } from "./site-view";

/**
 * Herkese açık ofis sitesi (O1c). "Mükellef girişi" uygulamanın giriş
 * sayfasına gider; ofis markalı giriş O2'de gelir. Kurumsal kimlik
 * kayıtlıysa renkler ve yazı tipi ondan gelir (#1167).
 */
export function PublicSitePage({ site }: { site: PublicOfficeSite }) {
  const images: Record<string, string> = {};
  for (const b of site.site.blocks) {
    if (b.image) images[b.image] = publicImageSrc(site.subdomain, b.image);
  }
  return (
    <SiteView
      site={site.site}
      name={site.name}
      logoSrc={publicSiteLogo(site)}
      loginHref={routes.guest.login}
      data={{
        brand: site.brand,
        legislation: site.legislation,
        slug: site.slug,
        images,
        subdomain: site.subdomain,
      }}
    />
  );
}
