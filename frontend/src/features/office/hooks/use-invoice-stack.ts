"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useState, useSyncExternalStore } from "react";

import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

import { createSaveQueue, type SaveQueue } from "../lib/invoice-stack";
import { journalKeys } from "../services/journals.service";
import {
  officeInvoiceService,
  type InvoicePostingResult,
} from "../services/office-invoices.service";
import {
  REVIEW_PAGE_MAX,
  reviewKeys,
  type ReviewListFilter,
  type ReviewSuggestion,
} from "../services/review.service";
import { correctedAccountValue, decisionRequest } from "./use-review";

/** Kartın hesap önerileri: fatura detayındaki "Hesap kodları" ile aynı sorgu. */
export function stackSuggestionFilter(
  engagement: string,
  invoice: string,
): ReviewListFilter {
  return {
    engagement,
    invoice,
    status: "all",
    kind: "account_code",
    limit: REVIEW_PAGE_MAX,
    offset: 0,
  };
}

/** 4xx (zaman aşımı ve sınır dışında) yeniden denenmez. */
function permanent(err: unknown) {
  return (
    isApiError(err) &&
    err.status >= 400 &&
    err.status < 500 &&
    err.status !== 408 &&
    err.status !== 429
  );
}

/**
 * Çoklu fatura editörünün kayıt kuyruğu (#1167). Her alan (öneri) karar
 * ucuna (`/suggestions/{uuid}/correct|accept`) anında yazılır; kart kendi
 * önerilerini `register` ile bildirir. Pencere açık kaldıkça tek kuyruk.
 */
export function useInvoiceStackSave(engagement: string) {
  const { slug } = useTenant();
  const { t } = useLocale();
  const qc = useQueryClient();
  // Pencere açıkken mükellef ve ofis değişmez (değişirse pencere yeniden
  // kurulur): kuyruk ilk değerlerle bir kez kurulur.
  const [store] = useState(() =>
    createStackStore({
      slug,
      engagement,
      reason: t("office.invoice_stack.reason"),
      invalidate: (card) =>
        void qc.invalidateQueries({
          queryKey: reviewKeys.list(
            slug,
            stackSuggestionFilter(engagement, card),
          ),
        }),
    }),
  );
  const { queue } = store;

  useSyncExternalStore(queue.subscribe, queue.version, queue.version);

  return {
    queue,
    register: store.register,
    rememberName: store.rememberName,
  };
}

/**
 * Kuyruk ve kuyruğun öneri / hesap adı defteri. Kaydı karar ucu yapar:
 * düzeltmede kod (ve plandan seçildiyse adı), onayda öneri olduğu gibi.
 */
function createStackStore(ctx: {
  slug: string;
  engagement: string;
  reason: string;
  invalidate: (card: string) => void;
}) {
  const suggestions = new Map<string, ReviewSuggestion>();
  const names = new Map<string, string>();
  const queue: SaveQueue = createSaveQueue({
    isPermanent: permanent,
    run: async ({ field, op }) => {
      const s = suggestions.get(field);
      if (!s) throw new Error("suggestion not loaded");
      if (op.kind === "accept") {
        try {
          await decisionRequest(ctx.slug, { suggestion: s, action: "accept" });
        } catch (err) {
          // Başka yerden karar verilmiş: öneri artık bekliyor değil.
          if (isApiError(err) && err.status === 409) return;
          throw err;
        }
        return;
      }
      await decisionRequest(ctx.slug, {
        suggestion: s,
        action: "correct",
        value: correctedAccountValue(
          s.proposed_value,
          op.code,
          names.get(op.code),
        ),
        reason: ctx.reason,
      });
    },
    onSaved: ({ card }) => ctx.invalidate(card),
  });
  return {
    queue,
    register(list: readonly ReviewSuggestion[]) {
      for (const s of list) suggestions.set(s.uuid, s);
    },
    rememberName(code: string, name: string) {
      if (code && name) names.set(code, name);
    },
  };
}

/**
 * Kaydedilmemiş iş varken sekme kapanır / yenilenirse tarayıcı sorar.
 */
export function useUnsavedGuard(active: boolean) {
  useEffect(() => {
    if (!active) return;
    const onBefore = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      // Eski tarayıcılar için.
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", onBefore);
    return () => window.removeEventListener("beforeunload", onBefore);
  }, [active]);
}

export type StackPostingRow = InvoicePostingResult;

/**
 * "Fiş oluştur": kaydedilen faturalar tek tek fişe (faturanın kendi fişi;
 * alış ve satış aynı fişe girmez). Var olan fiş dokunulmamışsa güncel
 * hesaplarla yeniden kurulur; onaylanmış, aktarılmış ya da elle
 * değiştirilmiş fiş olduğu gibi kalır.
 */
export function useStackPosting(engagement: string) {
  const { slug } = useTenant();
  const qc = useQueryClient();
  const [running, setRunning] = useState(false);
  const [rows, setRows] = useState<StackPostingRow[] | null>(null);
  const [failed, setFailed] = useState<string[]>([]);

  const run = useCallback(
    async (invoices: readonly { uuid: string; number: string }[]) => {
      setRunning(true);
      setRows([]);
      setFailed([]);
      const out: StackPostingRow[] = [];
      const bad: string[] = [];
      for (const inv of invoices) {
        try {
          out.push(
            await officeInvoiceService.postInvoice(slug, engagement, inv.uuid, {
              rebuild: true,
            }),
          );
        } catch {
          bad.push(inv.number);
        }
        setRows([...out]);
      }
      setFailed(bad);
      setRunning(false);
      void qc.invalidateQueries({
        queryKey: journalKeys.all(slug, engagement),
      });
      return out;
    },
    [engagement, qc, slug],
  );

  return {
    run,
    running,
    rows,
    failed,
    reset: () => {
      setRows(null);
      setFailed([]);
    },
  };
}
