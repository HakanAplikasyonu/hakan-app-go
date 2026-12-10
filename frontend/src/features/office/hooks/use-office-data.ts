"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useRef } from "react";

import { useTenant } from "@/features/tenant/providers/tenant-provider";

import {
  lastPeriods,
  OFFICE_MATRIX_PERIODS,
  sliceMatrix,
} from "../lib/period-matrix";

import {
  engagementKeys,
  engagementService,
} from "../services/engagements.service";
import {
  officeSummaryKeys,
  officeSummaryService,
} from "../services/office-summary.service";
import { dashboardKeys, dashboardService } from "../services/dashboard.service";
import { deadlineKeys, deadlineService } from "../services/deadlines.service";
import {
  periodKeys,
  periodService,
  type PeriodMatrix,
} from "../services/periods.service";

/** Ofis matrisinin tazelik süresi; değiştiren işlemler ayrıca yeniler. */
const MATRIX_STALE = 2 * 60_000;

/**
 * Beyan takvimi (#1145, denetim 48): bütün mükelleflerin `from`..`to`
 * arasındaki beyan son günleri (bütün sayfalar). Süzgeçler istemcide.
 */
export function useOfficeDeadlines(range: { from: string; to: string }) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: deadlineKeys.all(slug, range),
    queryFn: () => deadlineService.listAll(slug, range),
    staleTime: MATRIX_STALE,
  });
}

/**
 * The one office matrix (all pages, the last six months ending at the current
 * month): command center, taxpayers, overviews and the engagement directory
 * read their slice of it with `select` instead of asking for their own copy.
 * Pass a stable `select` (module level or `useCallback`).
 */
export function useOfficeMatrix<T = PeriodMatrix>(
  select?: (m: PeriodMatrix) => T,
  enabled = true,
) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: periodKeys.matrixAll(slug, { periods: OFFICE_MATRIX_PERIODS }),
    queryFn: () =>
      periodService.matrixAll(slug, { periods: OFFICE_MATRIX_PERIODS }),
    staleTime: MATRIX_STALE,
    select,
    enabled,
  });
}

/** Period matrix for the office: the last `periods` months (at most six). */
export function usePeriodMatrix(periods: number) {
  const select = useCallback(
    (m: PeriodMatrix) => lastPeriods(m, periods),
    [periods],
  );
  return useOfficeMatrix(select);
}

/**
 * One engagement's row of the matrix (taxpayer detail header). Starts from
 * the office matrix when it is cached and fresh, so the header draws at once
 * without a request.
 */
export function useEngagementMatrix(
  engagement: string | null | undefined,
  periods: number,
) {
  const { slug } = useTenant();
  const qc = useQueryClient();
  const officeKey = periodKeys.matrixAll(slug, {
    periods: OFFICE_MATRIX_PERIODS,
  });
  return useQuery({
    queryKey: periodKeys.engagement(slug, engagement ?? "", periods),
    queryFn: () =>
      periodService.engagementMatrix(slug, engagement ?? "", periods),
    enabled: !!engagement,
    staleTime: MATRIX_STALE,
    // Ofis matrisi önbellekte ve tazeyse satır ondan alınır: istek gitmez.
    // Bir karar onu bayat işaretlediyse kullanılmaz (sunucudan istenir).
    initialData: () => {
      const state = qc.getQueryState<PeriodMatrix>(officeKey);
      const office = state?.data;
      if (!office || state.isInvalidated) return undefined;
      const row = office.items.find((r) => r.engagement_uuid === engagement);
      if (!row) return undefined;
      const sliced = lastPeriods({ ...office, items: [row] }, periods);
      return { ...sliced, total: 1, limit: 1, offset: 0 };
    },
    initialDataUpdatedAt: () => qc.getQueryState(officeKey)?.dataUpdatedAt,
  });
}

export function usePendingSuggestionsTotal(enabled = true) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: officeSummaryKeys.pendingSuggestions(slug),
    queryFn: () => officeSummaryService.pendingSuggestions(slug),
    enabled,
  });
}

