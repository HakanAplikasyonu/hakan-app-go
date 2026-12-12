import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { PublicPostListPage } from "@/features/legislation/components/public-post-list-page";
import { publicPostList } from "@/features/legislation/lib/public-post";

type PageProps = { params: Promise<{ slug: string }> };

/** Ofisin mevzuat paylaşımları (#1167): `/mevzuat/<ofis>`, oturumsuz. */
export async function generateMetadata({
  params,
}: PageProps): Promise<Metadata> {
  const { slug } = await params;
  const view = await publicPostList(slug);
  if (!view) return { robots: { index: false, follow: false } };
  const title = `Mevzuat gündemi · ${view.brand.name}`;
  const description = `${view.brand.name} tarafından müşterileri için hazırlanan mevzuat notları.`;
  return {
    title: { absolute: title },
    description,
    robots: view.brand.public_index
      ? { index: true, follow: true }
      : { index: false, follow: false },
    openGraph: {
      type: "website",
      title,
      description,
      siteName: view.brand.name,
    },
  };
}

export default async function LegislationListRoute({ params }: PageProps) {
  const { slug } = await params;
  const view = await publicPostList(slug);
  if (!view) notFound();
  return <PublicPostListPage view={view} />;
}
