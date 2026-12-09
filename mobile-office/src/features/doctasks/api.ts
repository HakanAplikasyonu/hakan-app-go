import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { api } from '@/core/api/client';
import { env } from '@/core/config/env';
import type { Schemas } from '@/core/api/envelope';
import { useOrganization } from '@/core/auth/auth-provider';
import { session } from '@/core/auth/session';

import { isComingSoon, type Channel } from './channels';

export type DocTask = Schemas['DocumentTask'];
type Page = { items: DocTask[]; total: number; limit: number; offset: number };

const base = (engagement: string) => `/v1/tenant/engagements/${engagement}/document-tasks`;

/** Engagement'ın görevleri (`?status=all|open|submitted|...`). */
export function useTasks(engagement: string, status: string) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['doctasks', org, engagement, status],
    queryFn: () => api.get<Page>(base(engagement), { organization: org, query: { status, limit: 50 } }),
  });
}

export function useTask(engagement: string, uuid: string) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['doctask', org, uuid],
    queryFn: () => api.get<DocTask>(`${base(engagement)}/${uuid}`, { organization: org }),
  });
}

function useInvalidate(engagement: string) {
  const org = useOrganization();
  const qc = useQueryClient();
  return (task?: DocTask) => {
    void qc.invalidateQueries({ queryKey: ['doctasks', org, engagement] });
    void qc.invalidateQueries({ queryKey: ['engagement', org, engagement] });
    void qc.invalidateQueries({ queryKey: ['dashboard', org] });
    void qc.invalidateQueries({ queryKey: ['clients', org] });
    if (task) qc.setQueryData(['doctask', org, task.uuid], task);
  };
}

export type CreateRequestBody = {
  title: string;
  note?: string;
  due_days?: number;
  due_date?: string;
  /** Gönderim kanalları (#780); sunucu istek açılırken hepsinden gönderir. */
  channels?: Channel[];
  /** Son günden bu kadar gün önce seçilen kanallardan bir kez hatırlatır. */
  remind_days_before?: number;
};

/**
 * Belge talebi aç (`POST .../document-tasks`, #240). Kanallar ve hatırlatma
 * günü istekle birlikte gider (#780); ofis ayarında kanallar kapalıysa sunucu
 * yalnızca uygulama bildirimi gönderir.
 */
export function useCreateRequest(engagement: string) {
  const org = useOrganization();
  const done = useInvalidate(engagement);
  return useMutation({
    mutationFn: (body: CreateRequestBody) =>
      api.post<DocTask>(base(engagement), body, { organization: org }),
    onSuccess: (t) => done(t),
  });
}

export type TaskAction = { kind: 'complete' } | { kind: 'cancel'; reason?: string } | { kind: 'rerequest'; note: string; due_days: number };

export function useTaskAction(engagement: string, uuid: string) {
  const org = useOrganization();
  const done = useInvalidate(engagement);
  return useMutation({
    mutationFn: (a: TaskAction) => {
      const url = `${base(engagement)}/${uuid}/${a.kind}`;
      if (a.kind === 'rerequest') return api.post<DocTask>(url, { note: a.note, due_days: a.due_days }, { organization: org });
      if (a.kind === 'cancel') return api.post<DocTask>(url, a.reason ? { reason: a.reason } : undefined, { organization: org });
      return api.post<DocTask>(url, undefined, { organization: org });
    },
    onSuccess: (t) => done(t),
  });
}

/** Yüklenen dosya (görsel önizleme), oturum tokenıyla. */
export function uploadFileSource(org: string, engagement: string, task: string, upload: string) {
  const token = session.get()?.accessToken;
  return {
    uri: `${env.apiUrl}${base(engagement)}/${task}/uploads/${upload}/file`,
    headers: { 'X-Organization': org, ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    cacheKey: `doctask-upload-${upload}`,
  };
}

export type SendResult = 'sent' | 'soon';

/**
 * Belge isteğini seçilen kanallardan hemen gönderir ya da hatırlatır (#780):
 * `POST .../document-tasks/{uuid}/send` `{ channels, reminder }`. Az önce
 * hatırlatıldıysa sunucu `409 RECENTLY_REMINDED` döner (errorMessage
 * Türkçeleştirir). Uç bulunmazsa (eski sunucu: 404 / 405 / 501) 'soon'.
 */
export async function sendTaskNotice(
  org: string,
  engagement: string,
  task: string,
  body: { channels: Channel[]; reminder: boolean },
): Promise<SendResult> {
  try {
    await api.post<unknown>(`${base(engagement)}/${task}/send`, body, { organization: org });
    return 'sent';
  } catch (e) {
    if (isComingSoon(e)) return 'soon';
    throw e;
  }
}

/**
 * "Şimdi hatırlat": isteğin kendi kanallarından bir hatırlatma
 * (`POST .../document-tasks/{uuid}/remind`). Son 24 saatte hatırlatıldıysa
 * sunucu `409 REMINDED_TODAY`, kapanmış istekte `409 TASK_CLOSED` döner.
 */
export function useRemindTask(engagement: string, task: string) {
  const org = useOrganization();
  const done = useInvalidate(engagement);
  return useMutation({
    mutationFn: () => api.post<unknown>(`${base(engagement)}/${task}/remind`, {}, { organization: org }),
    onSuccess: () => done(),
  });
}

export type RemindAllResult = { reminded: number; skipped: number };

/**
 * "Hepsini hatırlat": mükellefin açık isteklerinin hepsi tek mesajda
 * (`POST .../document-tasks/remind`); son 24 saatte hatırlatılanlar atlanır.
 */
export function useRemindAll(engagement: string) {
  const org = useOrganization();
  const done = useInvalidate(engagement);
  return useMutation({
    mutationFn: () => api.post<RemindAllResult>(`${base(engagement)}/remind`, {}, { organization: org }),
    onSuccess: () => done(),
  });
}
