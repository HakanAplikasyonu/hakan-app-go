/**
 * Tek bırakma alanı (#1167): Z raporları, Masraflar, Banka ve Faturalar
 * sayfalarında ne bırakılırsa (Excel, PDF, fotoğraf, XML / ZIP) türü
 * dosyanın adından, tarayıcının söylediği türden ve ilk baytlarından
 * bulunur; her dosya o sayfada zaten var olan yola (fiş okuma, Excel
 * içe aktarma, ekstre okuyucu, e-Fatura yükleme) gider. Bu dosya saf
 * mantıktır: tür bulma ve yönlendirme; ağ çağrısı yoktur.
 */

/** Bırakma alanının bulunduğu sayfa. */
export type DropPage =
  | "zreports"
  | "expenses"
  | "bank"
  | "invoices"
  /** e-Müstahsil makbuzları (#1167). */
  | "mustahsil"
  /**
   * Mükellefin ay ekranı (#1167): her tür bırakılır; XML / ZIP e-Fatura
   * (e-Müstahsil makbuzu da) yüklemesine, Excel / MT940 ekstre okuyucuya,
   * fotoğraf fiş okumaya, PDF önce gömülü e-Faturaya sonra fiş okumaya
   * gider. Türü başka olan dosya için ekranda tür seçilir.
   */
  | "month";

/** Dosyanın bulunan türü. */
export type FileKind =
  /** .xlsx ya da .csv (metin tablo). */
  | "sheet"
  /** Eski Excel 97-2003 (.xls). */
  | "xls"
  | "pdf"
  /** JPEG, PNG, WebP, GIF. */
  | "image"
  /** iPhone fotoğrafı (HEIC / HEIF). */
  | "heic"
  | "xml"
  | "zip"
  /** Banka ekstresi MT940 (.sta, .940, .mt940, :61: satırlı metin). */
  | "mt940"
  | "unknown";

/** Dosyanın gideceği mevcut yol. */
export type DropRoute =
  /** Z raporu fotoğrafı / PDF'i: fiş okuma, tür "Z raporu". */
  | "z_capture"
  /** Z raporu Excel / CSV: Z raporu içe aktarma (başlık adlarından). */
  | "z_sheet"
  /** Fiş fotoğrafı / PDF'i: fiş okuma. */
  | "expense_capture"
  /** Masraf Excel / CSV: masraf içe aktarma (başlık adlarından). */
  | "expense_sheet"
  /** Banka ekstresi: ekstre okuyucu (banka kendiliğinden tanınır). */
  | "bank_statement"
  /**
   * Ekstrenin fotoğrafları (sayfaları, #1167): okunur, satırlar ve bakiye
   * denetimi kaydetmeden önce gösterilir.
   */
  | "bank_photo"
  /** e-Fatura XML / ZIP: UBL yükleme işi. */
  | "ubl_upload"
  /** Fatura PDF'i: önce gömülü UBL, yoksa alış faturası olarak okuma. */
  | "invoice_pdf"
  /** Fatura fotoğrafı: alış faturası olarak okuma. */
  | "invoice_capture"
  /** Fatura listesi Excel / CSV: ortak Excel içe aktarma. */
  | "invoice_sheet"
  /**
   * e-Müstahsil makbuzu XML / ZIP ya da XML'i gömülü PDF: aynı UBL yükleme
   * işi; PDF'te XML yoksa fiş okumaya düşmez (makbuz okunmaz).
   */
  | "mustahsil_ubl"
  /**
   * GİB portalının e-Müstahsil makbuz listesi (.xlsx): aynı yükleme işi;
   * her satır (ya da aynı makbuz no'lu satırlar) bir makbuz olur.
   */
  | "mustahsil_list";

/** Dosyanın neden okunmadığı (i18n: office.smart_drop.unsupported_*). */
export type UnsupportedReason =
  | "invoice_file"
  | "bank_file"
  /** e-Müstahsil sayfasında eski Excel (.xls): liste yalnız .xlsx okunur. */
  | "mustahsil_xls"
  /** e-Müstahsil sayfasında fotoğraf: makbuz fotoğraftan okunmaz. */
  | "mustahsil_photo"
  | "unknown";

