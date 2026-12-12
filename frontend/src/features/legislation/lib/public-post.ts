import { headers } from "next/headers";
import { cache } from "react";

import { fetchUpstream, forwardedForFromHeaders } from "@/lib/server/upstream";

import type {
  PublicLegislationList,
  PublicLegislationPostView,
} from "../services/legislation.service";

const SLUG = /^[a-z0-9-]{1,100}$/;
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Herkese açık mevzuat paylaşımı (#1167): sunucuda, oturumsuz okunur;
 * sayfa ve sayfa bilgisi aynı isteği paylaşır. Yoksa, geri çekildiyse ya
 * da ofis askıdaysa null.
 */
export const publicPost = cache(
  async (
    slug: string,
    post: string,
  ): Promise<PublicLegislationPostView | null> => {
    const s = slug.toLowerCase();
    if (!SLUG.test(s) || !UUID.test(post)) return null;
    const h = await headers();
    const xff = forwardedForFromHeaders(h);
    const res = await fetchUpstream(
      `public/legislation/${encodeURIComponent(s)}/${encodeURIComponent(post)}`,
      {
        method: "GET",
        headers: {
          Accept: "application/json",
          ...(xff ? { "X-Forwarded-For": xff } : {}),
        },
      },
    );
    if (res.status === 404) return null;
    if (res.status !== 200) {
      throw new Error(`legislation post ${s}: upstream ${res.status}`);
    }
    const body = JSON.parse(new TextDecoder().decode(res.body)) as {
      data?: PublicLegislationPostView;
    };
    return body.data ?? null;
  },
);

/**
 * Ofisin yayındaki mevzuat paylaşımları (#1167, sitenin "Tümü" bağlantısı):
 * en yenisi üstte, markasıyla. Ofis yoksa ya da askıdaysa null.
 */
export const publicPostList = cache(
  async (slug: string): Promise<PublicLegislationList | null> => {
    const s = slug.toLowerCase();
    if (!SLUG.test(s)) return null;
    const h = await headers();
    const xff = forwardedForFromHeaders(h);
    const res = await fetchUpstream(
      `public/legislation/${encodeURIComponent(s)}`,
      {
        method: "GET",
        headers: {
          Accept: "application/json",
          ...(xff ? { "X-Forwarded-For": xff } : {}),
        },
      },
    );
    if (res.status === 404) return null;
    if (res.status !== 200) {
      throw new Error(`legislation list ${s}: upstream ${res.status}`);
    }
    const body = JSON.parse(new TextDecoder().decode(res.body)) as {
      data?: PublicLegislationList;
    };
    return body.data ?? null;
  },
);
