"use client";

import {
  Copy,
  Download,
  FileText,
  Link2,
  Loader2,
  MessageCircle,
} from "lucide-react";
import Link from "next/link";
import { useMemo, useState } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/error-state";
import { Loading } from "@/components/common/loading";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { routes } from "@/config/routes";
import { SquareCardPreview } from "@/features/brand-kit/components/brand-preview";
import { useBrandKit } from "@/features/brand-kit/hooks/use-brand-kit";
import { kindTitle, turkishDate } from "@/features/brand-kit/lib/brand";
import {
  bulkShareText,
  publicPostPath,
  shareText,
  whatsappHref,
} from "@/features/brand-kit/lib/share-text";
import {
  loadImage,
  saveBlob,
  squareCardBlob,
} from "@/features/brand-kit/lib/square-card";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { resolveLogoSrc } from "@/lib/branding/logo-url";
import { useLocale } from "@/providers/locale-provider";

import { useLegislationPost } from "../hooks/use-legislation";
import {
  legislationService,
  type LegislationPost,
  type ShareChannel,
} from "../services/legislation.service";

function origin(): string {
  return typeof window === "undefined" ? "" : window.location.origin;
}

async function copy(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

/**
 * Onaylanan mevzuatı paylaş (#1167): herkese açık sayfa bağlantısı,
 * WhatsApp, metni kopyala, antetli PDF ve kare görsel. Her düğme paylaşım
 * sayacını bir artırır.
 */
export function ShareDialog({
  post,
  onClose,
}: {
  post: string;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const query = useLegislationPost(post);
  return (
    <Dialog open onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent
        className="sm:max-w-3xl"
        data-testid="legislation-share-dialog"
      >
        <DialogHeader>
          <DialogTitle>{t("legislation.share_title")}</DialogTitle>
          <DialogDescription>
            {t("legislation.share_description")}
          </DialogDescription>
        </DialogHeader>
        {query.isPending ? (
          <Loading />
        ) : query.isError ? (
          <ErrorState
            title={t("legislation.post_load_failed")}
            onRetry={() => void query.refetch()}
          />
        ) : (
          <ShareBody post={query.data} />
        )}
      </DialogContent>
    </Dialog>
  );
}

function ShareBody({ post }: { post: LegislationPost }) {
  const { t } = useLocale();
  const { slug, organization } = useTenant();
  const kit = useBrandKit();
  const [busy, setBusy] = useState<"pdf" | "square" | "story" | null>(null);
  const url = `${origin()}${publicPostPath(slug, post.uuid)}`;
  const office = kit.data?.name ?? organization.name;
  const text = shareText({ title: post.title, note: post.note, url }, office);
  const logoSrc = kit.data
    ? resolveLogoSrc(kit.data.logo_dark_url ?? kit.data.logo_light_url)
    : undefined;
  const card = useMemo(
    () =>
      kit.data
        ? {
            primary: kit.data.primary_color,
            secondary: kit.data.secondary_color,
            font: kit.data.font,
            office,
            contact: kit.data.contact_line,
            kind: kindTitle(post.item.kind),
            title: post.title,
            date: turkishDate(post.item.issue_date),
          }
        : null,
    [kit.data, office, post],
  );

  const count = (channel: ShareChannel) =>
    void legislationService
      .countShare(slug, [post.uuid], channel)
      .catch(() => undefined);

  const copyText = async (
    value: string,
    channel: ShareChannel,
    done: string,
  ) => {
    if (await copy(value)) {
      toast.success(done);
      count(channel);
    } else {
      toast.error(t("legislation.copy_failed"));
    }
  };

  const downloadPdf = async () => {
    setBusy("pdf");
    try {
      saveBlob(
        await legislationService.pdf(slug, post.uuid),
        `mevzuat-${post.item.issue_date}.pdf`,
      );
      count("pdf");
    } catch {
      toast.error(t("legislation.download_failed"));
    } finally {
      setBusy(null);
    }
  };
  const downloadCard = async (format: "square" | "story") => {
    if (!card) return;
    setBusy(format);
    try {
      const logo = await loadImage(logoSrc);
      saveBlob(
        await squareCardBlob({ ...card, logo }, format),
        `mevzuat-${post.item.issue_date}${format === "story" ? "-hikaye" : ""}.png`,
      );
      count("image");
    } catch {
      toast.error(t("legislation.download_failed"));
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className="grid gap-6 sm:grid-cols-[240px_minmax(0,1fr)]">
      <div className="flex flex-col gap-2">
        {card ? (
          <SquareCardPreview input={card} logoSrc={logoSrc} />
        ) : (
          <Loading />
        )}
        <Link
          href={routes.tenant.brandKit(slug)}
          className="text-brand-text text-center text-xs hover:underline"
        >
          {t("legislation.share_edit_brand")}
        </Link>
      </div>
      <div className="flex min-w-0 flex-col gap-4">
        <div>
          <p className="text-sm leading-snug font-semibold">{post.title}</p>
          <p className="text-text-3 mt-1 text-xs">
            {t("legislation.share_counts", {
              shares: post.share_count,
              views: post.view_count,
            })}
          </p>
        </div>
        <div className="flex flex-col gap-1.5">
          <span className="text-text-2 text-xs font-medium">
            {t("legislation.share_link")}
          </span>
          <div className="flex gap-2">
            <Input
              readOnly
              value={url}
              onFocus={(e) => e.currentTarget.select()}
              data-testid="legislation-share-url"
            />
            <Button
              variant="outline"
              onClick={() =>
                void copyText(url, "link", t("legislation.link_copied"))
              }
              aria-label={t("legislation.copy_link")}
            >
              <Link2 className="size-4" aria-hidden />
              {t("legislation.copy_link")}
            </Button>
          </div>
        </div>
        <div className="grid gap-2 sm:grid-cols-2">
          <Button
            asChild
            className="bg-[#1f8f4e] text-white hover:bg-[#19773f]"
          >
            <a
              href={whatsappHref(text)}
              target="_blank"
              rel="noopener noreferrer"
              onClick={() => count("whatsapp")}
              data-testid="legislation-share-whatsapp"
            >
              <MessageCircle className="size-4" aria-hidden />
              {t("legislation.share_whatsapp")}
            </a>
          </Button>
          <Button
            variant="outline"
            onClick={() =>
              void copyText(text, "copy", t("legislation.text_copied"))
            }
            data-testid="legislation-share-copy"
          >
            <Copy className="size-4" aria-hidden />
            {t("legislation.copy_text")}
          </Button>
          <Button
            variant="outline"
            disabled={busy !== null}
            onClick={() => void downloadPdf()}
            data-testid="legislation-share-pdf"
          >
            {busy === "pdf" ? (
              <Loader2 className="size-4 animate-spin" aria-hidden />
            ) : (
              <FileText className="size-4" aria-hidden />
            )}
            {t("legislation.download_pdf")}
          </Button>
          <Button
            variant="outline"
            disabled={busy !== null || !card}
            onClick={() => void downloadCard("square")}
            data-testid="legislation-share-image"
          >
            {busy === "square" ? (
              <Loader2 className="size-4 animate-spin" aria-hidden />
            ) : (
              <Download className="size-4" aria-hidden />
            )}
            {t("legislation.download_image")}
          </Button>
          <Button
            variant="outline"
            disabled={busy !== null || !card}
            onClick={() => void downloadCard("story")}
            data-testid="legislation-share-story"
          >
            {busy === "story" ? (
              <Loader2 className="size-4 animate-spin" aria-hidden />
            ) : (
              <Download className="size-4" aria-hidden />
            )}
            {t("legislation.download_story")}
          </Button>
        </div>
        <a
          href={url}
          target="_blank"
          rel="noopener noreferrer"
          className="text-brand-text self-start text-xs hover:underline"
        >
          {t("legislation.open_public")}
        </a>
      </div>
    </div>
  );
}

/**
 * Toplu paylaşım: seçilen onaylı maddeler tek mesajda (WhatsApp ya da
 * kopyala).
 */
export function useBulkShare() {
  const { t } = useLocale();
  const { slug, organization } = useTenant();
  const kit = useBrandKit();

  const build = async (posts: string[]) => {
    const full = await Promise.all(
      posts.map((p) => legislationService.post(slug, p)),
    );
    return bulkShareText(
      full.map((p) => ({
        title: p.title,
        note: p.note,
        url: `${origin()}${publicPostPath(slug, p.uuid)}`,
      })),
      kit.data?.name ?? organization.name,
      t("legislation.bulk_heading"),
    );
  };

  return {
    async whatsapp(posts: string[]) {
      // Pencere tıklamada açılır (açılır pencere engeli); metin sonra yazılır.
      const win = window.open("about:blank", "_blank");
      try {
        const text = await build(posts);
        if (win) win.location.href = whatsappHref(text);
        void legislationService
          .countShare(slug, posts, "whatsapp")
          .catch(() => undefined);
      } catch {
        win?.close();
        toast.error(t("legislation.share_failed"));
      }
    },
    async copy(posts: string[]) {
      try {
        const text = await build(posts);
        if (!(await copy(text))) throw new Error("clipboard");
        toast.success(t("legislation.text_copied"));
        void legislationService
          .countShare(slug, posts, "copy")
          .catch(() => undefined);
      } catch {
        toast.error(t("legislation.copy_failed"));
      }
    },
  };
}
