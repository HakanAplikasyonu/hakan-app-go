/**
 * Ay ekranının kayıtları (#1167): ayın kaynak kayıtları türlerine göre
 * (alış / satış faturası, masraf, Z raporu, banka hareketi, diğer fiş),
 * fişe dönmemiş olanlar da. Her kaydın önerilen ya da atanmış hesap kodu,
 * güveni, durumu (kod bekliyor / öneri / onaylı / aktarıldı), uyarıları ve
 * belgesi. Veri mevcut listelerden gelir (faturalar, hesap kodu önerileri,
 * masraflar, Z raporları, banka eşleştirmesi, uyarılar, Luca önizlemesinin
 * fişleri); burada yalnız birleştirilir. Saf mantık, ağ ve React yok.
 */
import type { BankPosting } from "../services/bank-posting.service";
import type { OfficeInvoice } from "../services/office-invoices.service";
import type {
  Expense,
  ReceiptCapture,
  RetailSale,
} from "../services/receipts.service";
import type { ReviewSuggestion } from "../services/review.service";
import type { ApiDataWarning } from "../services/warnings.service";
import {
  issueTone,
  type PreviewEntry,
  type PreviewIssue,
  type PreviewKind,
} from "./luca-preview";
import { codeOf, confidenceOf, tierOf, valueNameOf } from "./review-queue";
import { warningTransactions } from "./warning-transactions";

/** Kaydın kaynağı; uyarının ve "İlişkili kayıtlar"ın tür adlarıyla aynı. */
export type RecordSource =
  | "invoice"
  | "expense"
  | "retail_sale"
  | "bank_transaction"
  | "journal_draft"
  /** Okunamayan fiş fotoğrafı: taslağı yok (#568). */
  | "receipt_capture";

/** Kaydın bir bakışta durumu. */
export type RecordStatus =
  | "needs_code"
  | "suggested"
  | "approved"
  | "transferred"
  /** Fotoğraf okunamadı: kayıt elle girilir ya da yenisi istenir. */
  | "unreadable";

export const RECORD_STATUSES: readonly RecordStatus[] = [
  "needs_code",
  "suggested",
  "approved",
  "transferred",
  "unreadable",
];

/** Kodun nereden geldiği: atanmış, öneri, fiş ayarı (Z raporu) ya da yok. */
export type CodeOrigin = "assigned" | "suggested" | "setting" | "none";

export type Severity = "info" | "warning" | "blocker";

/** Kaydın bir uyarısı: veri uyarısı, fişin sorunu ya da kaydın kontrolü. */
export type RecordWarning =
  | {
      kind: "warning";
      key: string;
      uuid: string;
      code: string;
      severity: Severity;
      params: Record<string, string>;
    }
  | { kind: "issue"; key: string; severity: Severity; issue: PreviewIssue }
  | { kind: "check"; key: string; severity: Severity; code: string };

export type RecordDraft = {
  uuid: string;
  status: PreviewEntry["status"];
  entryNo: number;
};

