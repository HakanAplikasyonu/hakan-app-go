"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download } from "lucide-react";
import { toast } from "sonner";

import { StatusPill } from "@/components/tables";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { date } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";

import { noticeStatus } from "../lib/notice-form";
import type {
  NoticeRow,
  NoticesApi,
} from "../services/official-notices.service";
import { useNoticeError } from "./use-notice-error";

/** Durum etiketi: "Kapandı", "5 gün kaldı", "Son gün geçti (2 gün)". */
export function NoticeStatusPill({ notice }: { notice: NoticeRow }) {
  const { t, tp } = useLocale();
  const s = noticeStatus(notice);
  return (
    <StatusPill tone={s.tone}>
      {s.count === undefined ? t(s.key) : tp(s.key, s.count)}
    </StatusPill>
  );
}

/** Tebligatın ayrıntısı: tarihler, belge, düzelt, kapat / yeniden aç. */
export function NoticeDetailDialog({
  api,
  uuid,
  engagement,
  taxpayerTitle,
  canWrite,
  onEdit,
  onClose,
}: {
  api: NoticesApi;
  uuid: string;
  engagement?: string;
  taxpayerTitle?: string;
  canWrite: boolean;
  onEdit: (n: NoticeRow) => void;
  onClose: () => void;
}) {
  const { t, locale } = useLocale();
  const qc = useQueryClient();
  const errorText = useNoticeError();
  const q = useQuery({
    queryKey: [...api.key, "one", uuid],
    queryFn: () => api.get(uuid, engagement),
    meta: { silent: true },
  });
  const n = q.data;
  const close = useMutation({
    mutationFn: (closed: boolean) => api.update(uuid, { closed }, engagement),
    onSuccess: (saved) => {
      toast.success(
        t(saved.closed_at ? "notices.closed_done" : "notices.reopened_done"),
      );
      void qc.invalidateQueries({ queryKey: api.key });
      onClose();
    },
    onError: (e) => toast.error(errorText(e)),
  });
  const download = useMutation({
    mutationFn: (row: NoticeRow) => api.download(row, engagement),
    onError: () => toast.error(t("notices.download_failed")),
  });
  const day = (v: string) => date(v, undefined, locale);
  const rows: [string, string][] = n
    ? [
        ...(taxpayerTitle
          ? [[t("notices.taxpayer"), taxpayerTitle] as [string, string]]
          : []),
        [t("notices.institution"), n.institution],
        [t("notices.delivered_on"), day(n.delivered_on)],
        [t("notices.served_on"), day(n.served_on)],
        [
          t("notices.due_on"),
          n.due_on ? day(n.due_on) : t("notices.status_no_due"),
        ],
        [t("notices.entered_by"), t(`notices.entered_by_${n.entered_by}`)],
        ...(n.closed_at
          ? [[t("notices.closed_at"), day(n.closed_at)] as [string, string]]
          : []),
        ...(n.note ? [[t("notices.note"), n.note] as [string, string]] : []),
      ]
    : [];
  return (
    <Dialog open onOpenChange={(v) => (!v ? onClose() : undefined)}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="break-words">
            {n?.subject ?? t("notices.detail_title")}
          </DialogTitle>
          <DialogDescription>{t("notices.responsibility")}</DialogDescription>
        </DialogHeader>
        {q.isLoading ? (
          <p className="text-text-3 text-sm">{t("common.loading")}</p>
        ) : !n ? (
          <p role="alert" className="text-danger text-sm">
            {errorText(q.error)}
          </p>
        ) : (
          <>
            <div>
              <NoticeStatusPill notice={n} />
            </div>
            <dl className="space-y-2 text-sm" data-testid="notice-detail">
              {rows.map(([label, value]) => (
                <div
                  key={label}
                  className="flex flex-col gap-0.5 sm:flex-row sm:gap-4"
                >
                  <dt className="text-text-2 sm:w-44 sm:shrink-0">{label}</dt>
                  <dd className="min-w-0 font-medium break-words whitespace-pre-wrap">
                    {value}
                  </dd>
                </div>
              ))}
            </dl>
            {n.document ? (
              <Button
                variant="outline"
                className="max-w-full justify-start max-md:min-h-11"
                disabled={download.isPending}
                onClick={() => download.mutate(n)}
              >
                <Download className="size-4 shrink-0" aria-hidden />
                <span className="truncate">
                  {t("notices.download", { name: n.document.file_name })}
                </span>
              </Button>
            ) : (
              <p className="text-text-2 text-sm">{t("notices.no_file")}</p>
            )}
            {canWrite ? (
              <DialogFooter className="gap-2">
                <Button
                  variant="outline"
                  className="max-md:min-h-11"
                  onClick={() => onEdit(n)}
                >
                  {t("notices.edit")}
                </Button>
                <Button
                  className="max-md:min-h-11"
                  variant={n.closed_at ? "outline" : "default"}
                  disabled={close.isPending}
                  onClick={() => close.mutate(!n.closed_at)}
                >
                  {t(n.closed_at ? "notices.reopen" : "notices.close")}
                </Button>
              </DialogFooter>
            ) : null}
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
