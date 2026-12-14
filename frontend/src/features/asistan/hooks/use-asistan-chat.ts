"use client";

import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useRef, useState } from "react";

import { ApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

import {
  checkFile,
  newBatchId,
  runQueue,
  UPLOAD_CONCURRENCY,
} from "../lib/asistan";
import {
  asistanKeys,
  asistanService,
  type AsistanAction,
  type AsistanConversation,
  type AsistanFileCard,
  type AsistanMessage,
  type ResolveBody,
} from "../services/asistan.service";

/** A file on its way: its card replaces it once the server answers. */
export type PendingUpload = {
  id: string;
  batch: string;
  name: string;
  state: "uploading" | "reading" | "error";
  error?: string;
};

export type ChatEntry =
  | { type: "message"; message: AsistanMessage }
  | { type: "upload"; upload: PendingUpload };

export type ChatContext = {
  engagementUuid?: string;
  period?: string;
};

export type Streaming = { status: string; text: string };

const CHECK_KEYS = {
  type: "office.asistan.file_type",
  size: "office.asistan.file_size",
  empty: "office.asistan.file_empty",
} as const;

function fileMessage(card: AsistanFileCard): AsistanMessage {
  return {
    uuid: card.message_uuid,
    role: "file",
    text: card.file_name,
    created_at: new Date().toISOString(),
    batch: card.batch,
    file: card,
    cards: [],
    suggestions: [],
  };
}

/**
 * The assistant chat of one user (#1167): the stored conversation, files
 * routed three at a time with their live cards, answers streamed (SSE) with
 * a polling fallback, question and confirm cards.
 */
export function useAsistanChat(
  slug: string,
  ctx: ChatContext,
  enabled: boolean,
) {
  const { t } = useLocale();
  const [entries, setEntries] = useState<ChatEntry[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [ai, setAi] = useState(false);
  const [starters, setStarters] = useState<string[]>([]);
  const [streaming, setStreaming] = useState<Streaming | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [progress, setProgress] = useState<{
    done: number;
    total: number;
  } | null>(null);
  const ctxRef = useRef(ctx);
  useEffect(() => {
    ctxRef.current = ctx;
  });

  const lastUuid = useCallback(() => {
    for (let i = entries.length - 1; i >= 0; i--) {
      const e = entries[i];
      if (e?.type === "message") return e.message.uuid;
    }
    return undefined;
  }, [entries]);

  const conv = useQuery({
    queryKey: asistanKeys.messages(slug),
    queryFn: () => asistanService.messages(slug),
    enabled,
    staleTime: Infinity,
    gcTime: Infinity,
    retry: 1,
  });
  // The stored chat seeds the list once (adjusting state while rendering).
  const [seeded, setSeeded] = useState<AsistanConversation | null>(null);
  if (conv.data && seeded !== conv.data) {
    setSeeded(conv.data);
    if (!loaded) {
      setEntries(conv.data.items.map((m) => ({ type: "message", message: m })));
      setAi(conv.data.ai);
      setStarters(conv.data.suggestions);
      setLoaded(true);
    }
  }
  if (conv.isError && !loaded) {
    setLoaded(true);
    setError(t("office.asistan.error_generic"));
  }

  const append = useCallback((m: AsistanMessage) => {
    setEntries((list) =>
      list.some((e) => e.type === "message" && e.message.uuid === m.uuid)
        ? list
        : [...list, { type: "message", message: m }],
    );
  }, []);

  const replaceMessage = useCallback(
    (uuid: string, update: (m: AsistanMessage) => AsistanMessage) => {
      setEntries((list) =>
        list.map((e) =>
          e.type === "message" && e.message.uuid === uuid
            ? { type: "message", message: update(e.message) }
            : e,
        ),
      );
    },
    [],
  );

  /** Polling fallback: the messages after the last one the chat has. */
  const catchUp = useCallback(
    async (after?: string) => {
      const conv = await asistanService.messages(slug, after);
      for (const m of conv.items) append(m);
      return conv.items;
    },
    [slug, append],
  );

  const send = useCallback(
    async (raw: string) => {
      const text = raw.trim();
      if (!text || streaming) return;
      setError(null);
      const before = lastUuid();
      setStreaming({ status: t("office.asistan.thinking"), text: "" });
      try {
        const reply = await asistanService.ask(
          slug,
          {
            text,
            engagement_uuid: ctxRef.current.engagementUuid ?? null,
            period: ctxRef.current.period ?? "",
          },
          {
            onUser: append,
            onStatus: (status) =>
              setStreaming((s) => ({ text: s?.text ?? "", status })),
            onDelta: (d) =>
              setStreaming((s) => ({ status: "", text: (s?.text ?? "") + d })),
          },
        );
        append(reply);
      } catch (e) {
        if (e instanceof ApiError) {
          setError(
            e.status === 403
              ? t("office.asistan.error_forbidden")
              : t("office.asistan.error_ask"),
          );
        } else {
          // The stream broke: the answer may still have been stored.
          const got = await catchUp(before).catch(() => []);
          if (!got.some((m) => m.role === "assistant"))
            setError(t("office.asistan.error_ask"));
        }
      } finally {
        setStreaming(null);
      }
    },
    [slug, streaming, lastUuid, append, catchUp, t],
  );

  const setUpload = useCallback((id: string, patch: Partial<PendingUpload>) => {
    setEntries((list) =>
      list.map((e) =>
        e.type === "upload" && e.upload.id === id
          ? { type: "upload", upload: { ...e.upload, ...patch } }
          : e,
      ),
    );
  }, []);

  const uploadFiles = useCallback(
    async (files: File[]) => {
      if (!files.length) return;
      setError(null);
      const batch = newBatchId();
      const items = files.map((file, i) => ({ file, id: `${batch}-${i}` }));
      setEntries((list) => [
        ...list,
        ...items.map(({ file, id }): ChatEntry => ({
          type: "upload",
          upload: { id, batch, name: file.name, state: "uploading" },
        })),
      ]);
      setProgress({ done: 0, total: items.length });
      let sent = 0;
      await runQueue(items, UPLOAD_CONCURRENCY, async ({ file, id }) => {
        const check = checkFile(file.name, file.size);
        if (check !== "ok") {
          setUpload(id, { state: "error", error: t(CHECK_KEYS[check]) });
          setProgress((p) => p && { ...p, done: p.done + 1 });
          return;
        }
        // The bytes are on their way; past a moment the server is reading.
        const timer = setTimeout(
          () => setUpload(id, { state: "reading" }),
          700,
        );
        try {
          const out = await asistanService.upload(slug, file, {
            batch,
            engagement_uuid: ctxRef.current.engagementUuid,
            period: ctxRef.current.period,
          });
          sent++;
          setEntries((list) => {
            const at = list.findIndex(
              (e) => e.type === "upload" && e.upload.id === id,
            );
            const cards: ChatEntry[] = out.items.map((c) => ({
              type: "message",
              message: fileMessage(c),
            }));
            if (at < 0) return [...list, ...cards];
            return [...list.slice(0, at), ...cards, ...list.slice(at + 1)];
          });
        } catch (e) {
          setUpload(id, {
            state: "error",
            error:
              e instanceof ApiError && e.status === 403
                ? t("office.asistan.file_forbidden")
                : t("office.asistan.file_failed"),
          });
        } finally {
          clearTimeout(timer);
          setProgress((p) => p && { ...p, done: p.done + 1 });
        }
      });
      setProgress(null);
      if (sent > 0) {
        const summary = await asistanService
          .closeBatch(slug, batch)
          .catch(() => null);
        if (summary) append(summary);
      }
    },
    [slug, setUpload, append, t],
  );

  const resolve = useCallback(
    async (messageUuid: string, body: ResolveBody) => {
      setError(null);
      try {
        const card = await asistanService.resolve(slug, messageUuid, body);
        replaceMessage(messageUuid, (m) => ({ ...m, file: card }));
      } catch (e) {
        setError(
          e instanceof ApiError && e.status === 403
            ? t("office.asistan.error_forbidden")
            : t("office.asistan.error_generic"),
        );
      }
    },
    [slug, replaceMessage, t],
  );

  const decide = useCallback(
    async (messageUuid: string, action: AsistanAction, confirm: boolean) => {
      setError(null);
      try {
        const next = await asistanService.decide(slug, action.uuid, confirm);
        replaceMessage(messageUuid, (m) => ({
          ...m,
          cards: m.cards.map((c) =>
            c.action?.uuid === action.uuid
              ? {
                  ...c,
                  action: {
                    ...next,
                    items: next.items.length ? next.items : action.items,
                  },
                }
              : c,
          ),
        }));
      } catch (e) {
        setError(
          e instanceof ApiError && e.status === 403
            ? t("office.asistan.error_forbidden")
            : t("office.asistan.error_generic"),
        );
      }
    },
    [slug, replaceMessage, t],
  );

  const reset = useCallback(async () => {
    await asistanService.archive(slug).catch(() => undefined);
    setEntries([]);
    setError(null);
  }, [slug]);

  return {
    entries,
    loaded,
    ai,
    starters,
    streaming,
    error,
    progress,
    send,
    uploadFiles,
    resolve,
    decide,
    reset,
  };
}

export type AsistanChat = ReturnType<typeof useAsistanChat>;
