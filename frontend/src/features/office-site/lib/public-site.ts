import { headers } from "next/headers";
import { cache } from "react";

import { fetchUpstream, forwardedForFromHeaders } from "@/lib/server/upstream";

import type { PublicOfficeSite } from "../services/office-site.service";

/** Alt alan adı biçimi (backend officesite.CheckSubdomain ile aynı). */
const SUBDOMAIN = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/;

/**
 * Yayındaki ofis sitesi (O1): sunucuda, oturumsuz okunur. Sayfa ve sayfa
 * bilgisi (başlık, açıklama) aynı isteği paylaşır. Site yoksa,
 * yayında değilse ya da ofis askıdaysa null.
 */
export const publicSite = cache(
  async (subdomain: string): Promise<PublicOfficeSite | null> => {
    const sub = subdomain.toLowerCase();
    if (!SUBDOMAIN.test(sub)) return null;
    const h = await headers();
    const xff = forwardedForFromHeaders(h);
    const res = await fetchUpstream(`public/sites/${encodeURIComponent(sub)}`, {
      method: "GET",
      headers: {
        Accept: "application/json",
        ...(xff ? { "X-Forwarded-For": xff } : {}),
      },
    });
    if (res.status === 404) return null;
    if (res.status !== 200) {
      throw new Error(`office site ${sub}: upstream ${res.status}`);
    }
    const body = JSON.parse(new TextDecoder().decode(res.body)) as {
      data?: PublicOfficeSite;
    };
    return body.data ?? null;
  },
);
