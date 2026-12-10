import type { components } from "@/generated/api";

type Settings = components["schemas"]["ReceiptAccountSettings"];
type Input = components["schemas"]["ReceiptAccountSettingsInput"];
type RateAccounts = components["schemas"]["ReceiptRateAccounts"];

export type RateKey = keyof RateAccounts & `rate_${string}`;
const RATE_KEYS: RateKey[] = ["rate_0", "rate_1", "rate_10", "rate_20"];

type RateForm = Record<RateKey, string>;

/** Ekrandaki form: her alan metin; boş alan "plandan bulunsun" demektir. */
export type ReceiptAccountForm = {
  cash_account: string;
  pos_account: string;
  card_account: string;
  expense_base: RateForm;
  expense_vat: RateForm;
  z_sales: RateForm;
  z_vat: RateForm;
  description_format: string;
  group_days: string;
  max_lines: string;
};

const emptyRates = (): RateForm => ({
  rate_0: "",
  rate_1: "",
  rate_10: "",
  rate_20: "",
});

export const emptyAccountSettings: ReceiptAccountForm = {
  cash_account: "",
  pos_account: "",
  card_account: "",
  expense_base: emptyRates(),
  expense_vat: emptyRates(),
  z_sales: emptyRates(),
  z_vat: emptyRates(),
  description_format: "",
  group_days: "",
  max_lines: "",
};

function ratesOf(r: RateAccounts | undefined): RateForm {
  const out = emptyRates();
  for (const k of RATE_KEYS) out[k] = r?.[k] ?? "";
  return out;
}

function ratesIn(r: RateForm): RateAccounts {
  const out: RateAccounts = {};
  for (const k of RATE_KEYS) {
    const v = r[k].trim();
    if (v) out[k] = v;
  }
  return out;
}

const num = (v: number | undefined) => (v ? String(v) : "");

function intIn(v: string): number | undefined {
  const n = Number.parseInt(v.trim(), 10);
  return Number.isFinite(n) && n > 0 ? n : undefined;
}

/** Sunucudaki ayarlar → form. */
export function toAccountForm(s: Settings): ReceiptAccountForm {
  return {
    cash_account: s.cash_account ?? "",
    pos_account: s.pos_account ?? "",
    card_account: s.card_account ?? "",
    expense_base: ratesOf(s.expense_base_accounts),
    expense_vat: ratesOf(s.expense_vat_accounts),
    z_sales: ratesOf(s.z_sales_accounts),
    z_vat: ratesOf(s.z_vat_accounts),
    description_format: s.description_format ?? "",
    group_days: num(s.group_days),
    max_lines: num(s.max_lines_per_entry),
  };
}

/**
 * Form → kayıt isteği. Boş alanlar gönderilmez (sunucu onları boş sayar);
 * %0 için yalnız Z raporu satış hesabı vardır.
 */
export function toAccountInput(f: ReceiptAccountForm): Input {
  const base = ratesIn({ ...f.expense_base, rate_0: "" });
  const vat = ratesIn({ ...f.expense_vat, rate_0: "" });
  const zVat = ratesIn({ ...f.z_vat, rate_0: "" });
  const out: Input = {
    expense_base_accounts: base,
    expense_vat_accounts: vat,
    z_sales_accounts: ratesIn(f.z_sales),
    z_vat_accounts: zVat,
  };
  const cash = f.cash_account.trim();
  const pos = f.pos_account.trim();
  const card = f.card_account.trim();
  const format = f.description_format.trim();
  if (cash) out.cash_account = cash;
  if (pos) out.pos_account = pos;
  if (card) out.card_account = card;
  if (format) out.description_format = format;
  const days = intIn(f.group_days);
  const lines = intIn(f.max_lines);
  if (days) out.group_days = days;
  if (lines) out.max_lines_per_entry = lines;
  return out;
}
