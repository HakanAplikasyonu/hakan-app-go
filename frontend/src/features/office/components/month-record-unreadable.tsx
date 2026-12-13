"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { MessageSquareWarning, PencilLine, X } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { monthRecordKeys } from "../hooks/use-month-records";
import type { ReceiptRejection } from "../lib/reject-reason";
import type { MonthRecord } from "../lib/month-records";
import { createDocumentRequest } from "../services/engagement-documents.service";
import { receiptKeys, receiptsService } from "../services/receipts.service";
import { ExpenseCreateDialog } from "./expense-create-dialog";
import { useRejectReason } from "./reject-reason-dialog";

/**
 * Okunamayan fiş fotoğrafının eylemleri (#568, ay ekranı): taslağı yoktur.
 * Ofis fotoğrafa bakar ve masrafı elle girer, mükelleften yenisini ister ya
 * da yüklemeyi kapatır (gerekçesi mükellefe yazılır). Masraflar
 * sayfasındaki "Okunamayan fotoğraflar" bölümüyle aynı uçlar.
 */
export function UnreadableActions({
  engagement,
  record,
}: {
  engagement: string;
  record: MonthRecord;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const [manual, setManual] = useState(false);
  const refresh = () => {
    void qc.invalidateQueries({
      queryKey: monthRecordKeys.all(slug, engagement),
    });
    void qc.invalidateQueries({
      queryKey: receiptKeys.captures(slug, engagement, "failed"),
    });
  };
  const when = record.date
    ? new Date(record.date).toLocaleDateString(
        locale === "tr" ? "tr-TR" : "en-GB",
        { day: "numeric", month: "short", year: "numeric" },
      )
    : "";
  const request = useMutation({
    mutationFn: () =>
      createDocumentRequest(slug, engagement, {
        title: t("office.receipts.unreadable_request_title", { date: when }),
        note: t("office.receipts.unreadable_request_note"),
        due_days: 3,
      }),
    onSuccess: () => toast.success(t("office.receipts.unreadable_requested")),
    onError: () => toast.error(t("office.api.load_error")),
  });
  const close = useMutation({
    mutationFn: (reason: ReceiptRejection) =>
      receiptsService.closeCapture(slug, engagement, record.uuid, reason),
    onSuccess: () => {
      toast.success(t("office.receipts.unreadable_closed"));
      refresh();
    },
    onError: () => toast.error(t("office.receipts.decide_failed")),
  });
  const reject = useRejectReason(close.isPending);
  const canManual =
    record.kind === "expense" && can(permissions.tenant.receipts.write);
  const canRequest = can(permissions.tenant.docTasks.write);
  const canClose = can(permissions.tenant.receipts.approve);

  return (
    <div
      className="border-status-blocking/40 bg-status-blocking/5 flex flex-col gap-2 rounded-md border border-dashed px-3 py-2.5 text-xs"
      data-testid="month-record-unreadable"
    >
      <span className="text-foreground">
        {t("office.month_unified.unreadable_hint")}
      </span>
      <div className="flex flex-wrap gap-2">
        {canManual ? (
          <Button
            type="button"
            size="sm"
            className="h-7 text-xs max-md:min-h-11"
            onClick={() => setManual(true)}
            data-testid="month-record-unreadable-manual"
          >
            <PencilLine className="size-3.5" aria-hidden />
            {t("office.month_unified.unreadable_manual")}
          </Button>
        ) : null}
        {canRequest ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-xs max-md:min-h-11"
            disabled={request.isPending || request.isSuccess}
            onClick={() => request.mutate()}
            data-testid="month-record-unreadable-request"
          >
            <MessageSquareWarning className="size-3.5" aria-hidden />
            {request.isSuccess
              ? t("office.month_unified.unreadable_requested")
              : t("office.month_unified.unreadable_request")}
          </Button>
        ) : null}
        {canClose ? (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-7 text-xs max-md:min-h-11"
            disabled={close.isPending}
            onClick={() => reject.ask((reason) => close.mutate(reason))}
            data-testid="month-record-unreadable-close"
          >
            <X className="size-3.5" aria-hidden />
            {t("office.month_unified.unreadable_close")}
          </Button>
        ) : null}
      </div>
      {reject.dialog}
      {canManual ? (
        <ExpenseCreateDialog
          open={manual}
          onOpenChange={setManual}
          engagement={engagement}
          onCreated={refresh}
        />
      ) : null}
    </div>
  );
}
