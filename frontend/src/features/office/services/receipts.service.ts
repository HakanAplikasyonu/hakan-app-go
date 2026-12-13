import { apiConfig } from "@/config/api";
import type { components } from "@/generated/api";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

import type { ReceiptRejection } from "../lib/reject-reason";
import { downloadFile as download, downloadPost } from "./download";

export type Expense = components["schemas"]["Expense"];
export type ExpensePage = components["schemas"]["EnvelopeExpensePage"]["data"];
export type ExpenseCategory = components["schemas"]["ExpenseCategory"];
export type Vehicle = components["schemas"]["Vehicle"];
export type VehicleInput = components["schemas"]["VehicleInput"];
export type ExpenseCategoryInput =
  components["schemas"]["ExpenseCategoryInput"];
export type ExpensePostingInput = components["schemas"]["ExpensePostingInput"];
export type ManualExpenseInput = components["schemas"]["ManualExpenseInput"];
export type ExpenseLucaExportInput =
  components["schemas"]["ExpenseLucaExportInput"];
export type RetailSale = components["schemas"]["RetailSale"];
export type RetailSalePage =
  components["schemas"]["EnvelopeRetailSalePage"]["data"];
export type RetailSaleInput = components["schemas"]["RetailSaleInput"];
export type ReceiptCapture = components["schemas"]["ReceiptCapture"];
export type ReceiptImportResult =
  components["schemas"]["EnvelopeReceiptImportResult"]["data"];
export type ZReportPartsSettings =
  components["schemas"]["ZReportPartsSettings"];
export type ReceiptAccountSettings =
  components["schemas"]["ReceiptAccountSettings"];
export type ReceiptAccountSettingsInput =
  components["schemas"]["ReceiptAccountSettingsInput"];
export type ReceiptBulkApproveSettings =
  components["schemas"]["ReceiptBulkApproveSettings"];
export type ReceiptBulkPreview = components["schemas"]["ReceiptBulkPreview"];
export type ReceiptBulkApproval = components["schemas"]["ReceiptBulkApproval"];
/** Toplu onayın belge türü: masraf ya da Z raporu (#780). */
export type BulkKind = "expense" | "retail_sale";

export const bulkSettingsKey = (slug: string) =>
  ["tenant", slug.toLowerCase(), "receipt-bulk-approve-settings"] as const;

/** At most this many photos make one Z report (the server's limit). */
export const MAX_Z_PARTS = 5;

/** Multipart field of parça N: `image`, then `image_2` … `image_5`. */
export const partField = (n: number) => (n === 1 ? "image" : `image_${n}`);

export const zPartsSettingsKey = (slug: string) =>
  ["tenant", slug.toLowerCase(), "z-report-parts-settings"] as const;

