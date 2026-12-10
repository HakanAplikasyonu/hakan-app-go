import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

export type TaxpayerPhone = components["schemas"]["TaxpayerPhone"];
export type TaxpayerPhoneList = components["schemas"]["TaxpayerPhoneList"];
export type TaxpayerPhoneInput = components["schemas"]["TaxpayerPhoneInput"];
export type TaxpayerPhoneOwners = components["schemas"]["TaxpayerPhoneOwners"];

const base = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}/phones`;

export const phoneKeys = {
  list: (slug: string, engagement: string) =>
    ["tenant", slug.toLowerCase(), "taxpayer-phones", engagement] as const,
  owners: (slug: string, number: string, engagement: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "taxpayer-phone-owners",
      number,
      engagement,
    ] as const,
};

/**
 * Mükellefin telefonları (#1145): liste, ekle, düzenle, kaldır. Yazma
 * tenant.engagements.write ister; her işlem güncel listeyi döner.
 */
export const taxpayerPhonesService = {
  list(slug: string, engagement: string) {
    return tenantRequest<TaxpayerPhoneList>(slug, "GET", base(engagement));
  },
  create(slug: string, engagement: string, body: TaxpayerPhoneInput) {
    return tenantRequest<TaxpayerPhoneList>(slug, "POST", base(engagement), {
      body,
      silent: true,
    });
  },
  update(
    slug: string,
    engagement: string,
    phone: string,
    body: TaxpayerPhoneInput,
  ) {
    return tenantRequest<TaxpayerPhoneList>(
      slug,
      "PATCH",
      `${base(engagement)}/${encodeURIComponent(phone)}`,
      { body, silent: true },
    );
  },
  remove(slug: string, engagement: string, phone: string) {
    return tenantRequest<TaxpayerPhoneList>(
      slug,
      "DELETE",
      `${base(engagement)}/${encodeURIComponent(phone)}`,
      { silent: true },
    );
  },
  /** Numara ofiste başka hangi mükelleflerde kayıtlı (yalnız ofis içi, görünenlerin adı). */
  owners(slug: string, number: string, excludeEngagement: string) {
    return tenantRequest<TaxpayerPhoneOwners>(
      slug,
      "GET",
      "/v1/tenant/taxpayer-phones/owners",
      { query: { number, exclude_engagement: excludeEngagement } },
    );
  },
};
