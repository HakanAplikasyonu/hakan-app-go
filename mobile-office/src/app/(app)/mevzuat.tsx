import { BosDurum, HataDurumu, KristalYukleyici } from '@hakan/mobile-core/hakan';
import { useTheme } from '@hakan/mobile-core/ui/theme';
import { useEffect, useRef, useState } from 'react';
import { FlatList, Linking, RefreshControl, StyleSheet, View } from 'react-native';

import { Button, Chip, Notice, Text } from '@/components/ui';
import { errorMessage } from '@/core/api/envelope';
import { useAuth } from '@/core/auth/auth-provider';
import { safeLink } from '@/core/config/safe-link';
import { useLegislation, useMarkLegislationSeen, type LegislationItem } from '@/features/legislation/api';
import { ApproveSheet } from '@/features/legislation/approve-sheet';
import { issueDateLabel, kindLabel, postState, summaryText } from '@/features/legislation/format';
import { useSharePost } from '@/features/legislation/share';

/**
 * Mevzuat (#1167, mobil): Resmî Gazete'nin muhasebe ofisini ilgilendiren
 * maddeleri. Ofis onaylar (kendi başlığı ve notuyla) ve telefonun paylaş
 * menüsüyle müşterilerine gönderir (WhatsApp…); bağlantı herkese açık
 * sayfayı açar. Onay `tenant.settings.write` ister.
 */
export default function LegislationScreen() {
  const { can } = useAuth();
  const { colors: c } = useTheme();
  const q = useLegislation();
  const seen = useMarkLegislationSeen();
  const { share, busy, error: shareError } = useSharePost();
  const [approving, setApproving] = useState<LegislationItem | null>(null);
  const canApprove = can('tenant.settings.write');
  const items = q.data?.items ?? [];

  // Sayfa açıldı: yeni maddeler bir kez "görüldü" sayılır (pano rozeti söner).
  const marked = useRef(false);
  const { mutate: markSeen } = seen;
  useEffect(() => {
    if (marked.current || !q.data) return;
    marked.current = true;
    if (q.data.new_count > 0) markSeen();
  }, [q.data, markSeen]);

  if (q.isLoading) {
    return (
      <View style={{ flex: 1, alignItems: 'center', justifyContent: 'center', backgroundColor: c.bg }}>
        <KristalYukleyici etiket="Mevzuat yükleniyor" />
      </View>
    );
  }

  return (
    <>
      <FlatList
        testID="legislation-list"
        style={{ backgroundColor: c.bg }}
        contentContainerStyle={{ padding: 16, gap: 8 }}
        data={items}
        keyExtractor={(i) => i.uuid}
        refreshControl={<RefreshControl refreshing={q.isRefetching} onRefresh={() => void q.refetch()} tintColor={c.brandText} />}
        ListHeaderComponent={
          <View style={{ gap: 4, paddingBottom: 8 }}>
            <Text variant="heading" accessibilityRole="header">
              Resmî Gazete
            </Text>
            <Text tone="muted">{"Onaylayın, müşterilerinize WhatsApp'tan gönderin."}</Text>
            {shareError ? <Notice>{shareError}</Notice> : null}
          </View>
        }
        ListEmptyComponent={
          q.error ? (
            <HataDurumu
              baslik="Mevzuat alınamadı"
              aciklama={errorMessage(q.error)}
              eylem={<Button testID="legislation-retry" title="Tekrar dene" loading={q.isRefetching} onPress={() => void q.refetch()} />}
            />
          ) : (
            <BosDurum baslik="Yeni düzenleme yok" aciklama="Resmî Gazete her sabah taranır; ilgili maddeler burada görünür." />
          )
        }
        renderItem={({ item }) => (
          <ItemCard
            item={item}
            canApprove={canApprove}
            sharing={!!item.post && busy === item.post.uuid}
            onApprove={() => setApproving(item)}
            onShare={() => item.post && void share(item.post.uuid)}
          />
        )}
      />
      <ApproveSheet item={approving} onClose={() => setApproving(null)} onShare={(post) => void share(post)} />
    </>
  );
}

function ItemCard({
  item,
  canApprove,
  sharing,
  onApprove,
  onShare,
}: {
  item: LegislationItem;
  canApprove: boolean;
  sharing: boolean;
  onApprove: () => void;
  onShare: () => void;
}) {
  const { colors: c } = useTheme();
  const state = postState(item);
  const original = safeLink(item.url);
  const meta = [kindLabel(item.kind), issueDateLabel(item.issue_date), item.repeated ? 'Mükerrer' : null].filter(Boolean).join(' · ');
  return (
    <View testID="legislation-row" style={[styles.card, { backgroundColor: c.surface, borderColor: c.line }]}>
      <View
        accessible
        accessibilityLabel={`${item.title}. ${meta}.${item.new ? ' Yeni.' : ''}${state === 'published' ? ' Yayında.' : state === 'withdrawn' ? ' Geri çekildi.' : ''}`}
        style={{ gap: 4 }}>
        {item.new || state !== 'none' ? (
          <View style={styles.chips}>
            {item.new ? <Chip tone="brand" label="Yeni" /> : null}
            {state === 'published' ? <Chip tone="success" label="Yayında" /> : null}
            {state === 'withdrawn' ? <Chip tone="neutral" label="Geri çekildi" /> : null}
          </View>
        ) : null}
        <Text style={{ fontFamily: 'Inter_600SemiBold' }} numberOfLines={4}>
          {item.title}
        </Text>
        <Text variant="caption" tone="muted">
          {meta}
        </Text>
        {item.summary ? (
          <Text variant="caption" numberOfLines={3}>
            {summaryText(item.summary)}
          </Text>
        ) : null}
      </View>
      <View style={styles.actions}>
        {state === 'published' ? (
          <View style={{ flex: 1 }}>
            <Button testID="legislation-share" title="Paylaş" onPress={onShare} loading={sharing} />
          </View>
        ) : null}
        {state === 'none' && canApprove ? (
          <View style={{ flex: 1 }}>
            <Button testID="legislation-approve" title="Onayla" onPress={onApprove} />
          </View>
        ) : null}
        {original ? (
          <View style={{ flex: 1 }}>
            <Button title="Tam metin" variant="secondary" onPress={() => void Linking.openURL(original).catch(() => {})} />
          </View>
        ) : null}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  card: { borderWidth: StyleSheet.hairlineWidth, borderRadius: 16, padding: 14, gap: 12 },
  chips: { flexDirection: 'row', gap: 6, flexWrap: 'wrap' },
  actions: { flexDirection: 'row', gap: 8 },
});
