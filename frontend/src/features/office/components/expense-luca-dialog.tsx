"use client";

import { useMutation } from "@tanstack/react-query";
import { FileSpreadsheet } from "lucide-react";
import { useRef, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { MonthPicker } from "@/components/ui/month-picker";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { receiptsService } from "../services/receipts.service";
import {
  alreadyExported,
  LucaAlreadyExported,
  type AlreadyExported,
} from "./luca-already-exported";
import { LucaDocTypeWarning, missingDocTypes } from "./luca-doc-type-warning";

type RunOptions = { allowMissing?: boolean; all?: boolean };

/**
 * "Excel indir (elle yükleme)" (#780): seçilen dönemin masrafları Luca fiş
 * dosyası olarak iner (fiş dosyasıyla aynı başlık satırı). Her KDV oranı
 * kendi 191 satırında; kırılımı olmayan masraf tek 191 satırıyla ve
 * açıklamada işaretli yazılır.
 */
export function ExpenseLucaDialog({
  open,
  onOpenChange,
  engagement,
  period,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  engagement: string;
  period: string;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const [month, setMonth] = useState(period);
  const [reinclude, setReinclude] = useState(false);
  // Belge türü kodu eksik türler: dosya inmeden önce sorulur.
  const [missing, setMissing] = useState<string[] | null>(null);
  // Dönemin bütün masrafları daha önce aktarıldı (aynı dönem ikinci kez).
  const [already, setAlready] = useState<AlreadyExported | null>(null);
  // Pencere sayfadan (open ile) açılır: Radix o zaman onOpenChange(true)
  // çağırmaz. Her açılışta sayfanın dönemi ve temiz durum burada kurulur;
  // yoksa önceki açılışın dönemi kalır ve yanlış dönem indirilir.
  const [shown, setShown] = useState(open);
  if (open !== shown) {
    setShown(open);
    if (open) {
      setMonth(period);
      setReinclude(false);
      setMissing(null);
      setAlready(null);
    }
  }
  // Son istek: "Yine de indir" (belge türü) aynı seçimle yinelenir.
  const last = useRef<RunOptions>({});
  const run = useMutation({
    mutationFn: (opts: RunOptions = {}) => {
      last.current = opts;
      return receiptsService.exportExpensesLuca(slug, engagement, {
        period: month,
        include_exported: reinclude || opts.all || undefined,
        allow_missing_doc_type: opts.allowMissing || undefined,
      });
    },
    onSuccess: (h) => {
      const n = (k: string) => Number(h.get(k) ?? 0);
      // Sayılar başlıkta gelir; okunamazsa yalnız "indirildi" yazılır.
      const parts = [
        n("X-Expenses-Exported")
          ? t("office.expenses.luca_done_count", {
              count: n("X-Expenses-Exported"),
            })
          : t("office.expenses.luca_done"),
      ];
      if (n("X-Expenses-No-Breakdown"))
        parts.push(
          t("office.expenses.luca_no_breakdown", {
            count: n("X-Expenses-No-Breakdown"),
          }),
        );
      if (n("X-Expenses-Already-Exported"))
        parts.push(
          t("office.expenses.luca_already_exported", {
            count: n("X-Expenses-Already-Exported"),
          }),
        );
      if (n("X-Expenses-Not-In-Plan"))
        parts.push(
          t("office.expenses.luca_not_in_plan", {
            count: n("X-Expenses-Not-In-Plan"),
            accounts: h.get("X-Expenses-Plan-Accounts") ?? "",
          }),
        );
      if (n("X-Expenses-EDefter-Incomplete"))
        parts.push(
          t("office.expenses.luca_edefter_incomplete", {
            count: n("X-Expenses-EDefter-Incomplete"),
          }),
        );
      if (n("X-Expenses-Skipped"))
        parts.push(
          t("office.expenses.luca_skipped", {
            count: n("X-Expenses-Skipped"),
          }),
        );
      // Plana takılan masraf varsa dosya eksik gider: uyarı olarak söylenir.
      if (n("X-Expenses-Not-In-Plan") || n("X-Expenses-EDefter-Incomplete"))
        toast.warning(parts.join(" "));
      else toast.success(parts.join(" "));
      onOpenChange(false);
    },
    onError: (e) => {
      const kinds = missingDocTypes(e);
      if (kinds) {
        setMissing(kinds);
        setAlready(null);
        return;
      }
      const done = alreadyExported(e);
      if (done) {
        setAlready(done);
        setMissing(null);
        return;
      }
      toast.error(
        (e as { status?: number }).status === 422
          ? t("office.expenses.luca_empty")
          : t("office.expenses.luca_failed"),
      );
    },
  });
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("office.expenses.luca_title")}</DialogTitle>
          <DialogDescription>
            {t("office.expenses.luca_hint")}
          </DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-1">
          <Label
            htmlFor="expense-luca-period"
            className="text-xs leading-normal font-normal"
          >
            {t("office.expenses.luca_period")}
          </Label>
          <MonthPicker
            id="expense-luca-period"
            className="w-48"
            value={month}
            onChange={(m) => {
              setMonth(m);
              setMissing(null);
              setAlready(null);
            }}
          />
        </div>
        {/* Çift aktarım koruması (#780): daha önce Luca'ya giden masraf
            yalnız bu çıktı için açıkça istenirse yeniden girer. */}
        <Label className="flex items-start gap-2 text-sm leading-normal font-normal">
          <Checkbox
            checked={reinclude}
            onCheckedChange={(v) => setReinclude(v === true)}
            data-testid="expense-luca-reinclude"
          />
          <span>
            {t("office.expenses.luca_reinclude")}
            <span className="text-text-3 block text-xs">
              {t("office.expenses.luca_reinclude_hint")}
            </span>
          </span>
        </Label>
        {missing ? (
          <LucaDocTypeWarning
            slug={slug}
            kinds={missing}
            busy={run.isPending}
            onContinue={() =>
              run.mutate({ ...last.current, allowMissing: true })
            }
          />
        ) : null}
        {already ? (
          <LucaAlreadyExported
            info={already}
            busy={run.isPending}
            onDownloadAgain={() => run.mutate({ all: true })}
          />
        ) : null}
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t("office.expenses.create_cancel")}
          </Button>
          <Button
            disabled={!month || run.isPending}
            onClick={() => run.mutate({})}
            data-testid="expense-luca-download"
          >
            <FileSpreadsheet className="size-4" aria-hidden />
            {t("office.expenses.luca_download")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
