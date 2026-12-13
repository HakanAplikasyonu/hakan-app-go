"use client";

import { CheckCircle2, ExternalLink, Share2 } from "lucide-react";

import { Skeleton } from "@/components/ui/skeleton";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import {
  LetterheadPreview,
  previewBrandOf,
  useBrandKit,
} from "@/features/brand-kit";
import { useLocale } from "@/providers/locale-provider";

import { useLegislationPost } from "../hooks/use-legislation";
import { audienceKeys, formatIssueDate, kindLabel } from "../lib/feed";
import type { LegislationItem } from "../services/legislation.service";

/** "Kimi ilgilendirir: KDV mükellefleri, e-Fatura kullananlar" (yoksa boş). */
export function useAudienceLine() {
  const { t } = useLocale();
  return (tags: string[]) => {
    const keys = audienceKeys(tags);
    if (keys.length === 0) return "";
    return t("legislation.audience_line", {
      who: keys.map((k) => t(`legislation.audience_${k}`)).join(", "),
    });
  };
}

/**
 * Maddenin yan önizlemesi: ofisin antetli kağıdında nasıl çıkacağı. Onaylı
 * maddede ofisin başlığı ve notu, onaysızda Resmî Gazete başlığı ve özet
 * (yoksa kimi ilgilendirdiği) görünür. Onay / paylaş düğmesi altta.
 */
export function LegislationPreview({
  item,
  canWrite,
  onClose,
  onApprove,
  onShare,
}: {
  item: LegislationItem | null;
  canWrite: boolean;
  onClose: () => void;
  onApprove: (item: LegislationItem) => void;
  onShare: (post: string) => void;
}) {
  const { t, locale } = useLocale();
  const kit = useBrandKit();
  const audience = useAudienceLine();
  const published = item?.post?.status === "published" ? item.post : null;
  const post = useLegislationPost(published?.uuid ?? null);

  const lead = item ? item.summary || audience(item.tags) : "";
  const doc = item
    ? {
        kind: kindLabel(item.kind) || t("legislation.kind_unknown"),
        title: post.data?.title || item.title,
        date: formatIssueDate(item.issue_date, locale),
        paragraphs: [
          ...(post.data?.note ? [post.data.note] : []),
          ...(lead && lead !== post.data?.note ? [lead] : []),
          ...(post.data?.title && post.data.title !== item.title
            ? [item.title]
            : []),
        ],
        source: t("legislation.preview_source", {
          date: formatIssueDate(item.issue_date, locale),
        }),
        closing: t("brandkit.sample_closing"),
      }
    : undefined;

  return (
    <Sheet open={!!item} onOpenChange={(open) => (open ? null : onClose())}>
      <SheetContent
        className="flex w-full flex-col gap-4 overflow-y-auto sm:max-w-md"
        data-testid="legislation-preview"
      >
        <SheetHeader className="pr-6">
          <SheetTitle>{t("legislation.preview_title")}</SheetTitle>
          <SheetDescription>
            {published
              ? t("legislation.preview_description_published")
              : t("legislation.preview_description")}
          </SheetDescription>
        </SheetHeader>
        {item && doc ? (
          <>
            {kit.isPending || (published && post.isPending) ? (
              <Skeleton className="mx-auto aspect-[210/297] w-full max-w-[340px]" />
            ) : kit.data ? (
              <LetterheadPreview
                brand={previewBrandOf(kit.data)}
                doc={doc}
                className="max-w-[380px]"
              />
            ) : (
              <p className="text-text-2 text-sm">
                {t("legislation.preview_no_brand")}
              </p>
            )}
            <div className="mt-auto flex flex-wrap items-center gap-2 border-t pt-4">
              <Button variant="ghost" size="sm" asChild>
                <a href={item.url} target="_blank" rel="noopener noreferrer">
                  <ExternalLink className="size-4" aria-hidden />
                  {t("legislation.open_original")}
                </a>
              </Button>
              <span className="flex-1" />
              {published ? (
                <Button
                  size="sm"
                  onClick={() => onShare(published.uuid)}
                  data-testid="legislation-preview-share"
                >
                  <Share2 className="size-4" aria-hidden />
                  {t("legislation.share")}
                </Button>
              ) : item.post ? (
                <span className="inline-flex items-center gap-1.5 text-sm font-medium text-emerald-800 dark:text-emerald-300">
                  <CheckCircle2 className="size-4" aria-hidden />
                  {t("legislation.approved")}
                </span>
              ) : canWrite ? (
                <Button
                  size="sm"
                  onClick={() => onApprove(item)}
                  data-testid="legislation-preview-approve"
                >
                  {t("legislation.approve")}
                </Button>
              ) : null}
            </div>
          </>
        ) : null}
      </SheetContent>
    </Sheet>
  );
}
