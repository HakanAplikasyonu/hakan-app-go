import { ImageResponse } from "next/og";

import { readableOn } from "@/features/brand-kit/lib/brand";
import { fetchUpstream } from "@/lib/server/upstream";

import type { PublicOfficeSite } from "../services/office-site.service";
import { siteTheme } from "./blocks";

export const OG_SIZE = { width: 1200, height: 630 };

/**
 * Logo, görsele gömülecek veri adresi olarak (PNG ya da JPEG; çizici WEBP
 * okumaz). Yoksa ya da okunamazsa undefined.
 */
async function logoData(url: string | null | undefined) {
  if (!url?.startsWith("/v1/")) return undefined;
  try {
    const res = await fetchUpstream(url.slice(4), {
      method: "GET",
      headers: { Accept: "image/png,image/jpeg" },
    });
    const type = res.headers.get("content-type") ?? "";
    if (res.status !== 200 || !/^image\/(png|jpeg)/.test(type))
      return undefined;
    return `data:${type};base64,${Buffer.from(res.body).toString("base64")}`;
  } catch {
    return undefined;
  }
}

function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0]?.toLocaleUpperCase("tr-TR") ?? "")
    .join("");
}

/**
 * Sitenin paylaşım görseli (#1167): kurumsal kimliğin renkleri, logo ya
 * da baş harfler, site başlığı ve açıklaması. Bağlantı WhatsApp'ta ya da
 * sosyal medyada paylaşılınca bu görünür.
 */
export async function siteOgImage(site: PublicOfficeSite | null) {
  if (!site) {
    return new ImageResponse(
      <div style={{ width: "100%", height: "100%", background: "#1f6f5c" }} />,
      OG_SIZE,
    );
  }
  const theme = siteTheme(site.site, site.brand);
  const on = theme.onPrimary;
  const secondary = site.brand?.secondary_color ?? "#f4f4f5";
  const logo = await logoData(
    site.logo_url ?? site.brand?.logo_light_url ?? site.brand?.logo_dark_url,
  );
  const title = site.site.title || site.name;
  const description =
    site.site.description ||
    site.brand?.slogan ||
    site.brand?.contact_line ||
    "";
  return new ImageResponse(
    <div
      style={{
        width: "100%",
        height: "100%",
        display: "flex",
        flexDirection: "column",
        background: theme.primary,
        color: on,
        padding: "72px 80px",
      }}
    >
      <div style={{ display: "flex", alignItems: "center", gap: 28 }}>
        {logo ? (
          <div
            style={{
              display: "flex",
              background: "#ffffff",
              borderRadius: 20,
              padding: 16,
            }}
          >
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src={logo}
              alt=""
              height={88}
              style={{ objectFit: "contain" }}
            />
          </div>
        ) : (
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              width: 120,
              height: 120,
              borderRadius: 24,
              background: secondary,
              color: readableOn(secondary),
              fontSize: 52,
              fontWeight: 700,
            }}
          >
            {initials(site.name)}
          </div>
        )}
        <div style={{ display: "flex", fontSize: 34, opacity: 0.85 }}>
          {site.name}
        </div>
      </div>
      <div
        style={{
          display: "flex",
          marginTop: "auto",
          fontSize: title.length > 40 ? 60 : 76,
          fontWeight: 700,
          lineHeight: 1.1,
        }}
      >
        {title}
      </div>
      {description ? (
        <div
          style={{
            display: "flex",
            marginTop: 24,
            fontSize: 32,
            opacity: 0.85,
          }}
        >
          {description.length > 140
            ? `${description.slice(0, 139)}…`
            : description}
        </div>
      ) : null}
      <div
        style={{
          display: "flex",
          marginTop: 48,
          height: 12,
          width: 220,
          borderRadius: 6,
          background: secondary,
        }}
      />
    </div>,
    OG_SIZE,
  );
}
