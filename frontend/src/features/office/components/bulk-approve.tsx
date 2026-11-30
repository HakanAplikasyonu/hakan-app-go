"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCheck, Undo2 } from "lucide-react";
import { useState } from "react";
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
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { date } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  MAX_UNDO_REASON,
  skipReasonKey,
  sortGroups,
  thresholdPercent,
  undoReason,
} from "../lib/bulk-approve";
import {
  type BulkKind,
  bulkSettingsKey,
  type ReceiptBulkApproval,
  receiptKeys,
  receiptsService,
} from "../services/receipts.service";
import { Money } from "./office-ui";

function errText(err: unknown, fallback: string) {
  return isApiError(err) ? err.message : fallback;
}

/** Ofis ayarı: açık mı, eşik ne (varsayılan açık, 0,80). */
function useBulkSettings() {
  const { slug } = useTenant();
  return useQuery({
    queryKey: bulkSettingsKey(slug),
    queryFn: () => receiptsService.bulkSettings(slug),
  });
}

/**
 * "Temiz olanları toplu onayla" (#780): masraf ve Z raporu ekranında düğme.
 * Önce önizleme: kaç belge onaylanacak, toplam tutar, kaç belge hangi
 * nedenle dışarıda kaldı. Müşavir onaylayınca belgeler tek işlemde onaylanır
 * (ya hepsi ya hiçbiri). Otomatik onay yoktur. Yalnız onay yetkisi olan
 * görür; ofis ayardan kapatabilir.
 */
