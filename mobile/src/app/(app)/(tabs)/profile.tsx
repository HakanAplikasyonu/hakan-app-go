import { GorunumAyari, Kart } from '@hakan/mobile-core/ui/parcalar';
import { router } from 'expo-router';
import { useState } from 'react';
import { Linking, Pressable, StyleSheet, View } from 'react-native';

import { Button, Card, Field, Notice, Screen, Text } from '@/components/ui';
import { api } from '@/core/api/client';
import { errorMessage } from '@/core/api/envelope';
import { useAuth } from '@/core/auth/auth-provider';
import { useColors } from '@/core/theme';
import { env } from '@/core/config/env';
import { versionLabel } from '@/core/config/version';
import { contactRows } from '@/features/profile/contact';
import { useSupportChannel } from '@/features/support/use-support';

/**
 * Profil ve hesap (#202): gizlilik ve destek bağlantıları (yapılandırmadan),
 * çıkış ve uygulama içinden hesap silme (App Store 5.1.1(v)).
 *
 * Silme: /v1/auth/account/deactivate/request e-postaya kod gönderir, kod
 * /v1/auth/account/deactivate ile onaylanır. Hesap kapanır, oturumlar düşer;
 * muhasebe kayıtları müşavirde kalır (yasal saklama).
 */
