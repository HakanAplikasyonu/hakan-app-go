import { useState } from 'react';
import { KeyboardAvoidingView, Modal, Platform, Pressable, ScrollView, StyleSheet, View } from 'react-native';

import { Button, Field, Notice, Text } from '@/components/ui';
import { errorMessage } from '@/core/api/envelope';
import { useColors } from '@/core/theme';

import { useApproveLegislation, type LegislationItem } from './api';
import { approveBody, defaultNote, issueDateLabel, MAX_NOTE, MAX_TITLE } from './format';

type Props = {
  /** Onaylanacak madde; null: kapalı. */
  item: LegislationItem | null;
  onClose: () => void;
  /** Onaydan sonra telefonun paylaş menüsü (WhatsApp…). */
  onShare: (post: string) => void;
};

/**
 * "Onayla ve paylaş" (#1167, mobil): ofisin başlığı ve notu; onaydan sonra
 * aynı pencerede Paylaş düğmesi telefonun paylaş menüsünü açar.
 */
export function ApproveSheet(props: Props) {
  // Her madde için alanlar sıfırdan başlasın.
  return <Sheet key={props.item?.uuid ?? 'closed'} {...props} />;
}

function Sheet({ item, onClose, onShare }: Props) {
  const c = useColors();
  const approve = useApproveLegislation();
  const [title, setTitle] = useState(item ? item.title.slice(0, MAX_TITLE) : '');
  const [note, setNote] = useState(item ? defaultNote(item) : '');
  const [tried, setTried] = useState(false);
  const [post, setPost] = useState<string | null>(null);
  const result = approveBody(title, note);
  const error = tried && 'error' in result ? result.error : null;

  const submit = () => {
    setTried(true);
    if (!item || !('body' in result)) return;
    approve.mutate({ item: item.uuid, body: result.body }, { onSuccess: (ref) => setPost(ref.uuid) });
  };

  return (
    <Modal visible={!!item} transparent animationType="slide" onRequestClose={onClose}>
      <KeyboardAvoidingView style={{ flex: 1 }} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
        <Pressable style={[styles.backdrop, { backgroundColor: c.text }]} onPress={onClose} accessibilityLabel="Kapat" />
        <View style={[styles.sheet, { backgroundColor: c.background, borderColor: c.border }]}>
          {post ? (
            <View testID="legislation-approved" style={{ gap: 12 }}>
              <Text variant="heading" accessibilityRole="header">
                Onaylandı
              </Text>
              <Text tone="muted">{"Müşterilerinize gönderin: paylaş menüsünden WhatsApp'ı seçin."}</Text>
              <Button testID="legislation-share-now" title="Paylaş" onPress={() => onShare(post)} />
              <Button testID="legislation-approved-close" title="Kapat" variant="ghost" onPress={onClose} />
            </View>
          ) : (
            <ScrollView contentContainerStyle={{ gap: 12 }} keyboardShouldPersistTaps="handled">
              <Text variant="heading" accessibilityRole="header">
                Onayla ve paylaş
              </Text>
              <Text tone="muted">
                {item ? `${issueDateLabel(item.issue_date)} Resmî Gazete. Başlığı ve notu müşterileriniz görür.` : ''}
              </Text>
              <Field
                testID="legislation-approve-title"
                label="Başlık"
                value={title}
                onChangeText={setTitle}
                maxLength={MAX_TITLE}
                multiline
                error={error && !title.trim() ? error : null}
              />
              <Field
                testID="legislation-approve-note"
                label="Not"
                value={note}
                onChangeText={setNote}
                maxLength={MAX_NOTE}
                multiline
                style={{ minHeight: 110, textAlignVertical: 'top', paddingVertical: 10 }}
                error={error && title.trim() ? error : null}
              />
              {approve.error ? <Notice>{errorMessage(approve.error)}</Notice> : null}
              <Button
                testID="legislation-approve-confirm"
                title="Onayla"
                onPress={submit}
                disabled={approve.isPending}
                loading={approve.isPending}
              />
              <Button title="Vazgeç" variant="ghost" onPress={onClose} />
            </ScrollView>
          )}
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );
}

const styles = StyleSheet.create({
  backdrop: { flex: 1, opacity: 0.35 },
  sheet: { maxHeight: '85%', padding: 20, borderTopLeftRadius: 20, borderTopRightRadius: 20, borderWidth: StyleSheet.hairlineWidth },
});
