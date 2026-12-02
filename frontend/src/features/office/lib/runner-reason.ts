/**
 * Aktarıcı bilgisayarın neden görev yapamadığı (yardımcı heartbeat'i,
 * `runner.helper`): panel "Çevrimdışı"nın ya da "Edge kapandı"nın nedenini
 * buradan yazar. Eski masaüstü sürümleri `browser_open` / `last_error`
 * göndermez; o zaman yalnız çevrimdışı olduğu söylenir.
 */
export type RunnerReason =
  | { kind: "offline"; detail?: string }
  | { kind: "helper_off" }
  | { kind: "browser_closed" }
  | { kind: "error"; detail: string };

type RunnerLike = {
  online?: boolean;
  helper?: {
    enabled: boolean;
    browser_open?: boolean;
    last_error?: string;
  } | null;
} | null;

export function runnerReason(runner?: RunnerLike): RunnerReason | null {
  if (!runner) return null;
  const helper = runner.helper ?? null;
  const detail = helper?.last_error?.trim() || undefined;
  if (!runner.online) return detail ? { kind: "offline", detail } : { kind: "offline" };
  if (!helper) return null;
  if (!helper.enabled) return { kind: "helper_off" };
  if (helper.browser_open === false && detail) return { kind: "browser_closed" };
  if (detail) return { kind: "error", detail };
  return null;
}
