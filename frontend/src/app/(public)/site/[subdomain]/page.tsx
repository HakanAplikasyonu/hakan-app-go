import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { PublicSitePage } from "@/features/office-site/components/public-site-page";
import { publicSite } from "@/features/office-site/lib/public-site";

type PageProps = { params: Promise<{ subdomain: string }> };

/** Ofis web sitesi (O1): `/site/<alt alan>`, oturumsuz. */
export async function generateMetadata({
  params,
}: PageProps): Promise<Metadata> {
  const { subdomain } = await params;
  const site = await publicSite(subdomain);
  if (!site) return { robots: { index: false, follow: false } };
  return {
    title: { absolute: site.site.title || site.name },
    description: site.site.description || undefined,
    robots: site.site.index
      ? { index: true, follow: true }
      : { index: false, follow: false },
  };
}

export default async function OfficeSiteRoute({ params }: PageProps) {
  const { subdomain } = await params;
  const site = await publicSite(subdomain);
  if (!site) notFound();
  return <PublicSitePage site={site} />;
}
