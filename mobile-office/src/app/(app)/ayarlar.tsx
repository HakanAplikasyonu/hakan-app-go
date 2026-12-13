import { Ikon } from '@hakan/mobile-core/ui/ikon';
import { GorunumAyari, Kart, metin, Satir } from '@hakan/mobile-core/ui/parcalar';
import { useTheme } from '@hakan/mobile-core/ui/theme';
import { useRouter } from 'expo-router';
import { Linking, ScrollView, StyleSheet, Text, View } from 'react-native';

import { Button } from '@/components/ui';
import { useAuth } from '@/core/auth/auth-provider';
import { initials } from '@/features/clients/format';
import { env } from '@/core/config/env';
import { helpGuideUrl } from '@/features/support/help';
import { providerWidgetId } from '@/features/support/use-support';

/**
 * Profil ve ayarlar (#1167 mobil turu): panonun altındaki Görünüm, Yardım,
 * Destek, Ofis değiştir ve Çıkış buraya taşındı; pano yalnız işi gösterir.
 * Panodaki baş harfler düğmesi açar.
 */
export default function SettingsScreen() {
  const { me, office, offices, switchOffice, signOut } = useAuth();
  const { colors: c } = useTheme();
  const router = useRouter();
  const helpUrl = helpGuideUrl(env.helpUrl, office?.role);
  const name = [me?.user.name, me?.user.surname].filter(Boolean).join(' ');
  const officeName = office?.organization.name ?? '';

  return (
    <ScrollView testID="settings-screen" style={{ backgroundColor: c.bg }} contentContainerStyle={styles.body}>
      <Kart style={{ padding: 16 }}>
        <View style={styles.who}>
          <View style={[styles.av, { backgroundColor: c.text }]} importantForAccessibility="no-hide-descendants">
            <Text style={[styles.avText, { color: c.bg }]}>{initials(officeName)}</Text>
          </View>
          <View style={{ flex: 1, gap: 2 }} accessible accessibilityLabel={`${name}, ${me?.user.email ?? ''}, ${officeName}`}>
            <Text style={[metin.sm, { fontFamily: 'Inter_600SemiBold', color: c.text }]} numberOfLines={1}>
              {name || officeName}
            </Text>
            {me?.user.email ? (
              <Text style={[metin.xs, { color: c.text2 }]} numberOfLines={1}>
                {me.user.email}
              </Text>
            ) : null}
            <Text style={[metin.xs, { color: c.text3 }]} numberOfLines={1}>
              {officeName}
            </Text>
          </View>
        </View>
      </Kart>

      <Kart style={{ padding: 16 }}>
        <GorunumAyari />
      </Kart>

      {helpUrl || providerWidgetId || offices.length > 1 ? (
        <Kart>
          {/* Yardım (#522): rolün kılavuzu, web yardım merkezinde. */}
          {helpUrl ? (
            <Satir
              testID="open-help"
              ilk
              sol={<Ikon ad="ara" renk={c.text2} />}
              baslik="Yardım"
              alt="Rolünüzün kılavuzu web yardım merkezinde açılır"
              sag={<Ikon ad="ileri" renk={c.text3} />}
              onPress={() => void Linking.openURL(helpUrl).catch(() => {})}
            />
          ) : null}
          {/* Destek (#387): yazılım sağlayıcısının ClickFix widget'ı tanımlıysa. */}
          {providerWidgetId ? (
            <Satir
              ilk={!helpUrl}
              sol={<Ikon ad="eposta" renk={c.text2} />}
              baslik="Destek"
              alt="Yazılım sağlayıcınıza talep açın"
              sag={<Ikon ad="ileri" renk={c.text3} />}
              onPress={() => router.push('/destek')}
            />
          ) : null}
          {offices.length > 1 ? (
            <Satir
              ilk={!helpUrl && !providerWidgetId}
              sol={<Ikon ad="mukellef" renk={c.text2} />}
              baslik="Ofis değiştir"
              alt={officeName}
              sag={<Ikon ad="ileri" renk={c.text3} />}
              onPress={switchOffice}
            />
          ) : null}
        </Kart>
      ) : null}

      <Button testID="sign-out" title="Çıkış yap" variant="secondary" onPress={signOut} />
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  body: { padding: 16, gap: 12 },
  who: { flexDirection: 'row', alignItems: 'center', gap: 12 },
  av: { width: 44, height: 44, borderRadius: 12, alignItems: 'center', justifyContent: 'center' },
  avText: { fontFamily: 'Inter_700Bold', fontSize: 15 },
});
