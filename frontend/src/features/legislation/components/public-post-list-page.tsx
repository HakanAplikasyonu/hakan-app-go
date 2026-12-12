"use client";

import { ArrowUpRight } from "lucide-react";

import {
  fontStack,
  kindTitle,
  readableOn,
  turkishDate,
} from "@/features/brand-kit/lib/brand";
import { initials } from "@/features/brand-kit/lib/square-card";
import { resolveLogoSrc } from "@/lib/branding/logo-url";
import { useLocale } from "@/providers/locale-provider";

import type { PublicLegislationList } from "../services/legislation.service";

/**
 * `/mevzuat/{ofis}` (#1167): ofisin yayındaki bütün mevzuat paylaşımları,
 * markasıyla. Sitenin Mevzuat bloğundaki "Tümü" buraya gelir.
 */
export function PublicPostListPage({ view }: { view: PublicLegislationList }) {
  const { t } = useLocale();
  const { items, brand } = view;
  const primary = brand.primary_color;
  const secondary = brand.secondary_color;
  const onPrimary = readableOn(primary);
  const logo = resolveLogoSrc(brand.logo_dark_url ?? brand.logo_light_url);

  return (
    <div
      className="min-h-dvh bg-[#f6f7f9] text-gray-900"
      style={{ fontFamily: fontStack(brand.font) }}
      data-testid="public-legislation-list"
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
        </div>
        <div className="h-1" style={{ background: secondary }} />
      </header>

      <main className="mx-auto max-w-3xl px-5 py-8 sm:py-12">
        <h1 className="text-2xl font-bold sm:text-3xl">
          {t("legislation.public_list_title")}
        </h1>
        <p className="mt-2 text-sm text-gray-600">
          {t("legislation.public_list_description", { office: brand.name })}
        </p>
        {items.length === 0 ? (
          <p className="mt-8 rounded-2xl bg-white p-6 text-sm text-gray-500 ring-1 ring-black/5">
            {t("legislation.public_list_empty")}
          </p>
        ) : (
          <ul className="mt-8 divide-y overflow-hidden rounded-2xl bg-white shadow-sm ring-1 ring-black/5">
            {items.map((p) => (
              <li key={p.uuid}>
                <a
                  href={p.path}
                  className="flex items-start gap-4 p-5 hover:bg-gray-50 sm:p-6"
                  data-testid="public-legislation-list-item"
                >
                  <span className="min-w-0 flex-1">
                    <span className="flex flex-wrap items-center gap-2 text-xs text-gray-500">
                      <span
                        className="rounded-full px-2.5 py-0.5 font-bold tracking-wide uppercase"
                        style={{
                          background: secondary,
                          color: readableOn(secondary),
                        }}
                      >
                        {kindTitle(p.kind)}
                      </span>
                      {turkishDate(p.issue_date)}
                    </span>
                    <span className="mt-2 block text-base leading-snug font-semibold">
                      {p.title}
                    </span>
                    {p.note ? (
                      <span className="mt-1 line-clamp-2 block text-sm text-gray-600">
                        {p.note}
                      </span>
                    ) : null}
                  </span>
                  <ArrowUpRight
                    className="mt-1 size-4 shrink-0"
                    style={{ color: primary }}
                    aria-hidden
                  />
                </a>
              </li>
            ))}
          </ul>
        )}
        <p className="mt-6 text-center text-xs text-gray-400">
          {t("legislation.public_footer", { office: brand.name })}
        </p>
      </main>
    </div>
  );
}