export type RouteDecision =
  | { route: DropRoute; reason?: undefined }
  | { route?: undefined; reason: UnsupportedReason };

const EXT_KIND: Record<string, FileKind> = {
  xlsx: "sheet",
  xlsm: "sheet",
  csv: "sheet",
  xls: "xls",
  pdf: "pdf",
  jpg: "image",
  jpeg: "image",
  png: "image",
  webp: "image",
  gif: "image",
  heic: "heic",
  heif: "heic",
  xml: "xml",
  zip: "zip",
  sta: "mt940",
  "940": "mt940",
  mt940: "mt940",
};

/** Dosya adının uzantısı (küçük harf, noktasız); yoksa "". */
export function extensionOf(name: string): string {
  const i = name.lastIndexOf(".");
  return i < 0 || i === name.length - 1 ? "" : name.slice(i + 1).toLowerCase();
}

function startsWith(head: Uint8Array, bytes: number[], at = 0): boolean {
  if (head.length < at + bytes.length) return false;
  return bytes.every((b, i) => head[at + i] === b);
}

function ascii(head: Uint8Array, from: number, to: number): string {
  let s = "";
  for (let i = from; i < Math.min(to, head.length); i++)
    s += String.fromCharCode(head[i]);
  return s;
}

/**
 * Dosyanın ilk baytlarından tür (hafif koklama). Kesin bir imza yoksa null:
 * o zaman ad ve tarayıcı türü karar verir. Sıkıştırılmış dosya (PK) .xlsx de
 * olabilir; onu `detectKind` uzantıyla ayırır.
 */
export function sniffKind(head: Uint8Array): FileKind | "zip_container" | null {
  if (startsWith(head, [0x25, 0x50, 0x44, 0x46])) return "pdf"; // %PDF
  if (startsWith(head, [0xff, 0xd8, 0xff])) return "image"; // JPEG
  if (startsWith(head, [0x89, 0x50, 0x4e, 0x47])) return "image"; // PNG
  if (startsWith(head, [0x47, 0x49, 0x46, 0x38])) return "image"; // GIF8
  if (
    startsWith(head, [0x52, 0x49, 0x46, 0x46]) && // RIFF
    ascii(head, 8, 12) === "WEBP"
  )
    return "image";
  if (ascii(head, 4, 8) === "ftyp") {
    const brand = ascii(head, 8, 12);
    if (
      ["heic", "heix", "hevc", "hevx", "mif1", "msf1", "heis"].includes(brand)
    )
      return "heic";
  }
  if (startsWith(head, [0xd0, 0xcf, 0x11, 0xe0])) return "xls"; // OLE (BIFF)
  if (startsWith(head, [0x50, 0x4b, 0x03, 0x04])) return "zip_container";
  // Metin: BOM ve boşluk atlanır; "<" ile başlıyorsa XML.
  let i = startsWith(head, [0xef, 0xbb, 0xbf]) ? 3 : 0;
  while (i < head.length && [0x20, 0x09, 0x0d, 0x0a].includes(head[i])) i++;
  if (i < head.length && head[i] === 0x3c) return "xml";
  // MT940: ":20:" alanı ve ":61:" hareket satırı.
  const text = ascii(head, 0, head.length);
  if (text.includes(":20:") && (text.includes(":61:") || text.includes(":25:")))
    return "mt940";
  return null;
}

/**
 * Dosyanın türü: önce baytlar, sonra uzantı, en son tarayıcının MIME türü.
 * `head` dosyanın ilk birkaç yüz baytıdır (boş olabilir).
 */
