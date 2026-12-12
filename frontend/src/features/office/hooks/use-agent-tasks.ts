"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  agentTaskKeys,
  agentTaskService,
  OPEN_TASK_STATUSES,
  type DesktopHelperSettingsInput,
  type LucaEdefterCheckInput,
  type LucaChartReadsInput,
  type LucaCompanyMatchInput,
  type LucaExportInput,
  type LucaPreflightQuery,
} from "../services/agent-tasks.service";

export function useDesktopHelperSettings(slug: string) {
  const qc = useQueryClient();
  const query = useQuery({
    queryKey: agentTaskKeys.settings(slug),
    queryFn: () => agentTaskService.settings(slug),
    // Aktarıcının son görülmesi ve yardımcı durumu sayfa yenilenmeden güncel kalsın.
    refetchInterval: 30_000,
  });
  const save = useMutation({
    mutationFn: (input: DesktopHelperSettingsInput) =>
      agentTaskService.saveSettings(slug, input),
    onSuccess: (data) => qc.setQueryData(agentTaskKeys.settings(slug), data),
  });
  return { query, save };
}

/** Açık görev varken 15 sn'de bir yenilenir; hepsi bitince durur. */
export function useAgentTasks(slug: string, enabled = true) {
  return useQuery({
    queryKey: agentTaskKeys.all(slug),
    queryFn: () => agentTaskService.list(slug),
    enabled,
    refetchInterval: (q) =>
      q.state.data?.items.some((t) => OPEN_TASK_STATUSES.has(t.status))
        ? 15_000
        : false,
  });
}

/**
 * Mükellefin e-Defter uyumu kontrolleri: açık kontrol varken 10 sn'de bir
 * yenilenir.
 */
export function useEdefterChecks(slug: string, engagement: string) {
  return useQuery({
    queryKey: agentTaskKeys.edefter(slug, engagement),
    queryFn: () => agentTaskService.listEdefterChecks(slug, engagement),
    enabled: !!engagement,
    refetchInterval: (q) =>
      q.state.data?.items.some((t) => OPEN_TASK_STATUSES.has(t.status))
        ? 10_000
        : false,
  });
}

/**
 * Ofisin bu ayki Luca aktarımları (#1167 Aktarımlar özeti): mükellef
 * başına tür durumları bundan çıkar; açık aktarım varken 15 sn'de bir.
 */
export function useOfficeMonthTransfers(
  slug: string,
  period: string,
  enabled = true,
) {
  return useQuery({
    queryKey: [...agentTaskKeys.all(slug), "office-month", period],
    queryFn: () => agentTaskService.listPeriod(slug, period),
    enabled: enabled && !!period,
    refetchInterval: (q) =>
      q.state.data?.items.some((t) => OPEN_TASK_STATUSES.has(t.status))
        ? 15_000
        : false,
  });
}

/**
 * Mükellefin bu ayki Luca aktarımları: sayfa düğmesi hangi türün gittiğini
 * gösterir; açık aktarım varken 15 sn'de bir yenilenir.
 */
export function useMonthTransfers(
  slug: string,
  engagement: string,
  period: string,
  enabled = true,
) {
  return useQuery({
    queryKey: agentTaskKeys.month(slug, engagement, period),
    queryFn: () => agentTaskService.listMonth(slug, engagement, period),
    enabled: enabled && !!engagement && !!period,
    refetchInterval: (q) =>
      q.state.data?.items.some((t) => OPEN_TASK_STATUSES.has(t.status))
        ? 15_000
        : false,
  });
}

/**
 * "Luca'ya aktar" ön kontrolü: pencere açıkken 15 sn'de bir yenilenir
 * (yardımcının "son görülme"si ve tanıtma durumu güncel kalsın).
 */
export function useLucaPreflight(slug: string, q: LucaPreflightQuery | null) {
  return useQuery({
    queryKey: q
      ? agentTaskKeys.preflight(slug, q)
      : ["tenant", slug.toLowerCase(), "agent-tasks", "preflight"],
    queryFn: () =>
      agentTaskService.lucaPreflight(slug, q as LucaPreflightQuery),
    enabled: !!q,
    refetchInterval: 15_000,
  });
}

export function useStartEdefterCheck(slug: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: LucaEdefterCheckInput) =>
      agentTaskService.startEdefterCheck(slug, input),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: agentTaskKeys.all(slug) }),
  });
}

