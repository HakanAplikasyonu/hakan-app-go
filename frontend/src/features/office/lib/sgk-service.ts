/**
 * SGK hizmet listesi (APHB / MUHSGK) ekranının saf yardımcıları: dönem
 * seçimi, satır durumu ve düzeltme gövdesi.
 */

export type ServiceIssueLike = {
  code: string;
  severity: "error" | "warning";
};

export type ServiceLineLike = {
  employee_uuid: string | null;
  missing_days: number;
  missing_day_reason: string | null;
  issues: ServiceIssueLike[];
};

/** Bordrosu olan dönemler, yeniden eskiye, tekrarsız. */
export function servicePeriods(runs: { period: string }[]): string[] {
  return [...new Set(runs.map((r) => r.period))].sort((a, b) =>
    b.localeCompare(a),
  );
}

/**
 * Seçilecek dönem: kullanıcının seçtiği, yoksa ofis dönemi (bordrosu
 * varsa), yoksa en yeni bordro.
 */
export function pickServicePeriod(
  periods: string[],
  picked: string | null,
  focus?: string,
): string | undefined {
  if (picked && periods.includes(picked)) return picked;
  if (focus && periods.includes(focus)) return focus;
  return periods[0];
}

/** Satırın durumu: engelleyici bulgu, uyarı ya da temiz. */
export function lineState(line: {
  issues: ServiceIssueLike[];
}): "error" | "warning" | "ok" {
  if (line.issues.some((i) => i.severity === "error")) return "error";
  if (line.issues.length > 0) return "warning";
  return "ok";
}

/** Eksik gün varsa neden zorunludur. */
export function reasonRequired(line: ServiceLineLike): boolean {
  return line.missing_days > 0 && !line.missing_day_reason;
}

/** Satır düzenlenebilir mi: personeli bağlı ve yazma yetkisi var. */
export function lineEditable(line: ServiceLineLike, canWrite: boolean) {
  return canWrite && !!line.employee_uuid;
}

/** Bulgu kodunun metin anahtarı. */
export function issueKey(code: string): string {
  return `office.payroll.service_issue_${code}`;
}

export type ServiceField =
  | "document_type"
  | "missing_day_reason"
  | "occupation_code"
  | "incentive_law"
  | "exit_code"
  | "bonus";

/**
 * Tek alanlı düzeltme gövdesi. Boş metin alanı temizler (belge türü ve
 * kanun varsayılana döner); tutar virgüllü yazılabilir.
 */
export function entryPatch(
  field: ServiceField,
  value: string,
): Partial<Record<ServiceField, string>> {
  let v = value.trim();
  if (field === "bonus")
    v = v === "" ? "0" : v.replace(/\./g, "").replace(",", ".");
  return { [field]: v };
}
