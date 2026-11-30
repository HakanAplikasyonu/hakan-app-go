import { BosDurum, KristalYukleyici } from '@hakan/mobile-core/hakan';
import { Ikon } from '@hakan/mobile-core/ui/ikon';
import { Kart, metin, Satir } from '@hakan/mobile-core/ui/parcalar';
import { useTheme } from '@hakan/mobile-core/ui/theme';
import * as DocumentPicker from 'expo-document-picker';
import * as ImagePicker from 'expo-image-picker';
import { useState } from 'react';
import { RefreshControl, ScrollView, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { Button, Notice } from '@/components/ui';
import { useBankAccounts, useSendStatement, type PickedFile } from '@/features/statements/api';
import { AZAMI_BAYT, DOSYA_TURLERI, hataMetni, hesapAlti, sonucMetni } from '@/features/statements/ekstre';

/**
 * Ekstre gönder (#780): mükellef banka ekstresini WhatsApp yerine buradan
 * gönderir. Hesabı seçer, bankadan indirdiği PDF / Excel dosyasını ya da
 * ekstrenin fotoğrafını ekler. Okunabilen dosyanın hareketleri hemen ofise
 * aktarılır; okunamayan dosya ofisin görev listesine düşer, müşavir aktarır.
 */
export default function EkstreGonderScreen() {
  const { colors: c } = useTheme();
  const accounts = useBankAccounts();
  const send = useSendStatement();
  const [box, setBox] = useState<string | null>(null);
  const [file, setFile] = useState<PickedFile | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [denied, setDenied] = useState(false);

  // Tek hesap varsa seçili gelir.
  const selected = box ?? (accounts.items.length === 1 ? accounts.items[0].uuid : null);

  function choose(f: PickedFile, size?: number | null) {
    setMessage(null);
    if (size && size > AZAMI_BAYT) {
      setError("Dosya 20 MB'tan büyük. Daha kısa bir dönemin ekstresini gönderin.");
      return;
    }
    setError(null);
    setFile(f);
  }

  async function pickFile() {
    const res = await DocumentPicker.getDocumentAsync({ type: DOSYA_TURLERI, copyToCacheDirectory: true });
    const a = res.canceled ? undefined : res.assets[0];
    if (a) choose({ uri: a.uri, name: a.name || 'ekstre.pdf', mimeType: a.mimeType ?? 'application/octet-stream' }, a.size);
  }

  async function shoot() {
    const perm = await ImagePicker.requestCameraPermissionsAsync();
    if (!perm.granted) {
      setDenied(true);
      return;
    }
    const res = await ImagePicker.launchCameraAsync({ mediaTypes: ['images'], quality: 0.8 });
    const a = res.canceled ? undefined : res.assets[0];
    if (a) {
      const mimeType = a.mimeType ?? 'image/jpeg';
      choose({ uri: a.uri, name: a.fileName ?? `ekstre.${mimeType.split('/')[1] ?? 'jpg'}`, mimeType }, a.fileSize);
    }
  }

  function submit() {
    if (!file) return;
    setError(null);
    setMessage(null);
    send.mutate(
      { file, cashBox: selected },
      {
        onSuccess: (res) => {
          setFile(null);
          setMessage(sonucMetni(res));
        },
        onError: (err) => setError(hataMetni(err)),
      },
    );
  }

  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: c.bg }} edges={['left', 'right', 'bottom']}>
      <ScrollView
        testID="statement-screen"
        contentContainerStyle={{ padding: 16, gap: 12, maxWidth: 720, width: '100%', alignSelf: 'center' }}
        refreshControl={
          <RefreshControl refreshing={accounts.isRefetching} onRefresh={() => void accounts.refetch()} tintColor={c.brandText} />
        }>
        <Text style={[metin.sm, { color: c.text2 }]}>
          Bankanızın internet şubesinden ya da uygulamasından indirdiğiniz ekstreyi (PDF ya da Excel) buradan gönderin. Hareketler
          ofisinize hemen aktarılır; WhatsApp&apos;tan ayrıca göndermeniz gerekmez.
        </Text>

        {accounts.isLoading ? (
          <View style={{ alignItems: 'center', paddingVertical: 32 }}>
            <KristalYukleyici etiket="Banka hesapları yükleniyor" />
          </View>
        ) : accounts.isError ? (
          <BosDurum
            baslik="Banka hesapları şu an alınamadı"
            aciklama="Şirketinizin bağlı bir ofisi olmayabilir ya da bağlantı yok. Aşağı çekerek yeniden deneyin."
          />
        ) : (
          <>
            <Kart testID="statement-accounts">
              <Text accessibilityRole="header" style={[metin.govde, { fontFamily: 'Inter_700Bold', color: c.text, padding: 14 }]}>
                Hangi hesabın ekstresi?
              </Text>
              {accounts.items.length === 0 ? (
                <Text style={[metin.sm, { color: c.text2, paddingHorizontal: 14, paddingBottom: 14 }]}>
                  Ofisiniz henüz banka hesabı tanımlamamış. Yine de gönderebilirsiniz; dosyada hesap numarası yazıyorsa hesap
                  otomatik bulunur, yoksa müşaviriniz eşleştirir.
                </Text>
              ) : (
                accounts.items.map((h, i) => (
                  <Satir
                    key={h.uuid}
                    testID="statement-account"
                    ilk={i === 0}
                    vurgulu={h.uuid === selected}
                    baslik={h.name}
                    alt={hesapAlti(h)}
                    sag={h.uuid === selected ? <Ikon ad="onayla" renk={c.brandText} /> : null}
                    accessibilityLabel={`${h.name}, ${hesapAlti(h)}${h.uuid === selected ? ', seçili' : ''}`}
                    onPress={() => setBox(h.uuid)}
                  />
                ))
              )}
            </Kart>

            <Kart style={{ padding: 14, gap: 10 }}>
              <Text accessibilityRole="header" style={[metin.govde, { fontFamily: 'Inter_700Bold', color: c.text }]}>
                Ekstre dosyası
              </Text>
              <View style={{ flexDirection: 'row', gap: 8 }}>
                <View style={{ flex: 1 }}>
                  <Button testID="statement-file" title="PDF / Excel seç" variant="secondary" onPress={() => void pickFile()} />
                </View>
                <View style={{ flex: 1 }}>
                  <Button testID="statement-camera" title="Fotoğraf çek" variant="secondary" onPress={() => void shoot()} />
                </View>
              </View>
              {denied ? (
                <Notice tone="info">Kamera izni verilmedi. Telefon ayarlarından izin verebilir ya da dosya seçebilirsiniz.</Notice>
              ) : null}
              {file ? (
                <Satir
                  testID="statement-picked"
                  ilk
                  sol={<Ikon ad={file.mimeType.startsWith('image/') ? 'fisCek' : 'klasor'} renk={c.text2} />}
                  baslik={file.name}
                  alt="Gönderilmeye hazır"
                />
              ) : null}
              {accounts.items.length > 1 && !selected ? (
                <Text style={[metin.xs, { color: c.text3 }]}>Önce yukarıdan hesabı seçin.</Text>
              ) : null}
              {error ? <Notice>{error}</Notice> : null}
              {message ? (
                <View testID="statement-result">
                  <Notice tone="info">{message}</Notice>
                </View>
              ) : null}
              <Button
                testID="statement-send"
                title="Ekstreyi gönder"
                disabled={!file || (accounts.items.length > 1 && !selected)}
                loading={send.isPending}
                onPress={submit}
              />
            </Kart>
          </>
        )}
      </ScrollView>
    </SafeAreaView>
  );
}
