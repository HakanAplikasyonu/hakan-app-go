/**
 * İnceleme kuyruğunun saf yardımcıları: güven kademesi, klavye kısayolu,
 * kararın önbellekte anında yansıması (iyimser güncelleme), belgenin
 * önerilen kaydı (borç / alacak) ve satır uyarıları. React ve ağ yok;
 * birim testleri `review-queue.test.ts`.
 */
import { absDiff, percentOf, sum, toMinor } from "@/lib/decimal";

/** Kuyruktaki bir önerinin bu modülün okuduğu alanları. */
export type QueueSuggestion = {
  uuid: string;
  engagement_uuid?: string | null;
  kind: string;
  target_type: string;
  target_field: string;
  period?: string | null;
  status: string;
  confidence: string;
  /** Kural motorunun gerekçesi ("Önerildi" ipucu, #1167). */
  rationale?: string | null;
  proposed_value: unknown;
  applied_value?: unknown;
  provenance: {
    origin?: string;
    rule_ref?: string;
    inputs?: Record<string, unknown> | null;
  };
};

export const ACCOUNT_KIND = "account_code";
/** Banka hareketinin karşı hesabı (#383): değeri de hesap kodu. */
export const BANK_ACCOUNT_KIND = "bank_account";
export const RECEIPT_KIND = "receipt_field";

/** Mirrors the server's `engine.ValidCode`. */
export const ACCOUNT_CODE_RE = /^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$/;

export function confidenceOf(s: Pick<QueueSuggestion, "confidence">) {
  const n = Number(s.confidence);
  return Number.isFinite(n) ? n : 0;
}

function input(s: Pick<QueueSuggestion, "provenance">, key: string) {
  const v = s.provenance.inputs?.[key];
  return typeof v === "string" || typeof v === "number" ? String(v) : "";
}

/** `{account_code}` değerinin kodu; yoksa "". */
export function codeOf(value: unknown): string {
  if (!value || typeof value !== "object") return "";
  const c = (value as Record<string, unknown>).account_code;
  return typeof c === "string" ? c : "";
}

/** Plan adı yoksa önerinin taşıdığı ad (yeni cari önerisi). */
export function valueNameOf(value: unknown): string {
  if (!value || typeof value !== "object") return "";
  const n = (value as Record<string, unknown>).account_name;
  return typeof n === "string" ? n : "";
}

/** Yürürlükteki kod: uygulanmışsa uygulanan, değilse önerilen. */
export function effectiveCode(s: QueueSuggestion): string {
  return codeOf(s.applied_value) || codeOf(s.proposed_value);
}

/** Hesap kodu taşıyan öneri türleri (kod seçiciyle düzeltilir). */
export function isAccountKind(kind: string) {
  return kind === ACCOUNT_KIND || kind === BANK_ACCOUNT_KIND;
}

// --- Güven kademesi ve süzgeç -------------------------------------------------

/** Kuyruk süzgeci: güven kademesi (düşük < %60, orta %60–90) ya da uyarılı. */
export type Tier = "all" | "low" | "mid" | "warn";
export const TIERS: readonly Tier[] = ["all", "low", "mid", "warn"];

export function tierOf(c: number): "low" | "mid" | "high" {
  return c < 0.6 ? "low" : c < 0.9 ? "mid" : "high";
}

/** Öneren: kural, geçmiş (aynı karşı tarafın kararları), yapay zekâ, belge. */
export type Reason = "rule" | "history" | "ai" | "document" | "input";

export function reasonOf(s: QueueSuggestion): Reason {
  const ref = s.provenance.rule_ref ?? "";
  if (ref.startsWith("history") || ref.startsWith("memory")) return "history";
  if (s.provenance.origin === "model") return "ai";
  if (s.provenance.origin === "document") return "document";
  if (s.provenance.origin === "input") return "input";
  return "rule";
}

// --- Klavye -------------------------------------------------------------------

export type ShortcutAction =
  | "next"
  | "prev"
  | "approve"
  | "approve_rule"
  | "reject"
  | "edit"
  | "skip"
  | "undo"
  | "toggle_select"
  | "toggle_document"
  | "help";

