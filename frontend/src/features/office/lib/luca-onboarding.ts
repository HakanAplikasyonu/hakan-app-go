import type {
  LucaOnboarding,
  LucaOnboardingFirm,
} from "../services/agent-tasks.service";

/**
 * Luca'dan kurulum kartının hesapları (sunucu: lucaonboarding.go).
 */

/** Okunan (tam ya da yarım) hesap planı sayısı ve toplam: "n/toplam". */
export function chartCounts(p: LucaOnboarding["progress"]) {
  const read = p.done + p.incomplete;
  const settled = read + p.failed;
  return {
    read,
    total: p.total,
    percent: p.total ? Math.round((settled / p.total) * 100) : 0,
    active: p.queued + p.running > 0,
    queued: p.queued,
    running: p.running,
  };
}

/** "Bağla" satırları: aynı VKN'li ofis mükellefi Luca adıyla eşleşir. */
export function linkItems(firms: LucaOnboardingFirm[]) {
  return firms
    .filter((f) => f.status === "link" && f.engagement_uuid)
    .map((f) => ({
      engagement_uuid: f.engagement_uuid as string,
      luca_company_label: f.label,
    }));
}

function csvCell(v: string) {
  return /[";\n\r]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v;
}

/**
 * Mükellef ekleme listesi (CSV): kurulum sihirbazının "Mükellef listesi"
 * adımı bu sütunları tanır (VKN, Unvan, Eposta). E-posta boş kalır; ofis
 * doldurup yükler, mükellefe onay e-postası gider.
 */
export function firmsCsv(firms: LucaOnboardingFirm[]) {
  const rows = firms
    .filter((f) => f.status === "add" && f.tax_id)
    .map((f) => [f.tax_id as string, f.label, ""].map(csvCell).join(";"));
  return ["VKN;Unvan;Eposta", ...rows].join("\r\n") + "\r\n";
}
