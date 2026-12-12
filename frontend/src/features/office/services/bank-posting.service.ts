import { apiConfig } from "@/config/api";
import type { components } from "@/generated/api";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

export type BankPosting = components["schemas"]["BankPosting"];
export type BankPostingSummary = components["schemas"]["BankPostingSummary"];
export type BankPostingPage =
  components["schemas"]["EnvelopeBankPostingPage"]["data"];
export type BankPostingRun =
  components["schemas"]["EnvelopeBankPostingRun"]["data"];
export type BankPostingApproval =
  components["schemas"]["EnvelopeBankPostingApproval"]["data"];
export type BankPostingDrafts =
  components["schemas"]["EnvelopeBankPostingDrafts"]["data"];
export type BankLedgerAccount = components["schemas"]["BankLedgerAccount"];
export type BankAlias = components["schemas"]["BankCounterpartyAlias"];
export type BankAliasInput =
  components["schemas"]["BankCounterpartyAliasInput"];
export type BankAliasCandidate =
  components["schemas"]["BankCounterpartyAliasCandidate"];
export type BankStatementReport = components["schemas"]["BankStatementReport"];
export type BankStatementAnalysis =
  components["schemas"]["BankStatementAnalysis"];
export type BankStatementPhotoReview =
  components["schemas"]["BankStatementPhotoReview"];
/** WhatsApp'tan gelip kontrol bekleyen ekstre (#1167). */
export type BankStatementReviewItem =
  components["schemas"]["BankStatementReviewItem"];
export type BankStatementPreviewRow =
  components["schemas"]["BankStatementPreviewRow"];
/** Tablo önizlemesinde müşavirin kararları (içe aktarmaya gider). */
export type BankStatementOverrides = {
  columns: { header: string; field: BankStatementField | "" }[];
  skip_rows?: number[];
  edits?: { row: number; column: number; value: string }[];
};
export type BankStatementField = components["schemas"]["BankStatementField"];
export type BankStatementTemplate =
  components["schemas"]["BankStatementTemplate"];
export type BankStatementTemplateInput =
  components["schemas"]["BankStatementTemplateInput"];
export type PostingStatus = BankPosting["status"];
export type CashBox = components["schemas"]["CashBox"];
export type CashBoxInput = components["schemas"]["CreateCashBoxRequest"];
export type CashBoxPatch = components["schemas"]["UpdateCashBoxRequest"];
export type BankAccountCard = components["schemas"]["BankAccountCard"];