type KeyLike = {
  key: string;
  shiftKey?: boolean;
  metaKey?: boolean;
  ctrlKey?: boolean;
  altKey?: boolean;
};

/**
 * Kuyruk kısayolu: J/↓ sonraki, K/↑ önceki, Enter/A onayla, ⇧Enter/⇧A
 * onayla ve kural yap, E düzelt, R reddet, S atla, Z/U geri al, X seç,
 * D belge, ? kısayollar. Ctrl / ⌘ / Alt ile basılanlar tarayıcınındır.
 */
export function shortcutAction(e: KeyLike): ShortcutAction | null {
  if (e.metaKey || e.ctrlKey || e.altKey) return null;
  if (e.key === "?") return "help";
  if (e.key === "ArrowDown") return "next";
  if (e.key === "ArrowUp") return "prev";
  if (e.key === "Enter") return e.shiftKey ? "approve_rule" : "approve";
  const k = e.key.toLocaleLowerCase("en-US");
  if (e.shiftKey) return k === "a" ? "approve_rule" : null;
  switch (k) {
    case "j":
      return "next";
    case "k":
      return "prev";
    case "a":
      return "approve";
    case "e":
      return "edit";
    case "r":
      return "reject";
    case "s":
      return "skip";
    case "z":
    case "u":
      return "undo";
    case "x":
      return "toggle_select";
    case "d":
      return "toggle_document";
    default:
      return null;
  }
}

// --- İyimser önbellek güncellemesi -----------------------------------------

export type ListFilterLike = {
  engagement?: string;
  status?: string;
  kind?: string;
  period?: string;
  invoice?: string;
  limit?: number;
  offset?: number;
};

/** Önerinin, durumu dışında, liste süzgecine uyup uymadığı. */
export function filterMatches(f: ListFilterLike, s: QueueSuggestion) {
  if (f.engagement && f.engagement !== s.engagement_uuid) return false;
  if (f.kind && f.kind !== s.kind) return false;
  if (f.period && f.period !== (s.period ?? "")) return false;
  if (f.invoice && f.invoice !== input(s, "invoice_uuid")) return false;
  return true;
}

export type PageLike<T> = { items: T[]; total: number };

/**
 * Karar verilince (`from` → `to`) bir liste sayfasının yeni hâli: `from`
 * durumundaki süzgeçten öneri düşer, `to` durumundakine eklenir (toplam
 * bir artar; bekleyen ilk sayfaya öneri geri konur). Bütün durumların
 * listesinde (belgenin önerileri) satırın durumu ve uygulanan değeri
 * değişir. Uymayan süzgeç aynen döner (aynı nesne: önbellek değişmez).
 */
export function patchPage<T extends QueueSuggestion>(
  page: PageLike<T>,
  filter: ListFilterLike,
  s: T,
  from: string,
  to: string,
  applied?: unknown,
): PageLike<T> {
  const status = filter.status ?? "pending";
  if (!filterMatches(filter, s)) return page;
  if (status === "all") {
    // Belgenin bütün önerileri (önerilen kayıt): satırın durumu değişir.
    if (!page.items.some((x) => x.uuid === s.uuid)) return page;
    return {
      ...page,
      items: page.items.map((x) =>
        x.uuid === s.uuid
          ? {
              ...x,
              status: to,
              applied_value:
                applied !== undefined
                  ? applied
                  : to === "pending" || to === "rejected"
                    ? null
                    : x.proposed_value,
            }
          : x,
      ),
    };
  }
  if (status === from) {
    return {
      ...page,
      items: page.items.filter((x) => x.uuid !== s.uuid),
      total: Math.max(page.total - 1, 0),
    };
  }
  if (status === to) {
    const first = (filter.offset ?? 0) === 0;
    const present = page.items.some((x) => x.uuid === s.uuid);
    const items =
      to === "pending" && first && !present
        ? [...page.items, { ...s, status: to }].sort(
            (a, b) => confidenceOf(a) - confidenceOf(b),
          )
        : page.items;
    return { ...page, items, total: page.total + 1 };
  }
  return page;
}

