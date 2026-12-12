import { apiConfig } from "@/config/api";
import type { components } from "@/generated/api";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

import type { ExclusionDraft } from "../lib/invoice-exclusion";

export type OfficeInvoice = components["schemas"]["OfficeInvoice"];
export type OfficeInvoicePage = components["schemas"]["OfficeInvoicePage"];
export type OfficeInvoiceDetail = components["schemas"]["OfficeInvoiceDetail"];
export type OfficeInvoiceWarning =
  components["schemas"]["OfficeInvoiceWarning"];
export type UBLUploadJob = components["schemas"]["UBLUploadJob"];
export type UBLUploadItem = components["schemas"]["UBLUploadItem"];
export type EngagementPage = components["schemas"]["EngagementPage"];
export type EngagementTaxpayer = components["schemas"]["Taxpayer"];
export type InvoicePostingResult =
  components["schemas"]["InvoicePostingResult"];
export type InvoicePostingBatch = components["schemas"]["InvoicePostingBatch"];
export type InvoiceTaxAccounts = components["schemas"]["InvoiceTaxAccounts"];
export type InvoicePassengerCarState =
  components["schemas"]["InvoicePassengerCarState"];
export type InvoicePassengerCar = components["schemas"]["InvoicePassengerCar"];

/** Kilitli dönemde beyan dışı bırakma kararı talep olarak bekler (#546). */
export type InvoiceExclusionHeld =
  components["schemas"]["EnvelopeInvoiceExclusionHeld"]["data"];
export type InvoiceDuplicateCandidate =
  components["schemas"]["InvoiceDuplicateCandidate"];

export const isExclusionHeld = (
  r: OfficeInvoiceDetail | InvoiceExclusionHeld,
): r is InvoiceExclusionHeld => "change_request_uuid" in r;

export type InvoiceFilter = {
  direction?: "outgoing" | "incoming";
  period?: string;
  /** Beyan dışı bırakılanlar listede olmasın (#546). */
  hide_excluded?: "true";
  /** Gerçekleşme ayı belge ayından sonra olanlar: sonraki aya devreden (#1167). */
  carried_over?: "true";
  /** Belge sınıfı: e-Müstahsil sayfası "mustahsil" (#1167). */
  document_class?: "invoice" | "smm" | "mustahsil" | "price_difference";
  limit: number;
  offset: number;
};

