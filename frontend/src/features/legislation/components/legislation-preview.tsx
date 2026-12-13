"use client";

import {
  CheckCircle2,
  ExternalLink,
  FileText,
  Flag,
  Globe,
  ListChecks,
  Loader2,
  Share2,
  Sparkles,
  Users,
} from "lucide-react";
import type { ReactNode } from "react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import {
  LetterheadPreview,
  previewBrandOf,
  useBrandKit,
} from "@/features/brand-kit";
import { publicPostPath } from "@/features/brand-kit/lib/share-text";
import { saveBlob } from "@/features/brand-kit/lib/square-card";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import {
  useLegislationPdf,
  useLegislationPost,
  useLegislationSummary,
} from "../hooks/use-legislation";
import {
  audienceKeys,
  formatIssueDate,
  importance,
  kindLabel,
  parseSummary,
  summaryAsNote,
  type SummaryKey,
} from "../lib/feed";
import {
  legislationService,
  type LegislationItem,
} from "../services/legislation.service";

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

const SECTION_ICON: Record<SummaryKey, typeof Users> = {
  who: Users,
  what: FileText,
  todo: ListChecks,
};

/**
 * Maddenin okuma görünümü (yan panel): kısa not ("Kimi ilgilendirir / Ne
 * değişti / Ne yapmalı"), Resmî Gazete bağlantısı, ofisin paylaşımı ve
 * müşterinin göreceği antetli hali. Altta sabit eylemler: onaylanmamışsa
 * "Onayla ve hazırla"; yayındaysa antetli PDF, sitede gör ve paylaş.
 */
export function LegislationPreview({
  item,
  canWrite,
  summariesOn = false,
  onClose,
  onApprove,
  onShare,
}: {
  item: LegislationItem | null;
  canWrite: boolean;
  summariesOn?: boolean;
  onClose: () => void;
  onApprove: (item: LegislationItem) => void;
  onShare: (post: string) => void;
}) {
  const { t } = useLocale();
  return (
    <Sheet open={!!item} onOpenChange={(open) => (open ? null : onClose())}>
      <SheetContent
        className="flex w-full flex-col gap-0 overflow-y-auto p-0 sm:max-w-xl"
        data-testid="legislation-preview"
      >
        {item ? (
          <Detail
            key={item.uuid}
            item={item}
            canWrite={canWrite}
            summariesOn={summariesOn}
            onApprove={onApprove}
            onShare={onShare}
          />
        ) : (
          // Kapanış sırasında: Radix başlıksız pencere uyarısı vermesin.
          <>
            <SheetTitle className="sr-only">
              {t("legislation.preview_title")}
            </SheetTitle>
            <SheetDescription className="sr-only">
              {t("legislation.preview_description")}
            </SheetDescription>
          </>
        )}
      </SheetContent>
    </Sheet>
  );
}

