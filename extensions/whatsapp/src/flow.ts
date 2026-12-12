// Bir düğme tıklamasının akışı: dosyayı al → mükellefi bul (ya da seçtir)
// → belgede açık talep varsa sor → arka plana gönder → sonucu bildir.
// Tarayıcı API'leri (runtime mesajı, sayfa) dışarıdan verilir; testler
// sahteleriyle çalıştırır.

import type { ChatInfo } from "./dom";
import { alreadySaved, latestFor, phoneOfChat, type CaptureStatus } from "./badge";
import type { Capture, CashBox, ChatLookup, OpenTask, Reply, Request, Target, Taxpayer } from "./messages";

export interface FileData {
  blob: Blob;
  name: string;
}

export interface FlowDeps {
  send<T>(req: Request): Promise<Reply<T>>;
  /** phone: sohbetin numarası (kişi sohbetiyse); seçici "telefon olarak kaydet" kutusunu gösterir. */
  pickTaxpayer(
    chatTitle: string,
    suggestions: Taxpayer[],
    phone: string | null,
  ): Promise<{ taxpayer: Taxpayer; remember: boolean; savePhone?: boolean } | null>;
  pickTask(taxpayerTitle: string, tasks: OpenTask[]): Promise<OpenTask | undefined | null>;
  /** Ekstre için banka hesabı: undefined = dosyadan bulunsun, null = iptal. */
  pickCashBox(taxpayerTitle: string, boxes: CashBox[]): Promise<CashBox | undefined | null>;
  /**
   * Hatırlanan mükellefi onaylatır (#780): grup sohbetinde ve uzun süredir
   * onaylanmamış eşlemede. "confirm" = aynı mükellef, "change" = başka
   * mükellef seçilecek, null = iptal. Verilmezse sorulmaz.
   */
  confirmTaxpayer?(chatTitle: string, taxpayer: Taxpayer, reason: ConfirmReason): Promise<"confirm" | "change" | null>;
  /** Seçimler bitti, dosya gönderilmek üzere (bildirim için). */
  onSending?(): void;
  /** Dosya özeti (SHA-256): verilirse aynı dosya aynı türe yeniden gönderilmez. */
  hash?(blob: Blob): Promise<string>;
}

/** Hatırlanan eşleme bu günden eskiyse yeniden sorulur (#780). */
export const LINK_CONFIRM_DAYS = 30;

export type ConfirmReason = "group" | "stale";

/**
 * Hatırlanan eşleme sorulmadan kullanılır mı? Kişi sohbetinin taze eşlemesi
 * hızlı yoldur; grup sohbetinde (dosyayı kim gönderdiyse) ve son onayı
 * LINK_CONFIRM_DAYS günden eski eşlemede mükellef onaylatılır.
 */
export function confirmReason(lookup: ChatLookup, jid: string, now = Date.now()): ConfirmReason | null {
  const link = lookup.link;
  if (!link) return null;
  if (jid.endsWith("@g.us") || link.chat_key.startsWith("g:")) return "group";
  const at = link.updated_at ? Date.parse(link.updated_at) : NaN;
  if (Number.isFinite(at) && now - at > LINK_CONFIRM_DAYS * 86_400_000) return "stale";
  return null;
}

export type FlowResult =
  | { status: "saved"; capture: Capture; message: string; autoMatched?: boolean; sha256?: string }
  /** Aynı medya bu türe daha önce kaydedilmiş: hiçbir şey gönderilmedi. */
  | { status: "exists"; message: string; existing: CaptureStatus }
  | { status: "cancelled" }
  | { status: "error"; message: string };

/** Aynı dosya aynı türe kaydedildiyse uyarı; özet ya da sorgu başarısızsa kayıt sürer. */
async function existing(deps: FlowDeps, target: Target, blob: Blob): Promise<{ sha?: string; hit?: FlowResult }> {
  if (!deps.hash) return {};
  let sha: string;
  try {
    sha = await deps.hash(blob);
  } catch {
    return {};
  }
  const r = await deps.send<CaptureStatus[]>({ type: "statuses", sha256s: [sha] });
  if (!r.ok) return { sha };
  const warn = alreadySaved(r.data, sha, target);
  const hit = latestFor(r.data.filter((x) => x.target === target), sha);
  return warn && hit ? { sha, hit: { status: "exists", message: warn, existing: hit } } : { sha };
}

class FlowError extends Error {}

async function call<T>(deps: FlowDeps, req: Request): Promise<T> {
  const r = await deps.send<T>(req);
  if (!r.ok) throw new FlowError(r.error);
  return r.data;
}

export async function toBase64(blob: Blob): Promise<string> {
  const bytes = new Uint8Array(await blob.arrayBuffer());
  let bin = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    bin += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(bin);
}