export function detectKind(
  name: string,
  mime: string,
  head: Uint8Array = new Uint8Array(),
): FileKind {
  const ext = extensionOf(name);
  const byExt = EXT_KIND[ext];
  const sniffed = sniffKind(head);
  if (sniffed === "zip_container") {
    if (byExt === "sheet") return "sheet";
    if (byExt === "zip") return "zip";
    // Uzantısız ya da yanlış adlı dosya: .xlsx'in parçaları "xl/" altında
    // (yerel başlıklarda dosya adları sıkıştırılmadan durur).
    // Office dosyası ([Content_Types].xml) Word / PowerPoint değilse tablo
    // sayılır; değilse sunucu nedenini söyler.
    const names = ascii(head, 0, head.length);
    if (
      names.includes("xl/") ||
      (names.includes("[Content_Types].xml") &&
        !names.includes("word/") &&
        !names.includes("ppt/")) ||
      mime.toLowerCase().includes("spreadsheetml")
    )
      return "sheet";
    return "zip";
  }
  if (sniffed) return sniffed;
  if (ext === "txt") return "sheet";
  if (byExt) return byExt;
  const m = mime.toLowerCase();
  if (m === "image/heic" || m === "image/heif") return "heic";
  if (m.startsWith("image/")) return "image";
  if (m === "application/pdf") return "pdf";
  if (m === "text/csv" || m.includes("spreadsheetml")) return "sheet";
  if (m === "application/vnd.ms-excel") return "xls";
  if (m.endsWith("/xml") || m.endsWith("+xml")) return "xml";
  if (m.includes("zip")) return "zip";
  return "unknown";
}

/** Sayfaya göre türün gideceği yol ya da neden okunmadığı. */
export function routeFor(page: DropPage, kind: FileKind): RouteDecision {
  switch (page) {
    case "zreports":
      switch (kind) {
        case "image":
        case "heic":
        case "pdf":
          return { route: "z_capture" };
        // Eski Excel (.xls) da aynı içe aktarmaya gider: sunucu okur (#1167).
        case "sheet":
        case "xls":
          return { route: "z_sheet" };
        case "xml":
        case "zip":
          return { reason: "invoice_file" };
        case "mt940":
          return { reason: "bank_file" };
        default:
          return { reason: "unknown" };
      }
    case "expenses":
      switch (kind) {
        case "image":
        case "heic":
        case "pdf":
          return { route: "expense_capture" };
        case "sheet":
        case "xls":
          return { route: "expense_sheet" };
        case "xml":
        case "zip":
          return { reason: "invoice_file" };
        case "mt940":
          return { reason: "bank_file" };
        default:
          return { reason: "unknown" };
      }
    case "bank":
      switch (kind) {
        // Ekstre okuyucu .xls'i de okur (eski Excel desteği orada var).
        case "sheet":
        case "xls":
        case "pdf":
        case "mt940":
          return { route: "bank_statement" };
        // Ekstre fotoğrafı (#1167): sayfalar okunur, kontrol penceresinde
        // gösterilir; taranmış PDF ekstre okuyucuya gider, metni yoksa
        // aynı kontrol penceresine geçer.
        case "image":
        case "heic":
          return { route: "bank_photo" };
        case "xml":
        case "zip":
          return { reason: "invoice_file" };
        default:
          return { reason: "unknown" };
      }
    case "invoices":
      switch (kind) {
        case "xml":
        case "zip":
          return { route: "ubl_upload" };
        case "pdf":
          return { route: "invoice_pdf" };
        case "image":
        case "heic":
          return { route: "invoice_capture" };
        case "sheet":
        case "xls":
          return { route: "invoice_sheet" };
        case "mt940":
          return { reason: "bank_file" };
        default:
          return { reason: "unknown" };
      }
    case "mustahsil":
      switch (kind) {
        case "xml":
        case "zip":
        case "pdf":
          return { route: "mustahsil_ubl" };
        // GİB portalının makbuz listesi (.xlsx); CSV'yi sunucu reddeder.
        case "sheet":
          return { route: "mustahsil_list" };
        case "xls":
          return { reason: "mustahsil_xls" };
        case "image":
        case "heic":
          return { reason: "mustahsil_photo" };
        case "mt940":
          return { reason: "bank_file" };
        default:
          return { reason: "unknown" };
      }
    case "month":
      switch (kind) {
        case "xml":
        case "zip":
          return { route: "ubl_upload" };
        // Ayın Excel'i çoğunlukla banka ekstresidir; masraf, Z ya da
        // e-Müstahsil listesi için ekranda tür seçilir.
        case "sheet":
        case "xls":
        case "mt940":
          return { route: "bank_statement" };
        case "pdf":
          return { route: "invoice_pdf" };
        case "image":
        case "heic":
          return { route: "expense_capture" };
        default:
          return { reason: "unknown" };
      }
  }
}

