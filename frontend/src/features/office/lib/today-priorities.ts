/**
 * Ana sayfanın "Bugün" listesi (#1167 UX): müşavirin "bugün ne yapmalıyım?"
 * sorusunun cevabı. Panodaki sayılar, dönem matrisi, beyan takvimi ve
 * panonun dikkat listesi (okunamayan fiş, başarısız aktarım) tek sıralı
 * listeye döner; her satır tek tıkla işin yapıldığı ekrana gider. Saf
 * modül; ekran today-priorities.tsx.
 */
import { routes } from "@/config/routes";

import type { AgendaItem } from "./deadline-agenda";
import { taxReturnHref } from "./related-href";

export type PriorityTone = "danger" | "warn" | "info";

export type PriorityKind =
  | "deadline_overdue"
  | "blockers"
  | "failed_transfer"
  | "deadline_soon"
  | "review"
  | "missing_docs"
  | "missing_statements"
  | "overdue_requests"
  | "unreadable_receipt";

/** Satırda adı geçen mükellef (en çok üç tanesi gösterilir). */
export type PriorityTaxpayer = { engagement: string; title: string };

export type Priority = {
  kind: PriorityKind;
  tone: PriorityTone;
  /** Ekranda büyük yazılan sayı (iş adedi). */
  count: number;
  /** İşin dokunduğu mükellefler, çok işi olan önce. */
  taxpayers: PriorityTaxpayer[];
  /** Bütün mükellef sayısı (taxpayers kısaltılmış olabilir). */
  taxpayerCount: number;
  /** Tek beyan söz konusuysa türü ve dönemi (doğrudan beyana gidilir). */
  only?: { kind: string; period: string };
};

export type AttentionRow = {
  kind: string;
  engagement_uuid: string;
  taxpayer_title: string;
  count: number;
};

export type MatrixCellLike = {
  open_blockers: number;
  missing_items: readonly { requested: boolean }[];
};

export type MatrixRowLike = {
  engagement_uuid: string;
  taxpayer_title: string;
  cell: MatrixCellLike | undefined;
};

export type PriorityInput = {
  /** Onay bekleyen öneri (izin yoksa null). */
  review: number | null;
  /** Açık engelleyici uyarı (izin yoksa null). */
  blockers: number | null;
  /** Son tarihi geçmiş açık belge isteği (izin yoksa null). */
  overdueRequests: number | null;
  /** Seçili dönemin matris satırları. */
  rows: readonly MatrixRowLike[];
  /** Beyan takvimi (yüklenmediyse boş). */
  deadlines: readonly AgendaItem[];
  /** Panonun dikkat listesi. */
  attention: readonly AttentionRow[];
  /** Onay bekleyenler mükellef mükellef (yüklenmediyse boş). */
  reviewTaxpayers?: readonly { engagement_uuid: string; total: number }[];
  /**
   * Eksik banka ekstreleri (hesap + ay); yalnız henüz istenmemiş olanlar
   * sayılır. Takip kapalıysa ya da izin yoksa boş.
   */
  statementGaps?: readonly StatementGapLike[];
};

export type StatementGapLike = {
  engagement_uuid: string;
  taxpayer_title: string;
  requested: boolean;
};

/** "Yakında" sayılan son gün aralığı (gün). */
export const SOON_DAYS = 7;
/** Bir satırda adı yazılan en çok mükellef. */
export const NAMES_SHOWN = 3;

const TONE_RANK: Record<PriorityTone, number> = { danger: 0, warn: 1, info: 2 };

/** Aynı tonda işlerin sırası: süresi olan ve dışarıya giden önce. */
const KIND_RANK: Record<PriorityKind, number> = {
  deadline_overdue: 0,
  blockers: 1,
  failed_transfer: 2,
  deadline_soon: 3,
  review: 4,
  missing_docs: 5,
  missing_statements: 6,
  overdue_requests: 7,
  unreadable_receipt: 8,
};

/** Mükellef başına iş sayısından adlar: çok olan önce, eşitse unvan. */
function topTaxpayers(counts: Map<string, { title: string; n: number }>) {
  const all = [...counts.entries()]
    .map(([engagement, v]) => ({ engagement, title: v.title, n: v.n }))
    .sort((a, b) => b.n - a.n || a.title.localeCompare(b.title, "tr"));
  return {
    taxpayers: all
      .slice(0, NAMES_SHOWN)
      .map(({ engagement, title }) => ({ engagement, title })),
    taxpayerCount: all.length,
  };
}

