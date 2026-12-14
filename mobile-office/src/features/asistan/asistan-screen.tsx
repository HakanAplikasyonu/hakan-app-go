import { KristalYukleyici, HataDurumu } from '@hakan/mobile-core/hakan';
import { Ikon, type IkonAdi } from '@hakan/mobile-core/ui/ikon';
import { EkranBasligi, IlerlemeCubugu, metin } from '@hakan/mobile-core/ui/parcalar';
import { tokens, useTheme } from '@hakan/mobile-core/ui/theme';
import * as ImagePicker from 'expo-image-picker';
import { HeaderHeightContext } from 'expo-router/build/react-navigation/elements/Header/HeaderHeightContext';
import { use, useCallback, useRef, useState } from 'react';
import { Alert, FlatList, KeyboardAvoidingView, Platform, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { Button } from '@/components/ui';

import { AnswerCard, FileCardView, Secim, UploadRow } from './cards';
import { contextLabel, duplicateCount, isBatchSummary, pickedFile, type ChatContext, type ChatEntry, type PickedFile } from './chat';
import { useAsistanChat, type AsistanChat } from './use-asistan-chat';

const f = tokens.font;

/** Sohbette en çok bu kadar fotoğraf bir kerede seçilir. */
const LIBRARY_LIMIT = 20;

/**
 * HAKAN Asistan (#1167, mobil): ofisin tek sohbeti. Mükelleften gelen
 * dosyalar (kamera, galeri, belge) buraya bırakılır; her biri doğru
 * mükellefin doğru ayına gider ya da tek kısa soru sorulur. Yazılan sorular
 * ofisin verisinden yanıtlanır; yazan işler onay kartıyla bekler.
 *
 * `ctx`: sohbet bir mükellef / ay ekranından açıldıysa o mükellef ve ay
 * (yüklemeler ve sorular bu bağlamla gider).
 */
export function AsistanScreen({ ctx, showTitle }: { ctx: ChatContext; showTitle: boolean }) {
  const { colors: c } = useTheme();
  // Yığın başlığı varsa klavye bu yükseklik kadar kaydırılır.
  const headerHeight = use(HeaderHeightContext) ?? 0;
  const chat = useAsistanChat(ctx);
  const [text, setText] = useState('');
  const [attachOpen, setAttachOpen] = useState(false);
  const [shots, setShots] = useState<PickedFile[]>([]);
  const [notice, setNotice] = useState<string | null>(null);
  const list = useRef<FlatList<ChatEntry>>(null);

  const busy = chat.sending !== null;
  const empty = chat.loaded && chat.entries.length === 0 && !busy;
  const lastEntry = chat.entries[chat.entries.length - 1];
  const lastSuggestions =
    !busy && lastEntry?.type === 'message' && lastEntry.message.role === 'assistant' ? lastEntry.message.suggestions : [];

  const submit = useCallback(async () => {
    const t = text.trim();
    if (!t) return;
    setText('');
    const ok = await chat.send(t);
    if (!ok) setText(t);
  }, [text, chat]);

  const ask = useCallback((t: string) => void chat.send(t), [chat]);

  async function shoot() {
    setAttachOpen(false);
    const perm = await ImagePicker.requestCameraPermissionsAsync();
    if (!perm.granted) {
      setNotice('Kamera izni yok. Ayarlar → Hakan Ofis → Kamera iznini açın ya da galeriden seçin.');
      return;
    }
    setNotice(null);
    const res = await ImagePicker.launchCameraAsync({ mediaTypes: ['images'], quality: 0.7 });
    if (res.canceled || !res.assets[0]) return;
    const a = res.assets[0];
    setShots((s) => [...s, pickedFile(a, `foto-${Date.now().toString(36)}-${s.length + 1}`)]);
  }

  async function library() {
    setAttachOpen(false);
    const res = await ImagePicker.launchImageLibraryAsync({
      mediaTypes: ['images'],
      allowsMultipleSelection: true,
      selectionLimit: LIBRARY_LIMIT,
      quality: 0.7,
    });
    if (res.canceled || !res.assets.length) return;
    void chat.uploadFiles(res.assets.map((a, i) => pickedFile(a, `galeri-${Date.now().toString(36)}-${i + 1}`)));
  }

  async function documents() {
    setAttachOpen(false);
    // Belge seçici yeni bir yerel modül: eski derlemede yoksa sessizce düşmesin.
    let picker: typeof import('expo-document-picker');
    try {
      picker = await import('expo-document-picker');
    } catch {
      setNotice('Belge seçmek için uygulamayı güncelleyin. Şimdilik fotoğraf gönderebilirsiniz.');
      return;
    }
    const res = await picker.getDocumentAsync({ type: '*/*', multiple: true, copyToCacheDirectory: true });
    if (res.canceled || !res.assets?.length) return;
    void chat.uploadFiles(res.assets.map((a, i) => pickedFile(a, `belge-${i + 1}`)));
  }

  function sendShots() {
    const files = shots;
    setShots([]);
    void chat.uploadFiles(files);
  }

  function newChat() {
    Alert.alert('Yeni sohbet', 'Bu sohbet arşivlenir; yüklenen dosyalar yerinde kalır.', [
      { text: 'Vazgeç', style: 'cancel' },
      { text: 'Yeni sohbet', onPress: () => void chat.reset() },
    ]);
  }

  const header = (
    <View style={{ gap: 6 }}>
      {showTitle ? (
        <EkranBasligi
          baslik="HAKAN Asistan"
          sag={<IconButton ad="duzelt" label="Yeni sohbet" testID="asistan-new-chat" onPress={newChat} />}
        />
      ) : null}
      <View style={[styles.contextRow, { paddingTop: showTitle ? 0 : 10 }]}>
        <View
          testID="asistan-context"
          accessible
          accessibilityLabel={`Sohbetin bağlamı: ${contextLabel(ctx)}`}
          style={[styles.contextChip, { backgroundColor: ctx.engagementUuid ? c.brandTint : c.surface3 }]}>
          <Ikon ad={ctx.engagementUuid ? 'mukellef' : 'pano'} boyut={16} renk={ctx.engagementUuid ? c.brandText : c.text2} />
          <Text style={[metin.xs, { color: ctx.engagementUuid ? c.brandText : c.text2, fontFamily: f.sansSemi }]} numberOfLines={1}>
            {contextLabel(ctx)}
          </Text>
        </View>
        {!showTitle ? <IconButton ad="duzelt" label="Yeni sohbet" testID="asistan-new-chat" onPress={newChat} /> : null}
      </View>
      {chat.loaded && !chat.ai ? (
        <Text style={[metin.xs, { color: c.text3, paddingHorizontal: 20 }]}>Yapay zekâ anahtarı yok: kurallarla yanıtlıyorum.</Text>
      ) : null}
    </View>
  );

  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: c.bg }} edges={showTitle ? ['top', 'left', 'right'] : ['left', 'right', 'bottom']}>
      <KeyboardAvoidingView style={{ flex: 1 }} behavior={Platform.OS === 'ios' ? 'padding' : undefined} keyboardVerticalOffset={headerHeight}>
        {header}
        {chat.loadError ? (
          <View style={{ flex: 1, padding: 20 }}>
            <HataDurumu
              baslik="Sohbet açılamadı"
              aciklama="Bağlantınızı kontrol edip tekrar deneyin."
              eylem={<Button title="Tekrar dene" testID="load-retry" onPress={chat.retryLoad} />}
            />
          </View>
        ) : !chat.loaded ? (
          <View style={styles.center}>
            <KristalYukleyici etiket="Sohbet yükleniyor" />
          </View>
        ) : (
          <FlatList
            ref={list}
            testID="asistan-log"
            accessibilityLabel="Asistan sohbeti"
            data={chat.entries}
            keyExtractor={(e) => (e.type === 'message' ? e.message.uuid : e.upload.id)}
            contentContainerStyle={styles.log}
            keyboardShouldPersistTaps="handled"
            onContentSizeChange={() => list.current?.scrollToEnd({ animated: true })}
            ListEmptyComponent={empty ? <Empty starters={chat.starters} onAsk={ask} /> : undefined}
            renderItem={({ item }) => <EntryView entry={item} chat={chat} onAsk={ask} />}
            ListFooterComponent={
              <View style={{ gap: 10 }}>
                {chat.sending ? (
                  <>
                    <Bubble role="user" text={chat.sending} />
                    <View accessibilityLiveRegion="polite" accessibilityLabel="Düşünüyorum" style={styles.thinking}>
                      <KristalYukleyici boyut={20} etiket="Düşünüyorum…" gecikme={0} />
                      <Text style={[metin.sm, { color: c.text3 }]}>Düşünüyorum…</Text>
                    </View>
                  </>
                ) : null}
                {lastSuggestions.length ? (
                  <View accessibilityLabel="Önerilen sorular" style={styles.wrap}>
                    {lastSuggestions.map((s) => (
                      <Secim key={s} testID="asistan-suggestion" label={s} onPress={() => ask(s)} />
                    ))}
                  </View>
                ) : null}
              </View>
            }
          />
        )}

        {chat.progress ? (
          <View style={styles.progress}>
            <IlerlemeCubugu oran={chat.progress.done / Math.max(1, chat.progress.total)} etiket={`${chat.progress.done}/${chat.progress.total} dosya yerleştirildi`} />
            <Text style={[metin.xs, { color: c.text3 }]}>
              {chat.progress.done}/{chat.progress.total} dosya yerleştirildi
            </Text>
          </View>
        ) : null}

        {chat.error || notice ? (
          <Pressable
            accessibilityRole="alert"
            accessibilityHint="Kapatmak için dokunun"
            onPress={() => {
              chat.clearError();
              setNotice(null);
            }}
            style={[styles.notice, { borderColor: chat.error ? c.danger : c.brand, backgroundColor: c.surface }]}>
            <Text testID="asistan-error" style={[metin.sm, { color: chat.error ? c.danger : c.brandText }]}>
              {chat.error ?? notice}
            </Text>
          </Pressable>
        ) : null}

        {shots.length ? (
          <View testID="asistan-shots" style={[styles.tray, { borderColor: c.line, backgroundColor: c.surface }]}>
            <Text style={[metin.sm, { color: c.text, fontFamily: f.sansSemi }]}>{shots.length} fotoğraf hazır</Text>
            <Text style={[metin.xs, { color: c.text3 }]} numberOfLines={2}>
              {shots.map((s) => s.name).join(', ')}
            </Text>
            <View style={styles.wrap}>
              <Secim tone="primary" testID="asistan-shots-send" label={`Gönder (${shots.length})`} onPress={sendShots} />
              <Secim testID="asistan-shots-more" label="Bir fotoğraf daha" onPress={() => void shoot()} />
              <Secim tone="ghost" label="Vazgeç" onPress={() => setShots([])} />
            </View>
          </View>
        ) : null}

        {attachOpen ? (
          <View style={[styles.attach, { borderColor: c.line, backgroundColor: c.surface }]} accessibilityLabel="Dosya ekle">
            <AttachButton ad="fisCek" label="Fotoğraf çek" testID="asistan-camera" onPress={() => void shoot()} />
            <AttachButton ad="klasor" label="Galeriden seç" testID="asistan-library" onPress={() => void library()} />
            <AttachButton ad="yukle" label="Belge seç" hint="PDF, XML, ZIP, Excel" testID="asistan-documents" onPress={() => void documents()} />
          </View>
        ) : null}

        <Composer
          text={text}
          setText={setText}
          busy={busy}
          attachOpen={attachOpen}
          toggleAttach={() => setAttachOpen((v) => !v)}
          onSubmit={() => void submit()}
        />
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}