export type MonthRecord = {
  /** `${source}:${uuid}`: ekranda tekil. */
  key: string;
  kind: PreviewKind;
  source: RecordSource;
  uuid: string;
  date: string | null;
  /** Belge no: fatura no, fiş no, Z no, fiş (yevmiye) no. */
  number: string;
  /** Karşı taraf: müşteri / satıcı, ÖKC, banka hareketinin karşı tarafı. */
  party: string;
  description: string;
  amount: string | null;
  currency: string;
  /** Banka hareketinin yönü: giriş / çıkış. */
  direction?: "in" | "out";
  code: string;
  /** Kodun planındaki adı (varsa önerinin taşıdığı ad). */
  codeName: string;
  /** Kayıttaki farklı satır kodlarının sayısı (çok satırlı fatura). */
  codeCount: number;
  codeOrigin: CodeOrigin;
  /** Önerinin güveni (0–1); öneri yoksa null. */
  confidence: number | null;
  /** Önerinin gerekçesi (kural, geçmiş, yapay zekâ). */
  reason: string;
  /**
   * Gerekçenin kodu (ekranda çevrilir): masrafta hesabın kaynağı
   * (`account_source`), banka hareketinde `reason_code`.
   */
  reasonCode: string;
  /** Onay bekleyen hesap kodu önerileri (fatura). */
  pending: ReviewSuggestion[];
  /** Kaydın bütün canlı hesap kodu önerileri (fatura; kod değiştirme). */
  suggestions: ReviewSuggestion[];
  status: RecordStatus;
  warnings: RecordWarning[];
  /** Ofisin "İncelemeye işaretle" uyarısı (açıksa uuid'i). */
  flag: string | null;
  draft: RecordDraft | null;
  /** Fişin fotoğrafı: yakalamanın uuid'i (Z raporu). */
  receipt: string | null;
  /**
   * Masrafın belgesi var (fotoğraf, PDF ya da e-belge XML'i) ya da ön
   * muhasebe programında fişi var (istenince indirilir).
   */
  hasFile: boolean;
  /** Belge saklanmamış, ön muhasebe programından istenince indirilir. */
  fileRemote?: boolean;
  /**
   * Masrafın / Z raporunun nereden geldiği (capture_method: ocr, api,
   * excel_import, manual …): belgesi yoksa nedeni buradan yazılır.
   */
  origin?: string;
  /** Masraf / Z raporu onaylı (fişi taslakta kalmış olabilir). */
  sourceApproved: boolean;
};

export const FLAG_CODE = "REVIEW_FLAGGED";

/** Düşük güven: inceleme kuyruğunun "düşük" kademesi (%60 altı). */
export function lowConfidence(r: Pick<MonthRecord, "confidence" | "status">) {
  return (
    r.status === "suggested" &&
    r.confidence !== null &&
    tierOf(r.confidence) === "low"
  );
}

/** Kayıt dikkat istiyor: kodu yok, uyarısı var, işaretli ya da güveni düşük. */
export function needsAttention(r: MonthRecord) {
  return (
    r.status === "needs_code" ||
    r.status === "unreadable" ||
    r.warnings.length > 0 ||
    !!r.flag ||
    lowConfidence(r)
  );
}

/** Engelleyen uyarı (kırmızı satır). */
export function blocking(r: Pick<MonthRecord, "warnings">) {
  return r.warnings.some((w) => w.severity === "blocker");
}

// --- Girdi ---------------------------------------------------------------

export type MonthSources = {
  invoices?: readonly OfficeInvoice[];
  suggestions?: readonly ReviewSuggestion[];
  expenses?: readonly Expense[];
  /** Okunamayan fiş yüklemeleri (status=failed, yükleme ayı). */
  unreadable?: readonly ReceiptCapture[];
  retailSales?: readonly RetailSale[];
  bank?: readonly BankPosting[];
  warnings?: readonly ApiDataWarning[];
  entries?: readonly PreviewEntry[];
};

/** Kararı canlı öneri: reddedilen, geri alınan, yerine yenisi gelen değil. */
const LIVE = new Set(["pending", "auto_accepted", "accepted", "corrected"]);

function sevOfIssue(is: PreviewIssue): Severity {
  if (is.blocking) return "blocker";
  return issueTone(is) === "info" ? "info" : "warning";
}

function stringParams(p: Record<string, unknown> | undefined) {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(p ?? {}))
    if (typeof v === "string" || typeof v === "number") out[k] = String(v);
  return out;
}

function invoiceUuidOf(s: ReviewSuggestion) {
  const v = s.provenance.inputs?.invoice_uuid;
  return typeof v === "string" ? v : "";
}

const keyOf = (source: RecordSource, uuid: string) => `${source}:${uuid}`;

