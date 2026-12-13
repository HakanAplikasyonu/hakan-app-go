import { ApiError } from "@/lib/api/errors";

type T = (key: string, params?: Record<string, string | number>) => string;

/**
 * Faturanın fişi kurulamadı (`POST …/invoices/{uuid}/journal-draft`
 * "refused"): nedeni kodla, ekranda Türkçe yazılır.
 */
export class PostingRefusedError extends Error {
  readonly reason: string;
  readonly lineNo: number;
  readonly detail: string;
  constructor(r: {
    reason?: string | null;
    line_no?: number | null;
    detail?: string | null;
  }) {
    super(r.reason || "refused");
    this.name = "PostingRefusedError";
    this.reason = r.reason || "UNSUPPORTED_TYPE";
    this.lineNo = r.line_no ?? 0;
    this.detail = r.detail ?? "";
  }
}

/** Özel verginin kısa adı (posting.SpecialTaxName ile aynı). */
function taxName(code: string) {
  if (code === "4080" || code === "4081") return "ÖİV";
  if (code.startsWith("007") || code === "9077") return "ÖTV";
  if (code === "0059") return "Konaklama vergisi";
  return code ? `Vergi ${code}` : "";
}

const ISSUES = new Set([
  "unbalanced",
  "unknown_account",
  "parent_account",
  "period_locked",
  "missing_document",
  "possible_duplicate",
  "cari_missing",
  "cari_conflict",
  "vat_mismatch",
  "already_exported",
]);

/** Fişin engelleyen sorunu: "Satır 2: 770.99 hesap planında yok …". */
function issueText(
  t: T,
  d: { field?: string; code?: string; message?: string },
) {
  const code = d.code ?? "";
  const line = Number((d.field ?? "").replace(/\D+/g, "")) || 0;
  const account = d.message ?? "";
  // Fişin kontrol kodları (journals draftcheck / preview); bilinmeyen kod
  // olduğu gibi yazılır.
  const text = ISSUES.has(code)
    ? t(`office.luca_preview.issue_long.${code}`, {
        line,
        account,
        detail: "",
        difference: "",
        rate: "",
        expected: "",
        actual: "",
        expected_account: "",
        previous: "",
        previous_at: "",
      })
    : code;
  const fix =
    code === "unknown_account" || code === "parent_account"
      ? ` ${t("office.month_stack.err_fix_code")}`
      : "";
  return text + fix;
}

/**
 * Ay ekranının eylem hatası (onay, kod, onayı geri alma) kullanıcının
 * anlayacağı Türkçe metinle ve ne yapılacağıyla (#1167): sunucunun kodları
 * (JOURNAL_BLOCKED, ITEM_ACCOUNT_MISSING, PERIOD_LOCKED …) ekrana ham
 * gitmez.
 */
export function actionErrorText(t: T, err: unknown): string {
  if (err instanceof PostingRefusedError)
    return t(`office.invoice_posting.reason_${err.reason}`, {
      line: err.lineNo,
      tax: taxName(err.detail),
    });
  if (err instanceof ApiError) {
    switch (err.code) {
      case "JOURNAL_BLOCKED": {
        const issues = err.details.map((d) => issueText(t, d)).filter(Boolean);
        return t("office.month_stack.err_blocked", {
          issues: issues.join(" ") || t("office.journals.issue_unknown"),
        });
      }
      case "JOURNAL_DUPLICATE":
        return t("office.month_stack.err_duplicate");
      case "JOURNAL_NEEDS_CONFIRMATION":
        return t("office.month_stack.err_needs_confirmation");
      case "PERIOD_LOCKED":
        return t("office.month_stack.err_period_locked");
      case "LEDGER_NOT_BALANCE_SHEET":
        return t("office.month_stack.err_ledger");
      case "ACCOUNT_NOT_IN_PLAN":
        return t("office.month_stack.err_account_not_in_plan");
      case "ACCOUNT_IS_PARENT":
        return t("office.month_stack.err_account_is_parent");
      case "ALREADY_EXPORTED":
        return t("office.month_stack.err_already_exported");
      case "CONFLICT":
      case "NOT_APPROVED":
        return t("office.month_stack.err_state");
      case "VALIDATION_ERROR":
        return /account_code/.test(err.message)
          ? t("office.month_stack.code_invalid")
          : t("office.month_stack.err_invalid");
      case "FORBIDDEN":
        return t("office.month_stack.code_locked_permission");
      case "NOT_FOUND":
        return t("office.month_stack.err_not_found");
    }
    if (err.status === 0 || err.status >= 500)
      return t("office.month_stack.err_server");
    return t("office.month_stack.err_unknown", { code: err.code });
  }
  if (err instanceof TypeError) return t("office.month_stack.err_network");
  const msg =
    err && typeof err === "object" && "message" in err
      ? String((err as { message: unknown }).message ?? "")
      : "";
  return msg || t("office.journals.action_error");
}

/**
 * Bir ekranın verisi yüklenemedi: neden ve ne yapılacağı (#1167, ay
 * ekranının Excel görünümü). Ham sunucu iletisi gösterilmez.
 */
export function loadErrorText(t: T, err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === "FORBIDDEN" || err.status === 403)
      return t("office.month_stack.load_forbidden");
    if (err.status === 0 || err.status >= 500)
      return t("office.month_stack.err_server");
    return t("office.month_stack.err_unknown", { code: err.code });
  }
  return t("office.month_stack.err_network");
}
