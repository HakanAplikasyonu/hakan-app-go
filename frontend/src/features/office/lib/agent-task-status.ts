/**
 * Görev satırının gösterilen durumu (Luca aktarım akışı tasarımı, 3-5):
 * belgesiz biten aktarım ("0 dosya") yeşil "Tamamlandı" değil gri
 * "Aktarılacak belge yoktu"; yardımcının 10 dakikada almadığı görev
 * "Yardımcı almadı".
 */
export function displayStatus(task: {
  status: string;
  error_code?: string | null;
  display_status?: string | null;
}): string {
  // Belgesi olduğu halde hiçbiri dosyaya girmeyen aktarım "belge yoktu"
  // değil: sunucu kontrol ister (needs_check) ve nedenini yazar.
  if (task.status === "done" && task.error_code === "NOTHING_TO_EXPORT")
    return task.display_status === "needs_check" ? "needs_check" : "empty";
  if (task.status === "failed" && task.error_code === "HELPER_DID_NOT_TAKE") return "not_taken";
  // Sunucunun sade durumu (hazırlanıyor, yardımcı bekleniyor, yükleniyor…).
  return task.display_status || task.status;
}