/** Satır hesabı önerisi (KDV ve cari hesabı değil). */
const isLineCode = (s: ReviewSuggestion) =>
  s.target_type === "invoice_item" && s.target_field === "account_code";

/**
 * Faturanın kodu: satır hesaplarının ilki ve kaç farklı kod olduğu; güven
 * bekleyen önerilerin en düşüğü (yoksa canlı önerilerin).
 */
function invoiceCode(list: readonly ReviewSuggestion[]) {
  const lines = list.filter(isLineCode);
  const use = lines.length ? lines : list;
  const codes: string[] = [];
  let name = "";
  for (const s of use) {
    const c = codeOf(s.applied_value) || codeOf(s.proposed_value);
    if (c && !codes.includes(c)) codes.push(c);
    if (!name && c === codes[0])
      name = valueNameOf(s.applied_value) || valueNameOf(s.proposed_value);
  }
  const pending = use.filter((s) => s.status === "pending");
  const rated = pending.length ? pending : use;
  let confidence: number | null = null;
  let reason = "";
  for (const s of rated) {
    const c = confidenceOf(s);
    if (confidence === null || c < confidence) {
      confidence = c;
      reason = s.rationale ?? "";
    }
  }
  return {
    code: codes[0] ?? "",
    codes: codes.length,
    name,
    confidence,
    reason,
  };
}

function draftOf(e: PreviewEntry | undefined): RecordDraft | null {
  return e ? { uuid: e.uuid, status: e.status, entryNo: e.entry_no } : null;
}

/** Fişin ilk "asıl" satırının kodu (KDV ve cari satırı değil). */
function mainLine(e: PreviewEntry | undefined) {
  if (!e) return null;
  return (
    e.lines.find((l) => l.role !== "vat" && l.role !== "cari") ??
    e.lines[0] ??
    null
  );
}

function draftStatus(
  draft: RecordDraft | null,
  fallback: RecordStatus,
): RecordStatus {
  if (draft?.status === "exported") return "transferred";
  if (draft?.status === "approved") return "approved";
  return fallback;
}

/**
 * Okunamayan fotoğrafın sekmesi: okuyucunun söylediği tür. Z raporu Z
 * sekmesinde, fatura fotoğrafı Alış'ta, "diğer" Diğer'de; türü bilinmeyen
 * ya da fiş olan fotoğraf Masraf'ta (mobilden gelen fişlerin çoğu).
 */
export function captureKind(kind: string | null | undefined): PreviewKind {
  switch (kind) {
    case "z_report":
      return "z_report";
    case "purchase_invoice":
      return "purchase_invoice";
    case "other":
      return "other";
    default:
      return "expense";
  }
}

/**
 * Ayın kayıtları: kaynak listelerden, fişleri ve uyarıları kayda bağlanmış.
 * Kaynağı listelenmeyen fiş (elle fiş, bordro ya da kaynağı başka ayda)
 * kendi satırıdır (kaynak `journal_draft`), böylece ayın her fişi bir
 * satırda görünür.
 */
