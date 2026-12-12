/**
 * e-Müstahsil makbuzu sayfası (#1167) için saf hesap: makbuz, sunucuda
 * "mustahsil" sınıfında bir alış faturasıdır. Brüt tutar KDV hariç tutar,
 * stopaj gelir vergisi stopajı, net ödenen ödenecek tutardır; diğer
 * kesintiler (borsa tescil ücreti, SGK / Bağ-Kur prim kesintisi, mera fonu)
 * aradaki farktır: brüt − stopaj − net.
 */

import { fromMinor, toMinor } from "@/lib/decimal";

/** Sunucunun belge sınıfı. */
export const MUSTAHSIL_CLASS = "mustahsil";

/** Listede okunan fatura alanları (OfficeInvoice'un parçası). */
export type MakbuzSource = {
  uuid: string;
  invoice_number: string;
  issue_date: string;
  counterparty_name?: string;
  counterparty_tax_id?: string;
  tax_exclusive_amount: string;
  income_tax_withholding_amount?: string;
  payable_amount: string;
  status: string;
};

export type MakbuzRow = {
  uuid: string;
  number: string;
  date: string;
  producer: string;
  producerId: string;
  gross: string;
  withholding: string;
  other: string;
  net: string;
  cancelled: boolean;
};

export type MakbuzTotals = {
  count: number;
  gross: string;
  withholding: string;
  other: string;
  net: string;
};

const ZERO = BigInt(0);

/** Bozuk tutar ekranı düşürmez: sıfır sayılır. */
function minor(v: string | null | undefined): bigint {
  try {
    return toMinor(v);
  } catch {
    return ZERO;
  }
}

/** Bir makbuzun satırı: brüt, stopaj, diğer kesintiler, net. */
export function makbuzRow(x: MakbuzSource): MakbuzRow {
  const gross = minor(x.tax_exclusive_amount);
  const withholding = minor(x.income_tax_withholding_amount);
  const net = minor(x.payable_amount);
  let other = gross - withholding - net;
  // Yuvarlama ya da bozuk tutar: eksi kesinti gösterilmez.
  if (other < ZERO) other = ZERO;
  return {
    uuid: x.uuid,
    number: x.invoice_number,
    date: x.issue_date,
    producer: x.counterparty_name ?? "",
    producerId: x.counterparty_tax_id ?? "",
    gross: fromMinor(gross),
    withholding: fromMinor(withholding),
    other: fromMinor(other),
    net: fromMinor(net),
    cancelled: x.status === "cancelled",
  };
}

/** Dönemin toplamları; iptal edilen makbuz sayılmaz. */
export function makbuzTotals(rows: readonly MakbuzRow[]): MakbuzTotals {
  let gross = ZERO;
  let withholding = ZERO;
  let other = ZERO;
  let net = ZERO;
  let count = 0;
  for (const r of rows) {
    if (r.cancelled) continue;
    count++;
    gross += minor(r.gross);
    withholding += minor(r.withholding);
    other += minor(r.other);
    net += minor(r.net);
  }
  return {
    count,
    gross: fromMinor(gross),
    withholding: fromMinor(withholding),
    other: fromMinor(other),
    net: fromMinor(net),
  };
}

/** Stopaj oranı yüzde olarak ("2", "1.5"); brüt yoksa null. */
export function withholdingRate(r: MakbuzRow): string | null {
  const gross = minor(r.gross);
  if (gross === ZERO) return null;
  // Yüzde, iki haneye yuvarlı: stopaj × 10000 / brüt (yüzde × 100).
  const hundredths =
    (minor(r.withholding) * BigInt(10000) + gross / BigInt(2)) / gross;
  const s = fromMinor(hundredths);
  return s.replace(/\.?0+$/, "");
}

/** Excel listesinin (#1167) bir makbuzunun yükleme sonucu (rapor öğesi). */
export type ListItem = {
  status: string;
  rows?: number[] | null;
  error_code?: string;
};

/** Sunucunun liste / satır hata kodlarının metinleri. */
export const LIST_ERROR_TEXT: Record<string, string> = {
  list_no_header: "office.mustahsil.list_error.list_no_header",
  list_empty: "office.mustahsil.list_error.list_empty",
  row_number_missing: "office.mustahsil.list_error.row_number_missing",
  row_date_invalid: "office.mustahsil.list_error.row_date_invalid",
  row_producer_id_invalid:
    "office.mustahsil.list_error.row_producer_id_invalid",
  row_amount_invalid: "office.mustahsil.list_error.row_amount_invalid",
  row_gross_missing: "office.mustahsil.list_error.row_gross_missing",
  row_net_negative: "office.mustahsil.list_error.row_net_negative",
  row_conflict: "office.mustahsil.list_error.row_conflict",
  row_cancelled: "office.mustahsil.list_error.row_cancelled",
};

/** Rapordaki hatalı makbuzlardan kaçı tek tek yazılır. */
export const LIST_ERROR_SHOWN = 5;

/**
 * Excel listesinin okunamayan makbuzları, satır numaralarıyla düz Türkçe
 * ("Satır 4: tarih okunamadı"). En çok LIST_ERROR_SHOWN tane; fazlası
 * "ve 3 makbuz daha" olarak.
 */
export function listRowErrors(
  t: (key: string, params?: Record<string, string | number>) => string,
  items: ListItem[],
): string[] {
  const bad = items.filter((i) => i.status === "failed");
  const out = bad.slice(0, LIST_ERROR_SHOWN).map((i) => {
    const code = i.error_code ?? "";
    const message = t(
      code in LIST_ERROR_TEXT
        ? LIST_ERROR_TEXT[code]
        : "office.mustahsil.list_error.other",
    );
    const rows = i.rows ?? [];
    return rows.length > 0
      ? t("office.mustahsil.list_row", { rows: rows.join(", "), message })
      : message;
  });
  if (bad.length > LIST_ERROR_SHOWN)
    out.push(
      t("office.mustahsil.list_more", { count: bad.length - LIST_ERROR_SHOWN }),
    );
  return out;
}
