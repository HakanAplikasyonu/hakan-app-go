/**
 * Aktarıcı bilgisayarın "Son görülme X dk önce" yazısı (heartbeat / yoklama
 * zamanı). Panel bunu kendi kendine yeniler; sayfa yenilenmeden de
 * "Çevrimiçi" eskimez.
 */

/** Bu süreden uzun sessiz aktarıcı çevrimdışı sayılır (sunucuyla aynı). */
export const RUNNER_ONLINE_MS = 2 * 60 * 1000;

export type SeenAgo =
  | { unit: "sec" | "min" | "hour"; count: number }
  | { unit: "date" };

/** Son görülmeden bu yana geçen süre; bir günden eskiyse tarih yazılır. */
export function seenAgo(iso: string, now: number = Date.now()): SeenAgo {
  const ms = Math.max(0, now - Date.parse(iso));
  if (Number.isNaN(ms)) return { unit: "date" };
  const sec = Math.floor(ms / 1000);
  if (sec < 60) return { unit: "sec", count: sec };
  const min = Math.floor(sec / 60);
  if (min < 60) return { unit: "min", count: min };
  const hour = Math.floor(min / 60);
  if (hour < 24) return { unit: "hour", count: hour };
  return { unit: "date" };
}

/** Sunucunun "online" değeri eskiyebilir: son görülme de 2 dakikadan yeni olmalı. */
export function runnerOnline(
  runner: { online: boolean; last_seen_at?: string | null },
  now: number = Date.now(),
): boolean {
  if (!runner.online || !runner.last_seen_at) return false;
  return now - Date.parse(runner.last_seen_at) <= RUNNER_ONLINE_MS;
}