export function buildMonthRecords(src: MonthSources): MonthRecord[] {
  // Fişler kaynak kayda göre.
  const draftBy = new Map<string, PreviewEntry>();
  for (const e of src.entries ?? [])
    for (const s of e.sources ?? []) {
      const k = keyOf(s.kind, s.uuid);
      // Kaydın birden çok fişi varsa (ters kayıt) en son aktarılmamışı öne.
      const prev = draftBy.get(k);
      if (!prev || prev.status === "exported") draftBy.set(k, e);
    }

  // Uyarılar kayda göre (dönem düzeyindeki banka uyarısı hareketlerine).
  const warnBy = new Map<string, ApiDataWarning[]>();
  const addWarn = (k: string, w: ApiDataWarning) => {
    const list = warnBy.get(k) ?? [];
    if (!list.some((x) => x.uuid === w.uuid)) list.push(w);
    warnBy.set(k, list);
  };
  for (const w of src.warnings ?? []) {
    if (w.status !== "open") continue;
    if (w.entity_type === "period") {
      for (const tx of warningTransactions(w.params))
        addWarn(keyOf("bank_transaction", tx.uuid), w);
      continue;
    }
    if (!w.entity_uuid) continue;
    const source: RecordSource | null =
      w.entity_type === "invoice" || w.entity_type === "invoice_item"
        ? "invoice"
        : w.entity_type === "expense" ||
            w.entity_type === "retail_sale" ||
            w.entity_type === "bank_transaction"
          ? w.entity_type
          : null;
    if (source) addWarn(keyOf(source, w.entity_uuid), w);
  }

  const sugBy = new Map<string, ReviewSuggestion[]>();
  for (const s of src.suggestions ?? []) {
    if (!LIVE.has(s.status)) continue;
    const inv = invoiceUuidOf(s);
    if (!inv) continue;
    const list = sugBy.get(inv) ?? [];
    list.push(s);
    sugBy.set(inv, list);
  }

  const used = new Set<string>();
  const out: MonthRecord[] = [];
  const draftEntries = new Map((src.entries ?? []).map((e) => [e.uuid, e]));

  const finish = (
    r: Omit<MonthRecord, "warnings" | "flag" | "key"> & {
      checks?: readonly string[];
    },
  ): MonthRecord => {
    const key = keyOf(r.source, r.uuid);
    const warnings: RecordWarning[] = [];
    let flag: string | null = null;
    const codes = new Set<string>();
    for (const w of warnBy.get(key) ?? []) {
      if (w.code === FLAG_CODE) {
        flag = w.uuid;
        continue;
      }
      codes.add(w.code);
      warnings.push({
        kind: "warning",
        key: `w:${w.uuid}`,
        uuid: w.uuid,
        code: w.code,
        severity: w.severity,
        params: stringParams(w.params),
      });
    }
    for (const c of r.checks ?? []) {
      if (codes.has(c) || c === FLAG_CODE) continue;
      codes.add(c);
      warnings.push({
        kind: "check",
        key: `c:${c}`,
        code: c,
        severity: "warning",
      });
    }
    const entry = r.draft ? draftEntries.get(r.draft.uuid) : undefined;
    if (entry && entry.status !== "exported")
      entry.issues.forEach((is, i) =>
        warnings.push({
          kind: "issue",
          key: `i:${entry.uuid}:${is.code}:${is.line_no ?? 0}:${i}`,
          severity: sevOfIssue(is),
          issue: is,
        }),
      );
    const rank: Record<Severity, number> = { blocker: 0, warning: 1, info: 2 };
    warnings.sort((a, b) => rank[a.severity] - rank[b.severity]);
    const rest: Omit<typeof r, "checks"> & { checks?: unknown } = { ...r };
    delete rest.checks;
    return {
      ...(rest as Omit<MonthRecord, "warnings" | "flag" | "key">),
      key,
      warnings,
      flag,
    };
  };

  // Faturalar.
  for (const inv of src.invoices ?? []) {
    if (inv.status === "cancelled") continue;
    const kind: PreviewKind =
      inv.direction === "outgoing" ? "sales_invoice" : "purchase_invoice";
    const key = keyOf("invoice", inv.uuid);
    const entry = draftBy.get(key);
    if (entry) used.add(entry.uuid);
    const draft = draftOf(entry);
    const list = sugBy.get(inv.uuid) ?? [];
    const pending = list.filter((s) => s.status === "pending");
    const c = invoiceCode(list);
    let code = c.code;
    let name = c.name;
    let origin: CodeOrigin = code
      ? pending.length
        ? "suggested"
        : "assigned"
      : "none";
    if (!code) {
      const l = mainLine(entry);
      if (l?.account) {
        code = l.account;
        name = l.account_name ?? "";
        origin = draft?.status === "draft" ? "suggested" : "assigned";
      }
    }
    const status = draftStatus(
      draft,
      // Onaylı = fişi onaylı (draftStatus); kodları kararlı ama fişi
      // kurulmamış ya da taslak fatura onay bekler (onay fişi kurar).
      code ? "suggested" : "needs_code",
    );
    out.push(
      finish({
        kind,
        source: "invoice",
        uuid: inv.uuid,
        date: inv.issue_date ?? null,
        number: inv.invoice_number ?? "",
        party: inv.counterparty_name ?? "",
        description: "",
        amount: inv.payable_amount ?? null,
        currency: inv.currency || "TRY",
        code,
        codeName: name,
        codeCount: Math.max(c.codes, code ? 1 : 0),
        codeOrigin: origin,
        confidence:
          pending.length || origin === "suggested" ? c.confidence : null,
        reason: c.reason,
        reasonCode: "",
        pending,
        suggestions: list,
        status,
        draft,
        receipt: null,
        hasFile: false,
        sourceApproved: false,
      }),
    );
  }

  // Masraflar (reddedilenler aktarılmaz: listede yok).
  for (const e of src.expenses ?? []) {
    if (e.approval_status === "rejected") continue;
    const key = keyOf("expense", e.uuid);
    const entry = draftBy.get(key);
    if (entry) used.add(entry.uuid);
    const draft =
      draftOf(entry) ??
      (e.journal
        ? {
            uuid: e.journal.uuid,
            status: e.journal.status as RecordDraft["status"],
            entryNo: e.journal.entry_no,
          }
        : null);
    const code = e.account_code ?? "";
    const exported = !!e.exported_at || draft?.status === "exported";
    const status: RecordStatus = exported
      ? "transferred"
      : e.approval_status === "approved"
        ? draft?.status === "draft"
          ? "suggested"
          : "approved"
        : code
          ? "suggested"
          : "needs_code";
    out.push(
      finish({
        kind: "expense",
        source: "expense",
        uuid: e.uuid,
        date: e.expense_date ?? null,
        number: e.receipt_number ?? "",
        party: e.vendor_name ?? "",
        description: e.category_name ?? e.description ?? "",
        amount: e.amount ?? null,
        currency: e.currency || "TRY",
        code,
        codeName: "",
        codeCount: code ? 1 : 0,
        codeOrigin: !code ? "none" : e.suggested ? "suggested" : "assigned",
        confidence:
          e.suggested && e.account_confidence != null
            ? Number(e.account_confidence)
            : null,
        reason: "",
        reasonCode: e.account_source ?? "",
        pending: [],
        suggestions: [],
        status,
        draft,
        receipt: null,
        // Ön muhasebe programının fişi (Easytrade): saklanmamış olsa da
        // istenince programdan indirilir.
        hasFile: e.has_attachment || e.receipt_read != null,
        fileRemote: !e.has_attachment && e.receipt_read != null,
        origin: e.capture_method,
        sourceApproved: e.approval_status === "approved",
        checks: [...(e.checks ?? []), ...(e.read_checks ?? [])],
      }),
    );
  }

  // Okunamayan fotoğraflar (#568): taslak oluşmadı, ama ayın işi; ofis
  // fotoğrafa bakar, elle girer ya da mükelleften yenisini ister.
  for (const c of src.unreadable ?? []) {
    if (c.status !== "failed") continue;
    out.push(
      finish({
        kind: captureKind(c.kind),
        source: "receipt_capture",
        uuid: c.uuid,
        date: c.created_at ?? null,
        number: "",
        party: "",
        description: "",
        amount: null,
        currency: "TRY",
        code: "",
        codeName: "",
        codeCount: 0,
        codeOrigin: "none",
        confidence: null,
        reason: "",
        reasonCode: "",
        pending: [],
        suggestions: [],
        status: "unreadable",
        draft: null,
        receipt: c.uuid,
        hasFile: true,
        sourceApproved: false,
      }),
    );
  }

  // Z raporları: hesapları mükellefin fiş ayarlarından.
  for (const z of src.retailSales ?? []) {
    if (z.approval_status === "rejected") continue;
    const key = keyOf("retail_sale", z.uuid);
    const entry = draftBy.get(key);
    if (entry) used.add(entry.uuid);
    const draft =
      draftOf(entry) ??
      (z.journal
        ? {
            uuid: z.journal.uuid,
            status: z.journal.status as RecordDraft["status"],
            entryNo: z.journal.entry_no,
          }
        : null);
    const l = entry?.lines.find(
      (x) => x.credit && x.credit !== "0" && x.role !== "vat",
    );
    const status: RecordStatus =
      draft?.status === "exported"
        ? "transferred"
        : z.approval_status === "approved" && draft?.status !== "draft"
          ? "approved"
          : "suggested";
    out.push(
      finish({
        kind: "z_report",
        source: "retail_sale",
        uuid: z.uuid,
        date: z.sale_date ?? null,
        number: z.z_report_number ?? "",
        party: z.okc_serial_number ?? "",
        description: "",
        amount: z.total_amount ?? null,
        currency: z.currency || "TRY",
        code: l?.account ?? "",
        codeName: l?.account_name ?? "",
        codeCount: l ? 1 : 0,
        codeOrigin: l ? "assigned" : "setting",
        confidence: null,
        reason: "",
        reasonCode: "",
        pending: [],
        suggestions: [],
        status,
        draft,
        receipt: z.receipt_uuid ?? null,
        hasFile: z.has_attachment,
        origin: z.capture_method,
        sourceApproved: z.approval_status === "approved",
        checks: [
          ...(z.warnings ?? []),
          ...(z.read_checks ?? []),
          ...(z.breakdown_mismatch ? ["BREAKDOWN_MISMATCH"] : []),
        ],
      }),
    );
  }

  // Banka hareketleri: karşı hesap önerisi ve onayı banka eşleştirmesinden.
  for (const b of src.bank ?? []) {
    const key = keyOf("bank_transaction", b.uuid);
    const entry = draftBy.get(key);
    if (entry) used.add(entry.uuid);
    const draft =
      draftOf(entry) ??
      (b.journal_draft_uuid
        ? { uuid: b.journal_draft_uuid, status: "draft" as const, entryNo: 0 }
        : null);
    const code = b.account_code ?? "";
    const status = draftStatus(
      draft,
      b.status === "approved" || b.status === "drafted"
        ? "approved"
        : b.status === "suggested" && code
          ? "suggested"
          : "needs_code",
    );
    out.push(
      finish({
        kind: "bank",
        source: "bank_transaction",
        uuid: b.uuid,
        date: b.transaction_date ?? null,
        number: b.cash_box_name ?? "",
        party: b.counterparty_name ?? "",
        description: b.description ?? "",
        amount: b.amount ?? null,
        currency: b.currency || "TRY",
        direction: b.direction === "A" ? "in" : "out",
        code,
        codeName: b.account_name ?? "",
        codeCount: code ? 1 : 0,
        codeOrigin: !code
          ? "none"
          : b.status === "suggested"
            ? "suggested"
            : "assigned",
        confidence:
          b.status === "suggested" && b.confidence
            ? Number(b.confidence)
            : null,
        reason: b.reason ?? "",
        reasonCode: b.reason_code ?? "",
        pending: [],
        suggestions: [],
        status,
        draft,
        receipt: null,
        hasFile: false,
        sourceApproved: false,
        // Fişe dönmüş hareketin ana hesap uyarısı artık iş değil.
        checks:
          b.needs_sub_account &&
          b.status !== "drafted" &&
          b.status !== "approved"
            ? ["NEEDS_SUB_ACCOUNT"]
            : [],
      }),
    );
  }

  // Kaynağı listede olmayan fişler.
  for (const e of src.entries ?? []) {
    if (used.has(e.uuid)) continue;
    const l = mainLine(e);
    const draft = draftOf(e)!;
    out.push(
      finish({
        kind: e.kind,
        source: "journal_draft",
        uuid: e.uuid,
        date: e.entry_date ?? null,
        number: String(e.entry_no),
        party: e.counterparty?.name ?? "",
        description: e.description ?? "",
        amount: e.debit ?? null,
        currency: "TRY",
        code: l?.account ?? "",
        codeName: l?.account_name ?? "",
        codeCount: new Set(
          e.lines.filter((x) => x.role !== "vat").map((x) => x.account),
        ).size,
        codeOrigin: l?.account ? "assigned" : "none",
        confidence: null,
        reason: "",
        reasonCode: "",
        pending: [],
        suggestions: [],
        status: draftStatus(draft, "suggested"),
        draft,
        receipt: null,
        hasFile: false,
        sourceApproved: false,
      }),
    );
  }

  out.sort(
    (a, b) =>
      (a.date ?? "").slice(0, 10).localeCompare((b.date ?? "").slice(0, 10)) ||
      a.number.localeCompare(b.number, "tr", { numeric: true }) ||
      a.key.localeCompare(b.key),
  );
  return out;
}

