"use client";

import { Eye, Pencil, Share2, Undo2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { ErrorState } from "@/components/common/error-state";
import { Loading } from "@/components/common/loading";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { permissions } from "@/config/permissions";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  PAGE_SIZE,
  useLegislationPosts,
  useUpdateLegislationPost,
} from "../hooks/use-legislation";
import { formatIssueDate, kindLabel } from "../lib/feed";
import type { LegislationPost } from "../services/legislation.service";

const MAX_TITLE = 300;
const MAX_NOTE = 3000;

/**
 * Yayınlananlar (#1167): ofisin onayladığı maddeler, paylaşım ve
 * görüntülenme sayılarıyla. Düzenle, geri çek (herkese açık sayfa kapanır)
 * ya da yeniden yayınla.
 */
export function PublishedPosts({
  onShare,
}: {
  onShare: (post: string) => void;
}) {
  const { t, locale } = useLocale();
  const { can } = usePermission();
  const canWrite = can(permissions.tenant.settings.write);
  const [offset, setOffset] = useState(0);
  const [editing, setEditing] = useState<LegislationPost | null>(null);
  const query = useLegislationPosts(offset);
  const update = useUpdateLegislationPost();

  if (query.isLoading) return <Loading />;
  if (query.isError || !query.data) {
    return (
      <ErrorState
        title={t("legislation.posts_load_failed")}
        onRetry={() => void query.refetch()}
      />
    );
  }
  const page = query.data;
  if (page.total === 0) {
    return (
      <EmptyState
        title={t("legislation.posts_empty_title")}
        description={t("legislation.posts_empty")}
      />
    );
  }

  const setStatus = (p: LegislationPost, status: "published" | "withdrawn") =>
    update.mutate(
      { post: p.uuid, body: { title: p.title, note: p.note, status } },
      {
        onSuccess: () =>
          toast.success(
            status === "withdrawn"
              ? t("legislation.withdrawn_toast")
              : t("legislation.republished_toast"),
          ),
      },
    );

  return (
    <div className="flex flex-col gap-4">
      <dl
        className="grid grid-cols-3 gap-3"
        data-testid="legislation-posts-totals"
      >
        <Stat label={t("legislation.posts_total")} value={page.total} />
        <Stat label={t("legislation.posts_shares")} value={page.shares} />
        <Stat label={t("legislation.posts_views")} value={page.views} />
      </dl>
      <ul className="bg-card divide-line border-line divide-y overflow-hidden rounded-xl border">
        {page.items.map((p) => {
          const live = p.status === "published";
          return (
            <li
              key={p.uuid}
              className="flex flex-col gap-3 px-4 py-4 sm:flex-row sm:items-center sm:gap-6 sm:px-5"
              data-testid="legislation-post"
            >
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <div className="text-text-2 flex flex-wrap items-center gap-2 text-xs">
                  <span className="font-medium tracking-wide uppercase">
                    {kindLabel(p.item.kind) || t("legislation.kind_unknown")}
                  </span>
                  <span aria-hidden>·</span>
                  <span>{formatIssueDate(p.item.issue_date, locale)}</span>
                  {live ? (
                    <Badge variant="success">
                      {t("legislation.status_published")}
                    </Badge>
                  ) : (
                    <Badge variant="secondary">
                      {t("legislation.status_withdrawn")}
                    </Badge>
                  )}
                </div>
                <p className="text-[15px] leading-snug font-semibold">
                  {p.title}
                </p>
                <p className="text-text-3 flex items-center gap-3 text-xs">
                  <span className="inline-flex items-center gap-1">
                    <Share2 className="size-3.5" aria-hidden />
                    {t("legislation.post_shares", { count: p.share_count })}
                  </span>
                  <span className="inline-flex items-center gap-1">
                    <Eye className="size-3.5" aria-hidden />
                    {t("legislation.post_views", { count: p.view_count })}
                  </span>
                </p>
              </div>
              <div className="flex shrink-0 flex-wrap items-center gap-2">
                {live ? (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => onShare(p.uuid)}
                    data-testid="legislation-post-share"
                  >
                    <Share2 className="size-4" aria-hidden />
                    {t("legislation.share")}
                  </Button>
                ) : null}
                {canWrite ? (
                  <>
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => setEditing(p)}
                      data-testid="legislation-post-edit"
                    >
                      <Pencil className="size-4" aria-hidden />
                      {t("legislation.edit")}
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={update.isPending}
                      onClick={() =>
                        setStatus(p, live ? "withdrawn" : "published")
                      }
                      data-testid={
                        live
                          ? "legislation-post-withdraw"
                          : "legislation-post-republish"
                      }
                    >
                      <Undo2 className="size-4" aria-hidden />
                      {live
                        ? t("legislation.withdraw")
                        : t("legislation.republish")}
                    </Button>
                  </>
                ) : null}
              </div>
            </li>
          );
        })}
      </ul>
      {page.total > PAGE_SIZE ? (
        <div className="flex items-center justify-end gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
          >
            {t("legislation.prev")}
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={offset + page.items.length >= page.total}
            onClick={() => setOffset(offset + PAGE_SIZE)}
          >
            {t("legislation.next")}
          </Button>
        </div>
      ) : null}
      {editing ? (
        <EditDialog post={editing} onClose={() => setEditing(null)} />
      ) : null}
    </div>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <div className="bg-card rounded-xl border px-4 py-3">
      <dt className="text-text-2 text-xs">{label}</dt>
      <dd className="text-xl font-semibold tabular-nums">{value}</dd>
    </div>
  );
}

function EditDialog({
  post,
  onClose,
}: {
  post: LegislationPost;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const update = useUpdateLegislationPost();
  const [title, setTitle] = useState(post.title);
  const [note, setNote] = useState(post.note);
  const ok =
    title.trim().length > 0 &&
    title.length <= MAX_TITLE &&
    note.length <= MAX_NOTE;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!ok) return;
    await update.mutateAsync({
      post: post.uuid,
      body: { title: title.trim(), note: note.trim(), status: post.status },
    });
    toast.success(t("legislation.post_saved"));
    onClose();
  };

  return (
    <Dialog open onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="sm:max-w-2xl">
        <form onSubmit={(e) => void submit(e)} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>{t("legislation.edit_title")}</DialogTitle>
            <DialogDescription>
              {t("legislation.edit_description")}
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="post-edit-title">
              {t("legislation.post_title")}
            </Label>
            <Input
              id="post-edit-title"
              value={title}
              maxLength={MAX_TITLE}
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="post-edit-note">{t("legislation.post_note")}</Label>
            <Textarea
              id="post-edit-note"
              rows={7}
              value={note}
              maxLength={MAX_NOTE}
              onChange={(e) => setNote(e.target.value)}
            />
            <span className="text-text-3 self-end text-xs tabular-nums">
              {note.length}/{MAX_NOTE}
            </span>
          </div>
          <DialogFooter className="gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button
              type="submit"
              disabled={!ok || update.isPending}
              data-testid="legislation-post-save"
            >
              {t("common.save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