const eng = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}`;

async function upload<T>(
  slug: string,
  path: string,
  file: File | File[],
  fields: Record<string, string> = {},
): Promise<T> {
  const base = apiConfig.baseUrl.replace(/\/$/, "");
  const form = new FormData();
  for (const f of Array.isArray(file) ? file : [file])
    form.append("file", f, f.name);
  for (const [k, v] of Object.entries(fields)) form.append(k, v);
  const response = await fetch(`${base}${path}`, {
    method: "POST",
    credentials: "include",
    headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
    body: form,
  });
  const payload = await response.json().catch(() => undefined);
  // Şablon akışı hatayı kendisi gösterir (STATEMENT_LAYOUT_UNKNOWN → analiz).
  return unwrap<T>({ data: payload, response }, { silent: true });
}

/**
 * Banka hareketi → mizan hesabı eşleştirme (#383): öneriler, onay, fiş
 * taslağı, karşı taraf takma adları ve ekstre şablonları.
 */
export const bankPostingService = {
  list(
    slug: string,
    engagement: string,
    q: {
      period?: string;
      status?: PostingStatus;
      limit: number;
      offset: number;
    },
  ) {
    return tenantRequest<BankPostingPage>(
      slug,
      "GET",
      `${eng(engagement)}/bank-postings`,
      { query: q },
    );
  },
  suggest(slug: string, engagement: string, period: string) {
    return tenantRequest<BankPostingRun>(
      slug,
      "POST",
      `${eng(engagement)}/bank-postings/suggest`,
      { body: { period } },
    );
  },
  approve(slug: string, engagement: string, transactionUuids: string[]) {
    return tenantRequest<BankPostingApproval>(
      slug,
      "POST",
      `${eng(engagement)}/bank-postings/approve`,
      { body: { transaction_uuids: transactionUuids } },
    );
  },
  setAccount(
    slug: string,
    engagement: string,
    transaction: string,
    accountCode: string,
    accountName: string,
  ) {
    return tenantRequest<void>(
      slug,
      "PUT",
      `${eng(engagement)}/bank-postings/${encodeURIComponent(transaction)}`,
      { body: { account_code: accountCode, account_name: accountName } },
    );
  },
  drafts(slug: string, engagement: string, period?: string) {
    return tenantRequest<BankPostingDrafts>(
      slug,
      "POST",
      `${eng(engagement)}/bank-postings/drafts`,
      { body: period ? { period } : {} },
    );
  },
  ledgerAccounts(slug: string, engagement: string) {
    return tenantRequest<{ items: BankLedgerAccount[] }>(
      slug,
      "GET",
      `${eng(engagement)}/bank-ledger-accounts`,
    );
  },
  setLedgerAccount(
    slug: string,
    engagement: string,
    cashBox: string,
    accountCode: string,
  ) {
    return tenantRequest<void>(
      slug,
      "PUT",
      `${eng(engagement)}/bank-ledger-accounts/${encodeURIComponent(cashBox)}`,
      { body: { account_code: accountCode } },
    );
  },
  aliases(slug: string, engagement: string) {
    return tenantRequest<{ items: BankAlias[] }>(
      slug,
      "GET",
      `${eng(engagement)}/bank-counterparty-aliases`,
    );
  },
  aliasCandidates(slug: string, engagement: string) {
    return tenantRequest<{ items: BankAliasCandidate[] }>(
      slug,
      "GET",
      `${eng(engagement)}/bank-counterparty-aliases/candidates`,
    );
  },
  /** Mükellefin banka hesapları ve kasaları (#144, #780). */
  cashBoxes(slug: string, engagement: string) {
    return tenantRequest<{ items: CashBox[] }>(
      slug,
      "GET",
      `${eng(engagement)}/cash-boxes`,
    );
  },
  /** Hesap kartları (#53 denetim): yılın ayları, kapanış, bakiye kontrolü. */
  accountCards(slug: string, engagement: string, year: string) {
    return tenantRequest<{ year: string; items: BankAccountCard[] }>(
      slug,
      "GET",
      `${eng(engagement)}/bank-account-cards`,
      { query: { year } },
    );
  },
  createCashBox(slug: string, engagement: string, body: CashBoxInput) {
    return tenantRequest<CashBox>(
      slug,
      "POST",
      `${eng(engagement)}/cash-boxes`,
      { body, silent: true },
    );
  },
  updateCashBox(
    slug: string,
    engagement: string,
    id: string,
    body: CashBoxPatch,
  ) {
    return tenantRequest<CashBox>(
      slug,
      "PATCH",
      `${eng(engagement)}/cash-boxes/${encodeURIComponent(id)}`,
      { body, silent: true },
    );
  },
  createAlias(slug: string, engagement: string, body: BankAliasInput) {
    return tenantRequest<BankAlias>(
      slug,
      "POST",
      `${eng(engagement)}/bank-counterparty-aliases`,
      { body },
    );
  },
  promoteAlias(slug: string, engagement: string, alias: string) {
    return tenantRequest<BankAlias>(
      slug,
      "POST",
      `${eng(engagement)}/bank-counterparty-aliases/${encodeURIComponent(alias)}/promote`,
    );
  },
  deleteAlias(slug: string, engagement: string, alias: string) {
    return tenantRequest<void>(
      slug,
      "DELETE",
      `${eng(engagement)}/bank-counterparty-aliases/${encodeURIComponent(alias)}`,
    );
  },
  /**
   * Ekstreyi içe aktarır. overrides: tablo önizlemesindeki kararlar (kolon
   * eşlemesi, dışarıda bırakılan satırlar, düzeltilen hücreler).
   */
  importStatement(
    slug: string,
    engagement: string,
    file: File,
    overrides?: BankStatementOverrides,
    preview = false,
    /** Dosya hesap taşımıyorsa müşavirin seçtiği hesap (#780). */
    cashBox?: string,
    /**
     * Taranmış PDF doğrudan okunmaz; SCANNED_PDF_REVIEW döner ve sayfalar
     * kontrol penceresinde okunur (#1167).
     */
    reviewScanned = false,
    /**
     * Kontrol bekleyen ekstre (#1167): kaydedilince listeden düşer.
     */
    reviewUuid?: string,
  ) {
    const fields: Record<string, string> = {};
    if (overrides) fields.overrides = JSON.stringify(overrides);
    if (cashBox) fields.cash_box_uuid = cashBox;
    if (reviewScanned) fields.review_scanned = "true";
    if (reviewUuid) fields.review_uuid = reviewUuid;
    return upload<BankStatementReport>(
      slug,
      `${eng(engagement)}/bank-statements${preview ? "?preview=true" : ""}`,
      file,
      fields,
    );
  },
  /**
   * Ekstrenin fotoğraflarını (sayfa sırasıyla) ya da taranmış PDF'ini okur
   * (#1167); hiçbir şey yazılmaz. Sayfalar, özet ve bakiyenin bozulduğu
   * satır döner.
   */
  readStatementPhotos(slug: string, engagement: string, files: File[]) {
    return upload<BankStatementPhotoReview>(
      slug,
      `${eng(engagement)}/bank-statements/photo-read`,
      files,
    );
  },
  /**
   * WhatsApp'tan gelip kontrol bekleyen ekstreler (#1167): bakiyesi
   * tutmayan, bakiyesi olmayan ya da hesabı bulunamayan; hiçbir hareketi
   * aktarılmamış. Her biri okunan sayfalarla ve denetimle gelir.
   */
  async statementReviews(slug: string, engagement: string) {
    const r = await tenantRequest<{
      items: BankStatementReviewItem[];
      total: number;
    }>(slug, "GET", `${eng(engagement)}/bank-statements/reviews`);
    return r.items ?? [];
  },
  /**
   * Okunamayan ekstre fotoğrafının saklanan dosyası (#1167): panelde
   * yeniden okunur. Bulunamazsa null.
   */
  async statementReviewFile(slug: string, engagement: string, id: string) {
    const root = apiConfig.baseUrl.replace(/\/$/, "");
    const response = await fetch(
      `${root}${eng(engagement)}/bank-statements/reviews/${encodeURIComponent(id)}/file`,
      { credentials: "include", headers: { [ORGANIZATION_HEADER]: slug } },
    );
    if (!response.ok) return null;
    const blob = await response.blob();
    const ext = blob.type === "application/pdf" ? "pdf" : "jpg";
    return new File([blob], `ekstre.${ext}`, { type: blob.type });
  },
  /** Kontrol bekleyen ekstreyi listeden kaldırır (hiçbir şey aktarılmaz). */
  dismissStatementReview(slug: string, engagement: string, id: string) {
    return tenantRequest<void>(
      slug,
      "POST",
      `${eng(engagement)}/bank-statements/reviews/${encodeURIComponent(id)}/dismiss`,
    );
  },
  /** Düzeltilen sayfaları fotoğrafları yeniden okumadan denetler. */
  recheckStatementPhotos(
    slug: string,
    engagement: string,
    pages: string[][][],
  ) {
    return upload<BankStatementPhotoReview>(
      slug,
      `${eng(engagement)}/bank-statements/photo-read`,
      [],
      { pages: JSON.stringify(pages) },
    );
  },
  /**
   * Bir yüklemeyi geri alır (#31 denetim): o dosyanın getirdiği hareketler
   * silinir; başka kanaldan da gelen hareket kalır. Kilitli dönemin
   * hareketi varsa 409 PERIOD_LOCKED.
   */
  undoImport(slug: string, engagement: string, importId: string) {
    return tenantRequest<{ import_id: string; deleted: number }>(
      slug,
      "DELETE",
      `${eng(engagement)}/bank-statements/${encodeURIComponent(importId)}`,
      { silent: true },
    );
  },
  analyzeStatement(slug: string, file: File) {
    return upload<BankStatementAnalysis>(
      slug,
      "/v1/tenant/bank-statement-templates/analyze",
      file,
    );
  },
  saveTemplate(slug: string, body: BankStatementTemplateInput) {
    return tenantRequest<BankStatementTemplate>(
      slug,
      "POST",
      "/v1/tenant/bank-statement-templates",
      { body },
    );
  },
};