export type TaxpayerCounts = {
  items: {
    engagement_uuid: string;
    total: number;
    oldest_created_at: string;
  }[];
  total: number;
};

/** Mükellef sayımı (#710): bekleyen sayısı `delta` kadar değişir. */
export function patchTaxpayers(
  data: TaxpayerCounts,
  filter: { kind?: string; period?: string },
  s: QueueSuggestion,
  delta: number,
): TaxpayerCounts {
  if (!s.engagement_uuid || !filterMatches(filter, s)) return data;
  const items = data.items
    .map((x) =>
      x.engagement_uuid === s.engagement_uuid
        ? { ...x, total: Math.max(x.total + delta, 0) }
        : x,
    )
    .filter((x) => x.total > 0);
  return { ...data, items, total: Math.max(data.total + delta, 0) };
}

/** Kararın sunucudaki yeni durumu. */
export function decidedStatus(
  action: "accept" | "reject" | "correct" | "reopen" | "revert",
) {
  return action === "accept"
    ? "accepted"
    : action === "correct"
      ? "corrected"
      : action === "reject"
        ? "rejected"
        : action === "reopen"
          ? "pending"
          : "reverted";
}

// --- Plan denetimi ve uyarılar -------------------------------------------

/** `POST .../account-plan/check` yanıtı (mükellef başına). */
export type PlanCheck = {
  planLoaded: boolean;
  missing: ReadonlySet<string>;
  nonLeaf: ReadonlySet<string>;
  names: Readonly<Record<string, string>>;
};

export type ReviewWarning =
  | { code: "invalid_code"; account: string }
  | { code: "not_in_plan"; account: string }
  | { code: "open_new"; account: string; name: string }
  | { code: "group_account"; account: string }
  | {
      code: "vat_rate_mismatch";
      account: string;
      rate: string;
      nameRate: string;
    }
  | { code: "possible_duplicate"; number: string };

const RATE_IN_NAME = /%\s?(\d+(?:[.,]\d+)?)/;

/** "İNDİRİLECEK KDV %20" → "20"; oran yoksa "". */
export function rateInName(name: string) {
  const m = RATE_IN_NAME.exec(name);
  return m ? m[1].replace(",", ".") : "";
}

function sameRate(a: string, b: string) {
  const x = Number(a);
  const y = Number(b);
  return Number.isFinite(x) && Number.isFinite(y) && Math.abs(x - y) < 0.001;
}

/** Hesabın planındaki adı, yoksa önerinin taşıdığı ad. */
export function accountName(
  s: QueueSuggestion,
  code: string,
  check?: PlanCheck,
) {
  return (
    check?.names[code] ||
    (code === codeOf(s.proposed_value) ? valueNameOf(s.proposed_value) : "")
  );
}

/**
 * Bir önerinin satır uyarıları: kod geçersiz, mükellefin planında yok
 * (yeni cari açılacaksa bilgi), alt hesabı olan grup hesabı, KDV hesabının
 * adındaki oran satırın oranından farklı, aynı numaralı başka belge.
 * `check` yoksa (plan okunamadı) plana dayanan uyarı verilmez.
 */
export function suggestionWarnings(
  s: QueueSuggestion,
  check: PlanCheck | undefined,
  duplicates: ReadonlySet<string> = new Set(),
): ReviewWarning[] {
  const out: ReviewWarning[] = [];
  if (isAccountKind(s.kind)) {
    const code = codeOf(s.proposed_value);
    if (code && !ACCOUNT_CODE_RE.test(code)) {
      out.push({ code: "invalid_code", account: code });
    } else if (code && check?.planLoaded) {
      if (check.missing.has(code)) {
        const v = s.proposed_value as Record<string, unknown>;
        out.push(
          v.open_new === true
            ? { code: "open_new", account: code, name: valueNameOf(v) }
            : { code: "not_in_plan", account: code },
        );
      } else if (check.nonLeaf.has(code)) {
        out.push({ code: "group_account", account: code });
      }
    }
    const rate = input(s, "tax_rate");
    const name = code ? accountName(s, code, check) : "";
    const nameRate = rateInName(name);
    if (
      s.target_field === "vat_account_code" &&
      rate &&
      nameRate &&
      !sameRate(rate, nameRate)
    ) {
      out.push({ code: "vat_rate_mismatch", account: code, rate, nameRate });
    }
  }
  const doc = documentKey(s);
  if (doc && duplicates.has(doc)) {
    out.push({
      code: "possible_duplicate",
      number: input(s, "invoice_number"),
    });
  }
  return out;
}