const EXT_BY_TYPE: Record<string, string> = {
  "image/jpeg": ".jpg",
  "image/png": ".png",
  "image/webp": ".webp",
  "application/pdf": ".pdf",
  "text/csv": ".csv",
  "application/vnd.ms-excel": ".xls",
  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": ".xlsx",
};

export function fileNameFor(file: FileData, chat: ChatInfo): string {
  if (file.name) return file.name;
  const ext = EXT_BY_TYPE[file.blob.type] ?? "";
  const day = new Date().toISOString().slice(0, 10);
  return `whatsapp-${chat.jid.split("@")[0]}-${day}${ext}`;
}

/** Sunucunun error_key'i → kısa neden (#780); bilinmeyen genel iletiye düşer. */
const ERROR_REASONS: Record<string, string> = {
  ai_unavailable: "yapay zekâ şu an okuyamadı",
  period_locked: "dönem kilitli",
  invalid_file: "dosya okunamadı",
  task_closed: "belge talebi kapanmış",
  task_not_found: "belge talebi bulunamadı",
  unsupported_file: "bu dosya türü işlenemiyor",
  foreign_invoices_off: "mükellefte yabancı fatura takibi kapalı",
  unavailable: "hizmet şu an kullanılamıyor",
  timeout: "işlem zaman aşımına uğradı",
};

export function errorReason(key: string | null | undefined): string {
  return (key && ERROR_REASONS[key]) || "işlenemedi";
}

export function resultMessage(c: Capture): string {
  const who = c.taxpayer.title;
  // #780: hiçbir dosya kaybolmaz; işlenemeyen de saklanır, panelde bekler.
  if (c.status === "failed") {
    return `${who}: dosya saklandı ama işlenemedi (${errorReason(c.error_key)}). Ofis panelindeki WhatsApp sayfasından yeniden deneyin.`;
  }
  if (c.status === "manual") {
    return `${who}: fotoğraf saklandı; otomatik okunamıyor, ofiste elle girilecek.`;
  }
  // Ekstrenin tekrarında da özet gösterilir ("yeni satır yok…").
  if (c.replayed && c.target !== "bank_statement") {
    return c.target === "expense" || c.target === "income"
      ? `Bu fiş zaten kaydedildi (${who}).`
      : `Bu dosya zaten kaydedildi (${who}).`;
  }
  // #780: fiş arka planda okunur; taslak okuma bitince ofis panelinde çıkar.
  if (c.receipt_status === "processing" && (c.target === "expense" || c.target === "income")) {
    return c.target === "income" ? `${who}: Z raporu kaydedildi, okunuyor.` : `${who}: fiş kaydedildi, okunuyor.`;
  }
  switch (c.target) {
    case "expense":
      return c.receipt_status === "duplicate" ? `${who}: fiş daha önce kayıtlı (mükerrer).` : `${who}: gider taslağı oluşturuldu, onay bekliyor.`;
    case "income":
      return c.receipt_status === "duplicate" ? `${who}: Z raporu daha önce kayıtlı (mükerrer).` : `${who}: Z raporu (satış) taslağı oluşturuldu, onay bekliyor.`;
    case "document":
      return c.task_title
        ? `${who}: belge “${c.task_title}” talebine eklendi.`
        : `${who}: belge kaydedildi, ofisin gelen kutusunda bekliyor.`;
    case "foreign_invoice":
      return `${who}: yabancı hizmet faturası taslağı oluşturuldu, ofiste incelenecek.`;
    case "bank_statement":
      return `${who}: ${statementSummary(c)}`;
  }
}

/** Bekleme nedenleri (#1167). */
const WAIT_REASONS: Record<string, string> = {
  BALANCE_BREAK: "bakiye tutmuyor",
  NO_BALANCE: "bakiye bilgisi yok",
  ROW_ERRORS: "okunamayan satır var",
  NO_ACCOUNT: "hesap bulunamadı",
  UNREADABLE: "fotoğraf okunamadı",
};

/** Ekstre sonucu, şerit rozetinde de gösterilir: "12 satır içe aktarıldı". */
export function statementSummary(c: Capture): string {
  const s = c.bank_statement;
  if (!s) return "ekstre içe aktarıldı.";
  // #1167: fotoğraf ekstresi bakiyesi tutmadığı ya da hesabı bulunamadığı
  // için aktarılmadı; ofis Banka sayfasında düzeltip kaydeder.
  if (s.status === "pending" || s.waiting) {
    const why = s.reason && WAIT_REASONS[s.reason] ? ` (${WAIT_REASONS[s.reason]})` : "";
    return `ekstre alındı, kontrol bekliyor${why}. Hiçbir hareket aktarılmadı; panelde Banka sayfasından düzeltip kaydedin.`;
  }
  if (s.status === "replayed" && s.lines === 0) return "bu ekstre daha önce alındı.";
  if (s.lines === 0) return "ekstrede hareket yok.";
  if (s.inserted === 0) return `yeni satır yok, ${s.lines} satırın hepsi zaten kayıtlı.`;
  let out = `${s.inserted} satır içe aktarıldı.`;
  const known = s.skipped + s.merged;
  if (known > 0) out += ` ${known} satır zaten kayıtlıydı.`;
  if (s.gaps) out += " Bakiye tutarsızlığı var, panelde kontrol edin.";
  return out;
}

