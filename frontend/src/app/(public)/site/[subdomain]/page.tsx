import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { PublicSitePage } from "@/features/office-site/components/public-site-page";
import { publicSite } from "@/features/office-site/lib/public-site";
import { publicSiteLogo } from "@/features/office-site/lib/site-logo";

type PageProps = { params: Promise<{ subdomain: string }> };

/**
 * Ofis web sitesi (O1): `/site/<alt alan>`, oturumsuz. Sayfa bilgisi
 * (#1167): başlık, açıklama, paylaşım kartı (görsel opengraph-image'dan,
 * kurumsal kimlikle) ve logodan sekme simgesi.
 */
export async function generateMetadata({
  params,
}: PageProps): Promise<Metadata> {
  const { subdomain } = await params;
  const site = await publicSite(subdomain);
  if (!site) return { robots: { index: false, follow: false } };
  const title = site.site.title || site.name;
  const description = site.site.description || site.brand?.slogan || undefined;
  const logo = publicSiteLogo(site);
  return {
    title: { absolute: title },
    description,
    robots: site.site.index
      ? { index: true, follow: true }
      : { index: false, follow: false },
    openGraph: {
      type: "website",
      title,
      description,
      siteName: site.name,
      locale: "tr_TR",
    },
    twitter: { card: "summary_large_image", title, description },
    ...(logo ? { icons: { icon: logo, apple: logo } } : {}),
  };
}

export default async function OfficeSiteRoute({ params }: PageProps) {
  const { subdomain } = await params;
  const site = await publicSite(subdomain);
  if (!site) notFound();
  return <PublicSitePage site={site} />;
}
