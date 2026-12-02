/**
 * Luca aktarımında hata yönetimi (sözleşme §11): sade Türkçe neden, iki
 * çıkış ("Tekrar dene", "Elle yap") ve gönderilen / gönderilmeyen belgeler.
 * Sunucu kuralı: Luca'nın aldığı (ok) ya da kısmen aldığı (imported_count)
 * dosya yeniden gönderilmez; elle tamamlanan görev bir daha denenmez.
 */

type RecoveryFile = {
  uuid: string;
  name: string;
  status: string;
  imported_count?: number;
  documents: { document_key: string; document_no?: string; document_date?: string }[];
  entry_results: { document_key?: string; document_no?: string; status: string; reason?: string }[];
};

export type RecoveryTask = {
  kind: string;
  status: string;
  resolution?: string | null;
  error_code?: string;
  files: RecoveryFile[];
};

/** Hata kodu → panelde gösterilen neden anahtarı (office.luca_recovery.reason_*). */
const REASONS: Record<string, string> = {
  FIRM_MISMATCH: "firm",
  FIRM_NOT_FOUND: "firm",
  FIRM_UNVERIFIED: "firm_unverified",
  FIRM_CHOICE_NEEDED: "firm_choice",
  FIRM_NOT_IN_LUCA: "firm_not_in_luca",
  PERIOD_MISMATCH: "period",
  LOGIN_TIMEOUT: "session",
  BROWSER_CLOSED: "session",
  SCREEN_CHANGED: "screen",
  MAP_UNSUPPORTED: "screen",
  UPLOAD_RESULT_UNREAD: "unread",
  HELPER_DID_NOT_TAKE: "not_taken",
};

/** Görevin nedeni; bilinmeyen kodda null (yardımcının iletisi gösterilir). */
export function recoveryReason(task: RecoveryTask): string | null {
  if (task.error_code && REASONS[task.error_code]) return REASONS[task.error_code];
  if (task.files.some((f) => f.status === "failed")) return "rejected";
  return null;
}

/** Ekran tanınmadıysa yardımcı tıklamadan durdu; elle yol önerilir. */
export function suggestsManual(task: RecoveryTask): boolean {
  return recoveryReason(task) === "screen";
}

const ENDED = new Set(["failed", "partial", "needs_check"]);

/** "Elle yap": biten, kapatılmamış aktarım. */
export function canCompleteManually(task: RecoveryTask): boolean {
  return task.kind === "luca_bulk_export" && ENDED.has(task.status) && !task.resolution;
}

/** "Tekrar dene": Luca'nın hiç almadığı dosya kaldıysa (sunucu da denetler). */
export function canRetry(task: RecoveryTask): boolean {
  if (task.resolution) return false;
  // Yardımcı görevi hiç almadı (aktarım ya da rapor): dosyası yok, yalnız
  // yeniden sıraya girer.
  if (task.status === "failed" && task.error_code === "HELPER_DID_NOT_TAKE") return true;
  if (task.kind !== "luca_bulk_export") return false;
  return (
    (task.status === "failed" || task.status === "partial") &&
    task.files.some(
      (f) => f.status === "pending" || (f.status === "failed" && !f.imported_count),
    )
  );
}

/** Elle yüklenecek dosyalar: Luca'nın tamamını almadığı dosyalar. */
export function filesToUpload(task: RecoveryTask): RecoveryFile[] {
  return task.files.filter((f) => f.status !== "ok" && f.status !== "manual");
}

/** Kısmen alınmış dosya: yeniden yüklenirse alınan satırlar iki kez kesilir. */
export function isPartial(f: RecoveryFile): boolean {
  return f.status === "failed" && (f.imported_count ?? 0) > 0;
}

export type DocLine = { key: string; no: string; date: string; file: string; reason?: string };

