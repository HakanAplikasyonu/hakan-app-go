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
  PERIOD_MISMATCH: "period",
  LOGIN_TIMEOUT: "session",
  BROWSER_CLOSED: "session",
  SCREEN_CHANGED: "screen",
  MAP_UNSUPPORTED: "screen",
  UPLOAD_RESULT_UNREAD: "unread",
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
  return (
    task.kind === "luca_bulk_export" &&
    (task.status === "failed" || task.status === "partial") &&
    !task.resolution &&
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

const WAITING = new Set(["queued", "claimed", "waiting_user", "running"]);

export type WaitingFile = { taskId: string; taxpayer: string; fileId: string; name: string };

/**
 * Yardımcıyı bekleyen Luca aktarımlarının dosyaları (Luca'nın henüz
 * almadığı); engagement verilirse yalnız o mükellefinkiler.
 */
export function waitingLucaFiles(
  tasks: (RecoveryTask & {
    uuid: string;
    engagement_uuid: string;
    taxpayer: { title: string };
  })[],
  engagement?: string,
): WaitingFile[] {
  const out: WaitingFile[] = [];
  for (const t of tasks) {
    if (t.kind !== "luca_bulk_export" || !WAITING.has(t.status)) continue;
    if (engagement && t.engagement_uuid !== engagement) continue;
    for (const f of filesToUpload(t)) {
      out.push({ taskId: t.uuid, taxpayer: t.taxpayer.title, fileId: f.uuid, name: f.name });
    }
  }
  return out;
}