export function useOpenBlockersTotal(enabled = true) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: officeSummaryKeys.openBlockers(slug),
    queryFn: () => officeSummaryService.openBlockers(slug),
    enabled,
  });
}

export function useOfficeVATForecast(
  period: string | undefined,
  enabled = true,
) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: officeSummaryKeys.vatForecast(slug, period),
    queryFn: () => officeSummaryService.vatForecast(slug, period),
    enabled,
  });
}

export function useEngagementAssignments(engagement: string, enabled = true) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: engagementKeys.assignments(slug, engagement),
    queryFn: () => engagementService.assignments(slug, engagement),
    enabled,
    staleTime: 60_000,
  });
}

/**
 * Ofis geneli atamalar, ilişki uuid'sine göre (#639): mükellefler listesi
 * satır başına istek atmaz.
 */
export function useOrgAssignments() {
  const { slug } = useTenant();
  return useQuery({
    queryKey: engagementKeys.orgAssignments(slug),
    queryFn: () => engagementService.orgAssignments(slug),
    staleTime: 60_000,
    select: (data) =>
      new Map(data.items.map((e) => [e.engagement_uuid, e.items] as const)),
  });
}

export function useToggleAssignment(engagement: string) {
  const { slug } = useTenant();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ user, assigned }: { user: string; assigned: boolean }) =>
      assigned
        ? engagementService.unassign(slug, engagement, user)
        : engagementService.assign(slug, engagement, user),
    onSettled: () =>
      Promise.all([
        qc.invalidateQueries({
          queryKey: engagementKeys.assignments(slug, engagement),
        }),
        qc.invalidateQueries({
          queryKey: engagementKeys.orgAssignments(slug),
        }),
      ]),
  });
}

/**
 * Ofis panosu sayaçları: kenar menüdeki sayaçlar ve genel bakış KPI'ları aynı
 * sorguyu paylaşır. Dakikada bir tazelenir.
 */
export function useOfficeDashboard(enabled = true) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: dashboardKeys.office(slug),
    queryFn: () => dashboardService.office(slug),
    enabled,
    staleTime: 30_000,
    refetchInterval: 60_000,
    retry: false,
  });
}

/**
 * Tek dönemin matrisi (genel bakışın dönem tacı, #326). Dönem ofis matrisinin
 * altı ayı içindeyse ondan süzülür (ek istek yok); daha eskiyse kendi
 * sorgusu çalışır ve dönem değişirken önceki tablo ekranda kalır.
 */
export function usePeriodMatrixAt(period: string, enabled = true) {
  const { slug } = useTenant();
  const select = useCallback(
    (m: PeriodMatrix) =>
      m.periods.includes(period) ? sliceMatrix(m, [period]) : null,
    [period],
  );
  const shared = useOfficeMatrix(select, enabled);
  const outside = shared.isSuccess && shared.data === null;
  const last = useRef<PeriodMatrix | undefined>(undefined);
  const own = useQuery({
    queryKey: periodKeys.matrixAll(slug, { until: period, periods: 1 }),
    queryFn: () => periodService.matrixAll(slug, { until: period, periods: 1 }),
    enabled: enabled && outside,
    staleTime: 60_000,
    placeholderData: (prev) => prev ?? last.current,
  });
  const data = outside ? own.data : (shared.data ?? undefined);
  useEffect(() => {
    if (data) last.current = data;
  }, [data]);
  if (outside) return own;
  return {
    data,
    isLoading: shared.isLoading,
    isError: shared.isError,
    error: shared.error,
    isFetching: shared.isFetching,
    refetch: shared.refetch,
  };
}

/**
 * Dönemin öneri sayıları: toplam ve bekleyen (onay oranı = karara bağlanan /
 * toplam). Liste uçlarından `total` okunur.
 */
export function useReviewPeriodTotals(period: string, enabled = true) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: officeSummaryKeys.reviewTotals(slug, period),
    queryFn: () => officeSummaryService.reviewTotals(slug, period),
    enabled,
    staleTime: 60_000,
  });
}