function tally(
  items: readonly { engagement: string; title: string; n: number }[],
) {
  const m = new Map<string, { title: string; n: number }>();
  for (const i of items) {
    const prev = m.get(i.engagement);
    m.set(i.engagement, { title: i.title, n: (prev?.n ?? 0) + i.n });
  }
  return m;
}

/** Beyan takviminden açık (verilmemiş, kaydı olan) beyanlar. */
function openDeadlines(items: readonly AgendaItem[]) {
  return items.filter((i) => i.status !== "filed" && i.status !== "unknown");
}

/**
 * Sıralı "Bugün" listesi. Sıfır olan iş listelenmez. Sıra: önce kırmızı
 * (son günü geçen beyan, engelleyici uyarı, başarısız aktarım), sonra sarı
 * (yaklaşan son gün, onay, eksik belge, geciken istek, okunamayan fiş).
 */
export function todayPriorities(input: PriorityInput): Priority[] {
  const out: Priority[] = [];
  const push = (
    kind: PriorityKind,
    tone: PriorityTone,
    count: number,
    counts: Map<string, { title: string; n: number }> = new Map(),
    only?: { kind: string; period: string },
  ) => {
    if (count <= 0) return;
    out.push({
      kind,
      tone,
      count,
      ...topTaxpayers(counts),
      ...(only ? { only } : {}),
    });
  };
  const one = (xs: readonly AgendaItem[]) =>
    xs.length === 1 ? { kind: xs[0].kind, period: xs[0].period } : undefined;

  const open = openDeadlines(input.deadlines);
  const overdue = open.filter((i) => i.daysLeft < 0);
  const soon = open.filter((i) => i.daysLeft >= 0 && i.daysLeft <= SOON_DAYS);
  const asTally = (xs: readonly AgendaItem[]) =>
    tally(
      xs.map((i) => ({ engagement: i.engagement, title: i.taxpayer, n: 1 })),
    );
  push(
    "deadline_overdue",
    "danger",
    overdue.length,
    asTally(overdue),
    one(overdue),
  );
  push("deadline_soon", "warn", soon.length, asTally(soon), one(soon));

  if (input.blockers !== null) {
    push(
      "blockers",
      "danger",
      input.blockers,
      tally(
        input.rows
          .filter((r) => (r.cell?.open_blockers ?? 0) > 0)
          .map((r) => ({
            engagement: r.engagement_uuid,
            title: r.taxpayer_title,
            n: r.cell?.open_blockers ?? 0,
          })),
      ),
    );
  }

  const missing = input.rows
    .map((r) => ({
      engagement: r.engagement_uuid,
      title: r.taxpayer_title,
      n: (r.cell?.missing_items ?? []).filter((i) => !i.requested).length,
    }))
    .filter((r) => r.n > 0);
  push(
    "missing_docs",
    "warn",
    missing.reduce((n, r) => n + r.n, 0),
    tally(missing),
  );

  const gaps = (input.statementGaps ?? []).filter((g) => !g.requested);
  push(
    "missing_statements",
    "warn",
    gaps.length,
    tally(
      gaps.map((g) => ({
        engagement: g.engagement_uuid,
        title: g.taxpayer_title,
        n: 1,
      })),
    ),
  );

  if (input.review !== null) {
    const titles = new Map(
      input.rows.map((r) => [r.engagement_uuid, r.taxpayer_title]),
    );
    push(
      "review",
      "warn",
      input.review,
      tally(
        (input.reviewTaxpayers ?? [])
          .filter((r) => r.total > 0 && titles.has(r.engagement_uuid))
          .map((r) => ({
            engagement: r.engagement_uuid,
            title: titles.get(r.engagement_uuid) ?? "",
            n: r.total,
          })),
      ),
    );
  }
  if (input.overdueRequests !== null)
    push("overdue_requests", "warn", input.overdueRequests);

  for (const kind of ["failed_transfer", "unreadable_receipt"] as const) {
    const rows = input.attention.filter((a) => a.kind === kind);
    push(
      kind,
      kind === "failed_transfer" ? "danger" : "warn",
      rows.reduce((n, a) => n + a.count, 0),
      tally(
        rows.map((a) => ({
          engagement: a.engagement_uuid,
          title: a.taxpayer_title,
          n: a.count,
        })),
      ),
    );
  }

  return out.sort(
    (a, b) =>
      TONE_RANK[a.tone] - TONE_RANK[b.tone] ||
      KIND_RANK[a.kind] - KIND_RANK[b.kind],
  );
}

