import { useQuery } from '@tanstack/react-query';

import { api } from '@/core/api/client';
import type { Schemas } from '@/core/api/envelope';
import { useOrganization } from '@/core/auth/auth-provider';

export type StatementReview = Schemas['BankStatementReviewItem'];

/**
 * Mükellefin kontrol bekleyen ekstreleri (`GET …/bank-statements/reviews`,
 * #1167): yalnız okunur, en yeni önce, en çok 50.
 */
export function useStatementReviews(engagement: string, enabled = true) {
  const org = useOrganization();
  return useQuery({
    queryKey: ['engagement', org, engagement, 'bank-statement-reviews'],
    queryFn: () =>
      api.get<{ items: StatementReview[]; total: number }>(`/v1/tenant/engagements/${encodeURIComponent(engagement)}/bank-statements/reviews`, {
        organization: org,
      }),
    enabled: enabled && !!engagement,
    staleTime: 60_000,
  });
}
