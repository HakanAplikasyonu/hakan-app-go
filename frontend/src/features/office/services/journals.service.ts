import { apiConfig } from "@/config/api";
import type { components } from "@/generated/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

export type JournalDraft = components["schemas"]["JournalDraft"];
export type JournalDraftPage = components["schemas"]["JournalDraftPage"];
export type JournalDraftDetail = components["schemas"]["JournalDraftDetail"];
export type JournalDraftInput = components["schemas"]["JournalDraftInput"];
export type JournalDraftIssue = components["schemas"]["JournalDraftIssue"];
export type JournalExport = components["schemas"]["JournalExport"];
export type JournalExportSummary =
  components["schemas"]["JournalExportSummary"];
export type JournalExportInput = components["schemas"]["JournalExportInput"];
export type ExportDriver = components["schemas"]["ExportDriver"];
export type JournalTransfer = components["schemas"]["JournalTransfer"];
export type JournalTransferPage = components["schemas"]["JournalTransferPage"];
export type JournalTransferStatus =
  components["schemas"]["JournalTransferStatus"];
export type JournalExportCheck = components["schemas"]["JournalExportCheck"];
export type OfficeJournalTransfer =
  components["schemas"]["OfficeJournalTransfer"];
export type OfficeJournalTransferPage =
  components["schemas"]["OfficeJournalTransferPage"];
export type PendingJournalTransfer =
  components["schemas"]["PendingJournalTransfer"];
/** Ayın fişleri mükellef ve tür başına (#1167 Aktarımlar). */
export type MonthJournalKind = components["schemas"]["MonthJournalKind"];
export type MonthJournalKindList =
  components["schemas"]["MonthJournalKindList"];
export type PendingJournalTransferPage =
  components["schemas"]["PendingJournalTransferPage"];
export type JournalExportDocument =
  components["schemas"]["JournalExportDocument"];
export type JournalExportSettings =
  components["schemas"]["JournalExportSettings"];
export type OfficeJournalExportSettings =
  components["schemas"]["OfficeJournalExportSettings"];
export type ExportIssue = components["schemas"]["ExportIssue"];
export type LucaInvoiceGroups = components["schemas"]["LucaInvoiceGroups"];
export type LucaInvoiceGroup = components["schemas"]["LucaInvoiceGroup"];
export type JournalPreviewPage = components["schemas"]["JournalPreview"];
export type JournalLineRef = components["schemas"]["JournalLineRef"];
export type JournalPreviewSheet = components["schemas"]["JournalPreviewSheet"];
export type JournalLineAccountsResult =
  components["schemas"]["JournalLineAccountsResult"];
export type JournalAccountChange =
  components["schemas"]["JournalAccountChange"];
export type JournalAccountChangeLine =
  components["schemas"]["JournalAccountChangeLine"];
export type JournalAccountChangeInput =
  components["schemas"]["JournalAccountChangeInput"];
export type InvoiceEntryRebuild = components["schemas"]["InvoiceEntryRebuild"];
export type InvoiceEntryRebuildItem =
  components["schemas"]["InvoiceEntryRebuildItem"];

/** Integrators Luca can fetch e-invoices from itself (#466). */
export const LUCA_INTEGRATORS = ["isnet", "turmob", "gib"] as const;
export type LucaIntegrator = (typeof LUCA_INTEGRATORS)[number];

/** Programs whose exports the desktop agent can hand to the program (#391). */
export const TRANSFER_DRIVERS = new Set(["luca", "zirve"]);