export function useAgentTaskActions(slug: string) {
  const qc = useQueryClient();
  const refresh = () =>
    qc.invalidateQueries({ queryKey: agentTaskKeys.all(slug) });
  return {
    start: useMutation({
      mutationFn: (input: LucaExportInput) =>
        agentTaskService.startLucaExport(slug, input),
      onSuccess: refresh,
    }),
    approve: useMutation({
      mutationFn: (id: string) => agentTaskService.approve(slug, id),
      onSuccess: refresh,
    }),
    cancel: useMutation({
      mutationFn: (id: string) => agentTaskService.cancel(slug, id),
      onSuccess: refresh,
    }),
    retry: useMutation({
      mutationFn: (id: string) => agentTaskService.retry(slug, id),
      onSuccess: refresh,
    }),
    /** "Eskileri temizle": başarısız, iptal ve belgesiz satırlar gizlenir. */
    hideOld: useMutation({
      mutationFn: () => agentTaskService.hideOld(slug),
      onSuccess: refresh,
    }),
    prepareManual: useMutation({
      mutationFn: (id: string) => agentTaskService.prepareManual(slug, id),
      onSuccess: refresh,
    }),
    manualComplete: useMutation({
      mutationFn: (id: string) => agentTaskService.manualComplete(slug, id),
      onSuccess: () => {
        void refresh();
        void qc.invalidateQueries({
          queryKey: ["tenant", slug.toLowerCase(), "journal-transfers"],
        });
      },
    }),
    resolve: useMutation({
      mutationFn: (v: { id: string; imported: boolean }) =>
        agentTaskService.resolve(slug, v.id, v.imported),
      onSuccess: () => {
        void refresh();
        // Fiş aktarımı da kapanır; aktarım listeleri yenilenir.
        void qc.invalidateQueries({
          queryKey: ["tenant", slug.toLowerCase(), "journal-transfers"],
        });
      },
    }),
  };
}

/**
 * Arka planda otomatik aktarım ayarları: 30 sn'de bir yenilenir ("Yapılacak"
 * ve askı nedeni sunucunun 5 dakikalık turunda değişir). set: yalnız yönetici.
 */
export function useLucaAutoExports(slug: string, enabled = true) {
  const qc = useQueryClient();
  const query = useQuery({
    queryKey: agentTaskKeys.autoExports(slug),
    queryFn: () => agentTaskService.lucaAutoExports(slug),
    enabled,
    refetchInterval: 30_000,
  });
  const set = useMutation({
    mutationFn: (v: { engagement: string; enabled: boolean }) =>
      agentTaskService.setLucaAutoExport(slug, v.engagement, v.enabled),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: agentTaskKeys.autoExports(slug) });
    },
  });
  return { query, set };
}

/** Luca firma eşleştirmesi: liste ve müşavir onayı. */
export function useLucaCompanyMatches(slug: string, enabled = true) {
  const qc = useQueryClient();
  const query = useQuery({
    queryKey: agentTaskKeys.lucaMatches(slug),
    queryFn: () => agentTaskService.lucaCompanyMatches(slug),
    enabled,
  });
  const save = useMutation({
    mutationFn: (input: LucaCompanyMatchInput) =>
      agentTaskService.saveLucaCompanyMatches(slug, input),
    onSuccess: (data) => {
      qc.setQueryData(agentTaskKeys.lucaMatches(slug), data);
      void qc.invalidateQueries({ queryKey: agentTaskKeys.all(slug) });
      void qc.invalidateQueries({
        queryKey: agentTaskKeys.lucaOnboarding(slug),
      });
    },
  });
  return { query, save };
}

/**
 * Luca'dan kurulum kartı: sıra sürerken (okuma bekliyor ya da sürüyor) 10
 * sn'de bir yenilenir; ilerleme n/toplam görünür.
 */
export function useLucaOnboarding(slug: string, enabled = true) {
  const qc = useQueryClient();
  const key = agentTaskKeys.lucaOnboarding(slug);
  const query = useQuery({
    queryKey: key,
    queryFn: () => agentTaskService.lucaOnboarding(slug),
    enabled,
    refetchInterval: (q) => {
      const p = q.state.data?.progress;
      return p && p.queued + p.running > 0 ? 10_000 : false;
    },
  });
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: agentTaskKeys.all(slug) });
    void qc.invalidateQueries({ queryKey: agentTaskKeys.lucaMatches(slug) });
  };
  const start = useMutation({
    mutationFn: (input: LucaChartReadsInput) =>
      agentTaskService.startChartReads(slug, input),
    onSuccess: (data) => {
      qc.setQueryData(key, data.onboarding);
      refresh();
    },
  });
  const cancel = useMutation({
    mutationFn: () => agentTaskService.cancelChartReads(slug),
    onSuccess: (data) => {
      qc.setQueryData(key, data.onboarding);
      refresh();
    },
  });
  const link = useMutation({
    mutationFn: (input: LucaCompanyMatchInput) =>
      agentTaskService.saveLucaCompanyMatches(slug, input),
    onSuccess: (data) => {
      qc.setQueryData(agentTaskKeys.lucaMatches(slug), data);
      void qc.invalidateQueries({ queryKey: key });
    },
  });
  return { query, start, cancel, link };
}
