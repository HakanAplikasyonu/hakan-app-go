import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { api } from '@/core/api/client';
import type { Schemas } from '@/core/api/envelope';
import { useOrganization } from '@/core/auth/auth-provider';

import { isOpen, isReportKind, type ReportKind } from './format';

export type AgentTask = Schemas['AgentTask'];

/** Açık görev varken durum bu aralıkla yenilenir (yardımcı 10–15 sn'de bir yoklar). */
const POLL_MS = 10_000;

const key = (org: string, engagement: string) => ['engagement', org, engagement, 'luca-reports'] as const;

/**
 * Mükellefin Luca'dan mizan / bordro görevleri (`GET /v1/tenant/agent-tasks`,
 * sözleşme 1.6), yeni önce. Açık görev varken kendini yeniler.
 */
export function useLucaReportTasks(engagement: string, enabled = true) {
  const org = useOrganization();
  return useQuery({
    queryKey: key(org, engagement),
    queryFn: async () => {
      const page = await api.get<Schemas['AgentTaskPage']>('/v1/tenant/agent-tasks', {
        organization: org,
        query: { engagement_uuid: engagement, limit: 20 },
      });
      return page.items.filter((t) => isReportKind(t.kind));
    },
    enabled,
    refetchInterval: (q) => (q.state.data?.some((t) => isOpen(t.status)) ? POLL_MS : false),
  });
}

export type StartInput = { kind: ReportKind; period: string; period_start?: string };

/** "Luca'dan mizan çek" / "Luca'dan bordro çek": görev ofis bilgisayarına gider. */
export function useStartLucaReport(engagement: string) {
  const org = useOrganization();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ kind, period, period_start }: StartInput) =>
      api.post<AgentTask>(
        kind === 'luca_payroll_export' ? '/v1/tenant/agent-tasks/luca-payroll' : '/v1/tenant/agent-tasks/luca-trial-balance',
        { engagement_uuid: engagement, period, period_start: kind === 'luca_payroll_export' ? '' : (period_start ?? '') },
        { organization: org },
      ),
    onSettled: () => qc.invalidateQueries({ queryKey: key(org, engagement) }),
  });
}

/** Görev bitince mizan / bordro listeleri yenilensin. */
export function useRefreshImported(engagement: string) {
  const org = useOrganization();
  const qc = useQueryClient();
  return (kind: ReportKind) =>
    qc.invalidateQueries({
      queryKey: ['engagement', org, engagement, kind === 'luca_payroll_export' ? 'payroll-runs' : 'trial-balances'],
    });
}