function Composer({
  text,
  setText,
  busy,
  attachOpen,
  toggleAttach,
  onSubmit,
}: {
  text: string;
  setText: (t: string) => void;
  busy: boolean;
  attachOpen: boolean;
  toggleAttach: () => void;
  onSubmit: () => void;
}) {
  const { colors: c } = useTheme();
  const can = !!text.trim() && !busy;
  return (
    <View style={[styles.composer, { borderTopColor: c.line, backgroundColor: c.surface }]}>
      <Pressable
        testID="asistan-attach"
        accessibilityRole="button"
        accessibilityLabel="Dosya ekle"
        accessibilityState={{ expanded: attachOpen }}
        onPress={toggleAttach}
        style={({ pressed }) => [styles.round, { backgroundColor: attachOpen ? c.brandTint : c.surface3, opacity: pressed ? 0.7 : 1 }]}>
        <Ikon ad={attachOpen ? 'kapat' : 'yukle'} boyut={22} renk={attachOpen ? c.brandText : c.text} />
      </Pressable>
      <TextInput
        testID="asistan-input"
        value={text}
        onChangeText={setText}
        placeholder="Sorun ya da dosya ekleyin…"
        accessibilityLabel="Asistana mesaj"
        placeholderTextColor={c.text3}
        multiline
        maxLength={2000}
        style={[styles.input, { color: c.text, backgroundColor: c.surface2, borderColor: c.line }]}
      />
      <Pressable
        testID="asistan-send"
        accessibilityRole="button"
        accessibilityLabel="Gönder"
        accessibilityState={{ disabled: !can, busy }}
        disabled={!can}
        onPress={onSubmit}
        style={({ pressed }) => [styles.round, { backgroundColor: can ? c.brand : c.surface3, opacity: pressed ? 0.8 : 1 }]}>
        <Ikon ad="ileri" boyut={22} renk={can ? c.onBrand : c.text3} />
      </Pressable>
    </View>
  );
}

