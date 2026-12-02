/**
 * Görev satırının gösterilen durumu (Luca aktarım akışı tasarımı, 3-5):
 * belgesiz biten aktarım ("0 dosya") yeşil "Tamamlandı" değil gri
 * "Aktarılacak belge yoktu"; yardımcının 10 dakikada almadığı görev
 * "Yardımcı almadı".
 */
export function displayStatus(task: { status: string; error_code?: string | null }): string {
  if (task.status === "done" && task.error_code === "NOTHING_TO_EXPORT") return "empty";
  if (task.status === "failed" && task.error_code === "HELPER_DID_NOT_TAKE") return "not_taken";
  return task.status;
}
