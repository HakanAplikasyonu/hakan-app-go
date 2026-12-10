/**
 * "Luca'ya aktar" ön kontrolü (tasarım: Luca aktarım akışı §1). Sunucunun
 * satırları (GET luca-export/preflight) ofis satırları (yardımcı, ekran
 * tanıtma, hesap planı) ve mükellef satırları (firma, belge türü, belge
 * sayısı) olarak gruplanır; "Başlat" kırmızı satır varken ve hesap planı
 * uyarısı seçilmeden kapalıdır.
 */
export type PreflightStatus = "ok" | "warn" | "error";

export type PreflightCheckLike = {
  key: string;
  status: PreflightStatus;
  message: { tr: string; en: string };
  action: string;
  engagement_uuid?: string | null;
  taxpayer_title: string;
  /** doc_count: tür başına dönemdeki, gidecek belge ve neden gitmeyeceği. */
  counts?: KindCountLike[];
};

export type KindCountLike = {
  kind: string;
  total: number;
  going: number;
  why?: { tr: string; en: string };
};

export type PreflightLike = {
  checks: PreflightCheckLike[];
  can_start: boolean;
  skip_invoices: boolean;
  already_exported?: number;
};

export type PreflightGroup = {
  /** Mükellef satırlarında engagement; ofis satırlarında null. */
  engagement: string | null;
  title: string;
  checks: PreflightCheckLike[];
};

/** Ofis satırları önce, sonra mükellef başına satırlar (sunucunun sırası). */
export function preflightGroups(pf: PreflightLike): PreflightGroup[] {
  const office: PreflightGroup = { engagement: null, title: "", checks: [] };
  const byEngagement = new Map<string, PreflightGroup>();
  for (const c of pf.checks) {
    if (!c.engagement_uuid) {
      office.checks.push(c);
      continue;
    }
    let g = byEngagement.get(c.engagement_uuid);
    if (!g) {
      g = { engagement: c.engagement_uuid, title: c.taxpayer_title, checks: [] };
      byEngagement.set(c.engagement_uuid, g);
    }
    g.checks.push(c);
  }
  return [office, ...byEngagement.values()].filter((g) => g.checks.length > 0);
}

/**
 * Mükellefini koşudan çıkaran kırmızı satır: dosyaya girecek belgesi yok
 * (doc_count) ya da dönemin açık bir aktarımı var (open_task). Sunucu o
 * mükellefi atlar, diğerleri aktarılır.
 */
export function skipsTaxpayer(c: PreflightCheckLike): boolean {
  return c.status === "error" && (c.key === "doc_count" || c.key === "open_task");
}

/** Seçilen mükelleflerin hepsi atlanıyor: aktarım başlamaz. */
export function allSkipped(pf: PreflightLike): boolean {
  const seen = new Set<string>();
  const skipped = new Set<string>();
  for (const c of pf.checks) {
    if (!c.engagement_uuid) continue;
    seen.add(c.engagement_uuid);
    if (skipsTaxpayer(c)) skipped.add(c.engagement_uuid);
  }
  return seen.size > 0 && skipped.size === seen.size;
}

/** Seçilen mükelleflerin hiçbirinde aktarılacak onaylı belge yok. */
export function nothingToExport(pf: PreflightLike): boolean {
  const counts = pf.checks.filter((c) => c.key === "doc_count");
  return counts.length > 0 && counts.every((c) => c.status === "error");
}

/** Hesap planı okunamıyor: müşavir "Faturaları atla ve devam et"i seçmeli. */
export function needsInvoiceSkip(pf: PreflightLike): boolean {
  return pf.checks.some((c) => c.key === "accounts" && c.status === "warn");
}

/**
 * Ekranda gösterilen renk. Atlanan tek mükellef (belgesi yok ya da açık
 * aktarımı var) aktarımı durdurmaz: başka mükellef gidebiliyorsa sarıdır.
 */
export function shownStatus(c: PreflightCheckLike, pf: PreflightLike): PreflightStatus {
  if (skipsTaxpayer(c) && !allSkipped(pf)) return "warn";
  return c.status;
}

/** "Başlat" açık mı: sunucu izin veriyor ve sarı hesap planı satırı seçildi. */
export function canStartExport(pf: PreflightLike, skipAccepted: boolean): boolean {
  if (!pf.can_start) return false;
  if (pf.checks.some((c) => shownStatus(c, pf) === "error")) return false;
  return !needsInvoiceSkip(pf) || skipAccepted;
}

/**
 * "Daha önce aktarılanları yeniden aktar" kutusu gösterilir mi: dönemde
 * daha önce aktarıldığı için dışarıda kalan belge var ya da kutu zaten
 * seçili (seçiliyken sunucu o belgeleri gidecek sayar, sayı sıfıra iner).
 */
export function offersResend(pf: PreflightLike | null, resend: boolean): boolean {
  return resend || (pf?.already_exported ?? 0) > 0;
}