/** Bilgi (sarı değil): yeni cari açılması beklenen bir durumdur. */
export function isBlocking(w: ReviewWarning) {
  return w.code !== "open_new";
}

/** Belgenin kimliği: fatura, fiş ya da banka hareketi. */
export function documentKey(s: QueueSuggestion) {
  const inv = input(s, "invoice_uuid");
  if (inv) return `invoice:${inv}`;
  const rec = input(s, "receipt_uuid");
  if (rec) return `receipt:${rec}`;
  return "";
}

/**
 * Yüklü sayfada olası mükerrer belgeler: aynı karşı taraf (VKN) ve aynı
 * belge numarası farklı iki faturada. Dönen küme `documentKey` değerleridir.
 */
export function duplicateDocuments(list: readonly QueueSuggestion[]) {
  const byNumber = new Map<string, Set<string>>();
  for (const s of list) {
    const inv = input(s, "invoice_uuid");
    const no = input(s, "invoice_number");
    if (!inv || !no) continue;
    const key = `${s.engagement_uuid ?? ""}|${input(s, "counterparty_tax_id")}|${no}`;
    const set = byNumber.get(key) ?? new Set<string>();
    set.add(`invoice:${inv}`);
    byNumber.set(key, set);
  }
  const out = new Set<string>();
  for (const set of byNumber.values()) {
    if (set.size > 1) for (const k of set) out.add(k);
  }
  return out;
}

/** Sayfadaki hesap kodları, mükellef başına (plan denetimi için). */
export function codesByEngagement(list: readonly QueueSuggestion[]) {
  const out = new Map<string, Set<string>>();
  for (const s of list) {
    if (!s.engagement_uuid || !isAccountKind(s.kind)) continue;
    const code = effectiveCode(s);
    if (!code || !ACCOUNT_CODE_RE.test(code)) continue;
    const set = out.get(s.engagement_uuid) ?? new Set<string>();
    set.add(code);
    out.set(s.engagement_uuid, set);
  }
  return out;
}

/**
 * Denetlenen kodlar yalnız büyür: karar verilip öneri listeden düşünce plan
 * denetimi yeniden sorulmaz; yeni kod gelince (sonraki sayfa, yenileme)
 * mükellefin listesi genişler. Yeni kod yoksa aynı nesne döner.
 */
export function mergeCodes(
  known: Readonly<Record<string, readonly string[]>>,
  add: ReadonlyMap<string, ReadonlySet<string>>,
): Readonly<Record<string, readonly string[]>> {
  let out: Record<string, readonly string[]> | null = null;
  for (const [eng, codes] of add) {
    const have = new Set(known[eng] ?? []);
    const fresh = [...codes].filter((c) => !have.has(c));
    if (!fresh.length) continue;
    out ??= { ...known };
    out[eng] = [...have, ...fresh].sort();
  }
  return out ?? known;
}

// --- Önerilen kayıt (borç / alacak) ---------------------------------------

export type InvoiceItemLike = {
  line_no: number;
  name: string;
  tax_rate: string;
  tax_exclusive_amount: string;
  tax_amount: string;
};

export type InvoiceLike = {
  direction: string;
  type: string;
  currency: string;
  payable_amount: string;
  withholding_amount: string;
  items: InvoiceItemLike[];
};

export type PostingRole = "line" | "vat" | "counterparty" | "withholding";

export type PostingLine = {
  key: string;
  role: PostingRole;
  /** Boş: bu satır için öneri yok (ya da tevkifat satırı). */
  code: string;
  side: "debit" | "credit";
  amount: string;
  itemName?: string;
  rate?: string;
  /** Satırın önerisi (varsa) ve durumu. */
  suggestion?: QueueSuggestion;
};

