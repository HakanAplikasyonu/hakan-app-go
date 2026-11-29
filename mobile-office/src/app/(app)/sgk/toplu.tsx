import { Stack, useRouter } from 'expo-router';
import { useMemo, useState } from 'react';
import { ActivityIndicator, View } from 'react-native';

import { Button, Card, Chip, Notice, Row, Screen, Text } from '@/components/ui';
import { errorMessage } from '@/core/api/envelope';
import { useAuth } from '@/core/auth/auth-provider';
import { useColors } from '@/core/theme';
import { useRequestSgk, useSgkEnabled, useSgkTasks, useSgkWorkplaces } from '@/features/sgk/api';
import { runSummary, statusChip, statusTone, workplaceLabel } from '@/features/sgk/format';

/**
 * Toplu SGK borcu yoktur isteği: SGK girişi kayıtlı mükellefler seçilir,
 * her işyerine bir görev açılır. Açık isteği olan işyeri atlanır.
 */
export default function SgkBulkScreen() {
  const { can } = useAuth();
  const router = useRouter();
  const c = useColors();
  const allowed = can('tenant.journals.export');
  const enabled = useSgkEnabled(allowed);
  const on = allowed && enabled.data === true;
  const workplaces = useSgkWorkplaces(undefined, on);
  const recent = useSgkTasks(undefined, on);
  const request = useRequestSgk();
  const [selected, setSelected] = useState<string[]>([]);
  const [summary, setSummary] = useState<string | null>(null);

  const taxpayers = useMemo(() => {
    const m = new Map<string, { engagement: string; title: string; labels: string[] }>();
    for (const w of workplaces.data ?? []) {
      const e = m.get(w.engagement_uuid) ?? { engagement: w.engagement_uuid, title: w.taxpayer_title, labels: [] };
      e.labels.push(workplaceLabel(w));
      m.set(w.engagement_uuid, e);
    }
    return [...m.values()];
  }, [workplaces.data]);

  const toggle = (eng: string) => setSelected((l) => (l.includes(eng) ? l.filter((x) => x !== eng) : [...l, eng]));
  const all = taxpayers.length > 0 && selected.length === taxpayers.length;

  const ask = () => {
    setSummary(null);
    request.mutate(selected, {
      onSuccess: (run) => {
        setSummary(runSummary(run));
        setSelected([]);
      },
    });
  };

  return (
    <Screen>
      <Stack.Screen options={{ title: 'SGK borcu yoktur' }} />
      {!allowed ? <Notice>Bu işlem için yetkiniz yok.</Notice> : null}
      {allowed && enabled.data === false ? <Notice tone="info">SGK yardımcısı ofis ayarlarında kapalı.</Notice> : null}
      {on ? (
        <Card>
          <Text variant="heading">Mükellefleri seçin</Text>
          <Text variant="caption" tone="muted">
            Yalnızca SGK girişi ofis bilgisayarında kayıtlı mükellefler listelenir. Her işyeri için ayrı yazı alınır.
          </Text>
          {workplaces.isLoading ? <ActivityIndicator color={c.brand} /> : null}
          {workplaces.error ? <Notice>{errorMessage(workplaces.error)}</Notice> : null}
          {workplaces.data && taxpayers.length === 0 ? (
            <Text tone="muted">Kayıtlı SGK girişi yok. Ofis bilgisayarındaki yardımcıda “SGK girişleri” ekranından eklenir.</Text>
          ) : null}
          {taxpayers.length > 1 ? (
            <Button title={all ? 'Seçimi kaldır' : 'Hepsini seç'} variant="ghost" onPress={() => setSelected(all ? [] : taxpayers.map((t) => t.engagement))} />
          ) : null}
          <View style={{ gap: 6 }}>
            {taxpayers.map((t) => {
              const sel = selected.includes(t.engagement);
              return (
                <Row
                  key={t.engagement}
                  title={t.title}
                  subtitle={t.labels.join(', ')}
                  trailing={<Chip tone={sel ? 'brand' : 'neutral'} label={sel ? '✓ Seçili' : 'Seç'} />}
                  accessibilityLabel={`${t.title}${sel ? ', seçili' : ''}`}
                  onPress={() => toggle(t.engagement)}
                />
              );
            })}
          </View>
          <Button
            testID="sgk-bulk-request"
            title={selected.length ? `${selected.length} mükellef için yazı al` : 'SGK borcu yoktur yazısı al'}
            disabled={selected.length === 0}
            loading={request.isPending}
            onPress={ask}
          />
          {request.error ? <Notice>{errorMessage(request.error)}</Notice> : null}
          {summary ? <Notice tone="info">{summary}</Notice> : null}
        </Card>
      ) : null}
      {on && (recent.data ?? []).length > 0 ? (
        <Card>
          <Text variant="heading">Son istekler</Text>
          {(recent.data ?? []).map((t) => (
            <Row
              key={t.uuid}
              title={t.taxpayer.title}
              subtitle={t.sgk ? workplaceLabel(t.sgk) : undefined}
              trailing={<Chip tone={statusTone(t)} label={statusChip(t)} />}
              onPress={() => router.push({ pathname: '/sgk/[uuid]', params: { uuid: t.uuid, engagement: t.engagement_uuid } })}
            />
          ))}
        </Card>
      ) : null}
    </Screen>
  );
}
