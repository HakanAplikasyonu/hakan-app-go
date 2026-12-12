import { OG_SIZE, siteOgImage } from "@/features/office-site/lib/og-image";
import { publicSite } from "@/features/office-site/lib/public-site";

export const size = OG_SIZE;
export const contentType = "image/png";
export const alt = "Ofis web sitesi";

type Props = { params: Promise<{ subdomain: string }> };

/** Ofis sitesinin paylaşım görseli (#1167): kurumsal kimlikten üretilir. */
export default async function Image({ params }: Props) {
  const { subdomain } = await params;
  return siteOgImage(await publicSite(subdomain));
}