/** Türü bulunmuş bir dosya. */
export type DetectedFile = { file: File; kind: FileKind };

/** Tek iş: bir yol ve dosyaları (parçalı Z raporunda birden çok fotoğraf). */
export type DropJob =
  | { route: DropRoute; files: DetectedFile[]; reason?: undefined }
  | { route?: undefined; files: DetectedFile[]; reason: UnsupportedReason };

/** Bir Z raporu en çok bu kadar fotoğraftan oluşur (sunucunun sınırı). */
export const MAX_Z_PART_FILES = 5;

/** Bir ekstre en çok bu kadar fotoğraftan (sayfadan) oluşur (sunucu sınırı). */
export const MAX_BANK_PHOTO_PAGES = 10;

/**
 * Dosya adlarının doğal sırası: "sayfa2" "sayfa10"dan önce gelir. Telefonun
 * verdiği adlar (IMG_0012, IMG_0013) çekim sırasıdır; ekstre sayfaları bu
 * sırayla birleşir.
 */
export function byNaturalName<T extends { file: File }>(list: T[]): T[] {
  const coll = new Intl.Collator("tr", { numeric: true, sensitivity: "base" });
  return [...list].sort((a, b) => coll.compare(a.file.name, b.file.name));
}

/**
 * Bırakılan dosyalardan işler. Her dosya kendi işidir; "parçalı Z raporu"
 * seçiliyse Z sayfasındaki fotoğraflar sırasıyla tek Z raporunun parçaları
 * olur (en çok 5'erli). PDF parçalı olmaz: tek başına bir belgedir. Banka
 * sayfasındaki fotoğraflar ad sırasıyla tek ekstrenin sayfalarıdır (en çok
 * 10'arlı).
 */
export function planJobs(
  page: DropPage,
  files: DetectedFile[],
  opts: { zParts?: boolean } = {},
): DropJob[] {
  const jobs: DropJob[] = [];
  const parts: DetectedFile[] = [];
  const bankPages: DetectedFile[] = [];
  for (const f of files) {
    const d = routeFor(page, f.kind);
    // Banka sayfasında birlikte bırakılan fotoğraflar tek ekstrenin
    // sayfalarıdır (#1167).
    if (d.route === "bank_photo") {
      bankPages.push(f);
      continue;
    }
    if (
      opts.zParts &&
      d.route === "z_capture" &&
      (f.kind === "image" || f.kind === "heic")
    ) {
      parts.push(f);
      continue;
    }
    jobs.push(
      d.route
        ? { route: d.route, files: [f] }
        : { reason: d.reason, files: [f] },
    );
  }
  for (let i = 0; i < parts.length; i += MAX_Z_PART_FILES)
    jobs.push({
      route: "z_capture",
      files: parts.slice(i, i + MAX_Z_PART_FILES),
    });
  const pages = byNaturalName(bankPages);
  for (let i = 0; i < pages.length; i += MAX_BANK_PHOTO_PAGES)
    jobs.push({
      route: "bank_photo",
      files: pages.slice(i, i + MAX_BANK_PHOTO_PAGES),
    });
  return jobs;
}

/** Bırakma alanının dosya seçicisinde önerilen türler (her şey bırakılabilir). */
export const DROP_ACCEPT =
  ".xlsx,.xls,.csv,.txt,.pdf,.jpg,.jpeg,.png,.webp,.gif,.heic,.heif,.xml,.zip,.sta,.940,.mt940";
