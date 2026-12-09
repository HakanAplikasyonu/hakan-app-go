"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  agentKeys,
  agentService,
  type AgentDocumentKind,
} from "@/features/office/services/agents.service";
import { fetchLatestDesktopRelease } from "@/features/office/services/desktop-release.service";

/**
 * Agents of the office. A computer going online or offline reaches the panel
 * within seconds as `desktop.agents_changed` on the office channel
 * (DesktopLiveBridge, #1034): it comes online with its heartbeat, goes
 * offline when the app quits or signs out, or when its realtime connection
 * dropped and no heartbeat followed. The minute of polling is the fallback
 * without a realtime connection.
 */
export function useDesktopAgents(slug: string, enabled = true) {
  return useQuery({
    queryKey: agentKeys.list(slug),
    queryFn: () => agentService.list(slug),
    enabled,
    refetchInterval: 60_000,
  });
}

export function useRevokeDesktopAgent(slug: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (uuid: string) => agentService.revoke(slug, uuid),
    onSuccess: () => qc.invalidateQueries({ queryKey: agentKeys.list(slug) }),
  });
}

/** Files from the agent waiting for the office (#780 e). */
export function useAgentDocuments(slug: string, enabled = true) {
  return useQuery({
    queryKey: agentKeys.documents(slug),
    queryFn: () => agentService.documents(slug),
    enabled,
    refetchInterval: 60_000,
  });
}

export function useResolveAgentDocument(slug: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: {
      uuid: string;
      engagement: string;
      kind: AgentDocumentKind;
      period?: string;
    }) =>
      agentService.resolveDocument(slug, v.uuid, {
        engagement_uuid: v.engagement,
        kind: v.kind,
        ...(v.period ? { period: v.period } : {}),
      }),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: agentKeys.documents(slug) }),
  });
}

export function useDismissAgentDocument(slug: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (uuid: string) => agentService.dismissDocument(slug, uuid),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: agentKeys.documents(slug) }),
  });
}

/**
 * En yeni masaüstü sürümü (GitHub Release). Önbellek kısa tutulur (1 dk):
 * yeni sürüm yayımlanınca panel eski paketi vermesin. Sayfaya her gelişte ve
 * pencereye dönüldüğünde yeniden sorulur; anonim API saatte 60 istek
 * sınırlı olduğundan 1 dakikadan sık sorulmaz.
 */
export function useLatestDesktopRelease() {
  return useQuery({
    queryKey: ["desktop-release", "latest"],
    queryFn: fetchLatestDesktopRelease,
    staleTime: 60_000,
    gcTime: 5 * 60_000,
    retry: 1,
    refetchOnWindowFocus: true,
  });
}
