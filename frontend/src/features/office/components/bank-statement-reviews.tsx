"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileWarning } from "lucide-react";
import { type RefObject, useState } from "react";
import { toast } from "sonner";

import { StatusPill } from "@/components/tables";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { datetime } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  bankPostingService,
  type BankStatementReviewItem,
} from "../services/bank-posting.service";
import type { BankDropHandle } from "./bank-statement-upload";

/**
 * Kontrol bekleyen ekstreler (#1167): WhatsApp'tan gelen ve bakiyesi
 * tutmadığı, bakiyesi olmadığı ya da hesabı bulunamadığı için hiç
 * aktarılmayan ekstreler Banka sayfasının üstünde sayıyla görünür. "Kontrol
 * et" aynı "Ekstre fotoğrafını kontrol edin" penceresini okunan sayfalarla
 * dolu açar; kaydedilince listeden düşer. Salt okuma yetkisinde düğme yok.
 */
export function BankStatementReviews({
  engagement,
  handle,
}: {
  engagement: string;
  handle: RefObject<BankDropHandle | null>;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const canWrite = can("tenant.bank.write");
  const qc = useQueryClient();
  const [dropping, setDropping] = useState<string | null>(null);
  const key = [
    "tenant",
    slug.toLowerCase(),
    "bank-statement-reviews",
    engagement,
  ];
  const q = useQuery({
    queryKey: key,
    queryFn: () => bankPostingService.statementReviews(slug, engagement),
    enabled: can("tenant.bank.read"),
  });
  const dismiss = useMutation({
    mutationFn: (id: string) =>
      bankPostingService.dismissStatementReview(slug, engagement, id),
    onSuccess: () => {
      setDropping(null);
      toast.success(t("office.bank.review.dismissed"));
      void qc.invalidateQueries({ queryKey: key });
      void qc.invalidateQueries({
        queryKey: ["tenant", slug.toLowerCase(), "inbox"],
      });
    },
  });
  const items = q.data ?? [];
  if (items.length === 0) return null;

  const open = async (item: BankStatementReviewItem) => {
    if (item.has_file) {
      // Okunamamıştı: saklanan dosya yeniden okunur.
      const f = await bankPostingService.statementReviewFile(
        slug,
        engagement,
        item.uuid,
      );
      const r = f ? await handle.current?.readReview(item.uuid, [f]) : null;
      if (!f || r?.state === "failed")
        toast.error(
          r?.state === "failed"
            ? r.message
            : t("office.bank.review.unreadable"),
        );
      return;
    }
    if (!item.review || item.review.pages.length === 0) {
      toast.error(t("office.bank.review.unreadable"));
      return;
    }
    handle.current?.openReview(item.uuid, item.review);
  };

  return (
    <Alert data-testid="bank-statement-reviews">
      <FileWarning className="size-4" aria-hidden />
      <AlertTitle>
        {t("office.bank.review.title", { count: items.length })}
      </AlertTitle>
      <AlertDescription>
        <p>{t("office.bank.review.description")}</p>
        <ul className="mt-2 w-full space-y-2">
          {items.map((item) => (
            <li
              key={item.uuid}
              data-testid="bank-statement-review"
              className="border-line flex flex-wrap items-center gap-2 border-t pt-2"
            >
              <StatusPill tone="danger">
                {t(`office.bank.review.reason_${item.reason}`)}
              </StatusPill>
              <span className="min-w-0 flex-1 truncate font-medium">
                {item.file_name || "—"}
              </span>
              <span className="text-text-3 text-xs tabular-nums">
                {t("office.bank.review.meta", {
                  pages: item.page_count,
                  date: datetime(item.created_at, "dd.MM.yyyy HH:mm", locale),
                })}
              </span>
              {canWrite ? (
                <span className="flex gap-1.5">
                  <Button
                    size="sm"
                    className="max-md:min-h-11"
                    data-testid="bank-statement-review-open"
                    onClick={() => void open(item)}
                  >
                    {t("office.bank.review.open")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    className="max-md:min-h-11"
                    disabled={dismiss.isPending}
                    onClick={() => setDropping(item.uuid)}
                  >
                    {t("office.bank.review.dismiss")}
                  </Button>
                </span>
              ) : null}
            </li>
          ))}
        </ul>
      </AlertDescription>
      <AlertDialog
        open={dropping !== null}
        onOpenChange={(o) => {
          if (!o) setDropping(null);
        }}
      >
        <AlertDialogContent data-testid="bank-statement-review-dismiss">
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t("office.bank.review.dismiss")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("office.bank.review.dismiss_confirm")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={dismiss.isPending}>
              {t("common.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              disabled={dismiss.isPending}
              onClick={(e) => {
                e.preventDefault();
                if (dropping) dismiss.mutate(dropping);
              }}
            >
              {t("office.bank.review.dismiss")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Alert>
  );
}