function IconButton({ ad, label, onPress, testID }: { ad: IkonAdi; label: string; onPress: () => void; testID?: string }) {
  const { colors: c } = useTheme();
  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={label}
      onPress={onPress}
      hitSlop={6}
      style={({ pressed }) => [styles.round, { backgroundColor: c.surface3, opacity: pressed ? 0.7 : 1 }]}>
      <Ikon ad={ad} boyut={18} renk={c.text} />
    </Pressable>
  );
}

function AttachButton({ ad, label, hint, onPress, testID }: { ad: IkonAdi; label: string; hint?: string; onPress: () => void; testID: string }) {
  const { colors: c } = useTheme();
  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={hint ? `${label}, ${hint}` : label}
      onPress={onPress}
      style={({ pressed }) => [styles.attachBtn, { backgroundColor: pressed ? c.surface2 : 'transparent' }]}>
      <View style={[styles.round, { backgroundColor: c.brandTint }]}>
        <Ikon ad={ad} boyut={22} renk={c.brandText} />
      </View>
      <Text style={[metin.xs, { color: c.text, fontFamily: f.sansSemi, textAlign: 'center' }]} numberOfLines={2}>
        {label}
      </Text>
    </Pressable>
  );
}

function Empty({ starters, onAsk }: { starters: string[]; onAsk: (t: string) => void }) {
  const { colors: c } = useTheme();
  return (
    <View testID="asistan-empty" style={{ gap: 10, paddingTop: 12 }}>
      <Text accessibilityRole="header" style={[metin.baslik2, { color: c.text }]}>
        Mükelleften gelen dosyaları buraya bırakın
      </Text>
      <Text style={[metin.sm, { color: c.text2 }]}>
        Z raporu, masraf fişi, banka ekstresi, e-Fatura, ZIP… Her birini tanır, doğru mükellefin doğru ayına kaydederim. Sorularınızı da yanıtlarım.
      </Text>
      {starters.length ? (
        <View accessibilityLabel="Önerilen sorular" style={[styles.wrap, { marginTop: 4 }]}>
          {starters.map((s) => (
            <Secim key={s} testID="asistan-starter" label={s} onPress={() => onAsk(s)} />
          ))}
        </View>
      ) : null}
    </View>
  );
}

