/**
 * Cari bulunamazsa açılış yöntemi (#1167): seçicinin yanında gösterilen
 * örnek kod. Backend `luca.CariExample` ile aynı kural; kayıtlı ayar için
 * backend'in döndürdüğü `example` kullanılır, bu yalnız kaydetmeden önceki
 * taslak içindir.
 */
export type CariOpeningDraft = {
  method: "sequential" | "tax_id" | "first_letter" | "fixed";
  prefix: string;
  fixedCode: string;
};

const PREFIX_RE = /^[0-9]{3}(\.[0-9]+)*$/;
const FIXED_RE = /^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)+$/;

/** Taslak geçerli mi; değilse hata anahtarı (office.cari_opening.error_*). */
export function cariOpeningError(
  main: string,
  d: CariOpeningDraft,
): "prefix" | "fixed" | null {
  const prefix = d.prefix.trim();
  if (prefix && (!PREFIX_RE.test(prefix) || prefix.slice(0, 3) !== main)) {
    return "prefix";
  }
  if (d.method === "fixed") {
    const code = d.fixedCode.trim();
    if (!FIXED_RE.test(code) || code.slice(0, 3) !== main) return "fixed";
  }
  return null;
}

/** İlk carinin alacağı kod (boş planda). */
export function cariExample(main: string, d: CariOpeningDraft): string {
  const own = d.prefix.trim();
  const prefix = own || main;
  switch (d.method) {
    case "fixed":
      return d.fixedCode.trim();
    case "tax_id":
      return `${prefix}.<VKN/TCKN>`;
    case "first_letter":
      return `${prefix}.A.01`;
    default:
      return own ? `${prefix}.001` : `${main}.01.001`;
  }
}