// --- Sekmeler ve süzgeç ----------------------------------------------------

export type RecordTabCount = {
  tab: PreviewKind | "";
  total: number;
  /** Dikkat isteyen kayıt sayısı. */
  attention: number;
};

/**
 * Tür kartlarının sayıları listelenen kayıtlardan: "Tümü" türlerin toplamı,
 * bütün türler sabit sırada (boş tür 0).
 */
export function recordTabCounts(
  records: readonly MonthRecord[],
  kinds: readonly PreviewKind[],
): RecordTabCount[] {
  const per = kinds.map((k) => {
    const list = records.filter((r) => r.kind === k);
    return {
      tab: k as PreviewKind | "",
      total: list.length,
      attention: list.filter(needsAttention).length,
    };
  });
  return [
    {
      tab: "",
      total: per.reduce((n, x) => n + x.total, 0),
      attention: per.reduce((n, x) => n + x.attention, 0),
    },
    ...per,
  ];
}

/** Süzgeç: dikkat isteyen, düşük güvenli ya da uyarılı. */
export type RecordFilter = "" | "attention" | "low" | "warnings";

export const RECORD_FILTERS: readonly Exclude<RecordFilter, "">[] = [
  "attention",
  "low",
  "warnings",
];

export function filterRecords(
  records: readonly MonthRecord[],
  opts: { kind: PreviewKind | ""; filter: RecordFilter; search: string },
): MonthRecord[] {
  const q = opts.search.trim().toLocaleLowerCase("tr-TR");
  return records.filter((r) => {
    if (opts.kind && r.kind !== opts.kind) return false;
    if (opts.filter === "attention" && !needsAttention(r)) return false;
    if (opts.filter === "low" && !lowConfidence(r)) return false;
    if (opts.filter === "warnings" && !r.warnings.length && !r.flag)
      return false;
    if (!q) return true;
    return [
      r.number,
      r.party,
      r.description,
      r.code,
      r.codeName,
      r.amount ?? "",
    ]
      .join(" ")
      .toLocaleLowerCase("tr-TR")
      .includes(q);
  });
}

