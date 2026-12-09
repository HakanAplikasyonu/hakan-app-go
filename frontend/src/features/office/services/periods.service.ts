import type { QueryClient } from "@tanstack/react-query";

import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

import { matrixPageOffsets } from "../lib/period-matrix";

export type PeriodMatrix =
  components["schemas"]["EnvelopePeriodMatrix"]["data"];
export type PeriodMatrixRow = components["schemas"]["PeriodMatrixRow"];
export type PeriodMatrixCell = components["schemas"]["PeriodMatrixCell"];

export type PeriodMatrixQuery = {
  until?: string;
  periods?: number;
  /** Only this engagement of the office (taxpayer detail header). */
  engagement?: string;
  limit?: number;
  offset?: number;
};

/** The API caps one page of the matrix at 100 engagements. */
export const MATRIX_PAGE = 100;

export const periodKeys = {
  /** Every matrix query of the office (prefix; for invalidation). */
  matrixRoot: (slug: string) =>
    ["tenant", slug.toLowerCase(), "periods", "matrix"] as const,
  matrix: (slug: string, query: PeriodMatrixQuery) =>
    ["tenant", slug.toLowerCase(), "periods", "matrix", query] as const,
  matrixAll: (
    slug: string,
    query: Omit<PeriodMatrixQuery, "limit" | "offset" | "engagement">,
  ) =>
    ["tenant", slug.toLowerCase(), "periods", "matrix", "all", query] as const,
  /** One engagement's rows of the matrix (prefix; for invalidation). */
  engagementRoot: (slug: string, engagement: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "periods",
      "matrix",
      "engagement",
      engagement.toLowerCase(),
    ] as const,
  /** One engagement's row of the matrix (taxpayer detail header). */
  engagement: (slug: string, engagement: string, periods: number) =>
    [...periodKeys.engagementRoot(slug, engagement), periods] as const,
};

/**
 * Dönem matrisini değiştiren bir işlemden sonra (karar, yükleme, beyan):
 * mükellef biliniyorsa onun satırı hemen yenilenir, ofis matrisi bayat
 * işaretlenir ve onu gösteren ekran açılınca yenilenir (her küçük kararda
 * bütün ofis yeniden istenmez). Mükellef bilinmiyorsa açık matrisler
 * yenilenir.
 */
export function invalidateMatrix(
  qc: QueryClient,
  slug: string,
  engagement?: string | null,
) {
  if (!engagement)
    return qc.invalidateQueries({ queryKey: periodKeys.matrixRoot(slug) });
  return Promise.all([
    qc.invalidateQueries({
      queryKey: periodKeys.matrixRoot(slug),
      refetchType: "none",
    }),
    qc.invalidateQueries({
      queryKey: periodKeys.engagementRoot(slug, engagement),
    }),
  ]);
}

/**
 * Period management (issue #32): active engagements of the office (assigned
 * ones only without `tenant.engagements.read_all`) × the last N months, with
 * readiness and lock state. It is also the one office-wide list that carries
 * the taxpayer title next to each engagement.
 */
export const periodService = {
  /**
   * Dönemi kilitler: kayıtlar salt okunur olur. `tenant.periods.lock` ister.
   */
  lock(slug: string, engagement: string, period: string) {
    return tenantRequest<unknown>(
      slug,
      "POST",
      `/v1/tenant/engagements/${encodeURIComponent(engagement)}/periods/${encodeURIComponent(period)}/lock`,
      { body: {} },
    );
  },
  /**
   * Kilitli dönemi gerekçeyle açar (#669 A); gerekçe dönemin kilit
   * geçmişine yazılır. `tenant.periods.lock` ister.
   */
  unlock(slug: string, engagement: string, period: string, reason: string) {
    return tenantRequest<unknown>(
      slug,
      "POST",
      `/v1/tenant/engagements/${encodeURIComponent(engagement)}/periods/${encodeURIComponent(period)}/unlock`,
      { body: { reason } },
    );
  },
  matrix(slug: string, query: PeriodMatrixQuery) {
    return tenantRequest<PeriodMatrix>(
      slug,
      "GET",
      "/v1/tenant/periods/matrix",
      {
        query,
      },
    );
  },
  /**
   * Every page of the matrix (offices are at most a few hundred taxpayers).
   * The first page gives the total; the rest are asked at once.
   */
  async matrixAll(
    slug: string,
    query: Omit<PeriodMatrixQuery, "limit" | "offset" | "engagement">,
  ): Promise<PeriodMatrix> {
    const first = await periodService.matrix(slug, {
      ...query,
      limit: MATRIX_PAGE,
      offset: 0,
    });
    const rest = await Promise.all(
      matrixPageOffsets(first.total, MATRIX_PAGE).map((offset) =>
        periodService.matrix(slug, { ...query, limit: MATRIX_PAGE, offset }),
      ),
    );
    const items = [...first.items, ...rest.flatMap((p) => p.items)];
    return { ...first, items, limit: items.length, offset: 0 };
  },
  /** One engagement's row (empty `items` when the office does not see it). */
  engagementMatrix(slug: string, engagement: string, periods: number) {
    return periodService.matrix(slug, { engagement, periods, limit: 1 });
  },
};