const eng = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}`;

const base = (slug: string, engagement: string) =>
  [
    "tenant",
    slug.toLowerCase(),
    "engagements",
    engagement.toLowerCase(),
  ] as const;

export const journalKeys = {
  drivers: (slug: string) =>
    ["tenant", slug.toLowerCase(), "export-drivers"] as const,
  all: (slug: string, engagement: string) =>
    [...base(slug, engagement), "journals"] as const,
  drafts: (slug: string, engagement: string, period: string) =>
    [...base(slug, engagement), "journals", "drafts", period] as const,
  draft: (slug: string, engagement: string, draft: string) =>
    [...base(slug, engagement), "journals", "draft", draft] as const,
  /** Luca önizleme of a period (under "journals": every fix refreshes it). */
  preview: (slug: string, engagement: string, period: string) =>
    [...base(slug, engagement), "journals", "preview", period] as const,
  /** Hesap kodu değişiklik önerileri (#1154), under "journals". */
  accountChanges: (slug: string, engagement: string, period: string) =>
    [...base(slug, engagement), "journals", "account-changes", period] as const,
  /** Excel görünümü of a period (under "journals": every fix refreshes it). */
  sheet: (slug: string, engagement: string, period: string, kind: string) =>
    [...base(slug, engagement), "journals", "sheet", period, kind] as const,
  exports: (slug: string, engagement: string) =>
    [...base(slug, engagement), "journals", "exports"] as const,
  transfers: (slug: string, engagement: string) =>
    [...base(slug, engagement), "journals", "transfers"] as const,
  documents: (slug: string, engagement: string, q: string, batch: string) =>
    [...base(slug, engagement), "journals", "documents", q, batch] as const,
  settings: (slug: string, engagement: string) =>
    [...base(slug, engagement), "journals", "settings"] as const,
  /** Aylık toplu fiş önizlemesi (#1167). */
  invoiceGroups: (slug: string, engagement: string, period: string) =>
    [...base(slug, engagement), "journals", "invoice-groups", period] as const,
  officeSettings: (slug: string) =>
    ["tenant", slug.toLowerCase(), "journal-export-settings"] as const,
  /** Ofis geneli aktarım görünümü (#574). */
  officeTransfers: (slug: string) =>
    ["tenant", slug.toLowerCase(), "journal-transfers"] as const,
  officePending: (slug: string) =>
    ["tenant", slug.toLowerCase(), "journal-transfers", "pending"] as const,
  officeMonthKinds: (slug: string, period: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "journal-transfers",
      "kinds",
      period,
    ] as const,
};

/**
 * Journal drafts (yevmiye taslağı) and their export to accounting programs
 * (issue #143): create, approve, export to Luca / Zirve / Excel, download,
 * reverse.
 */
export const journalService = {
  drivers(slug: string) {
    return tenantRequest<{ items: ExportDriver[] }>(
      slug,
      "GET",
      "/v1/tenant/export-drivers",
    );
  },
  drafts(slug: string, engagement: string, period: string) {
    return tenantRequest<JournalDraftPage>(
      slug,
      "GET",
      `${eng(engagement)}/journal-drafts`,
      { query: { period: period || undefined, limit: 200 } },
    );
  },
  /**
   * Luca önizleme: the period's vouchers in Luca's columns with their
   * issues and the cari list; a page holds at most 500 vouchers.
   */
  preview(slug: string, engagement: string, period: string, offset = 0) {
    return tenantRequest<JournalPreviewPage>(
      slug,
      "GET",
      `${eng(engagement)}/journal-preview`,
      { query: { period, limit: 500, offset } },
    );
  },
  /**
   * Excel görünümü: the sheet the Luca driver writes for the period's open
   * vouchers (every row with its draft line and checks).
   */
  sheet(slug: string, engagement: string, period: string, kind: string) {
    return tenantRequest<JournalPreviewSheet>(
      slug,
      "GET",
      `${eng(engagement)}/journal-preview/sheet`,
      { query: { period, kind: kind || undefined } },
    );
  },
  /**
   * Downloads the Luca fiş Excel of the Excel view: the driver's own file
   * of the same sheet. Nothing is recorded and nothing goes to Luca.
   */
  async downloadSheet(
    slug: string,
    engagement: string,
    period: string,
    kind: string,
    name: string,
  ) {
    const apiBase = apiConfig.baseUrl.replace(/\/$/, "");
    const q = new URLSearchParams({ period, name });
    if (kind) q.set("kind", kind);
    const response = await fetch(
      `${apiBase}${eng(engagement)}/journal-preview/sheet/file?${q}`,
      { credentials: "include", headers: { [ORGANIZATION_HEADER]: slug } },
    );
    if (!response.ok) throw new Error(`download ${response.status}`);
    saveBlob(await response.blob(), name);
  },
  /** A draft line's description (Excel görünümü: Detay Açıklama). */
  setLineDescription(
    slug: string,
    engagement: string,
    draft: string,
    line: number,
    description: string,
  ) {
    return tenantRequest<JournalDraftDetail>(
      slug,
      "PATCH",
      `${eng(engagement)}/journal-drafts/${encodeURIComponent(draft)}/lines/${line}`,
      { body: { description }, silent: true },
    );
  },
  /** One account code for many draft lines ("aynı türdeki satırlar"). */
  setLineAccounts(
    slug: string,
    engagement: string,
    lines: JournalLineRef[],
    account: string,
    silent = false,
  ) {
    return tenantRequest<JournalLineAccountsResult>(
      slug,
      "POST",
      `${eng(engagement)}/journal-drafts/line-accounts`,
      { body: { account, lines }, silent },
    );
  },
  /** The taxpayer's latest account change proposals (#1154). */
  accountChanges(slug: string, engagement: string, period: string) {
    return tenantRequest<{ items: JournalAccountChange[] }>(
      slug,
      "GET",
      `${eng(engagement)}/journal-account-changes`,
      { query: { period: period || undefined } },
    );
  },
  /**
   * Proposes an account code change for the draft lines matching a filter:
   * records it with each line before and after; nothing changes yet.
   */
  proposeAccountChange(
    slug: string,
    engagement: string,
    input: JournalAccountChangeInput,
  ) {
    return tenantRequest<JournalAccountChange>(
      slug,
      "POST",
      `${eng(engagement)}/journal-account-changes`,
      { body: input, silent: true },
    );
  },
  /** Applies a proposal in one go (only draft lines change). */
  applyAccountChange(slug: string, engagement: string, change: string) {
    return tenantRequest<JournalAccountChange>(
      slug,
      "POST",
      `${eng(engagement)}/journal-account-changes/${encodeURIComponent(change)}/apply`,
      { silent: true },
    );
  },
  /** One proposal with its lines (and the sentence it came from). */
  accountChange(slug: string, engagement: string, change: string) {
    return tenantRequest<JournalAccountChange>(
      slug,
      "GET",
      `${eng(engagement)}/journal-account-changes/${encodeURIComponent(change)}`,
      { silent: true },
    );
  },
  /** Undoes the taxpayer's latest applied change. */
  undoAccountChange(slug: string, engagement: string, change: string) {
    return tenantRequest<JournalAccountChange>(
      slug,
      "POST",
      `${eng(engagement)}/journal-account-changes/${encodeURIComponent(change)}/undo`,
      { silent: true },
    );
  },
  draft(slug: string, engagement: string, draft: string) {
    return tenantRequest<JournalDraftDetail>(
      slug,
      "GET",
      `${eng(engagement)}/journal-drafts/${encodeURIComponent(draft)}`,
    );
  },
  create(slug: string, engagement: string, input: JournalDraftInput) {
    return tenantRequest<JournalDraft>(
      slug,
      "POST",
      `${eng(engagement)}/journal-drafts`,
      { body: input },
    );
  },
  /**
   * Eksik belgeli fiş yalnız `confirm` ile onaylanır; yoksa 409
   * JOURNAL_NEEDS_CONFIRMATION (#669). Mükerrer fiş engellidir (409
   * JOURNAL_DUPLICATE); yalnız `sendDuplicate` ve gerekçeyle geçer (#710).
   */
  approve(
    slug: string,
    engagement: string,
    draft: string,
    opts?: {
      confirm?: boolean;
      note?: string;
      sendDuplicate?: boolean;
      reason?: string;
    },
  ) {
    const body: Record<string, unknown> = {};
    if (opts?.confirm) {
      body.confirm_warnings = true;
      if (opts.note) body.note = opts.note;
    }
    if (opts?.sendDuplicate) {
      body.send_duplicate = true;
      body.reason = opts.reason ?? "";
    }
    return tenantRequest<JournalDraftDetail>(
      slug,
      "POST",
      `${eng(engagement)}/journal-drafts/${encodeURIComponent(draft)}/approve`,
      Object.keys(body).length ? { body } : undefined,
    );
  },
  /** Kontrol ekranında satırın hesap kodu düzeltilir (#566). */
  setLineAccount(
    slug: string,
    engagement: string,
    draft: string,
    line: number,
    account: string,
  ) {
    return tenantRequest<JournalDraftDetail>(
      slug,
      "PATCH",
      `${eng(engagement)}/journal-drafts/${encodeURIComponent(draft)}/lines/${line}`,
      { body: { account } },
    );
  },
  /**
   * Kaynaksız satırın tutarı düzeltilir (#566): borç-alacak tutmayan taslak
   * kontrol ekranında dengelenir. Tek taraf dolu olmalı.
   */
  setLineAmounts(
    slug: string,
    engagement: string,
    draft: string,
    line: number,
    debit: string,
    credit: string,
  ) {
    return tenantRequest<JournalDraftDetail>(
      slug,
      "PATCH",
      `${eng(engagement)}/journal-drafts/${encodeURIComponent(draft)}/lines/${line}`,
      { body: { debit, credit } },
    );
  },
  /** Onaylı, henüz aktarılmamış fişin onayını gerekçeyle geri alır (#566). */
  unapprove(slug: string, engagement: string, draft: string, reason: string) {
    return tenantRequest<JournalDraftDetail>(
      slug,
      "POST",
      `${eng(engagement)}/journal-drafts/${encodeURIComponent(draft)}/unapprove`,
      { body: { reason } },
    );
  },
  reverse(slug: string, engagement: string, draft: string, reason: string) {
    return tenantRequest<JournalDraftDetail>(
      slug,
      "POST",
      `${eng(engagement)}/journal-drafts/${encodeURIComponent(draft)}/reverse`,
      { body: { reason } },
    );
  },
  /** Aktarılmış fişin tamamen iptali (#710): aktarımdan çıkar, taslağa döner. */
  cancelExport(
    slug: string,
    engagement: string,
    draft: string,
    reason: string,
  ) {
    return tenantRequest<JournalDraftDetail>(
      slug,
      "POST",
      `${eng(engagement)}/journal-drafts/${encodeURIComponent(draft)}/cancel-export`,
      { body: { reason } },
    );
  },
  exports(slug: string, engagement: string) {
    return tenantRequest<{ items: JournalExportSummary[] }>(
      slug,
      "GET",
      `${eng(engagement)}/journal-exports`,
    );
  },
  export(slug: string, engagement: string, input: JournalExportInput) {
    return tenantRequest<JournalExport>(
      slug,
      "POST",
      `${eng(engagement)}/journal-exports`,
      { body: input, silent: true },
    );
  },
  /** Pre-export check (#466): issues and entries left out; nothing written. */
  check(slug: string, engagement: string, input: JournalExportInput) {
    return tenantRequest<JournalExportCheck>(
      slug,
      "POST",
      `${eng(engagement)}/journal-exports/check`,
      { body: input, silent: true },
    );
  },
  /** Document → file trail of the export history (#466). */
  documents(slug: string, engagement: string, q: string, batch: string) {
    return tenantRequest<{ items: JournalExportDocument[] }>(
      slug,
      "GET",
      `${eng(engagement)}/journal-export-documents`,
      { query: { q: q || undefined, batch: batch || undefined, limit: 100 } },
    );
  },
  settings(slug: string, engagement: string) {
    return tenantRequest<JournalExportSettings>(
      slug,
      "GET",
      `${eng(engagement)}/journal-export-settings`,
    );
  },
  /**
   * Aylık toplu fiş önizlemesi (#1167): the grouped fişler the period's
   * invoices would go to Luca as. A dry run; nothing is recorded or sent.
   */
  invoiceGroups(slug: string, engagement: string, period: string) {
    return tenantRequest<LucaInvoiceGroups>(
      slug,
      "GET",
      `${eng(engagement)}/luca-invoice-groups?period=${encodeURIComponent(period)}`,
    );
  },
  /** Saves the taxpayer's export settings; `luca_pull_integrators: null`
   * returns to the office setting. */
  saveSettings(
    slug: string,
    engagement: string,
    input: Omit<JournalExportSettings, "effective_luca_pull_integrators">,
  ) {
    return tenantRequest<JournalExportSettings>(
      slug,
      "PUT",
      `${eng(engagement)}/journal-export-settings`,
      { body: input, silent: true },
    );
  },
  /**
   * Dönemin fatura fişlerini yeni düzene göre yeniden kur (#1160): only
   * drafts never exported and not edited by hand change. `dryRun` writes
   * nothing and gives the confirmation's counts.
   */
  rebuildInvoiceEntries(
    slug: string,
    engagement: string,
    period: string,
    dryRun: boolean,
  ) {
    return tenantRequest<InvoiceEntryRebuild>(
      slug,
      "POST",
      `${eng(engagement)}/invoice-postings/rebuild`,
      { body: { period, dry_run: dryRun }, silent: true },
    );
  },
  officeSettings(slug: string) {
    return tenantRequest<OfficeJournalExportSettings>(
      slug,
      "GET",
      "/v1/tenant/journal-export-settings",
    );
  },
  saveOfficeSettings(slug: string, input: OfficeJournalExportSettings) {
    return tenantRequest<OfficeJournalExportSettings>(
      slug,
      "PUT",
      "/v1/tenant/journal-export-settings",
      { body: input, silent: true },
    );
  },
  /** Ofis genelinde her çıktının son aktarımı ve mizan durumu (#574). */
  officeTransfers(slug: string) {
    return tenantRequest<OfficeJournalTransferPage>(
      slug,
      "GET",
      "/v1/tenant/journal-transfers",
      { query: { limit: 200 } },
    );
  },
  /** Ofis genelinde programa aktarılmamış onaylı fişler (#574). */
  officePending(slug: string) {
    return tenantRequest<PendingJournalTransferPage>(
      slug,
      "GET",
      "/v1/tenant/journal-transfers/pending",
      { query: { limit: 200 } },
    );
  },
  /** Ayın fişleri mükellef ve tür başına: kaç fiş, kaçı aktarıldı (#1167). */
  officeMonthKinds(slug: string, period: string) {
    return tenantRequest<MonthJournalKindList>(
      slug,
      "GET",
      "/v1/tenant/journal-transfers/kinds",
      { query: { period } },
    );
  },
  transfers(slug: string, engagement: string) {
    return tenantRequest<JournalTransferPage>(
      slug,
      "GET",
      `${eng(engagement)}/journal-transfers`,
      { query: { limit: 200 } },
    );
  },
  /** Queue an export for the desktop agent (#391). */
  requestTransfer(slug: string, engagement: string, batch: string) {
    return tenantRequest<JournalTransfer>(
      slug,
      "POST",
      `${eng(engagement)}/journal-exports/${encodeURIComponent(batch)}/transfers`,
      { body: { method: "agent_folder" }, silent: true },
    );
  },
  /**
   * "Luca'ya yükledim" (#780): indirilen çıktı programa elle yüklendi;
   * aktarım kim / ne zaman ile doğrudan "aktarıldı" olur.
   */
  markUploaded(slug: string, engagement: string, batch: string) {
    return tenantRequest<JournalTransfer>(
      slug,
      "POST",
      `${eng(engagement)}/journal-exports/${encodeURIComponent(batch)}/transfers`,
      { body: { method: "manual" }, silent: true },
    );
  },
  completeTransfer(
    slug: string,
    engagement: string,
    transfer: string,
    outcome: "imported" | "failed",
    message?: string,
  ) {
    return tenantRequest<JournalTransfer>(
      slug,
      "POST",
      `${eng(engagement)}/journal-transfers/${encodeURIComponent(transfer)}/complete`,
      { body: { outcome, message }, silent: true },
    );
  },
  cancelTransfer(slug: string, engagement: string, transfer: string) {
    return tenantRequest<JournalTransfer>(
      slug,
      "POST",
      `${eng(engagement)}/journal-transfers/${encodeURIComponent(transfer)}/cancel`,
      { silent: true },
    );
  },
  retryTransfer(slug: string, engagement: string, transfer: string) {
    return tenantRequest<JournalTransfer>(
      slug,
      "POST",
      `${eng(engagement)}/journal-transfers/${encodeURIComponent(transfer)}/retry`,
      { silent: true },
    );
  },
  /** Link for a stored export file (a plain GET; the BFF adds the session). */
  async download(
    slug: string,
    engagement: string,
    batch: string,
    file: string,
  ) {
    const apiBase = apiConfig.baseUrl.replace(/\/$/, "");
    const response = await fetch(
      `${apiBase}${eng(engagement)}/journal-exports/${encodeURIComponent(batch)}/files/${encodeURIComponent(file)}`,
      { credentials: "include", headers: { [ORGANIZATION_HEADER]: slug } },
    );
    if (!response.ok) throw new Error(`download ${response.status}`);
    saveBlob(await response.blob(), file);
  },
};

/** Hands a downloaded file to the browser under its name. */
function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}
