import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { PublicPostPage } from "@/features/legislation/components/public-post-page";
import { publicPost } from "@/features/legislation/lib/public-post";

type PageProps = { params: Promise<{ slug: string; post: string }> };

function clip(text: string, max: number): string {
  const t = text.replace(/\s+/g, " ").trim();
  return t.length <= max ? t : `${t.slice(0, max - 1).trimEnd()}…`;
}

/** Mevzuat paylaşımı (#1167): `/mevzuat/<ofis>/<paylaşım>`, oturumsuz. */
export async function generateMetadata({
  params,
}: PageProps): Promise<Metadata> {
  const { slug, post } = await params;
  const view = await publicPost(slug, post);
  if (!view) return { robots: { index: false, follow: false } };
  const description = clip(view.post.note || view.post.item.title, 200);
  return {
    title: { absolute: `${view.post.title} · ${view.brand.name}` },
    description,
    robots: view.brand.public_index
      ? { index: true, follow: true }
      : { index: false, follow: false },
    openGraph: {
      type: "article",
      title: view.post.title,
      description,
      siteName: view.brand.name,
      locale: "tr_TR",
      publishedTime: view.post.published_at,
    },
    twitter: { card: "summary", title: view.post.title, description },
  };
}

export default async function LegislationPostRoute({ params }: PageProps) {
  const { slug, post } = await params;
  const view = await publicPost(slug, post);
  if (!view) notFound();
  return <PublicPostPage view={view} officeSlug={slug} />;
}
