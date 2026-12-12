/**
 * "Luca'ya aktar" türleri (#1165): alış faturaları, satış faturaları,
 * masraflar, Z raporları ve banka ayrı ayrı gönderilir. Son seçim mükellef
 * başına hatırlanır (localStorage); sayfa düğmeleri yalnız kendi türlerini
 * gönderir ve ayın o türü daha önce gittiyse bunu gösterir.
 */

/** Sunucunun dosya türleri (AgentTaskFileKind ile aynı). */
export type LucaKind =
  | "bank"
  | "z"
  | "incoming_invoices"
  | "outgoing_invoices"
  | "expenses"
  | "journals";

/** Yükleme sırası (sunucuyla aynı). */
export const LUCA_KIND_ORDER: readonly LucaKind[] = [
  "bank",
  "z",
  "incoming_invoices",
  "outgoing_invoices",
  "expenses",
  "journals",
];

/** "Luca'ya aktar" düğmesi olan sayfalar. */
export type LucaPage =
  | "invoices"
  | "bank"
  | "expenses"
  | "z"
  | "mustahsil"
  /** Mükellefin ay ekranı (#1167): ayın bütün türleri. */
  | "month";

/** Sayfanın gönderebildiği türler. */
export const PAGE_KINDS: Record<LucaPage, readonly LucaKind[]> = {
  invoices: ["incoming_invoices", "outgoing_invoices"],
  bank: ["bank"],
  expenses: ["expenses"],
  z: ["z"],
  // e-Müstahsil makbuzları (#1167) Luca'ya alış faturası fişleriyle gider:
  // ayrı bir aktarım türü yok, "Alış faturaları" ayın makbuzlarını da taşır.
  mustahsil: ["incoming_invoices"],
  month: LUCA_KIND_ORDER,
};

export type KindStore = Pick<Storage, "getItem" | "setItem">;

/** Tarayıcının localStorage'ı; yoksa ya da kapalıysa null. */
export function browserStore(): KindStore | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}

const PREFIX = "office.luca.kinds";

function storeKey(slug: string, scope: string) {
  return `${PREFIX}:${slug.toLowerCase()}:${scope}`;
}

/** Yükleme sırasında, yalnız izin verilen türler, tekrarsız. */
export function orderKinds(
  kinds: Iterable<string>,
  allowed: readonly LucaKind[] = LUCA_KIND_ORDER,
): LucaKind[] {
  const want = new Set(kinds);
  return LUCA_KIND_ORDER.filter((k) => allowed.includes(k) && want.has(k));
}

/** Kayıtlı seçim; bozuk, boş ya da izinsizse null. */
export function readKinds(
  store: KindStore | null,
  slug: string,
  scope: string,
  allowed: readonly LucaKind[] = LUCA_KIND_ORDER,
): LucaKind[] | null {
  if (!store) return null;
  try {
    const raw = store.getItem(storeKey(slug, scope));
    if (!raw) return null;
    const v: unknown = JSON.parse(raw);
    if (!Array.isArray(v)) return null;
    const out = orderKinds(
      v.filter((x): x is string => typeof x === "string"),
      allowed,
    );
    return out.length ? out : null;
  } catch {
    return null;
  }
}

export function writeKinds(
  store: KindStore | null,
  slug: string,
  scope: string,
  kinds: readonly LucaKind[],
) {
  if (!store || !kinds.length) return;
  try {
    store.setItem(storeKey(slug, scope), JSON.stringify(orderKinds(kinds)));
  } catch {
    // Dolu ya da kapalı depolama: seçim hatırlanmaz, aktarım etkilenmez.
  }
}

const OFFICE_SCOPE = "office";
const taxpayerScope = (engagement: string) => `taxpayer:${engagement}`;
const pageScope = (page: LucaPage, engagement: string) =>
  `page:${page}:${engagement}`;

/**
 * Ana "Luca'ya aktar" penceresinin türleri: tek mükellef seçiliyse onun son
 * seçimi, yoksa ofisin son seçimi, o da yoksa varsayılan.
 */
export function rememberedKinds(
  store: KindStore | null,
  slug: string,
  engagements: readonly string[],
  fallback: readonly LucaKind[],
): LucaKind[] {
  const own =
    engagements.length === 1
      ? readKinds(store, slug, taxpayerScope(engagements[0]))
      : null;
  return own ?? readKinds(store, slug, OFFICE_SCOPE) ?? [...fallback];
}

