import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

import { matrixPageOffsets } from "../lib/period-matrix";

export type DeadlineList =
  components["schemas"]["EnvelopeDeadlineList"]["data"];
export type OfficeDeadline = components["schemas"]["Deadline"];
export type DeadlineKind = components["schemas"]["DeadlineKind"];
export type EngagementAssignee = components["schemas"]["EngagementAssignee"];

export type DeadlineQuery = {
  /** YYYY-MM-DD; varsayılan bugün. */
  from?: string;
  /** YYYY-MM-DD; varsayılan from + 30 gün, en çok 200 günlük pencere. */
  to?: string;
  kind?: DeadlineKind;
  /** `me`, `none` ya da üyenin uuid'si. */
  assignee?: string;
  limit?: number;
  offset?: number;
};

/** Sunucunun bir sayfada verdiği en çok satır. */
export const DEADLINE_PAGE = 500;
/** Bir pencerede okunan en çok sayfa (10 000 satır). */
export const DEADLINE_MAX_PAGES = 20;

export const deadlineKeys = {
  root: (slug: string) => ["tenant", slug.toLowerCase(), "deadlines"] as const,
  all: (slug: string, query: Omit<DeadlineQuery, "limit" | "offset">) =>
    [...deadlineKeys.root(slug), query] as const,
};

/**
 * Beyan takvimi (#1145, denetim 48-49): bütün mükelleflerin bir tarih
 * penceresindeki beyan son günleri. Son günleri sunucu hesaplar.
 */
export const deadlineService = {
  list(slug: string, query: DeadlineQuery) {
    return tenantRequest<DeadlineList>(slug, "GET", "/v1/tenant/deadlines", {
      query,
    });
  },
  /** Penceredeki bütün sayfalar (ilk sayfa toplamı verir, gerisi birlikte). */
  async listAll(
    slug: string,
    query: Omit<DeadlineQuery, "limit" | "offset">,
  ): Promise<DeadlineList> {
    const first = await deadlineService.list(slug, {
      ...query,
      limit: DEADLINE_PAGE,
      offset: 0,
    });
    const offsets = matrixPageOffsets(first.total, DEADLINE_PAGE).slice(
      0,
      DEADLINE_MAX_PAGES - 1,
    );
    const rest = await Promise.all(
      offsets.map((offset) =>
        deadlineService.list(slug, { ...query, limit: DEADLINE_PAGE, offset }),
      ),
    );
    const items = [...first.items, ...rest.flatMap((p) => p.items)];
    return {
      ...first,
      items,
      limit: items.length,
      offset: 0,
      truncated: first.truncated || items.length < first.total,
    };
  },
};