const eng = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}`;

/**
 * Bütün etkin mükellefiyetler. Sunucu sayfası en fazla 100 satır ve en yeniden
 * eskiye sıralı; tek sayfa alınırsa 100'den çok mükellefi olan ofiste en eski
 * mükellefler seçicilerde hiç görünmez. Sayfalar `total`a kadar gezilir.
 */
export async function allActiveEngagements(
  slug: string,
  opts: { silent?: boolean } = {},
): Promise<EngagementPage> {
  const limit = 100;
  const page = (offset: number) =>
    tenantRequest<EngagementPage>(slug, "GET", "/v1/tenant/engagements", {
      query: { status: "active", limit, offset },
      ...(opts.silent ? { silent: true } : {}),
    });
  const first = await page(0);
  const items = [...first.items];
  // Üst sınır: 50 sayfa (5.000 mükellef); sonsuz döngüye karşı.
  for (let n = 1; items.length < first.total && n < 50; n++) {
    const next = await page(items.length);
    if (next.items.length === 0) break;
    items.push(...next.items);
  }
  return { ...first, items, limit: items.length, offset: 0 };
}

export const officeInvoiceKeys = {
  engagements: (slug: string) =>
    ["tenant", slug.toLowerCase(), "engagements", "active"] as const,
  taxpayer: (slug: string, engagement: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "taxpayer",
    ] as const,
  invoices: (slug: string, engagement: string, filter: InvoiceFilter) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "invoices",
      filter,
    ] as const,
  invoice: (slug: string, engagement: string, invoice: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "invoice",
      invoice.toLowerCase(),
    ] as const,
  ubl: (slug: string, engagement: string, invoice: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "invoice",
      invoice.toLowerCase(),
      "ubl",
    ] as const,
  uploads: (slug: string, engagement: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "ubl-uploads",
    ] as const,
  upload: (slug: string, engagement: string, job: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "ubl-uploads",
      job.toLowerCase(),
    ] as const,
  /** Fatura vergi hesapları (#1167). */
  taxAccounts: (slug: string, engagement: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "invoice-tax-accounts",
    ] as const,
  /** Faturanın binek otomobil KKEG kararı (#1167). */
  passengerCar: (slug: string, engagement: string, invoice: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "invoice",
      invoice.toLowerCase(),
      "passenger-car",
    ] as const,
};

/**
 * Office panel invoices (issue #142): the engagement's invoices (office
 * period plus shared history), one invoice with its lines and warnings, its
 * stored UBL for the preview, and UBL / ZIP uploads.
 */
export const officeInvoiceService = {
  activeEngagements(slug: string) {
    return allActiveEngagements(slug);
  },
  taxpayer(slug: string, engagement: string) {
    return tenantRequest<EngagementTaxpayer>(
      slug,
      "GET",
      `${eng(engagement)}/taxpayer`,
      { silent: true },
    );
  },
  invoices(slug: string, engagement: string, filter: InvoiceFilter) {
    return tenantRequest<OfficeInvoicePage>(
      slug,
      "GET",
      `${eng(engagement)}/invoices`,
      { query: filter },
    );
  },
  invoice(slug: string, engagement: string, invoice: string) {
    return tenantRequest<OfficeInvoiceDetail>(
      slug,
      "GET",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}`,
    );
  },
  /** Eksik kuru tamamlar (#571); faturanın yeni hâli döner. */
  setExchangeRate(
    slug: string,
    engagement: string,
    invoice: string,
    rate: string,
  ) {
    return tenantRequest<OfficeInvoiceDetail>(
      slug,
      "PUT",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/exchange-rate`,
      { body: { rate }, silent: true },
    );
  },
  /** Eksik/geçersiz karşı taraf VKN/TCKN'sini girer; cari bağlanır, uyarı çözülür. */
  setCounterpartyTaxID(
    slug: string,
    engagement: string,
    invoice: string,
    taxID: string,
  ) {
    return tenantRequest<OfficeInvoiceDetail>(
      slug,
      "PUT",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/counterparty-tax-id`,
      { body: { tax_id: taxID }, silent: true },
    );
  },
  /** Mükellefin fatura vergi hesapları (#1167): ÖTV / ÖİV, tevkifat, 601, 610. */
  taxAccounts(slug: string, engagement: string) {
    return tenantRequest<InvoiceTaxAccounts>(
      slug,
      "GET",
      `${eng(engagement)}/invoice-tax-accounts`,
    );
  },
  saveTaxAccounts(slug: string, engagement: string, body: InvoiceTaxAccounts) {
    return tenantRequest<InvoiceTaxAccounts>(
      slug,
      "PUT",
      `${eng(engagement)}/invoice-tax-accounts`,
      { body, silent: true },
    );
  },
  /**
   * Faturanın binek otomobil KKEG kararı (#1167): plaka faturadan okunur ya
   * da müşavir seçer; birden çok binek araçta plaka seçilmeli.
   */
  passengerCar(slug: string, engagement: string, invoice: string) {
    return tenantRequest<InvoicePassengerCarState>(
      slug,
      "GET",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/passenger-car`,
    );
  },
  /**
   * Plakayı seçer: binek araç plakası, "-" (binek değil) ya da null (seçimi
   * kaldır). Fişi varsa ve dokunulmamışsa yeniden kurulur.
   */
  setPassengerCar(
    slug: string,
    engagement: string,
    invoice: string,
    plate: string | null,
  ) {
    return tenantRequest<InvoicePassengerCarState>(
      slug,
      "PUT",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/passenger-car`,
      { body: { plate }, silent: true },
    );
  },
  /**
   * İhracat gerçekleşme (intaç) tarihi ve kuru (#1167): fiş bu tarihe ve
   * kura göre kesilir; `date: null` ikisini de temizler. Faturanın yeni
   * hâli döner.
   */
  setRealization(
    slug: string,
    engagement: string,
    invoice: string,
    body: { date: string | null; rate: string | null },
  ) {
    return tenantRequest<OfficeInvoiceDetail>(
      slug,
      "PUT",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/realization`,
      { body, silent: true },
    );
  },
  /**
   * KDV indirim dönemi (#640): alış faturasının KDV'si sonraki bir aya alınır;
   * `null` belge ayına döndürür. Faturanın yeni hâli döner.
   */
  setVatDeductionPeriod(
    slug: string,
    engagement: string,
    invoice: string,
    period: string | null,
  ) {
    const path = `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/vat-deduction-period`;
    return period
      ? tenantRequest<OfficeInvoiceDetail>(slug, "PUT", path, {
          body: { period },
          silent: true,
        })
      : tenantRequest<OfficeInvoiceDetail>(slug, "DELETE", path, {
          silent: true,
        });
  },
  /**
   * Faturayı beyan dışı bırakır; `null` beyana geri alır (#546). Dönem
   * kilitliyse kayıt değişmez, açılan değişiklik talebi döner.
   */
  setExclusion(
    slug: string,
    engagement: string,
    invoice: string,
    draft: ExclusionDraft | null,
  ) {
    return tenantRequest<OfficeInvoiceDetail | InvoiceExclusionHeld>(
      slug,
      draft ? "PUT" : "DELETE",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/exclusion`,
      draft ? { body: draft, silent: true } : { silent: true },
    );
  },
  /** Mükerrerin aslı olabilecek faturalar (#546). */
  duplicateCandidates(slug: string, engagement: string, invoice: string) {
    return tenantRequest<{ items: InvoiceDuplicateCandidate[] }>(
      slug,
      "GET",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/duplicate-candidates`,
      { silent: true },
    );
  },
  /**
   * Faturadan fiş (#669): dönemin fişi olmayan alış / satış faturaları
   * taslak fişe; satış belge ayında, alış KDV indirim ayında.
   */
  postPeriod(
    slug: string,
    engagement: string,
    period: string,
    documentClass?: InvoiceFilter["document_class"],
  ) {
    return tenantRequest<InvoicePostingBatch>(
      slug,
      "POST",
      `${eng(engagement)}/invoice-postings`,
      {
        body: documentClass
          ? { period, document_class: documentClass }
          : { period },
        silent: true,
      },
    );
  },
  /**
   * Tek faturanın fişi (#1167, çoklu fatura editörü): fişi varsa o döner
   * (`existing`), yoksa taslak fiş kurulur ya da nedeni (`refused`).
   * `rebuild`: var olan fiş onaylanmadıysa, aktarılmadıysa ve elle
   * değiştirilmediyse faturanın güncel hesaplarıyla yeniden kurulur.
   */
  postInvoice(
    slug: string,
    engagement: string,
    invoice: string,
    opts: { rebuild?: boolean } = {},
  ) {
    return tenantRequest<InvoicePostingResult>(
      slug,
      "POST",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/journal-draft`,
      { body: opts.rebuild ? { rebuild: true } : {}, silent: true },
    );
  },
  /** Faturanın fişi (yoksa `draft: null`). */
  invoiceDraft(slug: string, engagement: string, invoice: string) {
    return tenantRequest<{ draft: InvoicePostingResult["draft"] | null }>(
      slug,
      "GET",
      `${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/journal-draft`,
      { silent: true },
    );
  },
  /** The stored UBL-TR XML as text (not JSON, so not through tenantRequest). */
  async ubl(slug: string, engagement: string, invoice: string) {
    const base = apiConfig.baseUrl.replace(/\/$/, "");
    const response = await fetch(
      `${base}${eng(engagement)}/invoices/${encodeURIComponent(invoice)}/ubl`,
      {
        credentials: "include",
        headers: { Accept: "application/xml", [ORGANIZATION_HEADER]: slug },
      },
    );
    if (!response.ok) throw new Error(`UBL ${response.status}`);
    return response.text();
  },
  uploads(slug: string, engagement: string) {
    return tenantRequest<{ items: UBLUploadJob[] }>(
      slug,
      "GET",
      `${eng(engagement)}/ubl-uploads`,
      { query: { limit: 20 } },
    );
  },
  upload(slug: string, engagement: string, job: string) {
    return tenantRequest<UBLUploadJob>(
      slug,
      "GET",
      `${eng(engagement)}/ubl-uploads/${encodeURIComponent(job)}`,
    );
  },
  /** Multipart upload; the browser sets the boundary header itself. */
  async createUpload(slug: string, engagement: string, file: File) {
    const base = apiConfig.baseUrl.replace(/\/$/, "");
    const form = new FormData();
    form.append("file", file);
    const response = await fetch(`${base}${eng(engagement)}/ubl-uploads`, {
      method: "POST",
      credentials: "include",
      headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
      body: form,
    });
    const payload = await response.json().catch(() => undefined);
    return unwrap<UBLUploadJob>({ data: payload, response });
  },
};
