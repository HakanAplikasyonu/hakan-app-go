import { useState } from 'react';
import { View } from 'react-native';

import { Card, Chip, Row, Text } from '@/components/ui';
import { useAuth } from '@/core/auth/auth-provider';

import { useStatementReviews } from './api';
import { pendingReviews, reasonSummary, REVIEW_HINT, reviewTitle } from './format';

/**
 * Mükellef ayrıntısında "N banka ekstresi kontrol bekliyor" (#1167): yalnız
 * okunur. WhatsApp'tan gelip aktarılmayan ekstreler web'de Banka sayfasında
 * kontrol edilir; satıra dokununca bu söylenir. Bekleyen yoksa ya da yetki
 * yoksa kart görünmez.
 */
export function StatementReviewsCard({ engagement }: { engagement: string }) {
  const { can } = useAuth();
  const readable = can('tenant.bank.read');
  const list = useStatementReviews(engagement, readable);
  const [open, setOpen] = useState(false);

  const pending = pendingReviews(list.data?.items ?? []);
  if (!readable || pending.length === 0) return null;
  const title = reviewTitle(pending.length);

  return (
    <Card>
      <View testID="client-statement-reviews" style={{ gap: 6 }}>
        <Row
          title={title}
          subtitle={reasonSummary(pending)}
          trailing={<Chip tone="warning" label={String(pending.length)} />}
          accessibilityLabel={`${title}. Ayrıntı için dokunun.`}
          onPress={() => setOpen((v) => !v)}
        />
        {open ? (
          <Text testID="client-statement-reviews-hint" variant="caption" tone="muted">
            {`WhatsApp'tan geldi; hiçbir hareket aktarılmadı. ${REVIEW_HINT}`}
          </Text>
        ) : null}
      </View>
    </Card>
  );
}
