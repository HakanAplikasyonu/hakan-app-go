/**
 * Fotoğraf / taranmış ekstre (#1167): kontrol penceresinin saf mantığı.
 * Sayfalar sunucudan hücre tablosu olarak gelir; müşavir yanlış okunan
 * hücreyi düzeltir, sayfaların sırasını değiştirir; kaydederken sayfalar
 * ekstre dosyası olarak (JSON) olağan ekstre yüklemesine gider. Ağ çağrısı
 * yoktur.
 */

/** Sunucunun tanıdığı tablo belgesinin türü (statement.PhotoTableKind). */
export const PHOTO_TABLE_KIND = "bank_statement_photo_table";

/** Kontrol edilmiş sayfalar ekstre dosyası olarak (olağan yüklemeye gider). */
export function photoTableFile(
  pages: string[][][],
  name = "ekstre-foto",
): File {
  const body = JSON.stringify({ kind: PHOTO_TABLE_KIND, pages });
  return new File([body], `${name}.json`, { type: "application/json" });
}

/** Bir hücreyi değiştirir (kopya döner; satır kısaysa uzatılır). */
export function setCell(
  pages: string[][][],
  page: number,
  row: number,
  col: number,
  value: string,
): string[][][] {
  return pages.map((p, i) =>
    i !== page
      ? p
      : p.map((r, j) => {
          if (j !== row) return r;
          const next = [...r];
          while (next.length <= col) next.push("");
          next[col] = value;
          return next;
        }),
  );
}

/** Sayfayı bir yukarı (-1) ya da aşağı (+1) taşır; sınırda aynı kalır. */
export function movePage(
  pages: string[][][],
  index: number,
  by: -1 | 1,
): string[][][] {
  const to = index + by;
  if (to < 0 || to >= pages.length) return pages;
  const next = [...pages];
  [next[index], next[to]] = [next[to], next[index]];
  return next;
}

/** Sayfanın en geniş satırı kadar sütun (boş tablo için 0). */
export function columnCount(page: string[][]): number {
  return page.reduce((n, r) => Math.max(n, r.length), 0);
}

/** Bakiyenin bozulduğu yer (sunucunun BALANCE_BREAK ayrıntıları). */
export type BalanceBreak = {
  check: string;
  page: number;
  row: number;
  date: string;
  amount: string;
  direction: string;
  expected: string;
  actual: string;
};

type Detail = { field?: string; message?: string; code?: string };

/**
 * STATEMENT_BALANCE_MISMATCH hatasının ayrıntıları: hangi sayfa ve satırda,
 * beklenen ve okunan bakiye. Ayrıntı yoksa null.
 */
export function balanceBreakOf(
  details: Detail[] | null | undefined,
): BalanceBreak | null {
  const d = (details ?? []).filter((x) => x?.code === "BALANCE_BREAK");
  if (d.length === 0) return null;
  const get = (f: string) => d.find((x) => x.field === f)?.message ?? "";
  const num = (f: string) => {
    const n = Number(get(f));
    return Number.isInteger(n) && n > 0 ? n : 0;
  };
  return {
    check: get("check"),
    page: num("page"),
    row: num("row"),
    date: get("date"),
    amount: get("amount"),
    direction: get("direction"),
    expected: get("expected"),
    actual: get("actual"),
  };
}

/** "2026-10-03" → "03.10.2026"; başka biçim olduğu gibi kalır. */
export function trDate(iso: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  return m ? `${m[3]}.${m[2]}.${m[1]}` : iso;
}

/** "1250.5" → "1.250,50"; sayı değilse olduğu gibi kalır. */
export function trAmount(v: string): string {
  const n = Number(v);
  if (v === "" || !Number.isFinite(n)) return v;
  return n.toLocaleString("tr-TR", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
}
