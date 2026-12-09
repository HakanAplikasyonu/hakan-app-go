import type {
  BankStatementAnalysis,
  BankStatementReport,
} from "../services/bank-posting.service";

// Ekstre yükleme ve önizlemenin saf yardımcıları: sunucudan beklenmedik
// biçimde (boş liste yerine null, geçersiz tarih, eksik hücre) gelen yanıt
// ekranı düşürmesin.

const PERIOD = /^\d{4}-(0[1-9]|1[0-2])$/;

/** Raporun hesapları: sunucu boş listeyi `null` yollasa da dizi. */
export function accountsOf(
  rep: BankStatementReport | null | undefined,
): BankStatementReport["accounts"] {
  return Array.isArray(rep?.accounts) ? rep.accounts : [];
}

/**
 * Raporun yeni hareket eklenen dönemleri (YYYY-MM; en çok 12). Tarihi
 * okunamayan hesap atlanır (geçersiz tarih ekranı düşürmez).
 */
export function periodsOf(
  rep: BankStatementReport | null | undefined,
): string[] {
  const out = new Set<string>();
  for (const a of accountsOf(rep)) {
    if (!a || !(Number(a.inserted) > 0) || !a.from || !a.to) continue;
    const start = String(a.from).slice(0, 7);
    const end = String(a.to).slice(0, 7);
    if (!PERIOD.test(start) || !PERIOD.test(end)) continue;
    let [y, m] = start.split("-").map(Number);
    for (let i = 0; i < 12; i++) {
      const p = `${y}-${String(m).padStart(2, "0")}`;
      out.add(p);
      if (p >= end) break;
      m++;
      if (m > 12) [y, m] = [y + 1, 1];
    }
  }
  return [...out].sort();
}

/**
 * Sunucunun analizini güvenli biçime getirir: boş listeler `null` gelse,
 * hücre dizisi eksik olsa ya da aynı satır numarası iki kez gelse de
 * önizleme çizilir (ekran düşmez).
 */
export function safeAnalysis(a: BankStatementAnalysis): BankStatementAnalysis {
  const columns = (Array.isArray(a.columns) ? a.columns : []).filter(Boolean);
  const seen = new Set<number>();
  const rows = (Array.isArray(a.rows) ? a.rows : []).filter((r) => {
    if (!r || !Number.isFinite(r.row) || seen.has(r.row)) return false;
    seen.add(r.row);
    return true;
  });
  return {
    ...a,
    columns: columns.map((c) => ({ ...c, header: String(c.header ?? "") })),
    rows: rows.map((r) => ({
      ...r,
      cells: (Array.isArray(r.cells) ? r.cells : []).map((c) =>
        c === null || c === undefined ? "" : String(c),
      ),
    })),
    warnings: (Array.isArray(a.warnings) ? a.warnings : []).filter(
      (w) => typeof w === "string" && w !== "",
    ),
    warning_codes: (Array.isArray(a.warning_codes)
      ? a.warning_codes
      : []
    ).filter((w) => typeof w === "string" && (w as string) !== ""),
  };
}

/** Kodlu ileti (sunucu: kod + parametreler). */
export type CodedNotice = { code: string; params?: Record<string, string> };

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

/**
 * Kodlu iletiyi çevirir (#39-42 denetim): `prefix` + kod anahtarı yoksa
 * `fallback` anahtarı (sade Türkçe genel ileti). Ekrana hiçbir zaman
 * "KOD: english" çıkmaz.
 */
export function noticeText(
  t: Translate,
  prefix: string,
  n: CodedNotice | string | null | undefined,
  fallback: string,
  vars: Record<string, string | number> = {},
): string {
  const code = typeof n === "string" ? n : (n?.code ?? "");
  const params = typeof n === "string" ? {} : (n?.params ?? {});
  if (!code) return t(fallback);
  const key = `${prefix}${code}`;
  const text = t(key, { ...params, ...vars });
  return text === key ? t(fallback) : text;
}

/** IBAN'ın yalnız başı ve sonu: "TR12 •••• 3456" (kartta tam IBAN yok). */
export function maskIban(iban: string | null | undefined): string {
  const c = String(iban ?? "")
    .replace(/\s+/g, "")
    .toUpperCase();
  if (c.length <= 8) return c;
  return `${c.slice(0, 4)} •••• ${c.slice(-4)}`;
}

/** Para birimine göre giriş / çıkış (#35 denetim). */
export type CurrencyTotal = {
  currency: string;
  in_total: string;
  out_total: string;
};

/**
 * Hareket özetinin para birimi toplamları. Eski sunucu `by_currency`
 * yollamıyorsa tek satır döner; para birimi bilinmediği için "" (ekran
 * para birimi yazmaz, TL diye göstermez).
 */
export function currencyTotals(
  sum:
    | {
        in_total?: string;
        out_total?: string;
        by_currency?: CurrencyTotal[] | null;
      }
    | null
    | undefined,
): CurrencyTotal[] {
  if (!sum) return [];
  if (Array.isArray(sum.by_currency))
    return sum.by_currency.filter((c) => c && c.currency);
  return [
    {
      currency: "",
      in_total: sum.in_total ?? "0",
      out_total: sum.out_total ?? "0",
    },
  ];
}

/**
 * Hesap kartının bakiye durumu (#53 denetim): `ok` açılış + giriş − çıkış
 * kapanışa eşit; `diff` tutmuyor; `partial` ekstrede bakiye yok (kontrol
 * yapılamadı); `none` yılda hareket yok.
 */
export function balanceState(c: {
  movements: number;
  balanced: boolean;
  difference: string | null;
}): "ok" | "diff" | "partial" | "none" {
  if (!(Number(c.movements) > 0)) return "none";
  if (c.balanced) return "ok";
  if (c.difference !== null && c.difference !== undefined) return "diff";
  return "partial";
}

/** Yılın on iki ayı (YYYY-01 … YYYY-12). */
export function monthsOfYear(year: string | number): string[] {
  return Array.from(
    { length: 12 },
    (_, i) => `${year}-${String(i + 1).padStart(2, "0")}`,
  );
}

/**
 * Hareket aramasının sorgu değeri: boşluklar kırpılır, 100 karakterle
 * sınırlanır (sunucu sınırı); boşsa gönderilmez.
 */
export function searchQuery(
  raw: string | null | undefined,
): string | undefined {
  const v = String(raw ?? "")
    .trim()
    .slice(0, 100);
  return v === "" ? undefined : v;
}
