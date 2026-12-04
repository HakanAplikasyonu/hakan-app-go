import { RealtimeEvents } from "@/lib/realtime/events";

/**
 * Masaüstünden gelen canlı olaylar (#1034): olay yalnız "değişti" der,
 * hangi sorguların yeniden okunacağını bu tablo söyler. Anahtarların ilk iki
 * parçası her zaman `["tenant", slug]`dir.
 */
const AFFECTED: Record<string, readonly string[]> = {
  [RealtimeEvents.DesktopTasksChanged]: [
    "agent-tasks",
    "sgk",
    "luca-auto-exports",
    "journal-transfers",
  ],
  [RealtimeEvents.DesktopTransfersChanged]: ["journal-transfers"],
  [RealtimeEvents.DesktopSettingsChanged]: [
    "desktop-helper-settings",
    "agent-tasks",
  ],
  [RealtimeEvents.DesktopAgentsChanged]: ["agents", "desktop-helper-settings"],
};

export function isDesktopEvent(type: string) {
  return type in AFFECTED;
}

/** Olaydan sonra yeniden okunacak sorgu mu? */
export function affectedByDesktopEvent(
  type: string,
  slug: string,
  queryKey: readonly unknown[],
) {
  const [scope, tenant, area] = queryKey;
  if (scope !== "tenant" || tenant !== slug.toLowerCase()) return false;
  if (typeof area === "string" && AFFECTED[type]?.includes(area)) return true;
  // Mükellefin aktarım listesi: ["tenant", slug, …, "journals", "transfers"].
  return (
    type === RealtimeEvents.DesktopTransfersChanged &&
    queryKey.at(-2) === "journals" &&
    queryKey.at(-1) === "transfers"
  );
}
