import { BosDurum, HataDurumu, KristalYukleyici } from '@hakan/mobile-core/hakan';
import { useTheme } from '@hakan/mobile-core/ui/theme';
import { useRouter } from 'expo-router';
import { FlatList, RefreshControl, View } from 'react-native';

import { Button, Chip, Row, Text } from '@/components/ui';
import { errorMessage } from '@/core/api/envelope';
import { useEDefterWarnings } from '@/features/edefter/api';
import { rowChip, rowSubtitle, rowTone, warningSummary } from '@/features/edefter/format';

/**
 * e-Defter uyarısı (#1167, mobil): bu yıl eksik ya da süresi geçmiş beratı
 * olan mükellefler, süresi geçenler önce. Satır mükellef ayrıntısını açar;
 * berat yükleme ve son gün girişi ofis panelinde.
 */
export default function EDefterScreen() {
  const q = useEDefterWarnings();
  const router = useRouter();
  const { colors: c } = useTheme();
  const items = q.data?.items ?? [];
  const summary = warningSummary(q.data);

  if (q.isLoading) {
    return (
      <View style={{ flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg }}>
        <KristalYukleyici etiket="e-Defter yükleniyor" />
      </View>
    );
  }

  return (
    <FlatList
      testID="edefter-list"
      style={{ backgroundColor: c.bg }}
      contentContainerStyle={{ padding: 16, gap: 8 }}
      data={items}
      keyExtractor={(r) => r.engagement_uuid}
      refreshControl={<RefreshControl refreshing={q.isRefetching} onRefresh={() => void q.refetch()} tintColor={c.brandText} />}
      ListHeaderComponent={
        q.data ? (
          <View style={{ gap: 4, paddingBottom: 8 }}>
            <Text variant="heading" accessibilityRole="header">
              Berat takibi · {q.data.year}
            </Text>
            <Text tone="muted">{summary ?? 'Eksik berat yok.'}</Text>
          </View>
        ) : undefined
      }
      ListEmptyComponent={
        q.error ? (
          <HataDurumu
            baslik="e-Defter takibi alınamadı"
            aciklama={errorMessage(q.error)}
            eylem={<Button testID="edefter-retry" title="Tekrar dene" loading={q.isRefetching} onPress={() => void q.refetch()} />}
          />
        ) : (
          <BosDurum baslik="Eksik berat yok" aciklama="Biten dönemlerin beratları tamam." />
        )
      }
      renderItem={({ item }) => {
        const sub = rowSubtitle(item);
        return (
          <View testID="edefter-row">
            <Row
              title={item.taxpayer_title}
              subtitle={sub}
              trailing={<Chip tone={rowTone(item)} label={rowChip(item)} />}
              accessibilityLabel={`${item.taxpayer_title}. ${rowChip(item)}. ${sub}.`}
              onPress={() =>
                router.push({ pathname: '/clients/[engagement]', params: { engagement: item.engagement_uuid, title: item.taxpayer_title } })
              }
            />
          </View>
        );
      }}
    />
  );
}