/** Kaç iş acil (kırmızı). */
export function urgentCount(list: readonly Priority[]): number {
  return list.filter((p) => p.tone === "danger").length;
}

/**
 * Satırın tek düğmesi nereye gider: iş tek mükellefteyse onun tam yeri
 * (ay ekranı süzgeçli, beyanı, kuyruğu); birden çok mükellefteyse ofis
 * genelindeki liste. Ofis listesi olmayan iş (okunamayan fiş) en çok işi
 * olan mükellefle başlar.
 */
export function priorityHref(
  p: Priority,
  slug: string,
  period: string,
): string {
  const single = p.taxpayerCount === 1 ? p.taxpayers[0]?.engagement : undefined;
  const top = p.taxpayers[0]?.engagement;
  const t = routes.tenant;
  switch (p.kind) {
    case "deadline_overdue":
    case "deadline_soon": {
      if (single && p.only)
        return taxReturnHref(slug, single, p.only.kind, p.only.period);
      const status = p.kind === "deadline_overdue" ? "late" : "open";
      const q = new URLSearchParams({ view: "calendar", cstatus: status });
      if (single) q.set("q", p.taxpayers[0].title);
      return `${t.taxReturns(slug)}?${q.toString()}`;
    }
    case "blockers":
      return single
        ? t.engagementMonth(slug, single, { period, problems: true })
        : `${t.warnings(slug)}?severity=blocker`;
    case "failed_transfer":
      return single
        ? t.engagementMonth(slug, single, { period })
        : t.transfers(slug);
    case "review":
      return single ? t.engagementReview(slug, single) : t.review(slug);
    case "missing_docs":
      return t.documentCollection(slug, period, single);
    case "missing_statements":
      return top ? t.engagementBank(slug, top) : t.home(slug);
    case "overdue_requests":
      return t.lateDocuments(slug);
    case "unreadable_receipt":
      return top ? t.engagementExpenses(slug, top) : t.home(slug);
  }
}

/** Mükellef adının bağlantısı: o mükellefte bu işin yapıldığı yer. */
export function taxpayerHref(
  kind: PriorityKind,
  engagement: string,
  slug: string,
  period: string,
): string {
  const t = routes.tenant;
  switch (kind) {
    case "deadline_overdue":
    case "deadline_soon":
      return t.engagementTaxReturns(slug, engagement);
    case "blockers":
      return t.engagementMonth(slug, engagement, { period, problems: true });
    case "review":
      return t.engagementReview(slug, engagement);
    case "missing_docs":
      return t.documentCollection(slug, period, engagement);
    case "unreadable_receipt":
      return t.engagementExpenses(slug, engagement);
    case "missing_statements":
      return t.engagementBank(slug, engagement);
    default:
      return t.engagementMonth(slug, engagement, { period });
  }
}

/**
 * Tek mükellefin "Sıradaki iş" listesi (#1167 UX, mükellef sayfası): ana
 * sayfadaki "Bugün" ile aynı kurallar, yalnız bu mükellefin işleri. Ofis
 * geneli sayılar (onay, engelleyici, geciken istek) mükellefin kendi
 * sayılarıyla değiştirilir.
 */
export function taxpayerPriorities(
  input: PriorityInput,
  engagement: string,
  own: {
    /** Mükellefin dönemdeki engelleyici uyarısı (izin yoksa null). */
    blockers: number | null;
    /** Mükellefin son tarihi geçmiş açık belge isteği (bilinmiyorsa null). */
    overdueRequests: number | null;
  },
): Priority[] {
  const reviewTaxpayers = (input.reviewTaxpayers ?? []).filter(
    (r) => r.engagement_uuid === engagement,
  );
  return todayPriorities({
    review:
      input.review === null
        ? null
        : reviewTaxpayers.reduce((n, r) => n + r.total, 0),
    blockers: own.blockers,
    overdueRequests: own.overdueRequests,
    rows: input.rows.filter((r) => r.engagement_uuid === engagement),
    deadlines: input.deadlines.filter((d) => d.engagement === engagement),
    attention: input.attention.filter((a) => a.engagement_uuid === engagement),
    reviewTaxpayers,
    statementGaps: (input.statementGaps ?? []).filter(
      (g) => g.engagement_uuid === engagement,
    ),
  });
}
