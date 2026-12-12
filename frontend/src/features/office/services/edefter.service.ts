import { apiConfig } from "@/config/api";
import type { components } from "@/generated/api";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

export type EDefterView = components["schemas"]["LedgerEDefterView"];
export type EDefterImportResult = components["schemas"]["LedgerImportResult"];
export type EDefterOffice = components["schemas"]["EDefterOffice"];
export type EDefterOfficeRow = components["schemas"]["EDefterOfficeRow"];
export type EDefterDeadlineOverride =
  components["schemas"]["EDefterDeadlineOverride"];

const base = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}/ledgers/e-defter`;
const root = () => apiConfig.baseUrl.replace(/\/$/, "");

export const edefterKeys = {
  view: (slug: string, engagement: string, year: number) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "ledgers",
      "e-defter",
      year,
    ] as const,
  office: (slug: string, year: number, onlyIncomplete: boolean) =>
    ["tenant", slug.toLowerCase(), "e-defter", year, onlyIncomplete] as const,
  officeAll: (slug: string) => ["tenant", slug.toLowerCase(), "e-defter"],
};

/**
 * e-Defter beyan takibi ve saklama (#1167): mükellefin dönem tablosu,
 * entegratör dökümünü içe aktarma, yılın ZIP'i, ofis geneli tablo ve
 * ofisin berat son günü (GİB süre uzatması).
 */
export const edefterService = {
  /** `year` 0: son biten ayın yılı (sunucu seçer). */
  view(slug: string, engagement: string, year: number) {
    return tenantRequest<EDefterView>(
      slug,
      "GET",
      year > 0 ? `${base(engagement)}?year=${year}` : base(engagement),
    );
  },
  async import(
    slug: string,
    engagement: string,
    files: File[],
    period?: string,
  ) {
    const form = new FormData();
    for (const f of files) form.append("files", f);
    if (period) form.append("period", period);
    const response = await fetch(`${root()}${base(engagement)}/import`, {
      method: "POST",
      credentials: "include",
      headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
      body: form,
    });
    const payload = await response.json().catch(() => undefined);
    return unwrap<EDefterImportResult>(
      { data: payload, response },
      { silent: true },
    );
  },
  async downloadYear(slug: string, engagement: string, year: number) {
    const response = await fetch(
      `${root()}${base(engagement)}/archive?year=${year}`,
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
    a.download = `e-defter-${year}.zip`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10_000);
  },
  office(slug: string, year: number, onlyIncomplete: boolean) {
    const q = new URLSearchParams();
    if (year > 0) q.set("year", String(year));
    if (onlyIncomplete) q.set("only_incomplete", "true");
    return tenantRequest<EDefterOffice>(
      slug,
      "GET",
      `/v1/tenant/e-defter?${q.toString()}`,
    );
  },
  setDeadline(slug: string, period: string, dueDate: string | null, note = "") {
    return tenantRequest<EDefterDeadlineOverride | undefined>(
      slug,
      "PUT",
      `/v1/tenant/e-defter/deadlines/${encodeURIComponent(period)}`,
      { body: { due_date: dueDate, note } },
    );
  },
};
