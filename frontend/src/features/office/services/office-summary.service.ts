import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

import { matrixPageOffsets } from "../lib/period-matrix";

type Page = { total: number };
/** KDV tahmini ucunun sayfa sınırı (apiquery.MaxLimit). */
const VAT_PAGE = 100;
export type VATForecast = components["schemas"]["VATForecast"];
export type VATForecastPage =
  components["schemas"]["EnvelopeVATForecastOfficePage"]["data"];

export const officeSummaryKeys = {
  pendingSuggestions: (slug: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "office-summary",
      "pending-suggestions",
    ] as const,
  openBlockers: (slug: string) =>
    ["tenant", slug.toLowerCase(), "office-summary", "open-blockers"] as const,
  reviewTotals: (slug: string, period: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "office-summary",
      "review-totals",
      period,
    ] as const,
  vatForecast: (slug: string, period?: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "office-summary",
      "vat-forecast",
      period ?? "",
    ] as const,
};

/**
 * Totals for the office home. Each asks the list endpoint for one row and
 * reads `total`, so the numbers match what the list screens show.
 */
export const officeSummaryService = {
  async pendingSuggestions(slug: string) {
    const page = await tenantRequest<Page>(
      slug,
      "GET",
      "/v1/tenant/review/suggestions",
      {
        query: { status: "pending", limit: 1 },
        silent: true,
      },
    );
    return page.total;
  },
  async reviewTotals(slug: string, period: string) {
    const count = (status: "all" | "pending") =>
      tenantRequest<Page>(slug, "GET", "/v1/tenant/review/suggestions", {
        query: { status, period, limit: 1 },
        silent: true,
      }).then((p) => p.total);
    const [all, pending] = await Promise.all([count("all"), count("pending")]);
    return { all, pending };
  },
  async openBlockers(slug: string) {
    const page = await tenantRequest<Page>(slug, "GET", "/v1/tenant/warnings", {
      query: { status: "open", severity: "blocker", limit: 1 },
      silent: true,
    });
    return page.total;
  },
  /**
   * Bütün sayfalar (#780 ay sonu KDV raporu, #1145 ana sayfa toplamı tüm
   * mükellefleri kapsar). Uç sayfa başına en çok 100 mükellef verir (sınırlı
   * liste); sayfalar sırayla istenir (her sayfa sunucuda 100 tahmin hesaplar).
   * Sayfa sayısı ilk sayfanın `total`ına göre sınırlıdır; boş sayfa gelirse
   * durur. `complete`: toplam bütün mükellefleri kapsıyor mu.
   */
  async vatForecast(slug: string, period?: string) {
    const first = await tenantRequest<VATForecastPage>(
      slug,
      "GET",
      "/v1/tenant/vat-forecast",
      { query: { period, limit: VAT_PAGE }, silent: true },
    );
    const items = [...first.items];
    for (const offset of matrixPageOffsets(first.total, VAT_PAGE)) {
      const next = await tenantRequest<VATForecastPage>(
        slug,
        "GET",
        "/v1/tenant/vat-forecast",
        { query: { period, limit: VAT_PAGE, offset }, silent: true },
      );
      if (next.items.length === 0) break;
      items.push(...next.items);
    }
    return {
      ...first,
      items,
      limit: items.length,
      complete: items.length >= first.total,
    };
  },
};
