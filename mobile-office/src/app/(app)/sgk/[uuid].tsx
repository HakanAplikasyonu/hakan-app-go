import { Image } from 'expo-image';
import { Stack, useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { ActivityIndicator, View } from 'react-native';

import { Button, Card, Chip, Field, Notice, Screen, Text } from '@/components/ui';
import { errorMessage, isApiError } from '@/core/api/envelope';
import { useOrganization } from '@/core/auth/auth-provider';
import { useColors } from '@/core/theme';
import { previewFile } from '@/features/files/open';
import { sgkDocumentFile, useAnswerCaptcha, useSgkCaptcha, useSgkTask } from '@/features/sgk/api';
import { cleanCode, countdownLabel, isFinished, secondsLeft, statusChip, statusText, statusTone, workplaceLabel } from '@/features/sgk/format';

/**
 * SGK e-Borcu Yoktur görevi (sözleşme 1.7): durum, güvenlik kodu ve belge.
 * Yardımcı kod resmini yükleyince burada görünür; kullanıcı kodu yazar,
 * sunucu yardımcıya iletir. Kod otomatik çözülmez. Yanlış kodda yeni resim
 * gelir; 5 dakikada yazılmazsa görevin süresi dolar.
 */
export default function SgkTaskScreen() {
  const { uuid, engagement: engParam } = useLocalSearchParams<{ uuid: string; engagement?: string }>();
  const org = useOrganization();
  const c = useColors();
  const task = useSgkTask(uuid);
  const t = task.data;
  const cap = t?.sgk?.captcha ?? null;
  const waiting = !!t && t.status === 'waiting_user' && !!cap && !cap.answered;
  const image = useSgkCaptcha(uuid, waiting ? cap?.uuid : undefined);
  const answer = useAnswerCaptcha(uuid);
  // The typed code belongs to one image: a new image (wrong code) starts empty.
  const [entry, setEntry] = useState({ captcha: '', code: '', error: null as string | null });
  const mine = entry.captcha === (cap?.uuid ?? '');
  const code = mine ? entry.code : '';
  const codeError = mine ? entry.error : null;
  const setCode = (v: string) => setEntry({ captcha: cap?.uuid ?? '', code: v, error: null });
  const setCodeError = (e: string | null) => setEntry({ captcha: cap?.uuid ?? '', code, error: e });
  const [opening, setOpening] = useState(false);
  const [openError, setOpenError] = useState<string | null>(null);
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (!waiting) return;
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [waiting]);

  const engagement = engParam ?? t?.engagement_uuid ?? '';
  const left = secondsLeft(image.data?.expires_at ?? cap?.expires_at, now);
  const doc = t?.sgk?.document ?? null;

  const send = () => {
    const v = cleanCode(code);
    if (!v.valid) {
      setCodeError('Resimdeki kodu yazın (3–12 harf ya da rakam).');
      return;
    }
    if (!cap) return;
    setCodeError(null);
    answer.mutate({ captcha: cap.uuid, code: v.code });
  };

  const open = async () => {
    if (!doc || !engagement) return;
    setOpening(true);
    setOpenError(null);
    try {
      await previewFile(org, sgkDocumentFile(engagement, doc));
    } catch (e) {
      setOpenError(errorMessage(e));
    } finally {
      setOpening(false);
    }
  };

  return (
    <Screen>
      <Stack.Screen options={{ title: 'SGK borcu yoktur' }} />
      {task.isLoading ? <ActivityIndicator color={c.brand} /> : null}
      {task.error ? <Notice>{errorMessage(task.error)}</Notice> : null}
      {t ? (
        <Card>
          <View style={{ gap: 4 }}>
            <Text variant="heading" numberOfLines={3}>
              {t.taxpayer.title}
            </Text>
            {t.sgk ? <Text tone="muted">{workplaceLabel(t.sgk)}</Text> : null}
          </View>
          <View style={{ flexDirection: 'row' }}>
            <Chip tone={statusTone(t)} label={statusChip(t)} />
          </View>
          <Text testID="sgk-status">{statusText(t)}</Text>
          {!isFinished(t.status) && !waiting ? <ActivityIndicator color={c.brand} /> : null}
        </Card>
      ) : null}

      {waiting ? (
        <Card>
          <Text variant="heading">Güvenlik kodu</Text>
          <Text variant="caption" tone="muted">
            SGK giriş sayfasındaki resmi görüyorsunuz. Resimdeki kodu yazıp gönderin; yardımcı girişi tamamlar.
            {cap && cap.attempt > 1 ? ' Önceki kod kabul edilmedi; bu yeni resim.' : ''}
          </Text>
          {image.isLoading ? <ActivityIndicator color={c.brand} /> : null}
          {image.error ? (
            <Notice>{isApiError(image.error) && image.error.code === 'CAPTCHA_EXPIRED' ? 'Kodun süresi doldu; görev bitti. Yeniden isteyin.' : errorMessage(image.error)}</Notice>
          ) : null}
          {image.data ? (
            <Image
              testID="sgk-captcha-image"
              accessibilityLabel="SGK güvenlik kodu resmi"
              source={{ uri: `data:${image.data.content_type};base64,${image.data.image_base64}` }}
              contentFit="contain"
              style={{ width: '100%', height: 90, backgroundColor: '#fff', borderRadius: 8 }}
            />
          ) : null}
          <Text variant="caption" tone="muted">
            Kalan süre: {countdownLabel(left)}
          </Text>
          <Field
            testID="sgk-captcha-code"
            label="Kod"
            value={code}
            onChangeText={setCode}
            autoCapitalize="none"
            autoCorrect={false}
            autoComplete="off"
            maxLength={20}
            error={codeError}
            onSubmitEditing={send}
            returnKeyType="send"
          />
          <Button testID="sgk-captcha-send" title="Gönder" loading={answer.isPending} disabled={left === 0} onPress={send} />
          {answer.error ? <Notice>{errorMessage(answer.error)}</Notice> : null}
        </Card>
      ) : null}

      {doc ? (
        <Card>
          <Text variant="heading">{doc.title}</Text>
          <Text variant="caption" tone="muted">
            Mükellef arşivine (SGK) kaydedildi.
          </Text>
          <Button testID="sgk-open-document" title="Belgeyi aç" loading={opening} onPress={() => void open()} />
          {openError ? <Notice>{openError}</Notice> : null}
        </Card>
      ) : null}
    </Screen>
  );
}
