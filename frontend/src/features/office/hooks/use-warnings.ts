"use client";

import {
  type QueryClient,
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import {
  warningKeys,
  warningService,
  type ApiDataWarningPage,
  type WarningDecisionAction,
  type WarningGroupQuery,
  type WarningListQuery,
} from "@/features/office/services/warnings.service";
import { dashboardKeys } from "@/features/office/services/dashboard.service";
import { invalidateMatrix } from "@/features/office/services/periods.service";
import { useAuth } from "@/providers/auth-provider";

import { decideInPage } from "../lib/warning-decision";

/**
 * Uyarı listesi, pano sayaçları ve dönem matrisi birlikte yenilenir. Yalnız
 * uyarı listeleri beklenir: karar düğmesi pano ve matris gelene dek meşgul
 * kalmaz. Mükellef biliniyorsa matriste yalnız onun satırı hemen yenilenir.
 */
export function invalidateWarningCounts(
  queryClient: QueryClient,
  slug: string,
  engagement?: string | null,
) {
  void queryClient.invalidateQueries({ queryKey: dashboardKeys.office(slug) });
  void invalidateMatrix(queryClient, slug, engagement);
  return queryClient.invalidateQueries({ queryKey: warningKeys.all(slug) });
}

/**
 * Warnings list: office-wide, or one engagement's when `engagement` is set
 * (the office-wide endpoint has no engagement filter).
 */
export function useWarnings(
  slug: string,
  query: WarningListQuery,
  engagement?: string,
  enabled = true,
) {
  return useQuery({
    enabled,
    queryKey: engagement
      ? warningKeys.engagement(slug, engagement, query)
      : warningKeys.office(slug, query),
    queryFn: () =>
      engagement
        ? warningService.listEngagement(slug, engagement, query)
        : warningService.listOffice(slug, query),
    placeholderData: keepPreviousData,
  });
}

export function useWarningRules(slug: string) {
  return useQuery({
    queryKey: warningKeys.rules(slug),
    queryFn: () => warningService.rules(slug),
    staleTime: 10 * 60_000,
  });
}

/**
 * Acknowledge / resolve one open warning, then refetch the lists. The row
 * shows the decision at once (optimistic); a failure puts it back.
 */
export function useDecideWarning(slug: string) {
  const queryClient = useQueryClient();
  const { user } = useAuth();
  return useMutation({
    mutationFn: (vars: {
      engagement: string;
      warning: string;
      action: WarningDecisionAction;
      note: string;
    }) =>
      warningService.decide(
        slug,
        vars.engagement,
        vars.warning,
        vars.action,
        vars.note,
      ),
    onMutate: async (vars) => {
      const key = warningKeys.all(slug);
      await queryClient.cancelQueries({ queryKey: key });
      const before = queryClient.getQueriesData<ApiDataWarningPage>({
        queryKey: key,
      });
      const decision = {
        uuid: vars.warning,
        action: vars.action,
        note: vars.note,
        by: user?.fullName || null,
        at: new Date().toISOString(),
      };
      for (const [k, page] of before) {
        // Yalnız uyarı listeleri (grup sayıları ayrı biçimde).
        if (page && Array.isArray(page.items) && !k.includes("groups"))
          queryClient.setQueryData(k, decideInPage(page, decision));
      }
      return { before };
    },
    onError: (_err, _vars, ctx) => {
      for (const [k, page] of ctx?.before ?? [])
        queryClient.setQueryData(k, page);
    },
    // Kenar menü ve pano sayaçları da yenilenir: aynı sayı her yerde (#576).
    onSettled: (_data, _err, vars) =>
      invalidateWarningCounts(queryClient, slug, vars.engagement),
  });
}

/** Uyarı grupları (koda göre sayılar). */
export function useWarningGroups(
  slug: string,
  query: WarningGroupQuery,
  engagement?: string,
) {
  return useQuery({
    queryKey: warningKeys.groups(slug, query, engagement),
    queryFn: () => warningService.groups(slug, query, engagement),
    placeholderData: keepPreviousData,
  });
}

/** "Tümünü gördüm": koddaki açık uyarıları toplu görüldü yapar. */
export function useAcknowledgeWarningGroup(slug: string, engagement?: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (vars: { code: string; period?: string; note: string }) =>
      warningService.acknowledgeBulk(slug, vars, engagement),
    // Kenar menü ve pano sayaçları da yenilenir: aynı sayı her yerde (#576).
    onSettled: () => invalidateWarningCounts(queryClient, slug, engagement),
  });
}