/** Dosyası alınmış bir kaydı tamamlar. */
export async function save(deps: FlowDeps, target: Target, chat: ChatInfo, file: FileData): Promise<FlowResult> {
  try {
    const pre = await existing(deps, target, file.blob);
    if (pre.hit) return pre.hit;
    const lookup = await call<ChatLookup>(deps, { type: "lookup", chatKey: chat.jid });
    let taxpayer = lookup.link?.taxpayer ?? null;
    let autoMatched = false;
    let note = "";
    const reason = confirmReason(lookup, chat.jid);
    if (taxpayer && reason && deps.confirmTaxpayer) {
      const answer = await deps.confirmTaxpayer(chat.title, taxpayer, reason);
      if (answer === null) return { status: "cancelled" };
      if (answer === "change") taxpayer = null;
      else if (reason === "stale") {
        // Onay eşlemeyi tazeler; yazılamazsa kayıt yine sürer.
        await deps.send<ChatLookup>({ type: "link", engagementUuid: taxpayer.engagement_uuid, chatKey: chat.jid, label: chat.title });
      }
    }
    if (!taxpayer && !reason && lookup.suggestions.length === 1 && !lookup.ambiguous) {
      // Sohbet numarası tek bir mükellefin telefonuyla eşleşti: sorulmaz (#780).
      // Numara ofiste başka mükellefte de varsa (#1145) tahmin edilmez.
      taxpayer = lookup.suggestions[0]!;
      autoMatched = true;
    }
    if (!taxpayer) {
      const phone = phoneOfChat(chat.jid);
      const picked = await deps.pickTaxpayer(chat.title, lookup.suggestions, phone);
      if (!picked) return { status: "cancelled" };
      taxpayer = picked.taxpayer;
      if (picked.remember) {
        await call<ChatLookup>(deps, { type: "link", engagementUuid: taxpayer.engagement_uuid, chatKey: chat.jid, label: chat.title });
      }
      if (picked.savePhone && phone) {
        // Kayıt sürsün: telefon yazılamazsa (yetki, geçersiz numara) yalnızca bildirilir.
        const r = await deps.send<boolean>({ type: "savePhone", engagementUuid: taxpayer.engagement_uuid, phone });
        note = r.ok ? " Numara mükellefin telefonu olarak kaydedildi." : ` Numara kaydedilemedi: ${r.error}`;
      }
    }
    let taskUuid: string | undefined;
    if (target === "document") {
      const tasks = await call<OpenTask[]>(deps, { type: "tasks", engagementUuid: taxpayer.engagement_uuid }).catch(() => []);
      if (tasks.length > 0) {
        const t = await deps.pickTask(taxpayer.title, tasks);
        if (t === null) return { status: "cancelled" };
        taskUuid = t?.uuid;
      }
    }
    let cashBoxUuid: string | undefined;
    if (target === "bank_statement") {
      // Hesap listesi okunamazsa (yetki) dosyadan bulunması denenir.
      const boxes = await call<CashBox[]>(deps, { type: "cashBoxes", engagementUuid: taxpayer.engagement_uuid }).catch(() => []);
      if (boxes.length > 0) {
        const b = await deps.pickCashBox(taxpayer.title, boxes);
        if (b === null) return { status: "cancelled" };
        cashBoxUuid = b?.uuid;
      }
    }
    deps.onSending?.();
    const capture = await call<Capture>(deps, {
      type: "capture",
      engagementUuid: taxpayer.engagement_uuid,
      target,
      chatKey: chat.jid,
      fileName: fileNameFor(file, chat),
      mimeType: file.blob.type || "application/octet-stream",
      data: await toBase64(file.blob),
      ...(taskUuid ? { taskUuid } : {}),
      ...(cashBoxUuid ? { cashBoxUuid } : {}),
    });
    const prefix = autoMatched ? `Mükellef telefondan bulundu: ${taxpayer.title}. ` : "";
    return { status: "saved", capture, message: prefix + resultMessage(capture) + note, autoMatched, ...(pre.sha ? { sha256: pre.sha } : {}) };
  } catch (e) {
    return { status: "error", message: e instanceof Error ? e.message : "İşlem tamamlanamadı." };
  }
}
