"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  sgkNoticeKeys,
  sgkNoticesService,
  type SgkNoticeInput,
} from "../services/sgk-notices.service";

/** Mükellefin giriş / çıkış bildirgeleri ve kaydı olmayan çıkışlar. */
export function useSgkNotices(
  slug: string,
  engagement: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: sgkNoticeKeys.list(slug, engagement),
    queryFn: () => sgkNoticesService.list(slug, engagement),
    enabled,
  });
}

/** SGK işten ayrılış nedeni kodları (sabit katalog). */
export function useSgkExitCodes(
  slug: string,
  engagement: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: sgkNoticeKeys.exitCodes(slug),
    queryFn: async () =>
      (await sgkNoticesService.exitCodes(slug, engagement)).items,
    enabled,
    staleTime: Infinity,
  });
}

/** Yeni kayıt ya da düzeltme / "bildirge verildi" işareti. */
export function useSaveSgkNotice(slug: string, engagement: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (a: { uuid?: string; body: SgkNoticeInput }) =>
      a.uuid
        ? sgkNoticesService.update(slug, engagement, a.uuid, a.body)
        : sgkNoticesService.create(slug, engagement, a.body),
    onSettled: () =>
      qc.invalidateQueries({ queryKey: sgkNoticeKeys.all(slug, engagement) }),
  });
}