function Bubble({ role, text, testID }: { role: 'user' | 'assistant'; text: string; testID?: string }) {
  const { colors: c } = useTheme();
  const user = role === 'user';
  return (
    <View
      testID={testID}
      accessible
      accessibilityLabel={`${user ? 'Siz' : 'Asistan'}: ${text}`}
      style={[
        styles.bubble,
        user ? { alignSelf: 'flex-end', backgroundColor: c.brand } : { alignSelf: 'flex-start', backgroundColor: c.surface, borderColor: c.line, borderWidth: 1 },
      ]}>
      <Text selectable style={[metin.govde, { color: user ? c.onBrand : c.text }]}>
        {text}
      </Text>
    </View>
  );
}

function EntryView({ entry, chat, onAsk }: { entry: ChatEntry; chat: AsistanChat; onAsk: (t: string) => void }) {
  const { colors: c } = useTheme();
  if (entry.type === 'upload') return <UploadRow upload={entry.upload} />;
  const m = entry.message;
  if (m.role === 'file' && m.file) {
    return <FileCardView card={m.file} onResolve={(body) => chat.resolve(m.uuid, body)} />;
  }
  if (m.role === 'user') return <Bubble role="user" text={m.text} />;
  if (isBatchSummary(m)) {
    const dup = duplicateCount(chat.entries, m.batch ?? '');
    return (
      <View testID="asistan-summary" accessible accessibilityLabel={m.text} style={[styles.summary, { backgroundColor: c.surface2, borderColor: c.line }]}>
        <Ikon ad="onayla" boyut={18} renk={c.ok} />
        <View style={{ flex: 1, gap: 4 }}>
          <Text style={[metin.sm, { color: c.text, fontFamily: f.sansSemi }]}>{m.text}</Text>
          {dup ? (
            <Text testID="asistan-duplicate" style={[metin.xs, { color: c.warn }]}>
              {dup === 1 ? 'Bir dosya zaten yüklenmişti; yeniden aktarılmadı.' : `${dup} dosya zaten yüklenmişti; yeniden aktarılmadı.`}
            </Text>
          ) : null}
        </View>
      </View>
    );
  }
  return (
    <View style={{ gap: 8 }}>
      {m.text ? <Bubble role="assistant" text={m.text} testID="asistan-reply" /> : null}
      {m.cards.map((card, i) => (
        <AnswerCard
          key={`${m.uuid}-${i}`}
          card={card}
          disabled={chat.sending !== null}
          onSend={onAsk}
          onDecide={(action, confirm) => chat.decide(m.uuid, action, confirm)}
        />
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  center: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  contextRow: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 20 },
  contextChip: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: 10, minHeight: 30, borderRadius: 999, flexShrink: 1 },
  log: { padding: 16, gap: 10, flexGrow: 1 },
  bubble: { maxWidth: '88%', borderRadius: 16, paddingHorizontal: 14, paddingVertical: 10 },
  thinking: { flexDirection: 'row', alignItems: 'center', gap: 8, paddingVertical: 4 },
  wrap: { flexDirection: 'row', flexWrap: 'wrap', gap: 8 },
  summary: { flexDirection: 'row', gap: 10, borderWidth: 1, borderRadius: tokens.radius.lg, padding: 12, alignItems: 'flex-start' },
  progress: { paddingHorizontal: 16, paddingBottom: 6, gap: 4 },
  notice: { marginHorizontal: 16, marginBottom: 8, borderWidth: 1, borderRadius: 12, padding: 10 },
  tray: { marginHorizontal: 16, marginBottom: 8, borderWidth: 1, borderRadius: tokens.radius.lg, padding: 12, gap: 8 },
  attach: { flexDirection: 'row', justifyContent: 'space-around', borderTopWidth: 1, paddingVertical: 10, paddingHorizontal: 8 },
  attachBtn: { flex: 1, alignItems: 'center', gap: 6, paddingVertical: 6, borderRadius: 12, minHeight: 44 },
  composer: { flexDirection: 'row', alignItems: 'flex-end', gap: 8, paddingHorizontal: 12, paddingVertical: 8, borderTopWidth: StyleSheet.hairlineWidth },
  round: { width: 44, height: 44, borderRadius: 22, alignItems: 'center', justifyContent: 'center' },
  input: { flex: 1, minHeight: 44, maxHeight: 140, borderWidth: 1, borderRadius: 22, paddingHorizontal: 14, paddingTop: 11, paddingBottom: 11, fontSize: 15, fontFamily: f.sans },
});
