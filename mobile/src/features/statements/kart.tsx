import { Ikon } from '@hakan/mobile-core/ui/ikon';
import { DOKUNMA } from '@hakan/mobile-core/ui/layout';
import { Kart, metin } from '@hakan/mobile-core/ui/parcalar';
import { useTheme } from '@hakan/mobile-core/ui/theme';
import { router } from 'expo-router';
import { Pressable, StyleSheet, Text, View } from 'react-native';

import { useBankAccounts } from './api';

/**
 * Ana sayfada "Banka ekstresi gönder" (#780): ekstre WhatsApp yerine
 * uygulamadan gider. Şirketin etkin ofisi yoksa kart görünmez.
 */
export function EkstreKarti() {
  const { colors: c } = useTheme();
  const q = useBankAccounts();
  if (q.isError || !q.data) return null;
  return (
    <Pressable
      testID="home-statement"
      accessibilityRole="button"
      accessibilityLabel="Banka ekstresi gönder. PDF, Excel ya da fotoğraf; hareketler ofisinize aktarılır."
      onPress={() => router.push('/ekstre-gonder')}
      style={({ pressed }) => ({ opacity: pressed ? 0.85 : 1 })}>
      <Kart style={styles.kart}>
        <Ikon ad="yukle" renk={c.brandText} />
        <View style={{ flex: 1, gap: 2 }}>
          <Text style={[metin.sm, { fontFamily: 'Inter_600SemiBold', color: c.text }]}>Banka ekstresi gönder</Text>
          <Text style={[metin.xs, { color: c.text3 }]}>PDF, Excel ya da fotoğraf; hareketler ofisinize aktarılır</Text>
        </View>
        <Ikon ad="sag" boyut={16} renk={c.text3} />
      </Kart>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  kart: { padding: 14, flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: DOKUNMA },
});
