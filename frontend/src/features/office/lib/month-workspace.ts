/**
 * Mükellefin ay ekranı (#1167): Luca önizlemesinin fişleri ayın tek
 * ekranında. Tür sekmelerinin sayıları (kaç fiş, kaçı sorunlu), sekmenin
 * Luca türü, seçili fişlerden gönderilecek türler ve satırın durumu. Saf
 * mantık; ekran taxpayer-month-page.tsx.
 */
import type { DropPage } from "./smart-drop";
import type { LucaKind } from "./luca-kinds";
import {
  PREVIEW_KINDS,
  type JournalPreview,
  type PreviewEntry,
  type PreviewKind,
} from "./luca-preview";

/** Sekme: "" = Tümü. */
export type MonthTab = PreviewKind | "";

export type TabCount = {
  tab: MonthTab;
  /** Sekmedeki fiş sayısı (dönemin tamamı, sayfalardan bağımsız). */
  total: number;
  /** Sekmedeki sorunlu fiş sayısı. */
  problems: number;
};

/**
 * Sekmelerin sayıları sunucunun dönem özetinden: "Tümü" türlerin toplamı,
 * böylece sekmelerin toplamı her zaman Tümü'ye eşittir. Bütün türler her
 * zaman görünür, sıra sabit (Alış, Satış, Masraf, Z raporu, Banka, Diğer):
 * boş tür 0 der, kart yerinden kaymaz.
 */
export function tabCounts(
  summary: Pick<JournalPreview["summary"], "kinds" | "kind_problems"> | null,
): TabCount[] {
  const kinds = PREVIEW_KINDS.map((k) => ({
    tab: k as MonthTab,
    total: summary?.kinds[k] ?? 0,
    problems: summary?.kind_problems?.[k] ?? 0,
  }));
  const all: TabCount = {
    tab: "",
    total: kinds.reduce((n, k) => n + k.total, 0),
    problems: kinds.reduce((n, k) => n + k.problems, 0),
  };
  return [all, ...kinds];
}

/** Önizleme türünün "Luca'ya aktar" türü. */
export const LUCA_KIND_OF: Record<PreviewKind, LucaKind> = {
  purchase_invoice: "incoming_invoices",
  sales_invoice: "outgoing_invoices",
  expense: "expenses",
  z_report: "z",
  bank: "bank",
  other: "journals",
};

/** Seçili fişlerin (ya da sekmenin) gönderilecek türleri, tekrarsız. */
export function lucaKindsOf(kinds: Iterable<PreviewKind>): LucaKind[] {
  const out = new Set<LucaKind>();
  for (const k of kinds) out.add(LUCA_KIND_OF[k]);
  return [...out];
}

/** Satırın bir bakışta durumu. */
export type RowState = "blocked" | "problem" | "ready" | "exported";

/**
 * Engelleyen sorun kırmızı, diğer sorunlar sarı; sorunsuz taslak / onaylı
 * fiş "hazır" (yeşil tik), aktarılmış fiş "aktarıldı".
 */
export function rowState(entry: Pick<PreviewEntry, "status" | "issues">) {
  if (entry.status === "exported") return "exported" as const;
  if (entry.issues.some((i) => i.blocking)) return "blocked" as const;
  if (entry.issues.length) return "problem" as const;
  return "ready" as const;
}

/**
 * Seçimden onaylanabilecek fişler: taslak, engelleyen sorunu olmayan ve
 * mükerrer olabileceği söylenmeyen (Fişler ekranındaki "temizleri onayla"
 * ile aynı; sunucu engelli fişi zaten 422 ile reddeder).
 */
export function approvable(entries: readonly PreviewEntry[]): PreviewEntry[] {
  return entries.filter(
    (e) =>
      e.status === "draft" &&
      !e.issues.some((i) => i.blocking || i.code === "possible_duplicate"),
  );
}

/** Bırakma alanının tür seçimi: "auto" = ay ekranının kendi kuralı. */
export type DropChoice =
  "auto" | "invoices" | "bank" | "expenses" | "zreports" | "mustahsil";

export const DROP_CHOICES: readonly DropChoice[] = [
  "auto",
  "invoices",
  "bank",
  "expenses",
  "zreports",
  "mustahsil",
];

/** Seçilen türün bırakma sayfası (mevcut yönlendirme kuralları). */
export function dropPageOf(choice: DropChoice): DropPage {
  return choice === "auto" ? "month" : choice;
}