const eng = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}`;

const bulkPath = (kind: BulkKind) =>
  kind === "expense" ? "expenses" : "retail-sales";

const base = (slug: string, engagement: string) =>
  [
    "tenant",
    slug.toLowerCase(),
    "engagements",
    engagement.toLowerCase(),
  ] as const;

export const receiptKeys = {
  expenses: (slug: string, engagement: string) =>
    [...base(slug, engagement), "expenses"] as const,
  expense: (slug: string, engagement: string, expense: string) =>
    [...base(slug, engagement), "expenses", expense] as const,
  categories: (slug: string, engagement: string) =>
    [...base(slug, engagement), "expense-categories"] as const,
  accountSettings: (slug: string, engagement: string) =>
    [...base(slug, engagement), "receipt-account-settings"] as const,
  vehicles: (slug: string, engagement: string) =>
    [...base(slug, engagement), "vehicles"] as const,
  captures: (slug: string, engagement: string, status: string) =>
    [...base(slug, engagement), "receipts", status] as const,
  retail: (slug: string, engagement: string) =>
    [...base(slug, engagement), "retail-sales"] as const,
  retailSale: (slug: string, engagement: string, sale: string) =>
    [...base(slug, engagement), "retail-sales", sale] as const,
  bulk: (slug: string, engagement: string, kind: BulkKind, period: string) =>
    [...base(slug, engagement), "bulk-approve", kind, period] as const,
};

export type ExpenseQuery = {
  period?: string;
  status?: string;
  category?: string;
  q?: string;
  limit: number;
  offset: number;
};

export type RetailQuery = {
  period?: string;
  status?: string;
  okc?: string;
  limit: number;
  offset: number;
};

/** Multipart upload; the browser sets the boundary header itself. */
async function upload(slug: string, path: string, file: File) {
  const root = apiConfig.baseUrl.replace(/\/$/, "");
  const form = new FormData();
  form.append("file", file);
  const response = await fetch(`${root}${path}`, {
    method: "POST",
    credentials: "include",
    headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
    body: form,
  });
  const payload = await response.json().catch(() => undefined);
  return unwrap<ReceiptImportResult>({ data: payload, response });
}

/**
 * Masraflar, masraf kategorileri ve Z raporları (#384): ofis panelinde
 * mükellef bazında liste, kategori / hesap seçimi, onay (yevmiye taslağı),
 * Excel içe / dışa aktarma.
 */
export const receiptsService = {
  expenses(slug: string, engagement: string, q: ExpenseQuery) {
    return tenantRequest<ExpensePage>(
      slug,
      "GET",
      `${eng(engagement)}/expenses`,
      { query: q },
    );
  },
  /** Elle masraf (#780): KDV oran kırılımıyla. */
  createExpense(slug: string, engagement: string, input: ManualExpenseInput) {
    return tenantRequest<Expense>(slug, "POST", `${eng(engagement)}/expenses`, {
      body: input,
    });
  },
  expense(slug: string, engagement: string, expense: string) {
    return tenantRequest<Expense>(
      slug,
      "GET",
      `${eng(engagement)}/expenses/${encodeURIComponent(expense)}`,
    );
  },
  setPosting(
    slug: string,
    engagement: string,
    expense: string,
    input: ExpensePostingInput,
  ) {
    return tenantRequest<Expense>(
      slug,
      "PATCH",
      `${eng(engagement)}/expenses/${encodeURIComponent(expense)}`,
      {
        body: input,
        silent: true,
      },
    );
  },
  decideExpense(
    slug: string,
    engagement: string,
    expense: string,
    approve: boolean,
    reason?: ReceiptRejection,
  ) {
    return tenantRequest<Expense>(
      slug,
      "POST",
      `${eng(engagement)}/expenses/${encodeURIComponent(expense)}/${approve ? "approve" : "reject"}`,
      { silent: true, ...(!approve && reason ? { body: reason } : {}) },
    );
  },
  /** Fiş yüklemeleri (#568: okunamayanlar `status=failed`). */
  captures(slug: string, engagement: string, status: string) {
    return tenantRequest<{ items: ReceiptCapture[]; total: number }>(
      slug,
      "GET",
      `${eng(engagement)}/receipts`,
      { query: { status, limit: 20 }, silent: true },
    );
  },
  /**
   * Ayın okunamayan yüklemeleri (#1167 ay ekranı): taslağı olmadığı için
   * masraf listesinde yoktur; yükleme ayına göre süzülür.
   */
  failedCaptures(
    slug: string,
    engagement: string,
    q: { period: string; limit: number; offset: number },
  ) {
    return tenantRequest<{ items: ReceiptCapture[]; total: number }>(
      slug,
      "GET",
      `${eng(engagement)}/receipts`,
      { query: { status: "failed", ...q }, silent: true },
    );
  },
  /** Okunamayan fotoğrafı kapatır (taslağı yoktur, #568). */
  closeCapture(
    slug: string,
    engagement: string,
    capture: string,
    reason?: ReceiptRejection,
  ) {
    return tenantRequest<ReceiptCapture>(
      slug,
      "POST",
      `${eng(engagement)}/receipts/${encodeURIComponent(capture)}/reject`,
      { silent: true, ...(reason ? { body: reason } : {}) },
    );
  },
  /**
   * Parçalı Z raporu (Oğuz'un demo geri bildirimi): uzun Z raporunun
   * fotoğrafları sırasıyla parça 1, 2, 3 … olarak tek yüklemede gider;
   * sunucu tek Z raporu çıkarır.
   */
  async uploadZReportParts(slug: string, engagement: string, files: File[]) {
    const root = apiConfig.baseUrl.replace(/\/$/, "");
    const form = new FormData();
    for (const [i, f] of files.slice(0, MAX_Z_PARTS).entries())
      form.append(partField(i + 1), f, f.name);
    form.append("kind", "z_report");
    const response = await fetch(`${root}${eng(engagement)}/receipts`, {
      method: "POST",
      credentials: "include",
      headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
      body: form,
    });
    const payload = await response.json().catch(() => undefined);
    return unwrap<ReceiptCapture>({ data: payload, response });
  },
  /** Toplu onay ofis ayarı (#780): açık/kapalı ve okuma güveni eşiği. */
  bulkSettings(slug: string) {
    return tenantRequest<ReceiptBulkApproveSettings>(
      slug,
      "GET",
      "/v1/tenant/receipt-bulk-approve-settings",
      { silent: true },
    );
  },
  saveBulkSettings(
    slug: string,
    input: { enabled?: boolean; confidence_threshold?: string },
  ) {
    return tenantRequest<ReceiptBulkApproveSettings>(
      slug,
      "PUT",
      "/v1/tenant/receipt-bulk-approve-settings",
      { body: input },
    );
  },
  /** "Temiz olanları toplu onayla" önizlemesi: hiçbir şeyi değiştirmez. */
  bulkPreview(
    slug: string,
    engagement: string,
    kind: BulkKind,
    period: string,
  ) {
    return tenantRequest<ReceiptBulkPreview>(
      slug,
      "GET",
      `${eng(engagement)}/${bulkPath(kind)}/bulk-approve`,
      { query: { period }, silent: true },
    );
  },
  /** Önizlemedeki temiz belgeleri tek işlemde onaylar (ya hepsi ya hiçbiri). */
  bulkApprove(
    slug: string,
    engagement: string,
    kind: BulkKind,
    period: string,
    documents: string[],
  ) {
    return tenantRequest<ReceiptBulkApproval>(
      slug,
      "POST",
      `${eng(engagement)}/${bulkPath(kind)}/bulk-approve`,
      { body: { period, documents }, silent: true },
    );
  },
  bulkApprovals(
    slug: string,
    engagement: string,
    kind: BulkKind,
    period: string,
  ) {
    return tenantRequest<{ items: ReceiptBulkApproval[] }>(
      slug,
      "GET",
      `${eng(engagement)}/receipt-bulk-approvals`,
      { query: { kind, period }, silent: true },
    );
  },
  /** Toplu onayı gerekçeyle geri alır (yevmiye onayı geri alma deseni). */
  undoBulkApproval(
    slug: string,
    engagement: string,
    approval: string,
    reason: string,
  ) {
    return tenantRequest<ReceiptBulkApproval>(
      slug,
      "POST",
      `${eng(engagement)}/receipt-bulk-approvals/${encodeURIComponent(approval)}/undo`,
      { body: { reason }, silent: true },
    );
  },
  /** Parçalı Z raporu ofis ayarı; varsayılan açık. */
  partsSettings(slug: string) {
    return tenantRequest<ZReportPartsSettings>(
      slug,
      "GET",
      "/v1/tenant/z-report-parts-settings",
      { silent: true },
    );
  },
  savePartsSettings(slug: string, enabled: boolean) {
    return tenantRequest<ZReportPartsSettings>(
      slug,
      "PUT",
      "/v1/tenant/z-report-parts-settings",
      { body: { enabled } },
    );
  },
  /** Fiş fotoğrafı ya da PDF'i (#780); bulunamazsa null. */
  async captureImage(
    slug: string,
    engagement: string,
    capture: string,
  ): Promise<{ url: string; pdf: boolean } | null> {
    const root = apiConfig.baseUrl.replace(/\/$/, "");
    const response = await fetch(
      `${root}${eng(engagement)}/receipts/${encodeURIComponent(capture)}/image`,
      { credentials: "include", headers: { [ORGANIZATION_HEADER]: slug } },
    );
    if (!response.ok) return null;
    const blob = await response.blob();
    return {
      url: URL.createObjectURL(blob),
      pdf: blob.type === "application/pdf",
    };
  },
  categories(slug: string, engagement: string) {
    return tenantRequest<{ items: ExpenseCategory[] }>(
      slug,
      "GET",
      `${eng(engagement)}/expense-categories`,
    );
  },
  saveCategory(
    slug: string,
    engagement: string | null,
    input: ExpenseCategoryInput,
  ) {
    const path = engagement
      ? `${eng(engagement)}/expense-categories`
      : "/v1/tenant/expense-categories";
    return tenantRequest<ExpenseCategory>(slug, "PUT", path, {
      body: input,
      silent: true,
    });
  },
  /** Mükellef fiş hesap ayarları (#1167). */
  accountSettings(slug: string, engagement: string) {
    return tenantRequest<ReceiptAccountSettings>(
      slug,
      "GET",
      `${eng(engagement)}/receipt-account-settings`,
    );
  },
  saveAccountSettings(
    slug: string,
    engagement: string,
    input: ReceiptAccountSettingsInput,
  ) {
    return tenantRequest<ReceiptAccountSettings>(
      slug,
      "PUT",
      `${eng(engagement)}/receipt-account-settings`,
      { body: input, silent: true },
    );
  },
  deleteCategory(slug: string, engagement: string | null, category: string) {
    const path = engagement
      ? `${eng(engagement)}/expense-categories/${encodeURIComponent(category)}`
      : `/v1/tenant/expense-categories/${encodeURIComponent(category)}`;
    return tenantRequest<void>(slug, "DELETE", path, { silent: true });
  },
  vehicles(slug: string, engagement: string) {
    return tenantRequest<{ items: Vehicle[] }>(
      slug,
      "GET",
      `${eng(engagement)}/vehicles`,
    );
  },
  addVehicle(slug: string, engagement: string, input: VehicleInput) {
    return tenantRequest<Vehicle>(slug, "POST", `${eng(engagement)}/vehicles`, {
      body: input,
      silent: true,
    });
  },
  setPassengerCar(
    slug: string,
    engagement: string,
    vehicle: string,
    passengerCar: boolean,
  ) {
    return tenantRequest<Vehicle>(
      slug,
      "PATCH",
      `${eng(engagement)}/vehicles/${encodeURIComponent(vehicle)}`,
      { body: { passenger_car: passengerCar }, silent: true },
    );
  },
  deleteVehicle(slug: string, engagement: string, vehicle: string) {
    return tenantRequest<void>(
      slug,
      "DELETE",
      `${eng(engagement)}/vehicles/${encodeURIComponent(vehicle)}`,
      { silent: true },
    );
  },
  exportExpenses(
    slug: string,
    engagement: string,
    q: Omit<ExpenseQuery, "limit" | "offset">,
  ) {
    return download(
      slug,
      `${eng(engagement)}/expenses/export`,
      q,
      "masraflar.xlsx",
    );
  },
  /**
   * Dönemin masrafları Luca fiş dosyası olarak (#780): .xlsx ya da .zip.
   * Daha önce aktarılan masraf, includeExported olmadıkça dosyaya girmez.
   */
  exportExpensesLuca(
    slug: string,
    engagement: string,
    input: ExpenseLucaExportInput,
  ) {
    return downloadPost(
      slug,
      `${eng(engagement)}/expenses/luca`,
      input,
      `masraf_luca_fis_${input.period}.xlsx`,
    );
  },
  importExpenses(slug: string, engagement: string, file: File) {
    return upload(slug, `${eng(engagement)}/expenses/import`, file);
  },
  retailSales(slug: string, engagement: string, q: RetailQuery) {
    return tenantRequest<RetailSalePage>(
      slug,
      "GET",
      `${eng(engagement)}/retail-sales`,
      { query: q },
    );
  },
  retailSale(slug: string, engagement: string, sale: string) {
    return tenantRequest<RetailSale>(
      slug,
      "GET",
      `${eng(engagement)}/retail-sales/${encodeURIComponent(sale)}`,
    );
  },
  updateRetailSale(
    slug: string,
    engagement: string,
    sale: string,
    input: RetailSaleInput,
  ) {
    return tenantRequest<RetailSale>(
      slug,
      "PATCH",
      `${eng(engagement)}/retail-sales/${encodeURIComponent(sale)}`,
      {
        body: input,
        silent: true,
      },
    );
  },
  decideRetailSale(
    slug: string,
    engagement: string,
    sale: string,
    approve: boolean,
    reason?: ReceiptRejection,
  ) {
    return tenantRequest<RetailSale>(
      slug,
      "POST",
      `${eng(engagement)}/retail-sales/${encodeURIComponent(sale)}/${approve ? "approve" : "reject"}`,
      { silent: true, ...(!approve && reason ? { body: reason } : {}) },
    );
  },
  runContinuity(slug: string, engagement: string) {
    return tenantRequest<{ reports_with_findings: number }>(
      slug,
      "POST",
      `${eng(engagement)}/retail-sales/continuity`,
      { silent: true },
    );
  },
  exportRetailSales(
    slug: string,
    engagement: string,
    q: Omit<RetailQuery, "limit" | "offset">,
  ) {
    return download(
      slug,
      `${eng(engagement)}/retail-sales/export`,
      q,
      "z-raporlari.xlsx",
    );
  },
  importRetailSales(slug: string, engagement: string, file: File) {
    return upload(slug, `${eng(engagement)}/retail-sales/import`, file);
  },
};
