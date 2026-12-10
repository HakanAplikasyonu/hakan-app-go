"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useSyncExternalStore } from "react";

import { useTenant } from "@/features/tenant/providers/tenant-provider";

import {
  createAutoSuggester,
  shouldAutoSuggest,
  type AutoSuggestStatus,
} from "../lib/auto-suggest";
import { reviewKeys, reviewService } from "../services/review.service";
import { stackSuggestionFilter } from "./use-invoice-stack";
import { decisionRequest } from "./use-review";
import type { ReviewSuggestion } from "../services/review.service";

/** Sayfa oturumu boyunca tek kuyruk: fatura başına bir deneme, en çok 3 istek. */
const suggester = createAutoSuggester(3);

const keyOf = (slug: string, engagement: string, invoice: string) =>
  `${slug.toLowerCase()}:${engagement}:${invoice}`;

/**
 * Hesap önerisi kuyruğu (#1167). `request` faturanın önerisini sıraya koyar
 * (`force` yoksa oturumda bir kez); iş bitince faturanın öneri listesi
 * yenilenir, yani "bitti" durumu görüldüğünde öneriler de ekrandadır.
 */
export function useAutoSuggest() {
  const { slug } = useTenant();
  const qc = useQueryClient();
  useSyncExternalStore(
    suggester.subscribe,
    suggester.version,
    suggester.version,
  );
  const request = useCallback(
    (engagement: string, invoice: string, force = false) =>
      suggester.request(
        keyOf(slug, engagement, invoice),
        async () => {
          await reviewService.suggestInvoice(slug, engagement, invoice);
          await qc.invalidateQueries({
            queryKey: reviewKeys.list(
              slug,
              stackSuggestionFilter(engagement, invoice),
            ),
          });
        },
        force,
      ),
    [qc, slug],
  );
  const statusOf = useCallback(
    (engagement: string, invoice: string): AutoSuggestStatus =>
      suggester.status(keyOf(slug, engagement, invoice)),
    [slug],
  );
  const tried = useCallback(
    (engagement: string, invoice: string) =>
      suggester.tried(keyOf(slug, engagement, invoice)),
    [slug],
  );
  return { request, statusOf, tried };
}

/**
 * Tek fatura (detay sayfası): koşullar tutunca öneriyi kendiliğinden ister.
 * `rerun` küçük "Yeniden öner" bağlantısı içindir.
 */
export function useAutoSuggestAccounts(input: {
  engagement: string;
  invoice: string;
  canDecide: boolean;
  loaded: boolean;
  suggestionCount: number;
  missingCodes: boolean;
}) {
  const { request, statusOf, tried } = useAutoSuggest();
  const { engagement, invoice } = input;
  const run = shouldAutoSuggest({
    canDecide: input.canDecide,
    loaded: input.loaded && !!engagement && !!invoice,
    suggestionCount: input.suggestionCount,
    missingCodes: input.missingCodes,
    tried: tried(engagement, invoice),
  });
  useEffect(() => {
    if (run) request(engagement, invoice);
  }, [run, request, engagement, invoice]);
  return {
    status: statusOf(engagement, invoice),
    rerun: () => request(engagement, invoice, true),
  };
}

/**
 * Faturanın bekleyen önerilerini tek düğmeyle onaylar (#1167). Toplu karar
 * ucu yok: kararlar tek tek, sırayla gider; biri reddedilirse (409 vb.)
 * kalanlar sürer, hata sayısı döner.
 */
export function useAcceptAllSuggestions() {
  const { slug } = useTenant();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (pending: readonly ReviewSuggestion[]) => {
      let failed = 0;
      for (const suggestion of pending) {
        try {
          await decisionRequest(slug, { suggestion, action: "accept" });
        } catch {
          failed++;
        }
      }
      return { accepted: pending.length - failed, failed };
    },
    onSettled: () => qc.invalidateQueries({ queryKey: reviewKeys.all(slug) }),
  });
}
