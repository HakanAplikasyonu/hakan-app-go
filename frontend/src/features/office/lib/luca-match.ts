/**
 * Luca firma eşleştirme (sözleşme §10). Birincil anahtar VKN/TCKN'dir; ad
 * yalnızca Luca'daki adayı bulmaya yarar. Ekran öneriyi önceden doldurur ama
 * müşavir "Kaydet" demeden hiçbir şey kaydedilmez; yardımcı kayıtlı adı da
 * her seferinde Luca ana sayfa başlığındaki Vergi No / TC Kimlik No ile
 * doğrular.
 */

export type LucaMatchRow = {
  engagement_uuid: string;
  luca_company_label: string | null;
  suggestions: { label: string; score: number }[];
};

/** Öneri bu puanın üstündeyse seçim kutusu onunla açılır (yine onay ister). */
export const LUCA_PREFILL_SCORE = 0.8;

/** İlk seçimler: kayıtlı ad, yoksa güçlü öneri, yoksa boş. */
export function initialLucaChoices(
  rows: LucaMatchRow[],
): Record<string, string> {
  const out: Record<string, string> = {};
  for (const r of rows) {
    const saved = r.luca_company_label?.trim();
    const top = r.suggestions[0];
    out[r.engagement_uuid] =
      saved || (top && top.score >= LUCA_PREFILL_SCORE ? top.label : "");
  }
  return out;
}

/** Kaydedilecekler: seçimi dolu ve kayıtlı addan farklı satırlar. */
export function changedLucaMatches(
  rows: LucaMatchRow[],
  choices: Record<string, string>,
): { engagement_uuid: string; luca_company_label: string }[] {
  const out: { engagement_uuid: string; luca_company_label: string }[] = [];
  for (const r of rows) {
    const label = (choices[r.engagement_uuid] ?? "").trim();
    if (label && label !== (r.luca_company_label ?? "").trim()) {
      out.push({ engagement_uuid: r.engagement_uuid, luca_company_label: label });
    }
  }
  return out;
}

/**
 * Yardımcı firmayı kendisi seçemedi (ünvana uyan birden çok firma ya da
 * mükellef Luca listesinde görünmüyor); ofis "Luca'daki hangi firma?" yanıtlar.
 */
export function needsFirmChoice(task: {
  status: string;
  error_code?: string | null;
}): boolean {
  return (
    task.status === "failed" &&
    (task.error_code === "FIRM_CHOICE_NEEDED" || task.error_code === "FIRM_NOT_IN_LUCA")
  );
}
