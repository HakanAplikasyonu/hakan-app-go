/**
 * Masaüstü yardımcı görevinin panelden iptal edilip edilemeyeceği (denetim
 * K5). Yüklemeye başlamamış görev her zaman iptal edilir. Çalışan görev
 * (kullanıcı Luca'da "Yükle"ye basıyor olabilir) yalnızca masaüstü
 * uygulaması 5 dakikadır haber vermiyorsa iptal edilir; sunucu aynı kuralı
 * uygular. Uygulama 20 sn'de bir haber verir.
 */

export const SILENT_AGENT_MS = 5 * 60 * 1000;

export type CancellableTaskLike = {
  status: string;
  updated_at: string;
};

const NOT_STARTED = new Set(["queued", "claimed", "waiting_user"]);

export function isCancellable(
  task: CancellableTaskLike,
  now: number = Date.now(),
): boolean {
  if (NOT_STARTED.has(task.status)) return true;
  if (task.status !== "running") return false;
  const last = Date.parse(task.updated_at);
  return Number.isFinite(last) && now - last > SILENT_AGENT_MS;
}