/**
 * Gönderilen ve gönderilmeyen belgeler. Luca'nın aldığı dosyanın belgeleri
 * gönderildi; kısmen alınan dosyada yalnız reddedilen satırlar gönderilmedi
 * sayılır; elle tamamlanan dosya "elle" listesine girer.
 */
export function splitDocuments(task: RecoveryTask): {
  sent: DocLine[];
  notSent: DocLine[];
  manual: DocLine[];
} {
  const sent: DocLine[] = [];
  const notSent: DocLine[] = [];
  const manual: DocLine[] = [];
  for (const f of task.files) {
    const rejected = new Map<string, string>();
    for (const e of f.entry_results) {
      if (e.status !== "failed") continue;
      const key = e.document_key || e.document_no || "";
      if (key) rejected.set(key, e.reason ?? "");
    }
    for (const d of f.documents) {
      const line: DocLine = {
        key: d.document_key,
        no: d.document_no ?? "",
        date: d.document_date ?? "",
        file: f.name,
      };
      if (f.status === "manual") manual.push(line);
      else if (f.status === "ok") sent.push(line);
      else if (isPartial(f)) {
        const reason =
          rejected.get(d.document_key) ?? (d.document_no ? rejected.get(d.document_no) : undefined);
        if (reason === undefined) sent.push(line);
        else notSent.push({ ...line, reason });
      } else notSent.push(line);
    }
  }
  return { sent, notSent, manual };
}

/**
 * Luca otomatik aktarımı henüz açılmadı: aktarıcı bilgisayarın Luca ekran
 * haritası yer tutucu (sunucu ayarlarda `luca_map`). Yardımcı görev almaz;
 * görev bekler kalmasın diye panel dosyayı indirip elle yüklemeyi gösterir.
 */
export function lucaNotReady(settings?: {
  luca_enabled?: boolean;
  luca_map?: { placeholder: boolean } | null;
} | null): boolean {
  return !!settings?.luca_enabled && !!settings.luca_map?.placeholder;
}

/**
 * Aktarıcı bilgisayarda "Luca ekranlarını tanıt" açık: yardımcı görev almaz,
 * aktarım duraklatıldı (heartbeat'teki yardımcı durumu).
 */
export function discoveryPaused(runner?: {
  online?: boolean;
  helper?: { discovery_active: boolean } | null;
} | null): boolean {
  return !!runner?.helper?.discovery_active;
}

const WAITING = new Set(["queued", "claimed", "waiting_user", "running"]);

export type WaitingTask = {
  taskId: string;
  taxpayer: string;
  files: { fileId: string; name: string }[];
  /** Yardımcı üstlenmedi: dosya hazırlanıp indirilebilir. */
  canPrepare: boolean;
  /** Dosyalar hazır, yardımcı üstlenmedi: "Luca'ya elle yükledim, tamamlandı". */
  canComplete: boolean;
};

/**
 * Yardımcıyı bekleyen Luca aktarımları ve Luca'nın henüz almadığı
 * dosyaları; engagement verilirse yalnız o mükellefinkiler. Bekleyen
 * (queued) görevin dosyaları ilk kez "Dosyayı indir"de hazırlanır; yardımcı
 * görevi üstlendiyse elle kapatılamaz.
 */
export function waitingLucaTasks(
  tasks: (RecoveryTask & {
    uuid: string;
    engagement_uuid: string;
    taxpayer: { title: string };
  })[],
  engagement?: string,
): WaitingTask[] {
  const out: WaitingTask[] = [];
  for (const t of tasks) {
    if (t.kind !== "luca_bulk_export" || !WAITING.has(t.status)) continue;
    if (engagement && t.engagement_uuid !== engagement) continue;
    const files = filesToUpload(t).map((f) => ({ fileId: f.uuid, name: f.name }));
    const queued = t.status === "queued";
    out.push({
      taskId: t.uuid,
      taxpayer: t.taxpayer.title,
      files,
      canPrepare: queued,
      canComplete: queued && files.length > 0,
    });
  }
  return out;
}
