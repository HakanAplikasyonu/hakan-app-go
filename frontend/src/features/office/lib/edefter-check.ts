/**
 * Luca'da e-Defter uyumu kontrolünün panel durumu (salt okuma görevi).
 * Masaüstü yardımcısı Luca'da yalnızca okur; sonuç uyumsuz fiş sayısı ve
 * varsa mükerrer kayıt sayısıdır. Saf işlev: veritabanı ve ağ yok.
 */

export type EdefterCheckLike = {
  kind: string;
  status: string;
  period: string | null;
  engagement_uuid: string;
  created_at: string;
  error_code?: string;
  error_message?: string;
  edefter?: {
    uncompliant_count: number;
    duplicate_count: number | null;
  };
};

export type EdefterCheckState =
  | { state: "none" }
  | { state: "running" }
  | { state: "ok" }
  | { state: "warning"; uncompliant: number; duplicate: number | null }
  | { state: "unsupported" }
  | { state: "failed"; code: string; message: string }
  | { state: "cancelled" };

const OPEN = new Set(["queued", "claimed", "waiting_user", "running"]);

export const EDEFTER_CHECK_KIND = "luca_edefter_check";

/** Mükellef ve ayın en yeni e-Defter uyumu kontrolü. */
export function latestEdefterCheck<T extends EdefterCheckLike>(
  tasks: readonly T[],
  engagement: string,
  period: string,
): T | undefined {
  let best: T | undefined;
  for (const t of tasks) {
    if (t.kind !== EDEFTER_CHECK_KIND) continue;
    if (t.engagement_uuid !== engagement || t.period !== period) continue;
    if (!best || Date.parse(t.created_at) > Date.parse(best.created_at)) {
      best = t;
    }
  }
  return best;
}

/** Kontrolün panelde gösterilecek durumu. */
export function edefterCheckState(
  task: EdefterCheckLike | undefined,
): EdefterCheckState {
  if (!task) return { state: "none" };
  if (OPEN.has(task.status)) return { state: "running" };
  if (task.status === "cancelled") return { state: "cancelled" };
  if (task.status === "done" && task.edefter) {
    const uncompliant = task.edefter.uncompliant_count;
    const duplicate = task.edefter.duplicate_count ?? null;
    if (uncompliant > 0 || (duplicate ?? 0) > 0) {
      return { state: "warning", uncompliant, duplicate };
    }
    return { state: "ok" };
  }
  if (task.error_code === "MAP_UNSUPPORTED") return { state: "unsupported" };
  return {
    state: "failed",
    code: task.error_code ?? "",
    message: task.error_message ?? "",
  };
}
