import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { api } from '@/core/api/client';
import type { Schemas } from '@/core/api/envelope';
import { useOrganization } from '@/core/auth/auth-provider';

export type LegislationItem = Schemas['LegislationItem'];
export type LegislationPage = Schemas['LegislationPage'];
export type LegislationPost = Schemas['LegislationPost'];
export type LegislationPostRef = Schemas['LegislationPostRef'];
export type LegislationPostInput = Schemas['LegislationPostInput'];

const BASE = '/v1/tenant/legislation';

/**
 * Mevzuat akışı (`GET /v1/tenant/legislation`, #1167): Resmî Gazete
 * maddeleri, varsayılan olarak yalnız muhasebe ofisini ilgilendirenler.
 * Panodaki rozet `limit` 1 ile yalnız `new_count`'u kullanır.
 */
export function useLegislation(enabled = true, limit = 50) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['legislation', org, limit],
    enabled,
    queryFn: () => api.get<LegislationPage>(BASE, { organization: org, query: { filter: 'relevant', limit } }),
  });
}

/** Sayfa açıldı: bundan önceki maddeler artık "yeni" değil (`POST …/seen`). */
export function useMarkLegislationSeen() {
  const org = useOrganization();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.post<unknown>(`${BASE}/seen`, undefined, { organization: org }),
    // Açık listedeki "Yeni" işaretleri kalsın; yalnız pano rozeti tazelensin.
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['legislation', org, 1] }),
  });
}

/** Onayla (`POST …/items/{uuid}/approve`): ofisin başlığı ve notuyla paylaşım açılır. */
export function useApproveLegislation() {
  const org = useOrganization();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ item, body }: { item: string; body: LegislationPostInput }) =>
      api.post<LegislationPostRef>(`${BASE}/items/${encodeURIComponent(item)}/approve`, body, { organization: org }),
    onSettled: () => void qc.invalidateQueries({ queryKey: ['legislation', org] }),
  });
}

/** Paylaşımın kendisi (`GET …/posts/{uuid}`): paylaşım metni ofisin başlığı ve notundan. */
export function fetchLegislationPost(org: string, post: string) {
  return api.get<LegislationPost>(`${BASE}/posts/${encodeURIComponent(post)}`, { organization: org });
}

/** Paylaşım sayacı (`POST …/shares`); hata kullanıcıya gösterilmez. */
export function countLegislationShare(org: string, post: string) {
  return api.post<unknown>(`${BASE}/shares`, { posts: [post], channel: 'link' }, { organization: org }).catch(() => undefined);
}