/** Shift ile tıklanan aralık: `from` ile `to` arası (ikisi dahil). */
export function rangeKeys(
  list: readonly Pick<MonthRecord, "key">[],
  from: string,
  to: string,
): string[] {
  const a = list.findIndex((r) => r.key === from);
  const b = list.findIndex((r) => r.key === to);
  if (a < 0 || b < 0) return b < 0 ? [] : [to];
  const [lo, hi] = a < b ? [a, b] : [b, a];
  return list.slice(lo, hi + 1).map((r) => r.key);
}

/**
 * Onaylanabilir kayıt: aktarılmamış, onaylanmamış, engelleyen uyarısı
 * olmayan ve kodu olan (Z raporu kodunu fiş ayarlarından alır).
 */
export function canApprove(r: MonthRecord) {
  if (r.status === "approved" || r.status === "transferred") return false;
  if (blocking(r)) return false;
  return r.status === "suggested" || r.codeOrigin === "setting";
}

/** Kodu bu ekrandan değiştirilebilir kayıt. */
export function canChangeCode(r: MonthRecord) {
  if (r.status === "transferred") return false;
  switch (r.source) {
    case "invoice":
      // Önerisi olmayan fatura da kodlanır: öneriler istenir, düzeltilir.
      return r.status !== "approved";
    case "expense":
      // Onaylı ama fişi hiç kurulmamış masrafın hesabı da değişir (yalnız
      // kayıt); fişi onaylanmışsa önce onayı geri alınır.
      return r.status !== "approved" || !r.draft;
    case "bank_transaction":
      return r.status !== "approved";
    case "journal_draft":
      return r.draft?.status === "draft";
    default:
      return false;
  }
}

