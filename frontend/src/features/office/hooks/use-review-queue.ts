"use client";

import {
  useMutation,
  useQueries,
  useQueryClient,
  type QueryClient,
  type QueryKey,
} from "@tanstack/react-query";
import { useCallback, useMemo, useState } from "react";

import { useTenant } from "@/features/tenant/providers/tenant-provider";

import { receiptImageQuery } from "../components/review-receipt-image";
import {
  codesByEngagement,
  decidedStatus,
  mergeCodes,
  patchPage,
  patchTaxpayers,
  type PlanCheck,
  type TaxpayerCounts,
} from "../lib/review-queue";
import {
  officeInvoiceKeys,
  officeInvoiceService,
} from "../services/office-invoices.service";
import {
  reviewKeys,
  reviewService,
  type ReviewListFilter,
  type ReviewSuggestion,
  type ReviewSuggestionPage,
} from "../services/review.service";
import {
  decisionRequest,
  suggestionContext,
  type ReviewDecisionInput,
} from "./use-review";

/**
 * Kuyruk kararını sunucu onaylayınca liste bir kez tazelenir; arka arkaya
 * verilen kararlar (Enter, Enter, …) bitene kadar beklenir. Liste her
 * kararda yeniden çekilmez: öneri önbellekten anında düşer.
 */
const RECONCILE_MS = 1200;
const timers = new WeakMap<QueryClient, ReturnType<typeof setTimeout>>();

const decisionKey = (slug: string) =>
  [...reviewKeys.all(slug), "queue-decision"] as const;

function scheduleReconcile(qc: QueryClient, slug: string) {
  clearTimeout(timers.get(qc));
  timers.set(
    qc,
    setTimeout(() => {
      if (qc.isMutating({ mutationKey: decisionKey(slug) }) > 0) {
        scheduleReconcile(qc, slug);
        return;
      }
      void qc.invalidateQueries({ queryKey: reviewKeys.all(slug) });
    }, RECONCILE_MS),
  );
}

type Snapshot = [QueryKey, unknown][];

/** Kararı bütün liste ve sayım önbelleklerine yansıtır; eski hâlleri döner. */
function applyDecision(
  qc: QueryClient,
  slug: string,
  s: ReviewSuggestion,
  from: string,
  to: string,
  applied: unknown,
): Snapshot {
  const snapshot: Snapshot = [];
  const lists = qc.getQueriesData<ReviewSuggestionPage>({
    queryKey: [...reviewKeys.all(slug), "suggestions"],
  });
  for (const [key, data] of lists) {
    if (!data) continue;
    const filter = key[key.length - 1] as ReviewListFilter;
    const next = patchPage(data, filter, s, from, to, applied);
    if (next !== data) {
      snapshot.push([key, data]);
      qc.setQueryData(key, next);
    }
  }
  const delta = from === "pending" ? -1 : to === "pending" ? 1 : 0;
  if (delta) {
    const counts = qc.getQueriesData<TaxpayerCounts>({
      queryKey: [...reviewKeys.all(slug), "taxpayers"],
    });
    for (const [key, data] of counts) {
      if (!data) continue;
      const filter = key[key.length - 1] as { kind?: string; period?: string };
      const next = patchTaxpayers(data, filter, s, delta);
      if (next !== data) {
        snapshot.push([key, data]);
        qc.setQueryData(key, next);
      }
    }
  }
  return snapshot;
}

export type QueueDecisionInput = ReviewDecisionInput & {
  /** reopen: önerinin karar sonrası durumu (accepted, corrected, rejected). */
  from?: string;
};

/**
 * Kuyruk kararı (onay, düzeltme, ret, geri al): öneri sunucunun yanıtını
 * beklemeden listeden düşer, sayılar (başlık, döküm, mükellef) aynı anda
 * değişir; hata olursa her şey eski hâline döner. Hata bildirimini
 * çağıran gösterir (409 = başka yerden karara bağlanmış).
 */
export function useQueueDecision() {
  const { slug } = useTenant();
  const qc = useQueryClient();
  return useMutation({
    mutationKey: decisionKey(slug),
    mutationFn: (input: QueueDecisionInput) => decisionRequest(slug, input),
    onMutate: async (input) => {
      const to = decidedStatus(input.action);
      const from =
        input.action === "reopen" || input.action === "revert"
          ? (input.from ?? input.suggestion.status)
          : "pending";
      await Promise.all([
        qc.cancelQueries({
          queryKey: [...reviewKeys.all(slug), "suggestions"],
        }),
        qc.cancelQueries({ queryKey: [...reviewKeys.all(slug), "taxpayers"] }),
      ]);
      const applied = input.action === "correct" ? input.value : undefined;
      return {
        snapshot: applyDecision(qc, slug, input.suggestion, from, to, applied),
      };
    },
    onError: (_err, _input, ctx) => {
      for (const [key, data] of ctx?.snapshot ?? []) qc.setQueryData(key, data);
    },
    onSettled: () => scheduleReconcile(qc, slug),
  });
}

