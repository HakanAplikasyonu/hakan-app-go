"use client";

import { Loader2, Sparkles } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";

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
import { useLocale } from "@/providers/locale-provider";

import {
  useApproveLegislation,
  useLegislationSummary,
} from "../hooks/use-legislation";
import { formatIssueDate, summaryAsNote } from "../lib/feed";
import type {
  LegislationItem,
  LegislationSummary,
} from "../services/legislation.service";

const MAX_TITLE = 300;
const MAX_NOTE = 3000;

/**
 * "Onayla ve hazırla" (#1167): ofisin başlığı ve notu. Not, maddenin kısa
 * notundan (AI açıksa ve madde ilgiliyse ilk açılışta yazılır) ya da
 * hazır bir cümleden doldurulur; ofis değiştirip onaylar.
 */
export function ApproveDialog({
  item,
  summariesOn,
  onClose,
  onApproved,
}: {
  item: LegislationItem;
  summariesOn: boolean;
  onClose: () => void;
  /** Onaydan sonra paylaşım penceresi açılır. */
  onApproved?: (post: string) => void;
}) {
  const { t, locale } = useLocale();
  const approve = useApproveLegislation();
  const summary = useLegislationSummary();
  const date = formatIssueDate(item.issue_date, locale);
  const fallback = t("legislation.note_default", { date });
  const withSummary = (s: string) =>
    `${summaryAsNote(s)}\n\n${t("legislation.note_closing")}`;

  const [title, setTitle] = useState(item.title.slice(0, MAX_TITLE));
  const [note, setNote] = useState(
    item.summary ? withSummary(item.summary) : fallback,
  );
  const [state, setState] = useState<LegislationSummary["status"] | null>(
    item.summary ? "ready" : null,
  );
  const touched = useRef(false);
  const asked = useRef(false);

  // Kısa not yoksa ve yazılabilirse bir kez istenir; ofis o arada notu
  // değiştirdiyse üzerine yazılmaz.
  useEffect(() => {
    if (asked.current || item.summary || !item.relevant || !summariesOn) {
      return;
    }
    asked.current = true;
    summary.mutate(item.uuid, {
      onSuccess: (res) => {
        setState(res.status);
        if (res.summary && !touched.current) setNote(withSummary(res.summary));
      },
      onError: () => setState("failed"),
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- bir kez, açılışta
  }, []);

  const titleOk = title.trim().length > 0 && title.length <= MAX_TITLE;
  const noteOk = note.length <= MAX_NOTE;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!titleOk || !noteOk) return;
    const ref = await approve.mutateAsync({
      item: item.uuid,
      body: { title: title.trim(), note: note.trim() },
    });
    toast.success(t("legislation.approved_toast"));
    onClose();
    onApproved?.(ref.uuid);
  };

  return (
    <Dialog open onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="sm:max-w-2xl">
        <form onSubmit={submit} className="flex flex-col gap-5">
          <DialogHeader>
            <DialogTitle>{t("legislation.approve_title")}</DialogTitle>
            <DialogDescription>
              {t("legislation.approve_description", { date })}
            </DialogDescription>
          </DialogHeader>

          <div className="bg-muted/50 border-line rounded-lg border px-4 py-3 text-sm">
            <p className="text-text-2 text-xs font-medium">
              {t("legislation.original")}
            </p>
            <a
              href={item.url}
              target="_blank"
              rel="noopener noreferrer"
              className="text-brand-text font-medium underline-offset-2 hover:underline"
            >
              {item.title}
            </a>
          </div>

          <div className="flex flex-col gap-1.5">
            <Label htmlFor="legislation-post-title">
              {t("legislation.post_title")}
            </Label>
            <Input
              id="legislation-post-title"
              value={title}
              maxLength={MAX_TITLE}
              onChange={(e) => setTitle(e.target.value)}
              aria-invalid={!titleOk}
            />
          </div>

          <div className="flex flex-col gap-1.5">
            <div className="flex items-center justify-between gap-2">
              <Label htmlFor="legislation-post-note">
                {t("legislation.post_note")}
              </Label>
              <span
                className="text-text-2 text-xs tabular-nums"
                aria-live="polite"
              >
                {note.length} / {MAX_NOTE}
              </span>
            </div>
            <Textarea
              id="legislation-post-note"
              rows={7}
              value={note}
              maxLength={MAX_NOTE}
              onChange={(e) => {
                touched.current = true;
                setNote(e.target.value);
              }}
              className="leading-relaxed"
            />
            <SummaryHint state={state} pending={summary.isPending} />
          </div>

          <DialogFooter className="gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button
              type="submit"
              disabled={!titleOk || !noteOk || approve.isPending}
              data-testid="legislation-approve-submit"
            >
              {approve.isPending ? (
                <Loader2 className="size-4 animate-spin" aria-hidden />
              ) : null}
              {t("legislation.approve")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function SummaryHint({
  state,
  pending,
}: {
  state: LegislationSummary["status"] | null;
  pending: boolean;
}) {
  const { t } = useLocale();
  let text: string | null = null;
  if (pending) text = t("legislation.summary_pending");
  else if (state === "ready") text = t("legislation.summary_ready");
  else if (state === "limit") text = t("legislation.summary_limit");
  else if (state === "failed") text = t("legislation.summary_failed");
  if (!text) return null;
  return (
    <p className="text-text-2 flex items-center gap-1.5 text-xs">
      {pending ? (
        <Loader2 className="size-3.5 animate-spin" aria-hidden />
      ) : (
        <Sparkles className="text-brand-text size-3.5" aria-hidden />
      )}
      {text}
    </p>
  );
}
