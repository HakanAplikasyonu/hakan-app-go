/** WhatsApp Web uzantısı (#388) için küçük biçimlendiriciler. */

import { routes } from "@/config/routes";

/**
 * Sohbet anahtarı → okunur numara: 905321234567 → +90 532 123 45 67; grup
 * ve numarası gizli kişi için yalnızca tür.
 */
export function formatChatKey(key: string): string {
  if (key.startsWith("g:")) return "grup";
  if (key.startsWith("l:")) return "gizli numara";
  const m = /^90(\d{3})(\d{3})(\d{2})(\d{2})$/.exec(key);
  return m ? `+90 ${m[1]} ${m[2]} ${m[3]} ${m[4]}` : `+${key}`;
}

const RECEIPT_STATUS_KEYS: Record<string, string> = {
  processing: "office.whatsapp.receipt_processing",
  draft: "office.whatsapp.receipt_draft",
  duplicate: "office.whatsapp.receipt_duplicate",
  failed: "office.whatsapp.receipt_failed",
  approved: "office.whatsapp.receipt_approved",
  rejected: "office.whatsapp.receipt_rejected",
};

/** Fiş yakalama durumunun çeviri anahtarı. */
export function receiptStatusKey(status: string): string {
  return RECEIPT_STATUS_KEYS[status] ?? "office.whatsapp.result_none";
}

/** Kaydın panelde görünen hâli (#780: hiçbir dosya kaybolmaz). */
export type CaptureState =
  "saved" | "failed" | "manual" | "unfiled" | "handled";

type CaptureLike = {
  uuid: string;
  target: string;
  status: string;
  needs_attention: boolean;
  handled_at: string | null;
  receipt_uuid: string | null;
  task_uuid: string | null;
  taxpayer: { engagement_uuid: string };
};

/**
 * failed / manual (bekliyorsa), görevsiz belge "unfiled", ofisin kapattığı
 * "handled", gerisi "saved".
 */
export function captureState(c: CaptureLike): CaptureState {
  if (c.handled_at) return "handled";
  if (c.status === "failed") return "failed";
  if (c.status === "manual") return "manual";
  if (c.needs_attention) return "unfiled";
  return "saved";
}

const ERROR_KEYS = new Set([
  "ai_unavailable",
  "period_locked",
  "invalid_file",
  "task_closed",
  "task_not_found",
  "unsupported_file",
  "foreign_invoices_off",
  "unavailable",
  "timeout",
  "processing_failed",
  "heic_manual",
]);

/** İşlenemeyen kaydın nedeni: bilinmeyen anahtar genel iletiye düşer. */
export function captureErrorKey(key: string | null | undefined): string {
  return `office.whatsapp.error_${key && ERROR_KEYS.has(key) ? key : "processing_failed"}`;
}

/**
 * Kaydın oluşturduğu kayda bağlantı: belge isteği, masraf / Z raporu
 * listesi, yabancı fatura listesi. İşlenmemiş kayıt ve görevsiz belgede
 * null (eylemler satırda).
 */
export function captureHref(slug: string, c: CaptureLike): string | null {
  const eng = c.taxpayer.engagement_uuid;
  if (c.task_uuid)
    return routes.tenant.engagementDocTask(slug, eng, c.task_uuid);
  if (c.status !== "saved") return null;
  switch (c.target) {
    case "expense":
      return c.receipt_uuid
        ? routes.tenant.engagementExpenses(slug, eng)
        : null;
    case "income":
      return c.receipt_uuid
        ? routes.tenant.engagementZReports(slug, eng)
        : null;
    case "foreign_invoice":
      return routes.tenant.engagementForeignInvoices(slug, eng);
    default:
      return null;
  }
}
