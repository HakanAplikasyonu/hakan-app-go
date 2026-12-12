"use client";

import {
  keepPreviousData,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useAppMutation } from "@/lib/query/mutation";

import {
  legislationKeys,
  legislationService,
  type LegislationFilter,
  type LegislationPostInput,
  type LegislationPostUpdate,
} from "../services/legislation.service";

export const PAGE_SIZE = 30;

export function useLegislation(filter: LegislationFilter, offset: number) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: legislationKeys.list(slug, filter, offset),
    queryFn: () => legislationService.list(slug, filter, PAGE_SIZE, offset),
    placeholderData: keepPreviousData,
  });
}

export function useMarkLegislationSeen() {
  const { slug } = useTenant();
  return useAppMutation({
    mutationFn: () => legislationService.markSeen(slug),
  });
}

export function useLegislationSummary() {
  const { slug } = useTenant();
  return useAppMutation({
    mutationFn: (item: string) => legislationService.summary(slug, item),
  });
}

export function useLegislationPosts(offset: number) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: legislationKeys.posts(slug, offset),
    queryFn: () => legislationService.posts(slug, PAGE_SIZE, offset),
    placeholderData: keepPreviousData,
  });
}

export function useUpdateLegislationPost() {
  const { slug } = useTenant();
  const qc = useQueryClient();
  return useAppMutation({
    mutationFn: (v: { post: string; body: LegislationPostUpdate }) =>
      legislationService.updatePost(slug, v.post, v.body),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: legislationKeys.all(slug) }),
  });
}

export function useLegislationPost(post: string | null) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: legislationKeys.post(slug, post ?? ""),
    queryFn: () => legislationService.post(slug, post ?? ""),
    enabled: !!post,
  });
}

export function useApproveLegislation() {
  const { slug } = useTenant();
  const qc = useQueryClient();
  return useAppMutation({
    mutationFn: (v: { item: string; body: LegislationPostInput }) =>
      legislationService.approve(slug, v.item, v.body),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: legislationKeys.all(slug) }),
  });
}