export function BulkApproveButton({
  engagement,
  kind,
  period,
  onDone,
}: {
  engagement: string;
  kind: BulkKind;
  period: string;
  onDone: () => void;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const settings = useBulkSettings();
  const [open, setOpen] = useState(false);
  const preview = useQuery({
    queryKey: receiptKeys.bulk(slug, engagement, kind, period),
    queryFn: () => receiptsService.bulkPreview(slug, engagement, kind, period),
    enabled: open && !!period,
    refetchOnMount: "always",
  });
  const approve = useMutation({
    mutationFn: (documents: string[]) =>
      receiptsService.bulkApprove(slug, engagement, kind, period, documents),
    onSuccess: (b) => {
      setOpen(false);
      toast.success(t("office.bulk.done", { count: b.count }));
      onDone();
      void qc.invalidateQueries({
        queryKey: [...receiptKeys.bulk(slug, engagement, kind, period)],
      });
      void qc.invalidateQueries({
        queryKey: ["bulk-approvals", slug, engagement, kind, period],
      });
    },
    onError: (e) => {
      toast.error(errText(e, t("office.bulk.failed")));
      void preview.refetch();
    },
  });
  if (!can(permissions.tenant.receipts.approve) || !period) return null;
  if (settings.data?.enabled === false) return null;

  const p = preview.data;
  const groups = sortGroups(p?.groups ?? []);
  const busy = preview.isFetching || approve.isPending;
  const docLabel = (x: { label: string; date?: string | null }) =>
    [x.date ? date(x.date, "dd.MM.yyyy", locale) : null, x.label || null]
      .filter(Boolean)
      .join(" · ");
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        className="max-md:min-h-11"
        onClick={() => setOpen(true)}
        data-testid={`bulk-approve-open-${kind}`}
      >
        <CheckCheck className="size-4" aria-hidden />
        {t("office.bulk.open")}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          className="sm:max-w-lg"
          data-testid="bulk-approve-dialog"
        >
          <DialogHeader>
            <DialogTitle>{t("office.bulk.title")}</DialogTitle>
            <DialogDescription>
              {t("office.bulk.description", {
                threshold: thresholdPercent(
                  p?.confidence_threshold ??
                    settings.data?.confidence_threshold,
                ),
              })}
            </DialogDescription>
          </DialogHeader>
          {preview.isLoading || !p ? (
            preview.isError ? (
              <p className="text-destructive text-sm">
                {errText(preview.error, t("office.bulk.load_failed"))}
              </p>
            ) : (
              <Skeleton className="h-24 w-full" />
            )
          ) : (
            <div className="space-y-4 text-sm">
              <div
                className="bg-ok-tint rounded-md p-3"
                data-testid="bulk-approve-summary"
              >
                {p.count > 0 ? (
                  <p>
                    {t("office.bulk.will_approve", { count: p.count })}{" "}
                    <Money value={p.total_amount} className="font-semibold" />
                  </p>
                ) : (
                  <p>{t("office.bulk.none_clean")}</p>
                )}
              </div>
              {p.excluded > 0 ? (
                <div className="space-y-2" data-testid="bulk-approve-excluded">
                  <p className="font-medium">
                    {t("office.bulk.excluded", { count: p.excluded })}
                  </p>
                  <ul className="space-y-2">
                    {groups.map((g) => (
                      <li
                        key={g.reason}
                        data-testid={`bulk-reason-${g.reason}`}
                      >
                        <div className="flex justify-between gap-2">
                          <span>{t(skipReasonKey(g.reason))}</span>
                          <span className="tabular-nums">
                            {t("office.bulk.doc_count", { count: g.count })}
                          </span>
                        </div>
                        <div className="text-text-3 truncate text-xs">
                          {g.documents.slice(0, 3).map(docLabel).join(", ")}
                          {g.count > 3
                            ? ` ${t("office.bulk.and_more", { count: g.count - 3 })}`
                            : ""}
                        </div>
                      </li>
                    ))}
                  </ul>
                  <p className="text-text-3 text-xs">
                    {t("office.bulk.excluded_hint")}
                  </p>
                </div>
              ) : null}
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setOpen(false)}>
              {t("office.bulk.cancel")}
            </Button>
            <Button
              data-testid="bulk-approve-confirm"
              disabled={busy || !p || p.count === 0}
              onClick={() =>
                p && approve.mutate(p.documents.map((d) => d.uuid))
              }
            >
              {t("office.bulk.confirm", { count: p?.count ?? 0 })}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

/**
 * Dönemin son toplu onayları: "N belge toplu onaylandı · Geri al". Geri alma
 * yevmiye onayı geri alma desenini izler: gerekçe zorunlu; yevmiye fişi
 * onaylanmış / aktarılmışsa ya da dönem kilitliyse sunucu reddeder.
 */
export function BulkApprovalNotice({
  engagement,
  kind,
  period,
  onDone,
}: {
  engagement: string;
  kind: BulkKind;
  period: string;
  onDone: () => void;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const canApprove = can(permissions.tenant.receipts.approve);
  const list = useQuery({
    queryKey: ["bulk-approvals", slug, engagement, kind, period],
    queryFn: () =>
      receiptsService.bulkApprovals(slug, engagement, kind, period),
    enabled: canApprove && !!period,
  });
  const [target, setTarget] = useState<ReceiptBulkApproval | null>(null);
  const [text, setText] = useState("");
  const undo = useMutation({
    mutationFn: (v: { uuid: string; reason: string }) =>
      receiptsService.undoBulkApproval(slug, engagement, v.uuid, v.reason),
    onSuccess: (b) => {
      setTarget(null);
      setText("");
      toast.success(t("office.bulk.undone", { count: b.count }));
      onDone();
      void list.refetch();
      void qc.invalidateQueries({
        queryKey: [...receiptKeys.bulk(slug, engagement, kind, period)],
      });
    },
    onError: (e) => toast.error(errText(e, t("office.bulk.undo_failed"))),
  });
  const active = (list.data?.items ?? []).filter((b) => !b.undone_at);
  if (!canApprove || active.length === 0) return null;
  const reason = undoReason(text);
  return (
    <div className="space-y-2" data-testid="bulk-approval-notice">
      {active.map((b) => (
        <div
          key={b.uuid}
          className="bg-surface-2 flex flex-wrap items-center justify-between gap-2 rounded-md px-3 py-2 text-sm"
        >
          <span>
            {t("office.bulk.notice", {
              count: b.count,
              when: date(b.approved_at, "dd.MM.yyyy HH:mm", locale),
              threshold: thresholdPercent(b.confidence_threshold),
            })}{" "}
            <Money value={b.total_amount} />
          </span>
          <Button
            size="sm"
            variant="ghost"
            className="max-md:min-h-11"
            data-testid="bulk-undo-open"
            onClick={() => setTarget(b)}
          >
            <Undo2 className="size-4" aria-hidden />
            {t("office.bulk.undo")}
          </Button>
        </div>
      ))}
      <Dialog
        open={target !== null}
        onOpenChange={(o) => {
          if (!o) {
            setTarget(null);
            setText("");
          }
        }}
      >
        <DialogContent className="sm:max-w-md" data-testid="bulk-undo-dialog">
          <DialogHeader>
            <DialogTitle>{t("office.bulk.undo_title")}</DialogTitle>
            <DialogDescription>
              {t("office.bulk.undo_description", {
                count: target?.count ?? 0,
              })}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-1">
            <Label htmlFor="bulk-undo-reason">
              {t("office.bulk.undo_reason")}
            </Label>
            <Textarea
              id="bulk-undo-reason"
              data-testid="bulk-undo-reason"
              value={text}
              maxLength={MAX_UNDO_REASON}
              rows={3}
              onChange={(e) => setText(e.target.value)}
            />
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => {
                setTarget(null);
                setText("");
              }}
            >
              {t("office.bulk.cancel")}
            </Button>
            <Button
              variant="destructive"
              data-testid="bulk-undo-confirm"
              disabled={!reason || undo.isPending}
              onClick={() =>
                target && reason && undo.mutate({ uuid: target.uuid, reason })
              }
            >
              {t("office.bulk.undo_confirm")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