export default function ProfileScreen() {
  const { me, signOut, taxpayers, taxpayer, switchTaxpayer } = useAuth();
  const [step, setStep] = useState<'idle' | 'code'>('idle');
  const [code, setCode] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // Destek (#387): ClickFix widget'ı tanımlıysa uygulama içi ekran, yoksa
  // yapılandırmadaki destek bağlantısı.
  const support = useSupportChannel();
  const hasSupport = !!support.widgetId || !!env.supportUrl;

  async function run(fn: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await fn();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  const requestCode = () =>
    run(async () => {
      await api.post('/v1/auth/account/deactivate/request', {});
      setStep('code');
    });

  const confirmDelete = () =>
    run(async () => {
      await api.post('/v1/auth/account/deactivate', { code: code.trim() });
      await signOut();
    });

  const open = (url: string) => {
    Linking.openURL(url).catch(() => setError('Bağlantı açılamadı.'));
  };

  return (
    <Screen style={{ maxWidth: 640, width: '100%', alignSelf: 'center' }}>
      <Text variant="title" accessibilityRole="header">
        Profil
      </Text>
      <Card>
        <Text variant="heading">
          {me?.user.name} {me?.user.surname}
        </Text>
        <Text tone="muted">{me?.user.email}</Text>
      </Card>

      {taxpayer ? (
        /* Şirketin iletişim bilgisi (#780): müşavirin kayıtlı tuttuğu telefon ve e-posta; yalnız görüntülenir. */
        <Card>
          <Text variant="heading">{taxpayer.taxpayer.title}</Text>
          <Text variant="caption" tone="muted">
            Müşavirinizde kayıtlı iletişim bilgileri
          </Text>
          {contactRows(taxpayer.contact).map((r) => (
            <View key={r.key} testID={`contact-${r.key}`} style={{ gap: 2 }}>
              <Text variant="caption" tone="muted">
                {r.label}
              </Text>
              <Text tone={r.set ? 'default' : 'muted'}>{r.value}</Text>
            </View>
          ))}
          <Text variant="caption" tone="muted">
            Değiştirmek için müşavirinize yazın.
          </Text>
        </Card>
      ) : null}

      {/* Mobil denetim (#1167): ortada duran düz yazı düğmeler yerine
          açıklamalı, oklu liste satırları (dokunma alanı ≥ 52 pt). */}
      <Card style={{ paddingVertical: 4, gap: 0 }}>
        <MenuRow testID="open-gonderdiklerim" title="Gönderdiklerim" subtitle="Fişleriniz ulaştı mı, onaylandı mı?" onPress={() => router.push('/gonderdiklerim')} />
        {/* Mesajlarım (#780): ofisten gelen SMS ve e-postalar, her üyeye açık. */}
        <MenuRow testID="open-messages" title="Mesajlarım" subtitle="Müşavirinizin gönderdiği SMS ve e-postalar" onPress={() => router.push('/mesajlar')} />
        {/* Araçlarım (Fiş yapay zekâ kontrolleri): akaryakıt fişindeki plaka bu listeyle karşılaştırılır. */}
        <MenuRow testID="open-vehicles" title="Araçlarım" subtitle="Akaryakıt fişlerindeki plakalar" onPress={() => router.push('/araclar')} last />
      </Card>

      {env.privacyUrl || env.helpUrl || hasSupport || taxpayer?.role === 'owner' ? (
        <Card style={{ paddingVertical: 4, gap: 0 }}>
          {taxpayer?.role === 'owner' ? (
            <MenuRow testID="open-documents" title="Belgelerim" subtitle="Vekâletname, sözleşmeler, vergi levhası" onPress={() => router.push('/belgelerim')} />
          ) : null}
          {taxpayer?.role === 'owner' ? (
            <MenuRow testID="open-payroll" title="Bordro belgeleri" subtitle="Bordro dökümü ve SGK tahakkukları" onPress={() => router.push('/payroll')} />
          ) : null}
          {/* Yardım (#522): mükellef kılavuzu, web yardım merkezinde. */}
          {env.helpUrl ? <MenuRow testID="open-help" title="Yardım" onPress={() => open(`${env.helpUrl}/mukellef`)} /> : null}
          {env.privacyUrl ? <MenuRow title="Gizlilik ve KVKK aydınlatma metni" onPress={() => open(env.privacyUrl)} /> : null}
          {support.widgetId ? (
            <MenuRow title="Destek" onPress={() => router.push('/destek')} />
          ) : env.supportUrl ? (
            <MenuRow title="Destek" onPress={() => open(env.supportUrl)} />
          ) : null}
        </Card>
      ) : null}

      <Kart style={{ padding: 16 }}>
        <GorunumAyari />
      </Kart>

      {taxpayers.length > 1 ? <Button title="Şirket değiştir" variant="secondary" onPress={switchTaxpayer} /> : null}
      <Button title="Çıkış yap" variant="secondary" onPress={signOut} />

      <Card>
        <Text variant="heading">Hesabı sil</Text>
        <Text tone="muted">
          Hesabınız kapatılır ve bütün cihazlarda oturumunuz sonlanır. Müşavirinize gönderdiğiniz belgeler ve muhasebe kayıtları yasal
          saklama süresi boyunca müşavirinizde kalır.
        </Text>
        {error ? <Notice>{error}</Notice> : null}
        {step === 'idle' ? (
          <Button title="Hesabımı sil" variant="secondary" onPress={requestCode} loading={busy} />
        ) : (
          <View style={{ gap: 12 }}>
            <Text>E-posta adresinize gönderilen 6 haneli kodu girin.</Text>
            <Field label="Onay kodu" value={code} onChangeText={setCode} keyboardType="number-pad" textContentType="oneTimeCode" maxLength={32} />
            <Button title="Hesabı kalıcı olarak kapat" onPress={confirmDelete} loading={busy} disabled={code.trim().length < 4} />
            <Button title="Vazgeç" variant="ghost" onPress={() => setStep('idle')} disabled={busy} />
          </View>
        )}
      </Card>
      <Text variant="caption" tone="muted" style={{ textAlign: 'center' }} testID="app-version">
        {versionLabel()}
      </Text>
    </Screen>
  );
}

/** Profil menüsünün satırı: başlık, kısa açıklama, ok; bütün satır dokunulur. */
function MenuRow({ title, subtitle, onPress, testID, last }: { title: string; subtitle?: string; onPress: () => void; testID?: string; last?: boolean }) {
  const c = useColors();
  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={subtitle ? `${title}. ${subtitle}` : title}
      onPress={onPress}
      style={({ pressed }) => [menu.row, { borderBottomColor: c.border, borderBottomWidth: last ? 0 : StyleSheet.hairlineWidth, opacity: pressed ? 0.7 : 1 }]}>
      <View style={{ flex: 1, gap: 2 }}>
        <Text style={{ fontWeight: '600' }}>{title}</Text>
        {subtitle ? (
          <Text variant="caption" tone="muted" numberOfLines={1}>
            {subtitle}
          </Text>
        ) : null}
      </View>
      <Text tone="muted" style={{ fontSize: 20 }} accessibilityElementsHidden importantForAccessibility="no">
        ›
      </Text>
    </Pressable>
  );
}

const menu = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', gap: 12, minHeight: 56, paddingVertical: 8 },
});
