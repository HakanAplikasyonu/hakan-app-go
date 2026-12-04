"use client";

import { useQuery } from "@tanstack/react-query";
import { ExternalLink } from "lucide-react";

import {
  officialPortalKeys,
  officialPortalService,
} from "@/features/taxpayer/services/official-portals.service";
import { useLocale } from "@/providers/locale-provider";

/**
 * Mükellef ana sayfasında "Resmi portallar" (#957): yalnız resmi adresi açar.
 * Adres sunucudaki tek listeden gelir, burada hiçbir şey eklenmez. Ofis
 * hepsini kapattıysa kart görünmez.
 */
export function OfficialPortalsCard({ taxpayer }: { taxpayer: string }) {
  const { t, locale } = useLocale();
  const query = useQuery({
    queryKey: officialPortalKeys.list(taxpayer),
    queryFn: () => officialPortalService.list(taxpayer),
  });
  const portals = query.data?.portals ?? [];
  if (portals.length === 0) return null;

  return (
    <section
      aria-labelledby="tp-portals-title"
      className="bg-surface border-line rounded-xl border p-4 md:p-5"
    >
      <h2 id="tp-portals-title" className="font-display text-lg font-bold">
        {t("taxpayer.portals_title")}
      </h2>
      <p className="text-text-2 mt-1 text-sm">{t("taxpayer.portals_hint")}</p>
      <ul className="divide-line mt-3 divide-y">
        {portals.map((p) => (
          <li key={p.key}>
            <a
              href={p.url}
              target="_blank"
              rel="noopener noreferrer"
              className="group flex min-h-11 items-center justify-between gap-4 py-3"
            >
              <span className="min-w-0">
                <span className="block font-medium group-hover:underline">
                  {p.name}
                </span>
                <span className="text-text-2 block text-sm">
                  {locale === "tr" ? p.description.tr : p.description.en}
                </span>
                <span className="sr-only">{t("taxpayer.portals_new_tab")}</span>
              </span>
              <ExternalLink
                aria-hidden
                className="text-text-3 size-4 shrink-0"
              />
            </a>
          </li>
        ))}
      </ul>
    </section>
  );
}
