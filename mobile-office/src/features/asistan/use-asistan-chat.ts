import { useQuery } from '@tanstack/react-query';
import { useFocusEffect } from 'expo-router';
import { useCallback, useEffect, useReducer, useRef, useState } from 'react';

import { useOrganization } from '@/core/auth/auth-provider';

import { asistanApi, asistanKeys } from './api';
import {
  chatReducer,
  checkFile,
  CHECK_MESSAGES,
  initialChat,
  lastMessageUuid,
  newBatchId,
  runQueue,
  UPLOAD_CONCURRENCY,
  type AsistanAction,
  type ChatContext,
  type PickedFile,
  type PendingUpload,
} from './chat';
import { asistanError, type ResolveBody } from './client';

/** Yoklama aralığı: başka cihazdan (ofis paneli) gelen satırlar da görünür. */
const POLL_MS = 8000;

/**
 * Kullanıcının Asistan sohbeti (#1167, mobil): kayıtlı sohbet, üçer üçer
 * giden dosyalar ve canlı kartları, JSON cevap ve yoklama, soru ve onay
 * kartları. Ofis panelindeki `useAsistanChat` ile aynı akış.
 */
export function useAsistanChat(ctx: ChatContext) {
  const org = useOrganization();
  const [state, dispatch] = useReducer(chatReducer, initialChat);
  const [sending, setSending] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);
  const stateRef = useRef(state);
  const ctxRef = useRef(ctx);
  useEffect(() => {
    stateRef.current = state;
    ctxRef.current = ctx;
  });

  const conv = useQuery({
    queryKey: asistanKeys.messages(org),
    queryFn: () => asistanApi.messages(org),
    staleTime: 0,
    retry: 1,
  });
  useEffect(() => {
    if (conv.data) dispatch({ type: 'seed', conversation: conv.data });
  }, [conv.data]);

  /** Son satırdan sonrakileri getirir (yoklama ve kopan isteğin telafisi). */
  const catchUp = useCallback(
    async (after?: string) => {
      const c = await asistanApi.messages(org, after);
      if (c.items.length) dispatch({ type: 'append', messages: c.items });
      return c.items;
    },
    [org],
  );

  // Ekran açıkken yoklama.
  useFocusEffect(
    useCallback(() => {
      const timer = setInterval(() => {
        if (!stateRef.current.loaded) return;
        void catchUp(lastMessageUuid(stateRef.current)).catch(() => undefined);
      }, POLL_MS);
      return () => clearInterval(timer);
    }, [catchUp]),
  );

  const send = useCallback(
    async (raw: string): Promise<boolean> => {
      const text = raw.trim();
      if (!text || sending) return false;
      setError(null);
      const before = lastMessageUuid(stateRef.current);
      setSending(text);
      try {
        const out = await asistanApi.ask(org, {
          text,
          engagement_uuid: ctxRef.current.engagementUuid ?? null,
          period: ctxRef.current.period ?? '',
        });
        dispatch({ type: 'append', messages: [out.user, out.reply] });
        return true;
      } catch (e) {
        // Bağlantı koptuysa cevap yine de kaydedilmiş olabilir.
        const got = await catchUp(before).catch(() => []);
        if (got.some((m) => m.role === 'assistant')) return true;
        setError(asistanError(e, 'ask'));
        return false;
      } finally {
        setSending(null);
      }
    },
    [org, sending, catchUp],
  );

  const uploadFiles = useCallback(
    async (files: PickedFile[]) => {
      if (!files.length) return;
      setError(null);
      const batch = newBatchId();
      const items = files.map((file, i) => ({ file, id: `${batch}-${i}` }));
      dispatch({
        type: 'uploads',
        uploads: items.map(({ file, id }): PendingUpload => ({ id, batch, name: file.name, state: 'uploading' })),
      });
      setProgress({ done: 0, total: items.length });
      let sent = 0;
      await runQueue(items, UPLOAD_CONCURRENCY, async ({ file, id }) => {
        const check = checkFile(file.name, file.size);
        if (check !== 'ok') {
          dispatch({ type: 'upload-patch', id, patch: { state: 'error', error: CHECK_MESSAGES[check] } });
          setProgress((p) => p && { ...p, done: p.done + 1 });
          return;
        }
        // Baytlar yolda; bir an sonra sunucu okuyordur.
        const timer = setTimeout(() => dispatch({ type: 'upload-patch', id, patch: { state: 'reading' } }), 900);
        try {
          const out = await asistanApi.upload(org, file, {
            batch,
            engagement_uuid: ctxRef.current.engagementUuid,
            period: ctxRef.current.period,
          });
          sent++;
          dispatch({ type: 'upload-done', id, cards: out.items });
        } catch (e) {
          dispatch({ type: 'upload-patch', id, patch: { state: 'error', error: asistanError(e, 'file') } });
        } finally {
          clearTimeout(timer);
          setProgress((p) => p && { ...p, done: p.done + 1 });
        }
      });
      setProgress(null);
      if (sent > 0) {
        const summary = await asistanApi.closeBatch(org, batch).catch(() => null);
        if (summary) dispatch({ type: 'append', messages: [summary] });
      }
    },
    [org],
  );

  const resolve = useCallback(
    async (messageUuid: string, body: ResolveBody) => {
      setError(null);
      try {
        const card = await asistanApi.resolve(org, messageUuid, body);
        dispatch({ type: 'file', messageUuid, card });
      } catch (e) {
        setError(asistanError(e, 'generic'));
      }
    },
    [org],
  );

  const decide = useCallback(
    async (messageUuid: string, action: AsistanAction, confirm: boolean) => {
      setError(null);
      try {
        const next = await asistanApi.decide(org, action.uuid, confirm);
        dispatch({ type: 'action', messageUuid, action: next });
      } catch (e) {
        setError(asistanError(e, 'generic'));
      }
    },
    [org],
  );

  const reset = useCallback(async () => {
    await asistanApi.archive(org).catch(() => undefined);
    dispatch({ type: 'reset' });
    setError(null);
  }, [org]);

  return {
    ...state,
    loadError: !state.loaded && conv.isError,
    retryLoad: () => void conv.refetch(),
    sending,
    error,
    clearError: () => setError(null),
    progress,
    send,
    uploadFiles,
    resolve,
    decide,
    reset,
  };
}

export type AsistanChat = ReturnType<typeof useAsistanChat>;