/** Mükellefin kendi son seçimi; yoksa null. */
export function taxpayerKinds(
  store: KindStore | null,
  slug: string,
  engagement: string,
): LucaKind[] | null {
  return readKinds(store, slug, taxpayerScope(engagement));
}

/** Ana pencerenin seçimi: her seçilen mükellef ve ofis için saklanır. */
export function rememberKinds(
  store: KindStore | null,
  slug: string,
  engagements: readonly string[],
  kinds: readonly LucaKind[],
) {
  for (const e of engagements) writeKinds(store, slug, taxpayerScope(e), kinds);
  writeKinds(store, slug, OFFICE_SCOPE, kinds);
}

/** Sayfa düğmesinin türleri: o sayfada bu mükellef için son seçim. */
export function rememberedPageKinds(
  store: KindStore | null,
  slug: string,
  page: LucaPage,
  engagement: string,
): LucaKind[] {
  const allowed = PAGE_KINDS[page];
  return (
    readKinds(store, slug, pageScope(page, engagement), allowed) ?? [...allowed]
  );
}

export function rememberPageKinds(
  store: KindStore | null,
  slug: string,
  page: LucaPage,
  engagement: string,
  kinds: readonly LucaKind[],
) {
  writeKinds(
    store,
    slug,
    pageScope(page, engagement),
    orderKinds(kinds, PAGE_KINDS[page]),
  );
}

/**
 * Ayın aktarımlarından bir türün durumu: "open" sırada (yardımcı henüz
 * almadı), "running" yardımcı gönderiyor, "sent" Luca'ya gitti. Sunucu tür
 * başına tek açık aktarım tutar (göç 000301): ayın faturaları açıkken
 * bankası gönderilebilir, aynı tür açıkken yeniden gönderilemez.
 */
export type KindMonthState =
  | { kind: LucaKind; state: "none" }
  | { kind: LucaKind; state: "open" }
  | { kind: LucaKind; state: "running" }
  | { kind: LucaKind; state: "sent"; at: string | null };

/** monthKindStates'in okuduğu görev alanları. */
export type MonthTaskLike = {
  kind: string;
  period?: string | null;
  kinds: readonly string[];
  status: string;
  created_at: string;
  finished_at?: string | null;
  summary?: readonly {
    kind: string;
    sent: number;
    cut: number;
    unknown: number;
  }[];
};

const OPEN = new Set(["queued", "claimed", "waiting_user", "running"]);
const RUNNING = new Set(["claimed", "waiting_user", "running"]);
const FINISHED = new Set(["done", "partial", "needs_check"]);

/** Türün açık (sırada ya da gönderiliyor) aktarımı var mı. */
export function isOpenState(s: KindMonthState | undefined) {
  return s?.state === "open" || s?.state === "running";
}

/**
 * Sayfa türlerinin bu ayki durumu: yardımcı gönderiyorsa "running", sırada
 * bekliyorsa "open"; bitmiş
 * bir aktarım o türden Luca'ya fiş yüklediyse "sent" (en son ne zaman);
 * yoksa "none". Özeti olmayan eski görevde bitmiş ve türü seçilmişse
 * gönderilmiş sayılır.
 */
export function monthKindStates(
  tasks: readonly MonthTaskLike[],
  period: string,
  kinds: readonly LucaKind[],
): KindMonthState[] {
  const month = tasks.filter(
    (t) => t.kind === "luca_bulk_export" && t.period === period,
  );
  return kinds.map((kind): KindMonthState => {
    const mine = month.filter((t) => t.kinds.includes(kind));
    if (mine.some((t) => RUNNING.has(t.status)))
      return { kind, state: "running" };
    if (mine.some((t) => OPEN.has(t.status))) return { kind, state: "open" };
    let at: string | null = null;
    let sent = false;
    for (const t of mine) {
      if (!FINISHED.has(t.status)) continue;
      const row = t.summary?.find((s) => s.kind === kind);
      const went = row
        ? row.sent + row.cut + row.unknown > 0
        : !t.summary?.length;
      if (!went) continue;
      sent = true;
      const when = t.finished_at ?? t.created_at;
      if (!at || when > at) at = when;
    }
    return sent ? { kind, state: "sent", at } : { kind, state: "none" };
  });
}
