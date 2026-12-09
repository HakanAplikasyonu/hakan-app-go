import { Alert } from 'react-native';

import { Button } from '@/components/ui';
import { errorMessage } from '@/core/api/envelope';

import { useRemindAll, useRemindTask } from './api';
import { remindAllText } from './channels';

/**
 * Bekleyen belge isteği için "Hatırlat": isteğin kendi kanallarından bir
 * hatırlatma gider; aynı isteğe 24 saatte bir kez.
 */
export function RemindButton({ engagement, task, title }: { engagement: string; task: string; title: string }) {
  const remind = useRemindTask(engagement, task);

  async function send() {
    try {
      await remind.mutateAsync();
      Alert.alert('Hatırlatma gönderildi', `"${title}" için mükellefe hatırlatma gitti.`);
    } catch (e) {
      Alert.alert('Hatırlatılamadı', errorMessage(e));
    }
  }

  return (
    <Button
      title="Hatırlat"
      variant="secondary"
      testID="task-remind"
      loading={remind.isPending}
      onPress={() =>
        Alert.alert('Hatırlatılsın mı?', title, [
          { text: 'Vazgeç', style: 'cancel' },
          { text: 'Hatırlat', onPress: () => void send() },
        ])
      }
    />
  );
}

/** Mükellefin bütün açık istekleri için tek mesajlık hatırlatma. */
export function RemindAllButton({ engagement }: { engagement: string }) {
  const remind = useRemindAll(engagement);

  async function send() {
    try {
      const r = await remind.mutateAsync();
      Alert.alert('Hatırlatma', remindAllText(r));
    } catch (e) {
      Alert.alert('Hatırlatılamadı', errorMessage(e));
    }
  }

  return (
    <Button
      title="Hepsini hatırlat"
      variant="secondary"
      testID="tasks-remind-all"
      loading={remind.isPending}
      onPress={() =>
        Alert.alert('Hepsi hatırlatılsın mı?', 'Açık isteklerin hepsi mükellefe tek mesajda hatırlatılır.', [
          { text: 'Vazgeç', style: 'cancel' },
          { text: 'Hatırlat', onPress: () => void send() },
        ])
      }
    />
  );
}
