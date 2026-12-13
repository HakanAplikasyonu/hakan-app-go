"use client";

import { ArrowLeft, ArrowUpRight, Globe, Mail, Phone } from "lucide-react";
import Link from "next/link";

import {
  fontStack,
  kindTitle,
  readableOn,
  turkishDate,
  websiteLabel,
  withAlpha,
} from "@/features/brand-kit/lib/brand";
import { initials } from "@/features/brand-kit/lib/square-card";
import { resolveLogoSrc } from "@/lib/branding/logo-url";
import { useLocale } from "@/providers/locale-provider";

import type { PublicLegislationPostView } from "../services/legislation.service";

/**
 * `/mevzuat/{ofis}/{paylaşım}` (#1167): ofisin markasıyla bülten görünümü.
 * Oturumsuz; mükellef WhatsApp'tan gelen bağlantıyla açar.
 */
export function PublicPostPage({
  view,
  officeSlug,
}: {
  view: PublicLegislationPostView;
  /** Verilirse üstte ofisin tüm mevzuat notlarına dönüş bağlantısı. */
  officeSlug?: string;
}) {
  const { t } = useLocale();
  const { post, brand } = view;
  const primary = brand.primary_color;
  const secondary = brand.secondary_color;
  const onPrimary = readableOn(primary);
  const logo = resolveLogoSrc(brand.logo_dark_url ?? brand.logo_light_url);
  const paragraphs = post.note
    .split(/\n{2,}/)
    .map((p) => p.trim())
    .filter(Boolean);

  return (
    <div
      className="min-h-dvh bg-[#f6f7f9] text-gray-900"
      style={{ fontFamily: fontStack(brand.font) }}
      data-testid="public-legislation-post"
    >
      <header style={{ background: primary, color: onPrimary }}>
        <div className="mx-auto flex max-w-3xl items-center gap-3 px-5 py-5">
          {logo ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={logo}
              alt={brand.name}
              className="h-11 w-auto max-w-[180px] object-contain"
            />
          ) : (
            <span
              className="flex size-11 items-center justify-center rounded-lg text-lg font-bold"
              style={{ background: secondary, color: readableOn(secondary) }}
              aria-hidden
            >
              {initials(brand.name)}
            </span>
          )}
          <div className="min-w-0">
            <p className="truncate text-base font-semibold">{brand.name}</p>
            {brand.slogan ? (
              <p className="truncate text-xs opacity-80">{brand.slogan}</p>
            ) : null}
          </div>
          <span
            className="ml-auto hidden rounded-full px-3 py-1 text-xs font-semibold sm:inline"
            style={{ background: withAlpha("#ffffff", 0.14) }}
          >
            {t("legislation.public_badge")}
          </span>
        </div>
        <div className="h-1" style={{ background: secondary }} />
      </header>

      <main className="mx-auto max-w-3xl px-4 py-6 sm:px-5 sm:py-12">
        {officeSlug ? (
          <Link
            href={`/mevzuat/${encodeURIComponent(officeSlug)}`}
            className="mb-4 inline-flex items-center gap-1 text-sm font-medium hover:underline"
            style={{ color: primary }}
            data-testid="public-legislation-back"
          >
            <ArrowLeft className="size-4" aria-hidden />
            {t("legislation.public_back")}
          </Link>
        ) : null}
        <article className="rounded-2xl bg-white px-5 py-7 shadow-sm ring-1 ring-black/5 sm:px-12 sm:py-12">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
            <span
              className="inline-flex rounded-full px-3 py-1 text-[11px] font-bold tracking-wider uppercase"
              style={{ background: secondary, color: readableOn(secondary) }}
            >
              {kindTitle(post.item.kind)}
            </span>
            <span className="text-sm text-gray-500">
              {t("legislation.public_meta", {
                date: turkishDate(post.item.issue_date),
              })}
              {post.item.repeated ? ` · ${t("legislation.repeated")}` : ""}
            </span>
          </div>
          <h1 className="mt-5 text-[26px] leading-[1.2] font-bold tracking-tight text-balance text-gray-950 sm:text-[34px]">
            {post.title}
          </h1>
          <div
            className="mt-5 h-1 w-12 rounded-full"
            style={{ background: primary }}
            aria-hidden
          />

          {paragraphs.length > 0 ? (
            <div className="mt-7 max-w-[65ch] space-y-4 text-[16px] leading-[1.75] text-gray-800 sm:text-[17px]">
              {paragraphs.map((p, i) => (
                <p
                  key={i}
                  className={
                    i === 0 && paragraphs.length > 1
                      ? "text-[17px] whitespace-pre-line text-gray-900 sm:text-[19px]"
                      : "whitespace-pre-line"
                  }
                >
                  {p}
                </p>
              ))}
            </div>
          ) : null}

          <div
            className="mt-9 rounded-xl border-l-4 bg-gray-50 p-5"
            style={{ borderColor: primary }}
          >
            <p className="text-[11px] font-semibold tracking-wider text-gray-500 uppercase">
              {t("legislation.public_regulation")}
            </p>
            <p className="mt-1.5 text-[15px] leading-snug text-gray-800">
              {post.item.title}
            </p>
            <a
              href={post.item.url}
              target="_blank"
              rel="noopener noreferrer"
              className="mt-3 inline-flex items-center gap-1.5 rounded-lg px-4 py-2 text-sm font-semibold"
              style={{ background: primary, color: onPrimary }}
              data-testid="public-legislation-original"
            >
              {t("legislation.public_read_original")}
              <ArrowUpRight className="size-4" aria-hidden />
            </a>
          </div>
        </article>

        <section className="mt-6 rounded-2xl bg-white p-6 shadow-sm ring-1 ring-black/5">
          <p className="text-sm font-semibold">
            {t("legislation.public_contact", { office: brand.name })}
          </p>
          <ul className="mt-3 flex flex-wrap gap-x-5 gap-y-2 text-sm">
            {brand.phone ? (
              <li>
                <a
                  href={`tel:${brand.phone.replace(/[^0-9+]/g, "")}`}
                  className="inline-flex items-center gap-1.5 hover:underline"
                  style={{ color: primary }}
                >
                  <Phone className="size-4" aria-hidden />
                  {brand.phone}
                </a>
              </li>
            ) : null}
            {brand.email ? (
              <li>
                <a
                  href={`mailto:${brand.email}`}
                  className="inline-flex items-center gap-1.5 hover:underline"
                  style={{ color: primary }}
                >
                  <Mail className="size-4" aria-hidden />
                  {brand.email}
                </a>
              </li>
            ) : null}
            {brand.website ? (
              <li>
                <a
                  href={brand.website}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex items-center gap-1.5 hover:underline"
                  style={{ color: primary }}
                >
                  <Globe className="size-4" aria-hidden />
                  {websiteLabel(brand.website)}
                </a>
              </li>
            ) : null}
          </ul>
          {brand.address ? (
            <p className="mt-2 text-xs whitespace-pre-line text-gray-500">
              {brand.address}
            </p>
          ) : null}
        </section>

        <p className="mt-6 text-center text-xs text-gray-400">
          {t("legislation.public_footer", { office: brand.name })}
        </p>
      </main>
    </div>
  );
}