function Detail({
  item,
  canWrite,
  summariesOn,
  onApprove,
  onShare,
}: {
  item: LegislationItem;
  canWrite: boolean;
  summariesOn: boolean;
  onApprove: (item: LegislationItem) => void;
  onShare: (post: string) => void;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const kit = useBrandKit();
  const audience = useAudienceLine();
  const summary = useLegislationSummary();
  const pdf = useLegislationPdf();
  const published = item.post?.status === "published" ? item.post : null;
  const post = useLegislationPost(item.post?.uuid ?? null);
  const parsed = parseSummary(item.summary);
  const level = importance(item.tags, item.kind);
  const date = formatIssueDate(item.issue_date, locale);
  const kind = kindLabel(item.kind) || t("legislation.kind_unknown");
  const lead = item.summary ? summaryAsNote(item.summary) : audience(item.tags);

  const doc = {
    kind,
    title: post.data?.title || item.title,
    date,
    paragraphs: [
      ...(post.data?.note ? [post.data.note] : []),
      ...(lead && !post.data?.note ? [lead] : []),
      ...(post.data?.title && post.data.title !== item.title
        ? [item.title]
        : []),
    ],
    source: t("legislation.preview_source", { date }),
    closing: t("brandkit.sample_closing"),
  };

  const downloadPdf = async (uuid: string) => {
    try {
      saveBlob(await pdf.mutateAsync(uuid), `mevzuat-${item.issue_date}.pdf`);
      void legislationService
        .countShare(slug, [uuid], "pdf")
        .catch(() => undefined);
    } catch {
      toast.error(t("legislation.download_failed"));
    }
  };

  return (
    <>
      <header className="border-line flex flex-col gap-2 border-b px-6 pt-6 pb-5">
        <div className="flex flex-wrap items-center gap-2 pr-8 text-xs">
          <span className="text-text-2 font-semibold tracking-wide uppercase">
            {kind}
          </span>
          {level === "high" ? (
            <Badge variant="warning" className="gap-1">
              <Flag className="size-3" aria-hidden />
              {t("legislation.importance_high")}
            </Badge>
          ) : null}
          {item.new ? (
            <span className="bg-brand-tint text-brand-text rounded-md px-2 py-0.5 font-medium">
              {t("legislation.new")}
            </span>
          ) : null}
        </div>
        <SheetTitle className="font-display text-left text-xl leading-snug font-bold sm:text-[22px]">
          {item.title}
        </SheetTitle>
        <SheetDescription className="text-left">
          {t("legislation.gazette")} · {date}
          {item.repeated ? ` · ${t("legislation.repeated")}` : ""}
        </SheetDescription>
        {item.tags.length > 0 ? (
          <ul
            className="flex flex-wrap gap-1.5 pt-1"
            aria-label={t("legislation.tags")}
          >
            {item.tags.map((tag) => (
              <li
                key={tag}
                className="bg-brand/10 text-brand-text rounded-full px-2.5 py-0.5 text-xs font-medium"
              >
                {tag}
              </li>
            ))}
          </ul>
        ) : null}
      </header>

      <div className="flex flex-col gap-7 px-6 py-6">
        <Section
          title={t("legislation.summary_heading")}
          icon={<Sparkles className="text-brand-text size-4" aria-hidden />}
        >
          {parsed.sections.length > 0 ? (
            <dl
              className="flex flex-col gap-2.5"
              data-testid="legislation-detail-sections"
            >
              {parsed.sections.map((s) => {
                const Icon = SECTION_ICON[s.key];
                return (
                  <div
                    key={s.key}
                    className="border-line bg-surface-2/60 rounded-lg border px-4 py-3"
                  >
                    <dt className="text-text-2 flex items-center gap-1.5 text-xs font-semibold tracking-wide uppercase">
                      <Icon className="size-3.5" aria-hidden />
                      {t(`legislation.summary_${s.key}`)}
                    </dt>
                    <dd className="mt-1 text-[15px] leading-relaxed">
                      {s.text}
                    </dd>
                  </div>
                );
              })}
            </dl>
          ) : parsed.plain ? (
            <p className="text-[15px] leading-relaxed">{parsed.plain}</p>
          ) : (
            <div className="border-line flex flex-col gap-3 rounded-lg border border-dashed px-4 py-4">
              <p className="text-text-2 text-sm">
                {audience(item.tags) || t("legislation.summary_none")}
              </p>
              {canWrite && summariesOn && item.relevant ? (
                <Button
                  size="sm"
                  variant="outline"
                  className="self-start"
                  disabled={summary.isPending}
                  onClick={() =>
                    summary.mutate(item.uuid, {
                      onSuccess: (res) => {
                        if (res.status === "limit")
                          toast.error(t("legislation.summary_limit"));
                        else if (res.status !== "ready")
                          toast.error(t("legislation.summary_failed"));
                      },
                      onError: () =>
                        toast.error(t("legislation.summary_failed")),
                    })
                  }
                  data-testid="legislation-detail-summarize"
                >
                  {summary.isPending ? (
                    <Loader2 className="size-4 animate-spin" aria-hidden />
                  ) : (
                    <Sparkles className="size-4" aria-hidden />
                  )}
                  {t("legislation.summary_make")}
                </Button>
              ) : null}
            </div>
          )}
          {item.summary ? (
            <p className="text-text-3 mt-2 text-xs">
              {t("legislation.summary_ai_hint")}
            </p>
          ) : null}
        </Section>

        <Section title={t("legislation.original")}>
          <div className="border-line flex flex-col gap-3 rounded-lg border px-4 py-3.5 sm:flex-row sm:items-center">
            <p className="text-text-2 min-w-0 flex-1 text-sm leading-snug">
              {item.title}
            </p>
            <Button variant="outline" size="sm" className="shrink-0" asChild>
              <a
                href={item.url}
                target="_blank"
                rel="noopener noreferrer"
                data-testid="legislation-detail-original"
              >
                <ExternalLink className="size-4" aria-hidden />
                {t("legislation.open_original")}
              </a>
            </Button>
          </div>
        </Section>

        {item.post ? (
          <Section title={t("legislation.detail_post_heading")}>
            <div className="border-line flex flex-col gap-1.5 rounded-lg border px-4 py-3.5">
              <div className="flex items-center gap-2">
                {published ? (
                  <Badge variant="success">
                    {t("legislation.status_published")}
                  </Badge>
                ) : (
                  <Badge variant="secondary">
                    {t("legislation.status_withdrawn")}
                  </Badge>
                )}
              </div>
              {post.data ? (
                <p className="text-[15px] leading-snug font-semibold">
                  {post.data.title}
                </p>
              ) : (
                <Skeleton className="h-5 w-3/4" />
              )}
              <p className="text-text-2 text-xs">
                {published
                  ? t("legislation.detail_post_published")
                  : t("legislation.detail_post_withdrawn")}
              </p>
            </div>
          </Section>
        ) : null}

        <Section title={t("legislation.detail_letterhead_heading")}>
          {kit.isPending || (item.post && post.isPending) ? (
            <Skeleton className="mx-auto aspect-[210/297] w-full max-w-[340px]" />
          ) : kit.data ? (
            <LetterheadPreview
              brand={previewBrandOf(kit.data)}
              doc={doc}
              className="max-w-[360px]"
            />
          ) : (
            <p className="text-text-2 text-sm">
              {t("legislation.preview_no_brand")}
            </p>
          )}
        </Section>
      </div>

      <footer className="border-line bg-background/95 supports-[backdrop-filter]:bg-background/80 sticky bottom-0 mt-auto flex flex-wrap items-center gap-2 border-t px-6 py-3 backdrop-blur">
        {published ? (
          <>
            <Button
              size="sm"
              variant="outline"
              disabled={pdf.isPending}
              onClick={() => void downloadPdf(published.uuid)}
              data-testid="legislation-detail-pdf"
            >
              {pdf.isPending ? (
                <Loader2 className="size-4 animate-spin" aria-hidden />
              ) : (
                <FileText className="size-4" aria-hidden />
              )}
              {t("legislation.download_pdf")}
            </Button>
            <Button size="sm" variant="ghost" asChild>
              <a
                href={publicPostPath(slug, published.uuid)}
                target="_blank"
                rel="noopener noreferrer"
                data-testid="legislation-detail-site"
              >
                <Globe className="size-4" aria-hidden />
                {t("legislation.open_on_site")}
              </a>
            </Button>
            <span className="flex-1" />
            <Button
              size="sm"
              onClick={() => onShare(published.uuid)}
              data-testid="legislation-preview-share"
            >
              <Share2 className="size-4" aria-hidden />
              {t("legislation.share_clients")}
            </Button>
          </>
        ) : item.post ? (
          <span className="inline-flex items-center gap-1.5 text-sm font-medium text-emerald-800 dark:text-emerald-300">
            <CheckCircle2 className="size-4" aria-hidden />
            {t("legislation.approved")}
          </span>
        ) : canWrite ? (
          <>
            <p className="text-text-2 hidden min-w-0 flex-1 text-xs sm:block">
              {t("legislation.preview_description")}
            </p>
            <Button
              size="sm"
              className="max-sm:flex-1"
              onClick={() => onApprove(item)}
              data-testid="legislation-preview-approve"
            >
              <CheckCircle2 className="size-4" aria-hidden />
              {t("legislation.approve")}
            </Button>
          </>
        ) : null}
      </footer>
    </>
  );
}

function Section({
  title,
  icon,
  children,
}: {
  title: string;
  icon?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-2.5">
      <h3 className="text-text-2 flex items-center gap-1.5 text-xs font-semibold tracking-wide uppercase">
        {icon}
        {title}
      </h3>
      {children}
    </section>
  );
}
