"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { isOpenTask } from "../lib/sgk";
import { sgkKeys, sgkService } from "../services/sgk.service";

/** Mükellefin SGK girişi masaüstü yardımcısında kayıtlı işyerleri. */
export function useSgkWorkplaces(
  slug: string,
  engagement: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: sgkKeys.workplaces(slug, engagement),
    queryFn: async () => (await sgkService.workplaces(slug, engagement)).items,
    enabled,
  });
}

/** Mükellefin SGK görevleri; açık görev varken 4 sn'de bir yenilenir. */
export function useSgkTasks(
  slug: string,
  engagement: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: sgkKeys.tasks(slug, engagement),
    queryFn: async () => (await sgkService.tasks(slug, engagement)).items,
    enabled,
    refetchInterval: (q) =>
      q.state.data?.some((t) => isOpenTask(t.status)) ? 4_000 : false,
  });
}

export function useRequestSgk(slug: string, engagement: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (workplace: string) =>
      sgkService.request(slug, engagement, workplace),
    onSettled: () =>
      qc.invalidateQueries({ queryKey: sgkKeys.tasks(slug, engagement) }),
  });
}

/**
 * Bekleyen güvenlik kodu resmi. Resim süreli ve kişisel: önbellekte
 * tutulmaz (gcTime 0), yalnız o resmin kimliğiyle bir kez alınır; yanlış
 * kodda yeni kimlik gelir ve yeni resim istenir.
 */
export function useSgkCaptcha(
  slug: string,
  taskUuid: string,
  captchaUuid: string | undefined,
) {
  return useQuery({
    queryKey: sgkKeys.captcha(slug, taskUuid, captchaUuid ?? ""),
    queryFn: () => sgkService.captcha(slug, taskUuid),
    enabled: !!captchaUuid,
    gcTime: 0,
    staleTime: Infinity,
    retry: false,
    refetchOnWindowFocus: false,
  });
}

/** Kullanıcının yazdığı kod (günlüğe ve önbelleğe yazılmaz). */
export function useAnswerSgkCaptcha(
  slug: string,
  engagement: string,
  taskUuid: string,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (a: { captcha: string; code: string }) =>
      sgkService.answer(slug, taskUuid, a.captcha, a.code),
    gcTime: 0,
    onSettled: () =>
      qc.invalidateQueries({ queryKey: sgkKeys.tasks(slug, engagement) }),
  });
}