export type Posting = {
  lines: PostingLine[];
  debit: string;
  credit: string;
  /** |borç − alacak| kuruş; 1 kuruştan büyükse kayıt tutmuyor. */
  diffMinor: bigint;
  currency: string;
  /** Faturadaki KDV oranla uyuşmayan satırlar (satır no). */
  vatMismatchLines: number[];
};

/** Kapanmış (reddedilmiş, geri alınmış, yerine yenisi gelmiş) öneri sayılmaz. */
function live(s: QueueSuggestion) {
  return !["rejected", "reverted", "superseded"].includes(s.status);
}

function lineNoOf(s: QueueSuggestion) {
  return Number(input(s, "line_no")) || 0;
}

/**
 * Faturanın önerilen kaydı: her kalemin hesabı ve KDV hesabı, cari hesap
 * ve (varsa) tevkifat. Alışta kalem ve KDV borç, cari alacak; satışta
 * tersi; iade faturasında yönler yer değiştirir. Tutarlar faturadan
 * (vergisiz tutar, KDV, ödenecek). Aynı alanın birden çok önerisi varsa
 * kapanmamış olan (bekleyen ya da uygulanan) alınır.
 */
export function buildPosting(
  invoice: InvoiceLike,
  suggestions: readonly QueueSuggestion[],
): Posting {
  const pick = (pred: (s: QueueSuggestion) => boolean) =>
    suggestions.find((s) => live(s) && pred(s));
  const purchase = invoice.direction === "incoming";
  const refund = /IADE/i.test(invoice.type);
  const docSide: "debit" | "credit" = purchase !== refund ? "debit" : "credit";
  const cariSide: "debit" | "credit" = docSide === "debit" ? "credit" : "debit";
  const lines: PostingLine[] = [];
  const vatMismatchLines: number[] = [];
  for (const it of invoice.items) {
    const line = pick(
      (s) =>
        s.target_type === "invoice_item" &&
        s.target_field === "account_code" &&
        lineNoOf(s) === it.line_no,
    );
    lines.push({
      key: `line-${it.line_no}`,
      role: "line",
      code: line ? effectiveCode(line) : "",
      side: docSide,
      amount: it.tax_exclusive_amount,
      itemName: it.name,
      rate: it.tax_rate,
      suggestion: line,
    });
    if (toMinor(it.tax_amount) !== BigInt(0)) {
      const vat = pick(
        (s) =>
          s.target_type === "invoice_item" &&
          s.target_field === "vat_account_code" &&
          lineNoOf(s) === it.line_no,
      );
      lines.push({
        key: `vat-${it.line_no}`,
        role: "vat",
        code: vat ? effectiveCode(vat) : "",
        side: docSide,
        amount: it.tax_amount,
        itemName: it.name,
        rate: it.tax_rate,
        suggestion: vat,
      });
    }
    // Faturadaki KDV, vergisiz tutar × oran ile 5 kuruştan fazla ayrışıyorsa.
    if (
      it.tax_rate &&
      absDiff(it.tax_amount, percentOf(it.tax_exclusive_amount, it.tax_rate)) >
        BigInt(5)
    ) {
      vatMismatchLines.push(it.line_no);
    }
  }
  if (toMinor(invoice.withholding_amount) !== BigInt(0)) {
    lines.push({
      key: "withholding",
      role: "withholding",
      code: "",
      side: cariSide,
      amount: invoice.withholding_amount,
    });
  }
  const cari = pick((s) => s.target_type === "customer");
  lines.push({
    key: "counterparty",
    role: "counterparty",
    code: cari ? effectiveCode(cari) : "",
    side: cariSide,
    amount: invoice.payable_amount,
    suggestion: cari,
  });
  const debit = sum(
    lines.filter((l) => l.side === "debit").map((l) => l.amount),
  );
  const credit = sum(
    lines.filter((l) => l.side === "credit").map((l) => l.amount),
  );
  return {
    lines,
    debit,
    credit,
    diffMinor: absDiff(debit, credit),
    currency: invoice.currency || "TRY",
    vatMismatchLines,
  };
}
