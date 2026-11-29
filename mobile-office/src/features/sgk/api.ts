import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { api } from '@/core/api/client';
import type { Schemas } from '@/core/api/envelope';
import { useOrganization } from '@/core/auth/auth-provider';
import type { RemoteFile } from '@/features/files/open';

import { isFinished } from './format';

export type SgkWorkplace = Schemas['SgkWorkplace'];
export type SgkRun = Schemas['SgkDebtRun'];
export type SgkCaptchaImage = Schemas['SgkCaptchaImage'];
export type AgentTask = Schemas['AgentTask'];

const tasks = '/v1/tenant/agent-tasks';

/** Ofisin SGK yardımcı anahtarı (`desktop-helper-settings`); kapalıysa düğme görünmez. */
export function useSgkEnabled(enabled: boolean) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['org', org, 'desktop-helper-settings'],
    queryFn: async () => (await api.get<Schemas['DesktopHelperSettings']>('/v1/tenant/desktop-helper-settings', { organization: org })).sgk_enabled,
    enabled,
    staleTime: 5 * 60_000,
  });
}

/** SGK girişi ofis bilgisayarında kayıtlı işyerleri (tek mükellef ya da hepsi). */
export function useSgkWorkplaces(engagement: string | undefined, enabled = true) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['org', org, 'sgk-workplaces', engagement ?? 'all'],
    queryFn: async () =>
      (await api.get<Schemas['SgkWorkplaceList']>('/v1/tenant/sgk-workplaces', { organization: org, query: { engagement_uuid: engagement } })).items,
    enabled,
  });
}

/** Mükelleflerin SGK görevleri (son 20); açık olanlar birkaç saniyede bir yenilenir. */
export function useSgkTasks(engagement: string | undefined, enabled = true) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['org', org, 'sgk-tasks', engagement ?? 'all'],
    queryFn: async () =>
      (
        await api.get<Schemas['AgentTaskPage']>(tasks, {
          organization: org,
          query: { kind: 'sgk_debt_clearance', engagement_uuid: engagement, limit: 20 },
        })
      ).items,
    enabled,
    refetchInterval: (q) => (q.state.data?.some((t) => !isFinished(t.status)) ? 5_000 : false),
  });
}

/** "SGK borcu yoktur yazısı al": seçili mükelleflerin her işyerine bir görev. */
export function useRequestSgk() {
  const org = useOrganization();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (engagements: string[]) =>
      api.post<SgkRun>(`${tasks}/sgk-debt-clearance`, { engagement_uuids: engagements }, { organization: org }),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: ['org', org, 'sgk-tasks'] });
    },
  });
}

/** Tek görev; bitene kadar 3 saniyede bir yenilenir (kod resmi gelince ekran görür). */
export function useSgkTask(uuid: string) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['org', org, 'agent-task', uuid],
    queryFn: () => api.get<AgentTask>(`${tasks}/${encodeURIComponent(uuid)}`, { organization: org }),
    refetchInterval: (q) => (q.state.data && isFinished(q.state.data.status) ? false : 3_000),
  });
}

/** Bekleyen güvenlik kodu resmi; resim değişince (yanlış kod) yeni uuid gelir. */
export function useSgkCaptcha(task: string, captcha: string | undefined) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['org', org, 'agent-task', task, 'captcha', captcha ?? ''],
    queryFn: () => api.get<SgkCaptchaImage>(`${tasks}/${encodeURIComponent(task)}/captcha`, { organization: org }),
    enabled: !!captcha,
    gcTime: 0,
    staleTime: Infinity,
  });
}

/** Kullanıcının telefonda yazdığı kod (günlüğe yazılmaz). */
export function useAnswerCaptcha(task: string) {
  const org = useOrganization();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (a: { captcha: string; code: string }) =>
      api.post<{ status: string }>(
        `${tasks}/${encodeURIComponent(task)}/captcha/${encodeURIComponent(a.captcha)}/answer`,
        { code: a.code },
        { organization: org },
      ),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: ['org', org, 'agent-task', task] });
    },
  });
}

/** Arşive kaydedilen PDF (mükellef arşivinin dosya ucu). */
export function sgkDocumentFile(engagement: string, d: { uuid: string; title: string; file_name: string }): RemoteFile {
  return {
    path: `/v1/tenant/engagements/${encodeURIComponent(engagement)}/archive-documents/${encodeURIComponent(d.uuid)}/file`,
    uuid: d.uuid,
    prefix: 'sgk',
    title: d.title,
    fileName: d.file_name,
    contentType: 'application/pdf',
  };
}
