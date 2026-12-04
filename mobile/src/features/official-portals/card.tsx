import { Ikon } from '@hakan/mobile-core/ui/ikon';
import { DOKUNMA } from '@hakan/mobile-core/ui/layout';
import { Kart, metin } from '@hakan/mobile-core/ui/parcalar';
import { useTheme } from '@hakan/mobile-core/ui/theme';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Linking, Pressable, StyleSheet, Text, View } from 'react-native';

import { api } from '@/core/api/client';
import type { Schemas } from '@/core/api/envelope';
import { useAuth } from '@/core/auth/auth-provider';

/**
 * Ana sayfada "Resmi portallar" (#957): `GET /v1/taxpayer/official-portals`
 * ofisin gösterdiği resmi siteleri verir. Dokununca adres olduğu gibi
 * telefonun tarayıcısında açılır; uygulama şifre bilmez, adrese bir şey
 * eklemez. Liste boşsa ya da alınamadıysa kart görünmez.
 */
export function OfficialPortalsCard() {
  const { colors: c } = useTheme();
  const { taxpayer } = useAuth();
  const uuid = taxpayer?.taxpayer.uuid ?? '';
  const [failed, setFailed] = useState('');
  const q = useQuery({
    queryKey: ['taxpayer-official-portals', uuid],
    enabled: !!uuid,
    queryFn: () => api.get<Schemas['TaxpayerOfficialPortals']>('/v1/taxpayer/official-portals', { taxpayer: uuid }),
    retry: false,
  });
  const portals = q.data?.portals ?? [];
  if (portals.length === 0) return null;
  return (
    <Kart testID="home-official-portals" style={styles.card}>
      <Text accessibilityRole="header" style={[metin.govde, { fontFamily: 'Inter_700Bold', color: c.text }]}>
        Resmi portallar
      </Text>
      <Text style={[metin.xs, { color: c.text3 }]}>
        Resmi site tarayıcınızda açılır. HAKAN bu sitelerin şifresini bilmez; şifrenizi tarayıcınızın şifre yöneticisinde saklayabilirsiniz.
      </Text>
      {portals.map((p) => (
        <Pressable
          key={p.key}
          testID={`official-portal-${p.key}`}
          accessibilityRole="link"
          accessibilityLabel={`${p.name}. ${p.description.tr}`}
          onPress={() => {
            setFailed('');
            Linking.openURL(p.url).catch(() => setFailed(p.name));
          }}
          style={({ pressed }) => [styles.row, { borderTopColor: c.line, opacity: pressed ? 0.85 : 1 }]}>
          <View style={{ flex: 1, gap: 2 }}>
            <Text style={[metin.sm, { fontFamily: 'Inter_600SemiBold', color: c.text }]}>{p.name}</Text>
            <Text style={[metin.xs, { color: c.text3 }]}>{p.description.tr}</Text>
          </View>
          <Ikon ad="sag" boyut={16} renk={c.text3} />
        </Pressable>
      ))}
      {failed ? (
        <Text accessibilityRole="alert" style={[metin.xs, { color: c.danger }]}>
          {failed} açılamadı. Telefonunuzda bir tarayıcı olduğundan emin olun.
        </Text>
      ) : null}
    </Kart>
  );
}

const styles = StyleSheet.create({
  card: { padding: 14, gap: 8 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: DOKUNMA, paddingTop: 10, borderTopWidth: StyleSheet.hairlineWidth },
});
