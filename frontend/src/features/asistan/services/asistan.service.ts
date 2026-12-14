import { apiConfig } from "@/config/api";
import type { components } from "@/generated/api";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

import { parseSSE } from "../lib/asistan";

export type AsistanMessage = components["schemas"]["AsistanMessage"];
export type AsistanFileCard = components["schemas"]["AsistanFileCard"];
export type AsistanCard = components["schemas"]["AsistanCard"];
export type AsistanAction = components["schemas"]["AsistanAction"];
export type AsistanLink = components["schemas"]["AsistanLink"];
export type AsistanListItem = components["schemas"]["AsistanListItem"];
export type AsistanQuestion = components["schemas"]["AsistanQuestion"];
export type AsistanKindAnswer = components["schemas"]["AsistanFileKindAnswer"];
export type AsistanConversation =
  components["schemas"]["EnvelopeAsistanConversation"]["data"];
export type AsistanTaxpayer =
  components["schemas"]["EnvelopeAsistanTaxpayers"]["data"]["items"][number];

export type AskBody = {
  text: string;
  engagement_uuid?: string | null;
  period?: string;
};

export type UploadFields = {
  batch: string;
  engagement_uuid?: string;
  period?: string;
};

export type ResolveBody = {
  engagement_uuid?: string | null;
  kind?: AsistanKindAnswer;
  period?: string;
  dismiss?: boolean;
};

export type StreamHandlers = {
  onUser?: (m: AsistanMessage) => void;
  onStatus?: (text: string) => void;
  onDelta?: (text: string) => void;
};

const BASE = "/v1/tenant/asistan";

export const asistanKeys = {
  all: (slug: string) => ["tenant", slug.toLowerCase(), "asistan"] as const,
  messages: (slug: string) => [...asistanKeys.all(slug), "messages"] as const,
  taxpayers: (slug: string, q: string) =>
    [...asistanKeys.all(slug), "taxpayers", q] as const,
};

function root() {
  return apiConfig.baseUrl.replace(/\/$/, "");
}

/**
 * HAKAN Asistan (#1167): plain REST (the mobile office app uses the same
 * endpoints); the answer streams over SSE and falls back to JSON.
 */
export const asistanService = {
  messages(slug: string, after?: string) {
    return tenantRequest<AsistanConversation>(slug, "GET", `${BASE}/messages`, {
      query: { after },
      silent: true,
    });
  },

  /** Asks with a server-sent event stream; JSON when the stream is refused. */
  async ask(
    slug: string,
    body: AskBody,
    on: StreamHandlers = {},
  ): Promise<AsistanMessage> {
    const response = await fetch(`${root()}${BASE}/messages`, {
      method: "POST",
      credentials: "include",
      headers: {
        Accept: "text/event-stream",
        "Content-Type": "application/json",
        [ORGANIZATION_HEADER]: slug,
      },
      body: JSON.stringify(body),
    });
    const type = response.headers.get("Content-Type") ?? "";
    if (!response.ok || !type.includes("text/event-stream") || !response.body) {
      const payload = await response.json().catch(() => undefined);
      const out = await unwrap<{ user: AsistanMessage; reply: AsistanMessage }>(
        { data: payload, response },
        { silent: true },
      );
      on.onUser?.(out.user);
      return out.reply;
    }
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    let reply: AsistanMessage | null = null;
    let failure: string | null = null;
    for (;;) {
      const { value, done } = await reader.read();
      if (value) buffer += decoder.decode(value, { stream: true });
      const { events, rest } = parseSSE(done ? `${buffer}\n\n` : buffer);
      buffer = rest;
      for (const ev of events) {
        const data = JSON.parse(ev.data) as Record<string, unknown>;
        switch (ev.event) {
          case "user":
            on.onUser?.(data as unknown as AsistanMessage);
            break;
          case "status":
            on.onStatus?.(String(data.text ?? ""));
            break;
          case "delta":
            on.onDelta?.(String(data.text ?? ""));
            break;
          case "message":
            reply = data as unknown as AsistanMessage;
            break;
          case "error":
            failure = String(data.code ?? "ERROR");
            break;
        }
      }
      if (done) break;
    }
    if (!reply) throw new Error(failure ?? "ASISTAN_STREAM_ENDED");
    return reply;
  },

  async upload(slug: string, file: File, fields: UploadFields) {
    const form = new FormData();
    form.append("file", file, file.name);
    for (const [k, v] of Object.entries(fields)) if (v) form.append(k, v);
    const response = await fetch(`${root()}${BASE}/files`, {
      method: "POST",
      credentials: "include",
      headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
      body: form,
    });
    const payload = await response.json().catch(() => undefined);
    return unwrap<{ items: AsistanFileCard[] }>(
      { data: payload, response },
      { silent: true },
    );
  },

  resolve(slug: string, messageUuid: string, body: ResolveBody) {
    return tenantRequest<AsistanFileCard>(
      slug,
      "POST",
      `${BASE}/files/${encodeURIComponent(messageUuid)}/resolve`,
      { body, silent: true },
    );
  },

  closeBatch(slug: string, batch: string) {
    return tenantRequest<AsistanMessage>(
      slug,
      "POST",
      `${BASE}/batches/${encodeURIComponent(batch)}/close`,
      { silent: true },
    );
  },

  decide(slug: string, actionUuid: string, confirm: boolean) {
    return tenantRequest<AsistanAction>(
      slug,
      "POST",
      `${BASE}/actions/${encodeURIComponent(actionUuid)}/${confirm ? "confirm" : "cancel"}`,
      { silent: true },
    );
  },

  archive(slug: string) {
    return tenantRequest<void>(slug, "POST", `${BASE}/conversation/archive`, {
      silent: true,
    });
  },

  taxpayers(slug: string, q: string) {
    return tenantRequest<{ items: AsistanTaxpayer[] }>(
      slug,
      "GET",
      `${BASE}/taxpayers`,
      { query: { q }, silent: true },
    );
  },
};
