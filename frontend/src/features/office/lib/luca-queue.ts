/**
 * "Sırada" bekleyen Luca görevinin nedeni ve tek adımlık talimat
 * (saha testi, beta.15). Aktarıcı bilgisayarın son heartbeat'inden türetilir
 * (`luca_runner.helper`). Bilinen bir neden yoksa panel sunucunun
 * `display_reason`ını yazar.
 */

/** Yardımcı bu süreden uzun sessizse çevrimdışı sayılır. */
export const RUNNER_OFFLINE_MS = 2 * 60 * 1000;

export type QueueReason =
  | "approval"
  | "offline"
  | "helper_off"
  | "browser_closed"
  | "discovery"
  | "login"
  | "map_placeholder";

type QueueTask = { kind: string; status: string; approved?: boolean };

type QueueRunner = {
  online?: boolean;
  last_seen_at?: string | null;
  helper?: {
    enabled: boolean;
    discovery_active: boolean;
    login_wait: boolean;
    map_placeholder: boolean;
    browser_open?: boolean;
    last_error?: string;
  } | null;
} | null;

type QueueSettings = {
  luca_runner?: QueueRunner;
  luca_map?: { placeholder: boolean } | null;
} | null;

/**
 * Sıradaki görev neden alınmıyor; bilinen bir neden yoksa null (yardımcı
 * birazdan alır). Öncelik: onay, bilgisayar çevrimdışı, "Yardımcıyı aç"
 * kapalı, ekran tanıtma açık, Luca girişi, yer tutucu harita.
 */
export function queueReason(
  task: QueueTask,
  settings: QueueSettings | undefined,
  now: number = Date.now(),
): QueueReason | null {
  if (task.status !== "queued") return null;
  if (task.approved === false) return "approval";
  const runner = settings?.luca_runner ?? null;
  const seen = runner?.last_seen_at ? Date.parse(runner.last_seen_at) : NaN;
  if (!runner || !runner.online || !(now - seen <= RUNNER_OFFLINE_MS)) return "offline";
  const h = runner.helper;
  if (h && !h.enabled) return "helper_off";
  // Edge kapandı (yardımcı açık): sırada görev olunca pencereyi kendisi açar.
  if (h?.browser_open === false && h.last_error) return "browser_closed";
  if (h?.discovery_active) return "discovery";
  if (h?.login_wait) return "login";
  if (h?.map_placeholder || settings?.luca_map?.placeholder) return "map_placeholder";
  return null;
}