/**
 * Sayfadaki hesap kodları mükellefin etkin planında mı, adları ne: mükellef
 * başına bir denetim. Denetlenen kodlar yalnız büyür (karar verilince
 * yeniden sorulmaz). Plan yoksa ya da okunamıyorsa (yetki) o mükellef için
 * sonuç yoktur: uyarı da verilmez.
 */
export function usePlanChecks(
  list: readonly ReviewSuggestion[],
  extra?: { engagement?: string; codes: readonly string[] },
) {
  const { slug } = useTenant();
  const extraEngagement = extra?.engagement;
  const extraCodes = extra?.codes;
  const want = useMemo(() => {
    const m = codesByEngagement(list);
    if (extraEngagement && extraCodes?.length) {
      const set = new Set(m.get(extraEngagement) ?? []);
      for (const c of extraCodes) if (c) set.add(c);
      m.set(extraEngagement, set);
    }
    return m;
  }, [list, extraEngagement, extraCodes]);
  const [known, setKnown] = useState<
    Readonly<Record<string, readonly string[]>>
  >({});
  const merged = mergeCodes(known, want);
  if (merged !== known) setKnown(merged);
  const entries = Object.entries(merged).sort(([a], [b]) => a.localeCompare(b));
  return useQueries({
    queries: entries.map(([engagement, codes]) => ({
      queryKey: reviewKeys.planCheck(slug, engagement, codes.join(",")),
      queryFn: async () => ({
        engagement,
        res: await reviewService.checkCodes(slug, engagement, [...codes]),
      }),
      staleTime: 5 * 60_000,
      retry: false,
      placeholderData: (prev: PlanCheckData | undefined) => prev,
    })),
    combine: toPlanChecks,
  });
}

type PlanCheckData = {
  engagement: string;
  res: Awaited<ReturnType<typeof reviewService.checkCodes>>;
};

/** useQueries combine: stable function, re-run only when results change. */
function toPlanChecks(results: { data?: PlanCheckData }[]) {
  const out = new Map<string, PlanCheck>();
  for (const r of results) {
    const d = r.data;
    if (!d) continue;
    out.set(d.engagement, {
      planLoaded: d.res.plan_loaded,
      missing: new Set(d.res.missing),
      nonLeaf: new Set(d.res.non_leaf),
      names: d.res.names ?? {},
    });
  }
  return out;
}

/** Belgenin (faturanın) bütün önerileri: önerilen kayıt tablosu için. */
export function documentFilter(
  engagement: string,
  invoice: string,
): ReviewListFilter {
  return { engagement, invoice, status: "all", limit: 100, offset: 0 };
}

/**
 * Sıradaki önerinin belgesi önceden yüklenir (fatura, UBL, belgenin
 * önerileri, fiş fotoğrafı): müşavir Enter'a basınca ekran beklemez.
 */
export function usePrefetchReviewItem() {
  const { slug } = useTenant();
  const qc = useQueryClient();
  return useCallback(
    (s: ReviewSuggestion | undefined) => {
      const engagement = s?.engagement_uuid;
      if (!s || !engagement) return;
      const ctx = suggestionContext(s);
      if (ctx.invoiceUuid) {
        const invoice = ctx.invoiceUuid;
        void qc
          .prefetchQuery({
            queryKey: officeInvoiceKeys.invoice(slug, engagement, invoice),
            queryFn: () =>
              officeInvoiceService.invoice(slug, engagement, invoice),
          })
          .then(() => {
            const d = qc.getQueryData<{ has_ubl?: boolean }>(
              officeInvoiceKeys.invoice(slug, engagement, invoice),
            );
            if (!d?.has_ubl) return;
            return qc.prefetchQuery({
              queryKey: officeInvoiceKeys.ubl(slug, engagement, invoice),
              queryFn: () =>
                officeInvoiceService.ubl(slug, engagement, invoice),
              staleTime: Infinity,
            });
          });
        const filter = documentFilter(engagement, invoice);
        void qc.prefetchQuery({
          queryKey: reviewKeys.list(slug, filter),
          queryFn: () => reviewService.list(slug, filter),
        });
      }
      if (ctx.receiptUuid) {
        void qc.prefetchQuery(
          receiptImageQuery(slug, engagement, ctx.receiptUuid, 1),
        );
      }
    },
    [qc, slug],
  );
}
