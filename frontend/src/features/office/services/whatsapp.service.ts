import { apiConfig } from "@/config/api";
import type { components } from "@/generated/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";
import { download } from "@/lib/utils/format";

export type WhatsAppPairing = components["schemas"]["WhatsAppPairing"];
export type WhatsAppCapture = components["schemas"]["WhatsAppCapture"];
export type WhatsAppChatLink = components["schemas"]["WhatsAppChatLink"];
export type WhatsAppTarget = WhatsAppCapture["target"];
/** Liste süzgeci: kaydın durumu ya da "gelen kutusunda bekleyenler". */
export type WhatsAppStatusFilter = WhatsAppCapture["status"] | "attention";

export type WhatsAppCaptureQuery = {
  target?: WhatsAppTarget;
  status?: WhatsAppStatusFilter;
  engagement?: string;
  /** YYYY-MM-DD, kaydın günü (İstanbul), iki uç dahil. */
  from?: string;
  to?: string;
  limit: number;
  offset: number;
};

type Page<T> = { items: T[]; total: number; limit: number; offset: number };

export const whatsappKeys = {
  all: (slug: string) => ["tenant", slug.toLowerCase(), "whatsapp"] as const,
  captures: (slug: string, params: Record<string, unknown>) =>
    [...whatsappKeys.all(slug), "captures", params] as const,
  links: (slug: string, params: Record<string, unknown>) =>
    [...whatsappKeys.all(slug), "links", params] as const,
};

const captureBase = (capture: WhatsAppCapture) =>
  `/v1/tenant/engagements/${encodeURIComponent(capture.taxpayer.engagement_uuid)}/whatsapp/captures/${encodeURIComponent(capture.uuid)}`;

/** WhatsApp Web uzantısı (#388): eşleştirme kodu, kayıtlar, sohbet eşlemeleri. */
export const whatsappService = {
  createPairing(slug: string) {
    return tenantRequest<WhatsAppPairing>(
      slug,
      "POST",
      "/v1/tenant/whatsapp/pairings",
      { silent: true },
    );
  },
  captures(slug: string, q: WhatsAppCaptureQuery) {
    return tenantRequest<Page<WhatsAppCapture>>(
      slug,
      "GET",
      "/v1/tenant/whatsapp/captures",
      { query: q },
    );
  },
  /** "Yeniden dene" (#780): işlenemeyen kayıt saklı dosyadan yeniden işlenir. */
  retry(slug: string, capture: WhatsAppCapture) {
    return tenantRequest<WhatsAppCapture>(
      slug,
      "POST",
      `${captureBase(capture)}/retry`,
      { silent: true },
    );
  },
  /** "İşlendi" (#780): kayıt gelen kutusundan çıkar. */
  markHandled(slug: string, capture: WhatsAppCapture) {
    return tenantRequest<WhatsAppCapture>(
      slug,
      "POST",
      `${captureBase(capture)}/handled`,
      { silent: true },
    );
  },
  /** "Başka mükellefe taşı" (#780): dosya öbür mükellef için yeniden işlenir. */
  move(slug: string, capture: WhatsAppCapture, engagementUuid: string) {
    return tenantRequest<WhatsAppCapture>(
      slug,
      "POST",
      `/v1/tenant/whatsapp/captures/${encodeURIComponent(capture.uuid)}/move`,
      { body: { engagement_uuid: engagementUuid }, silent: true },
    );
  },
  links(slug: string, q: { limit: number; offset: number }) {
    return tenantRequest<Page<WhatsAppChatLink>>(
      slug,
      "GET",
      "/v1/tenant/whatsapp/chat-links",
      { query: q },
    );
  },
  deleteLink(slug: string, uuid: string) {
    return tenantRequest<void>(
      slug,
      "DELETE",
      `/v1/tenant/whatsapp/chat-links/${encodeURIComponent(uuid)}`,
    );
  },
  /** Kaydın saklı dosyasını indirir (BFF oturumu ekler). */
  async downloadFile(slug: string, capture: WhatsAppCapture) {
    const apiBase = apiConfig.baseUrl.replace(/\/$/, "");
    const response = await fetch(`${apiBase}${captureBase(capture)}/file`, {
      credentials: "include",
      headers: { [ORGANIZATION_HEADER]: slug },
    });
    if (!response.ok) throw new Error(`download ${response.status}`);
    download(await response.blob(), capture.file_name || "belge");
  },
};
