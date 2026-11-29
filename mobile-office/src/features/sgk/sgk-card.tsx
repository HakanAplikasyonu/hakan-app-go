import { useRouter } from 'expo-router';
import { useState } from 'react';
import { ActivityIndicator, View } from 'react-native';

import { Button, Card, Chip, Notice, Row, Text } from '@/components/ui';
import { errorMessage } from '@/core/api/envelope';
import { useAuth } from '@/core/auth/auth-provider';
import { useColors } from '@/core/theme';

import { useRequestSgk, useSgkEnabled, useSgkTasks, useSgkWorkplaces } from './api';
import { runSummary, statusChip, statusTone, workplaceLabel } from './format';

/**
 * Mükellef ayrıntısında "SGK borcu yoktur yazısı" (sözleşme 1.7): ofis
 * bilgisayarındaki yardımcı SGK İşveren Sistemi'nden e-Borcu Yoktur yazısını
 * alır; güvenlik kodunu kullanıcı telefonda yazar. SGK anahtarı kapalıysa ya
 * da yetki yoksa kart görünmez.
 */
export function SgkCard({ engagement }: { engagement: string }) {
  const { can } = useAuth();
  const router = useRouter();
  const c = useColors();
  const allowed = can('tenant.journals.export');
  const enabled = useSgkEnabled(allowed);
  const on = allowed && enabled.data === true;
  const workplaces = useSgkWorkplaces(engagement, on);
  const recent = useSgkTasks(engagement, on);
  const request = useRequestSgk();
  const [summary, setSummary] = useState<string | null>(null);

  if (!on) return null;
  const wps = workplaces.data ?? [];

  const ask = () => {
    setSummary(null);
    request.mutate([engagement], {
      onSuccess: (run) => {
        setSummary(runSummary(run));
        const first = run.items[0];
        if (run.items.length === 1 && first) router.push({ pathname: '/sgk/[uuid]', params: { uuid: first.uuid, engagement } });
      },
    });
  };

  return (
    <Card>
      <View testID="client-sgk" style={{ gap: 4 }}>
        <Text variant="heading">SGK borcu yoktur yazısı</Text>
        <Text variant="caption" tone="muted">
          Ofis bilgisayarındaki yardımcı SGK İşveren Sistemi’ne girer ve yazıyı mükellef arşivine kaydeder. Güvenlik kodunu siz telefondan yazarsınız.
        </Text>
      </View>
      {workplaces.isLoading ? <ActivityIndicator color={c.brand} /> : null}
      {workplaces.error ? <Notice>{errorMessage(workplaces.error)}</Notice> : null}
      {workplaces.data && wps.length === 0 ? (
        <Text tone="muted">Bu mükellefin SGK girişi yok. Ofis bilgisayarındaki yardımcıda “SGK girişleri” ekranından eklenir.</Text>
      ) : null}
      {wps.map((w) => (
        <Text key={w.uuid} variant="caption">
          {workplaceLabel(w)}
        </Text>
      ))}
      {wps.length > 0 ? <Button testID="sgk-request" title="SGK borcu yoktur yazısı al" loading={request.isPending} onPress={ask} /> : null}
      {request.error ? <Notice>{errorMessage(request.error)}</Notice> : null}
      {summary ? <Notice tone="info">{summary}</Notice> : null}
      {(recent.data ?? []).slice(0, 5).map((t) => (
        <Row
          key={t.uuid}
          title={t.sgk ? workplaceLabel(t.sgk) : 'SGK yazısı'}
          subtitle={new Date(t.created_at).toLocaleString('tr-TR', { dateStyle: 'short', timeStyle: 'short' })}
          trailing={<Chip tone={statusTone(t)} label={statusChip(t)} />}
          accessibilityLabel={`SGK yazısı isteği, ${statusChip(t)}`}
          onPress={() => router.push({ pathname: '/sgk/[uuid]', params: { uuid: t.uuid, engagement } })}
        />
      ))}
      <Button testID="sgk-bulk" title="Birden çok mükellef için iste" variant="ghost" onPress={() => router.push('/sgk/toplu')} />
    </Card>
  );
}
