import { useQuery } from '@tanstack/react-query';

import { api } from '@/core/api/client';
import type { Schemas } from '@/core/api/envelope';
import { useOrganization } from '@/core/auth/auth-provider';

export type EDefterOffice = Schemas['EDefterOffice'];
export type EDefterRow = Schemas['EDefterOfficeRow'];

/**
 * Ofis geneli e-Defter takibi (`GET /v1/tenant/e-defter`, #1167): bu yılın
 * dönemlerinde eksik ya da süresi geçmiş beratı olan mükellefler
 * (`only_incomplete`), gecikmişler önce. Sayılar (`incomplete`, `overdue`)
 * süzmeden önceki bütün e-defter mükelleflerine göredir.
 */
export function useEDefterWarnings(enabled = true) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['e-defter', org],
    enabled,
    queryFn: () => api.get<EDefterOffice>('/v1/tenant/e-defter', { organization: org, query: { only_incomplete: true } }),
    staleTime: 5 * 60_000,
  });
}
