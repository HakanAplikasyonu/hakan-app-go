import { apiConfig } from "@/config/api";
import type { components } from "@/generated/api";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

export type EffortView = components["schemas"]["EffortView"];
export type EffortEntry = components["schemas"]["EffortEntry"];
export type EffortTimer = components["schemas"]["EffortTimer"];
export type EffortCategory = components["schemas"]["EffortCategory"];
export type EffortReport = components["schemas"]["EffortReport"];
export type EffortReportRow = components["schemas"]["EffortReportRow"];
export type EffortRate = components["schemas"]["EffortRate"];

const base = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}/effort`;

export const effortKeys = {
  all: (slug: string) => ["tenant", slug.toLowerCase(), "effort"] as const,
  view: (slug: string, engagement: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "effort",
      "engagement",
      engagement.toLowerCase(),
    ] as const,
  report: (slug: string, month: string) =>
    ["tenant", slug.toLowerCase(), "effort", "report", month] as const,
  rates: (slug: string) =>
    ["tenant", slug.toLowerCase(), "effort", "rates"] as const,
  timer: (slug: string) =>
    ["tenant", slug.toLowerCase(), "effort", "timer"] as const,
};

export type EffortEntryBody = {
  category: EffortCategory;
  note: string;
  started_at: string;
  minutes: number;
};

/**
 * Efor / adam-saat ölçümü (#1167): mükellef sayfasındaki çalışma süresi
 * (otomatik haber ve süre ölçer), aylık rapor, saatlik maliyet ve ücret.
 */
export const effortService = {
  view(slug: string, engagement: string) {
    return tenantRequest<EffortView>(slug, "GET", base(engagement));
  },
  heartbeat(slug: string, engagement: string, actions: number) {
    return tenantRequest<unknown>(
      slug,
      "POST",
      `${base(engagement)}/heartbeat`,
      { body: { actions }, silent: true },
    );
  },
  start(
    slug: string,
    engagement: string,
    category: EffortCategory,
    note: string,
  ) {
    return tenantRequest<EffortTimer>(
      slug,
      "POST",
      `${base(engagement)}/timer/start`,
      { body: { category, note } },
    );
  },
  stop(slug: string, engagement: string) {
    return tenantRequest<EffortEntry>(
      slug,
      "POST",
      `${base(engagement)}/timer/stop`,
      { body: {} },
    );
  },
  /** Ekran dışı iş (görüşme, Luca'da çalışma): tarih, süre, not. */
  addEntry(slug: string, engagement: string, body: EffortEntryBody) {
    return tenantRequest<EffortEntry>(
      slug,
      "POST",
      `${base(engagement)}/entries`,
      { body },
    );
  },
  /** Çalışanın ofisteki çalışan süre ölçeri (üst çubukta her sayfada). */
  timer(slug: string) {
    // Her sayfada sessizce: hata üst çubukta bildirim çıkarmaz.
    return tenantRequest<{ timer: EffortTimer | null }>(
      slug,
      "GET",
      "/v1/tenant/effort/timer",
      { silent: true },
    );
  },
  updateEntry(
    slug: string,
    engagement: string,
    entry: string,
    body: EffortEntryBody,
  ) {
    return tenantRequest<EffortEntry>(
      slug,
      "PUT",
      `${base(engagement)}/entries/${encodeURIComponent(entry)}`,
      { body },
    );
  },
  deleteEntry(slug: string, engagement: string, entry: string) {
    return tenantRequest<undefined>(
      slug,
      "DELETE",
      `${base(engagement)}/entries/${encodeURIComponent(entry)}`,
    );
  },
  setFee(slug: string, engagement: string, amount: string | null) {
    return tenantRequest<{ monthly_fee?: string | null }>(
      slug,
      "PUT",
      `${base(engagement)}/fee`,
      { body: { amount } },
    );
  },
  report(slug: string, month: string) {
    return tenantRequest<EffortReport>(
      slug,
      "GET",
      `/v1/tenant/effort/report?month=${encodeURIComponent(month)}`,
    );
  },
  rates(slug: string) {
    return tenantRequest<{ items: EffortRate[] }>(
      slug,
      "GET",
      "/v1/tenant/effort/rates",
    );
  },
  setRate(slug: string, user: string, amount: string | null) {
    return tenantRequest<EffortRate>(
      slug,
      "PUT",
      `/v1/tenant/effort/rates/${encodeURIComponent(user)}`,
      { body: { amount } },
    );
  },
  async exportExcel(slug: string, month: string) {
    const response = await fetch(
      `${apiConfig.baseUrl.replace(/\/$/, "")}/v1/tenant/effort/report/export?month=${encodeURIComponent(month)}`,
      { credentials: "include", headers: { [ORGANIZATION_HEADER]: slug } },
    );
    if (!response.ok) {
      const payload = await response.json().catch(() => undefined);
      return unwrap<never>({ data: payload, response }, { silent: true });
    }
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `efor-${month}.xlsx`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  },
};
