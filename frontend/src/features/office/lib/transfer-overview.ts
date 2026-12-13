/**
 * Aktarımlar özeti (#1167): ofisin mükellefleri × seçili ay, her türün
 * gerçek durumu: ayın fişlerinden kaçı var, kaçı programa aktarıldı ve
 * masaüstü yardımcısının "Luca'ya aktar" görevleri (sırada, aktarılıyor,
 * aktarıldı). Satırın "Gönder"i mükellefin ay ekranını açar. Saf mantık;
 * ekran transfer-overview-table.tsx.
 */
import {
  monthKindStates,
  type LucaKind,
  type MonthTaskLike,
} from "./luca-kinds";
import { isSingleEntry } from "./ledger-type";
import type { PreviewKind } from "./luca-preview";
import { LUCA_KIND_OF } from "./month-workspace";

/** Özetin sütunları (ay ekranının tür kartlarıyla aynı sıra). */
export const OVERVIEW_KINDS: readonly LucaKind[] = [
  "incoming_invoices",
  "outgoing_invoices",
  "expenses",
  "z",
  "bank",
  "journals",
];

/**
 * Hücrenin durumu: "none" bu ay fiş yok; "waiting" fiş var, hiçbiri
 * gitmedi; "partial" bir kısmı gitti; "sent" hepsi gitti (ya da yardımcı
 * türü gönderdi); "open" / "running" yardımcının aktarımı sırada / sürüyor.
 */
export type OverviewState =
  "none" | "waiting" | "partial" | "sent" | "open" | "running";

export type OverviewCell = {
  kind: LucaKind;
  state: OverviewState;
  /** Ayın bu türdeki fiş sayısı. */
  total: number;
  /** Programa aktarılmış fiş sayısı. */
  exported: number;
  /** Henüz aktarılmamış fiş sayısı. */
  waiting: number;
  /** Yardımcının son gönderdiği an (biliniyorsa). */
  at: string | null;
};

/** Sunucunun ay sayımı: mükellef × önizleme türü. */
export type KindCountLike = {
  engagement_uuid: string;
  kind: string;
  total: number;
  exported: number;
};

export type OverviewRow = {
  engagement: string;
  title: string;
  states: OverviewCell[];
  /** Sırada ya da aktarılıyor olan tür sayısı. */
  open: number;
  /** Bu ay Luca'ya giden tür sayısı. */
  sent: number;
  /** Henüz aktarılmamış fiş sayısı (bütün türler). */
  waiting: number;
};

type TaskWithEngagement = MonthTaskLike & {
  engagement_uuid?: string | null;
};

/** Önizleme türü → aktarım türü (bilinmeyen tür "Diğer"e düşer). */
function lucaKindOf(kind: string): LucaKind {
  return LUCA_KIND_OF[kind as PreviewKind] ?? "journals";
}

/**
 * Bir mükellefin hücreleri: yardımcının açık aktarımı önce gelir; yardımcı
 * türü gönderdiyse "aktarıldı"; yoksa fişlerin durumu.
 */
export function overviewCells(
  tasks: readonly MonthTaskLike[],
  counts: readonly KindCountLike[],
  period: string,
): OverviewCell[] {
  const byKind = new Map<LucaKind, { total: number; exported: number }>();
  for (const c of counts) {
    const k = lucaKindOf(c.kind);
    const cur = byKind.get(k) ?? { total: 0, exported: 0 };
    cur.total += Number(c.total) || 0;
    cur.exported += Number(c.exported) || 0;
    byKind.set(k, cur);
  }
  return monthKindStates(tasks, period, OVERVIEW_KINDS).map((s) => {
    const n = byKind.get(s.kind) ?? { total: 0, exported: 0 };
    const exported = Math.min(n.exported, n.total);
    const cell = {
      kind: s.kind,
      total: n.total,
      exported,
      waiting: n.total - exported,
      at: s.state === "sent" ? s.at : null,
    };
    if (s.state !== "none") return { ...cell, state: s.state };
    const state: OverviewState = !n.total
      ? "none"
      : exported >= n.total
        ? "sent"
        : exported > 0
          ? "partial"
          : "waiting";
    return { ...cell, state };
  });
}

/**
 * Satırlar: bilanço defterli mükellefler (işletme defterinde fiş yok),
 * unvan sırasıyla; `query` unvanda ya da VKN'de arar.
 */
export function overviewRows(
  taxpayers: readonly {
    engagement_uuid: string;
    taxpayer_title: string;
    taxpayer_tax_id: string;
    ledger_type?: string | null;
  }[],
  tasks: readonly TaskWithEngagement[],
  period: string,
  query = "",
  counts: readonly KindCountLike[] = [],
): OverviewRow[] {
  const countsOf = new Map<string, KindCountLike[]>();
  for (const c of counts) {
    const list = countsOf.get(c.engagement_uuid) ?? [];
    list.push(c);
    countsOf.set(c.engagement_uuid, list);
  }
  const byEngagement = new Map<string, TaskWithEngagement[]>();
  for (const t of tasks) {
    if (!t.engagement_uuid) continue;
    const list = byEngagement.get(t.engagement_uuid) ?? [];
    list.push(t);
    byEngagement.set(t.engagement_uuid, list);
  }
  const q = query.trim().toLocaleLowerCase("tr-TR");
  return taxpayers
    .filter((x) => !isSingleEntry(x.ledger_type))
    .filter(
      (x) =>
        !q ||
        x.taxpayer_title.toLocaleLowerCase("tr-TR").includes(q) ||
        x.taxpayer_tax_id.startsWith(q),
    )
    .map((x) => {
      const states = overviewCells(
        byEngagement.get(x.engagement_uuid) ?? [],
        countsOf.get(x.engagement_uuid) ?? [],
        period,
      );
      return {
        engagement: x.engagement_uuid,
        title: x.taxpayer_title,
        states,
        open: states.filter((s) => s.state === "open" || s.state === "running")
          .length,
        sent: states.filter((s) => s.state === "sent").length,
        waiting: states.reduce(
          (n, s) => n + (s.state === "sent" ? 0 : s.waiting),
          0,
        ),
      };
    })
    .sort((a, b) => a.title.localeCompare(b.title, "tr"));
}
