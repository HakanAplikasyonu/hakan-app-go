/**
 * Aktarımlar özeti (#1167): ofisin mükellefleri × seçili ay, her türün Luca
 * aktarım durumu (gönderilmedi, sırada, aktarılıyor, aktarıldı). Satırın
 * "Gönder"i mükellefin ay ekranını açar. Saf mantık; ekran
 * office-transfers-page.tsx.
 */
import {
  monthKindStates,
  type KindMonthState,
  type LucaKind,
  type MonthTaskLike,
} from "./luca-kinds";
import { isSingleEntry } from "./ledger-type";

/** Özetin sütunları (ay ekranının sekme sırası). */
export const OVERVIEW_KINDS: readonly LucaKind[] = [
  "incoming_invoices",
  "outgoing_invoices",
  "expenses",
  "z",
  "bank",
];

export type OverviewRow = {
  engagement: string;
  title: string;
  states: KindMonthState[];
  /** Sırada ya da aktarılıyor olan tür sayısı. */
  open: number;
  /** Bu ay Luca'ya giden tür sayısı. */
  sent: number;
};

type TaskWithEngagement = MonthTaskLike & {
  engagement_uuid?: string | null;
};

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
): OverviewRow[] {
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
      const states = monthKindStates(
        byEngagement.get(x.engagement_uuid) ?? [],
        period,
        OVERVIEW_KINDS,
      );
      return {
        engagement: x.engagement_uuid,
        title: x.taxpayer_title,
        states,
        open: states.filter((s) => s.state === "open" || s.state === "running")
          .length,
        sent: states.filter((s) => s.state === "sent").length,
      };
    })
    .sort((a, b) => a.title.localeCompare(b.title, "tr"));
}