/**
 * Kodu değiştirme yetkisinin adı: masrafın hesabı masraf ucundan yazılır
 * (masraf yazma yetkisi), öbür kayıtlarınki fiş yazma yetkisiyle.
 */
export function codePermission(r: Pick<MonthRecord, "source">) {
  return r.source === "expense"
    ? "tenant.receipts.write"
    : "tenant.journals.write";
}

/** Kodu bu ekrandan, bu kullanıcının yetkisiyle değiştirilebilir kayıt. */
export function codeEditable(r: MonthRecord, perms: readonly string[]) {
  return perms.includes(codePermission(r)) && canChangeCode(r);
}

/**
 * Kodun neden değiştirilemediği (kutu salt okunur gösterilirken altında
 * yazar): onaylı / aktarılmış kayıt, kodu ayardan gelen kayıt ya da yetki.
 * Onaylı kayıtta fişin onayı geri alınabiliyorsa (`canUnapproveForCode`)
 * kutunun altında tek tıkla açma düğmesi çıkar.
 */
export function codeLockReason(
  r: MonthRecord,
  perms: readonly string[],
): "transferred" | "approved" | "setting" | "permission" | null {
  if (codeEditable(r, perms)) return null;
  if (r.status === "transferred") return "transferred";
  if (r.status === "approved") return "approved";
  if (!perms.includes(codePermission(r))) return "permission";
  if (r.source === "retail_sale" || r.codeOrigin === "setting")
    return "setting";
  return null;
}

/**
 * Kodu kilitli onaylı kaydın fişinin onayı geri alınırsa kod değişebilir:
 * masraf ve kaynağı listede olmayan fiş; fiş onaylı (aktarılmamış).
 */
export function canUnapproveForCode(
  r: Pick<MonthRecord, "source" | "status" | "draft">,
) {
  return (
    r.status === "approved" &&
    (r.source === "expense" || r.source === "journal_draft") &&
    r.draft?.status === "approved"
  );
}

/** Kaydın kod değişiminde düzeltilecek fatura önerileri: satır hesapları. */
export function lineSuggestions(r: Pick<MonthRecord, "suggestions">) {
  return r.suggestions.filter(isLineCode);
}

/** Canlı (karar verilebilir) satır hesabı önerisi. */
export function liveLineCode(s: ReviewSuggestion) {
  return isLineCode(s) && LIVE.has(s.status);
}

/** "İncelemeye işaretle" uyarısının varlık türü (fiş satırı işaretlenmez). */
export function flagEntity(r: MonthRecord) {
  return r.source === "journal_draft" || r.source === "receipt_capture"
    ? null
    : r.source;
}
