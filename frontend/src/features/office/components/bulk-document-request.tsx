"use client";

import { useMutation } from "@tanstack/react-query";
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
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { usePeriodText } from "../period";
import {
  documentCollectionService,
  type MissingDocumentsRequestResult,
} from "../services/document-collection.service";
import type { PeriodMatrixRow } from "../services/periods.service";
import {
  ChannelChoice,
  missingLabel,
  openItems,
  useRefresh,
  useResultToast,
  useSmsAvailable,
} from "./document-collection";

/**
 * Mükellefler listesinden "Belge iste" (#1167 UX): seçili mükelleflerin
 * dönemdeki istenmemiş eksik belgeleri, belge toplamadaki aynı uçla
 * (mükellef başına bir istek, sırayla). Eksiği olmayan seçim atlanır ve
 * bu yazılır; gönderilmeden önce kimden ne isteneceği görünür.
 */
export function BulkDocumentRequestDialog({
  rows,
  period,
  onClose,
}: {
  /** Seçili satırlar; null iken pencere kapalı. */
  rows: PeriodMatrixRow[] | null;
  period: string;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const periodText = usePeriodText();
  const [sms, setSms] = useState(false);
  const { available: smsAvailable } = useSmsAvailable();
  const showResult = useResultToast();
  const refresh = useRefresh();

  const withItems = (rows ?? [])
    .map((r) => ({
      row: r,
      items: openItems(r.cells.find((c) => c.period === period)),
    }))
    .filter((x) => x.items.length > 0);
  const skipped = (rows?.length ?? 0) - withItems.length;
  const total = withItems.reduce((n, x) => n + x.items.length, 0);

  const send = useMutation({
    mutationFn: async (engagements: string[]) => {
      const out: MissingDocumentsRequestResult[] = [];
      // Sırayla: ofisin SMS hızı ve sunucu yükü için (belge toplamayla aynı).
      for (const e of engagements) {
        out.push(
          await documentCollectionService.request(slug, e, {
            period,
            sms: sms && smsAvailable,
          }),
        );
      }
      return out;
    },
    onSuccess: (results) => {
      showResult(results);
      refresh();
      onClose();
    },
    onError: () => toast.error(t("office.api.load_error")),
  });

  return (
    <Dialog open={rows !== null} onOpenChange={(o) => (!o ? onClose() : null)}>
      <DialogContent
        className="max-h-[90vh] max-w-lg overflow-y-auto"
        data-testid="bulk-document-request"
      >
        <DialogHeader>
          <DialogTitle>
            {t("office.taxpayers.request_title", {
              period: periodText(period),
            })}
          </DialogTitle>
          <DialogDescription>
            {withItems.length
              ? t("office.taxpayers.request_summary", {
                  taxpayers: withItems.length,
                  items: total,
                })
              : t("office.taxpayers.request_none", {
                  period: periodText(period),
                })}
          </DialogDescription>
        </DialogHeader>
        {withItems.length ? (
          <ul className="divide-y rounded-lg border text-sm">
            {withItems.map(({ row, items }) => (
              <li key={row.engagement_uuid} className="px-3 py-2">
                <p className="font-medium">{row.taxpayer_title}</p>
                <p className="text-text-2 text-xs">
                  {items.map((i) => missingLabel(i, t)).join(" · ")}
                </p>
              </li>
            ))}
          </ul>
        ) : null}
        {skipped > 0 && withItems.length ? (
          <p className="text-text-2 text-xs">
            {t("office.taxpayers.request_skipped", { count: skipped })}
          </p>
        ) : null}
        {withItems.length ? (
          <ChannelChoice id="bulk-request-sms" sms={sms} onSms={setSms} />
        ) : null}
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t("office.taxpayers.request_cancel")}
          </Button>
          {withItems.length ? (
            <Button
              disabled={send.isPending}
              data-testid="bulk-document-request-send"
              onClick={() =>
                send.mutate(withItems.map((x) => x.row.engagement_uuid))
              }
            >
              {t("office.taxpayers.request_send", {
                count: withItems.length,
              })}
            </Button>
          ) : null}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
