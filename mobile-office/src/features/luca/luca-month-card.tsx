import { useMemo } from 'react';
import { View } from 'react-native';

import { Card, Chip, Row, Text } from '@/components/ui';
import { useAuth } from '@/core/auth/auth-provider';
import { recentPeriods } from '@/features/clients/format';
import { periodLabel } from '@/features/warnings/format';

import { useLucaMonthTransfers } from './api';
import { isOpenState, kindLabel, monthKindStates, monthTitle, stateText } from './month';

const dateText = (at: string) => new Date(at).toLocaleDateString('tr-TR');

/**
 * Mükellef ayrıntısında "Bu ayın Luca aktarımları" (#1165, #1167): seçili
 * ayın her türü (banka, Z raporları, alış / satış faturaları, masraflar)
 * sırada mı, aktarılıyor mu, aktarıldı mı. Yalnız okunur; gönderim web'den
 * yapılır. Ayın hiç aktarımı yoksa ya da yetki yoksa kart görünmez.
 */
export function LucaMonthCard({ engagement, period }: { engagement: string; period: string }) {
  const { can } = useAuth();
  const readable = can('tenant.journals.read');
  const [current] = useMemo(() => recentPeriods(), []);
  const tasks = useLucaMonthTransfers(engagement, period, readable);

  const states = useMemo(() => monthKindStates(tasks.data ?? [], period).filter((s) => s.state !== 'none'), [tasks.data, period]);
  if (!readable || states.length === 0) return null;

  return (
    <Card>
      <View testID="client-luca-month" style={{ gap: 6 }}>
        <Text variant="heading">{monthTitle(period, current, periodLabel)}</Text>
        {states.map((s) => (
          <Row
            key={s.kind}
            title={kindLabel[s.kind]}
            subtitle={stateText(s, dateText)}
            trailing={<Chip tone={isOpenState(s) ? 'warning' : 'success'} label={isOpenState(s) ? 'Sürüyor' : 'Aktarıldı'} />}
          />
        ))}
        <Text variant="caption" tone="muted">
          {"Her tür ayrı gönderilir. Aktarımı web'den başlatın."}
        </Text>
      </View>
    </Card>
  );
}
