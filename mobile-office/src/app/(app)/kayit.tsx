import { KristalYukleyici } from '@hakan/mobile-core/hakan';
import { tokens } from '@hakan/mobile-core/ui/theme';
import { Stack, useLocalSearchParams, useRouter } from 'expo-router';
import { useMemo, useState } from 'react';
import { ActivityIndicator, ScrollView, StyleSheet, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { LoadError } from '@/components/load-error';
import { Button, Card, Chip, Notice, Text } from '@/components/ui';
import { useAuth, useOrganization } from '@/core/auth/auth-provider';
import { useColors } from '@/core/theme';
import { AccountPicker } from '@/features/accounts/account-picker';
import { receiptImageSource } from '@/features/clients/api';
import { previewFile } from '@/features/files/open';
import { amountLabel, dateLabel } from '@/features/month/format';
import { useDraftCapture } from '@/features/month/api';
import { resultText, useMonthRecords, useRecordActions } from '@/features/records/api';
import { CodeLine, recordAmount, recordTitle, severityColor, warningLong } from '@/features/records/parts';
import {
  canApprove,
  canChangeCode,
  codePermission,
  isNew,
  kindLabel,
  reasonText,
  statusLabel,
  statusTone,
  type MonthRecord,
  type PreviewEntry,
} from '@/features/records/records';
import { ZoomableImage } from '@/features/records/zoomable-image';
import { periodLabel } from '@/features/warnings/format';

/**
 * Kaydın ayrıntısı (#1167; web'deki kayıt paneli ve çoklu kayıt
 * düzenleyicisinin mobil eşi): fiş / Z raporu fotoğrafı (iki parmakla
 * yakınlaştırma, döndürme), tutar ve tarih, hesap kodu, güveni ve
 * gerekçesi, fişin satırları ve KDV'si, uyarıların tam metni. Onayla,
 * hesap kodunu değiştir, incelemeye işaretle. Listeden açılan kayıtlar
 * arasında "Önceki / Sonraki" ile geçilir.
 */
export default function RecordScreen() {
  const params = useLocalSearchParams<{ engagement: string; period: string; key: string; keys?: string; title?: string }>();
  const { engagement, period, title } = params;
  const router = useRouter();
  const { can } = useAuth();
  const c = useColors();
  const q = useMonthRecords(engagement, period);
  const actions = useRecordActions(engagement, period);
  // Listenin o anki sırası: onaylanan kayıt süzgeçten çıksa da sayfalama bozulmaz.
  const [keys] = useState(() => (params.keys ? params.keys.split(',').filter(Boolean) : [params.key]));
  const [key, setKey] = useState(params.key);
  const [busy, setBusy] = useState<string | null>(null);
  const [message, setMessage] = useState<{ text: string; tone: 'info' | 'danger' } | null>(null);
  const [picking, setPicking] = useState(false);

  const r = q.records.find((x) => x.key === key);
  const index = keys.indexOf(key);
  const go = (i: number) => {
    setKey(keys[i]);
    setMessage(null);
  };

  const run = async (label: string, fn: () => Promise<{ done: number; failed: number; reason: string }>, verb: string, advance = false) => {
    setBusy(label);
    setMessage(null);
    try {
      const res = await fn();
      if (res.done && advance && index >= 0 && index < keys.length - 1) {
        go(index + 1);
        setMessage({ text: `Önceki kayıt ${verb}.`, tone: 'info' });
      } else {
        setMessage({ text: resultText(res, verb), tone: res.done ? 'info' : 'danger' });
      }
    } finally {
      setBusy(null);
    }
  };

  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: c.background }} edges={['left', 'right', 'bottom']}>
      <ScrollView contentContainerStyle={styles.scroll} keyboardShouldPersistTaps="handled">
      <Stack.Screen options={{ title: r ? kindLabel[r.kind] : 'Kayıt' }} />
      {keys.length > 1 ? (
        <View style={styles.pager}>
          <View style={{ flex: 1 }}>
            <Button testID="record-prev" title="‹ Önceki" variant="secondary" disabled={index <= 0} onPress={() => go(index - 1)} />
          </View>
          <Text testID="record-position" tone="muted" style={{ minWidth: 64, textAlign: 'center' }}>
            {index + 1} / {keys.length}
          </Text>
          <View style={{ flex: 1 }}>
            <Button testID="record-next" title="Sonraki ›" variant="secondary" disabled={index < 0 || index >= keys.length - 1} onPress={() => go(index + 1)} />
          </View>
        </View>
      ) : null}
      {message ? <Notice tone={message.tone}>{message.text}</Notice> : null}
      {q.isLoading && !r ? (
        <KristalYukleyici etiket="Kayıt yükleniyor" />
      ) : q.error && !r ? (
        <LoadError title="Kayıt alınamadı" error={q.error} retry={q.refetch} retrying={q.isRefetching} />
      ) : !r ? (
        <Notice tone="info">Bu kayıt artık bu ayda görünmüyor (reddedilmiş ya da başka aya taşınmış olabilir).</Notice>
      ) : (
        <RecordBody
          key={r.key}
          r={r}
          engagement={engagement}
          title={title}
          entry={q.entries.find((e) => e.uuid === r.draft?.uuid)}
          busy={busy}
          canCode={canChangeCode(r) && can(codePermission(r))}
          onCode={() => setPicking(true)}
          onInvoice={() => router.push({ pathname: '/belge/[uuid]', params: { uuid: r.uuid, engagement, kind: 'invoices', period, title: title ?? '' } })}
        />
      )}
      </ScrollView>
      {r ? (
        <ActionBar
          r={r}
          busy={busy}
          canFlag={can('tenant.warnings.write')}
          onApprove={() => void run('approve', () => actions.approve([r]), 'onaylandı', true)}
          onFlag={() => void run('flag', () => actions.flag([r], !r.flag), r.flag ? 'işaretten çıkarıldı' : 'incelemeye işaretlendi')}
        />
      ) : null}
      {r ? (
        <AccountPicker
          engagement={engagement}
          visible={picking}
          current={r.code || null}
          onClose={() => setPicking(false)}
          onPick={(a) => {
            setPicking(false);
            void run('code', () => actions.setCode([r], a.code, a.name), `kodu ${a.code} oldu`);
          }}
        />
      ) : null}
    </SafeAreaView>
  );
}

function RecordBody({
  r,
  engagement,
  title,
  entry,
  busy,
  canCode,
  onCode,
  onInvoice,
}: {
  r: MonthRecord;
  engagement: string;
  title?: string;
  entry: PreviewEntry | undefined;
  busy: string | null;
  canCode: boolean;
  onCode: () => void;
  onInvoice: () => void;
}) {
  const c = useColors();
  const reason = reasonText(r);

  return (
    <View style={{ gap: 16 }}>
      <View style={{ gap: 4 }}>
        {title ? (
          <Text variant="caption" tone="muted" numberOfLines={1}>
            {title}
          </Text>
        ) : null}
        <Text variant="heading" numberOfLines={3} testID="record-title">
          {recordTitle(r)}
        </Text>
        <View style={styles.chips}>
          <View testID={`record-detail-status-${r.status}`}>
            <Chip tone={statusTone[r.status]} label={statusLabel[r.status]} />
          </View>
          {isNew(r) ? <Chip tone="brand" label="Yeni" /> : null}
          {r.fromTaxpayer ? <Chip label="Mükelleften" /> : null}
          {r.flag ? <Chip tone="warning" label="İncelemeye işaretli" /> : null}
        </View>
      </View>

      <Photo r={r} engagement={engagement} />

      <Card>
        <Info label="Tutar" value={recordAmount(r)} strong />
        <Info label="Tarih" value={dateLabel(r.date)} />
        {r.number && r.kind !== 'z_report' ? <Info label={r.kind === 'bank' ? 'Hesap' : 'Belge no'} value={r.number} /> : null}
        {r.kind === 'z_report' && r.party ? <Info label="ÖKC no" value={r.party} /> : null}
        {r.description && r.description !== recordTitle(r) ? <Info label={r.kind === 'expense' ? 'Kategori' : 'Açıklama'} value={r.description} /> : null}
        {r.kind === 'purchase_invoice' || r.kind === 'sales_invoice' ? (
          <Button testID="record-invoice-detail" title="Faturanın kalemlerini aç" variant="ghost" onPress={onInvoice} />
        ) : null}
      </Card>

      <Card>
        <Text variant="caption" tone="muted" style={{ fontWeight: '600' }}>
          HESAP KODU
        </Text>
        <CodeLine r={r} />
        {reason ? (
          <Text variant="caption" tone="muted" testID="record-reason">
            Neden: {reason}
          </Text>
        ) : null}
        {canCode ? <Button testID="record-code-edit" title="Hesap kodunu değiştir" variant="secondary" loading={busy === 'code'} disabled={!!busy} onPress={onCode} /> : null}
      </Card>

      {r.warnings.length ? (
        <Card>
          <Text variant="caption" tone="muted" style={{ fontWeight: '600' }}>
            UYARILAR
          </Text>
          {r.warnings.map((w) => (
            <View key={w.key} style={styles.warn} testID="record-warning-item">
              <View style={[styles.dot, { backgroundColor: severityColor(c, w.severity) }]} />
              <Text style={{ flex: 1 }}>{warningLong(w)}</Text>
            </View>
          ))}
        </Card>
      ) : null}

      <Lines entry={entry} r={r} />

    </View>
  );
}

/** Kaydın eylemleri, ekranın altında hep el altında: İncelemeye işaretle, Onayla. */
function ActionBar({ r, busy, canFlag, onApprove, onFlag }: { r: MonthRecord; busy: string | null; canFlag: boolean; onApprove: () => void; onFlag: () => void }) {
  const c = useColors();
  const open = r.status !== 'approved' && r.status !== 'transferred';
  const approvable = canApprove(r);
  const why = !open ? null : r.warnings.some((w) => w.severity === 'blocker') ? 'Engelleyen uyarı var; önce onu giderin.' : !approvable ? 'Onay için önce hesap kodunu seçin.' : null;
  return (
    <View style={[styles.bar, { backgroundColor: c.surface, borderColor: c.border }]} testID="record-actions">
      {why ? (
        <Text variant="caption" tone="muted" style={{ textAlign: 'center' }}>
          {why}
        </Text>
      ) : null}
      {!open ? (
        <Text testID="record-done" tone="muted" style={{ textAlign: 'center' }}>
          {r.status === 'transferred' ? "Bu kayıt Luca'ya aktarıldı." : 'Bu kayıt onaylı.'}
        </Text>
      ) : null}
      <View style={{ flexDirection: 'row', gap: 8 }}>
        {canFlag && r.status !== 'transferred' ? (
          <View style={{ flex: 1 }}>
            <Button testID="record-flag" title={r.flag ? 'İşareti kaldır' : 'İncelemeye işaretle'} variant="secondary" loading={busy === 'flag'} disabled={!!busy} onPress={onFlag} />
          </View>
        ) : null}
        {open ? (
          <View style={{ flex: 1 }}>
            <Button testID="record-approve" title="Onayla" disabled={!approvable || !!busy} loading={busy === 'approve'} onPress={onApprove} />
          </View>
        ) : null}
      </View>
    </View>
  );
}

function Info({ label, value, strong }: { label: string; value: string; strong?: boolean }) {
  return (
    <View style={styles.info}>
      <Text variant="caption" tone="muted" style={{ flex: 1 }}>
        {label}
      </Text>
      <Text style={[{ flex: 1.6, textAlign: 'right' }, strong ? { fontFamily: tokens.font.sansSemi } : null]}>{value || '—'}</Text>
    </View>
  );
}

/** Fişin satırları ve KDV'si (Luca önizlemesinin fişi); fiş yoksa kısa not. */
function Lines({ entry, r }: { entry: PreviewEntry | undefined; r: MonthRecord }) {
  const c = useColors();
  if (!entry) {
    if (r.kind === 'bank' && r.status === 'needs_code') return null;
    return (
      <Text variant="caption" tone="muted">
        Fiş henüz kurulmadı; onaylayınca satırlar ve KDV burada görünür.
      </Text>
    );
  }
  return (
    <Card>
      <Text variant="caption" tone="muted" style={{ fontWeight: '600' }}>
        FİŞ {entry.entry_no || ''}: SATIRLAR VE KDV
      </Text>
      {entry.lines.map((l) => {
        const debit = l.debit && l.debit !== '0' && Number(l.debit) !== 0;
        return (
          <View key={l.line_no} style={[styles.line, { borderColor: c.border }]} testID="record-line">
            <View style={{ flex: 1, gap: 2 }}>
              <Text style={{ fontFamily: tokens.font.mono, fontSize: 13 }}>{l.account}</Text>
              <Text variant="caption" tone="muted" numberOfLines={2}>
                {[l.account_name, l.role === 'vat' && l.vat_rate ? `KDV %${l.vat_rate}` : null].filter(Boolean).join(' · ') || l.description}
              </Text>
            </View>
            <View style={{ alignItems: 'flex-end' }}>
              <Text variant="caption" tone="muted">
                {debit ? 'Borç' : 'Alacak'}
              </Text>
              <Text>{amountLabel(debit ? l.debit : l.credit)}</Text>
            </View>
          </View>
        );
      })}
      {entry.period ? (
        <Text variant="caption" tone="muted">
          {periodLabel(entry.period)} · {entry.status === 'draft' ? 'taslak' : entry.status === 'approved' ? 'onaylı' : 'aktarıldı'}
        </Text>
      ) : null}
    </Card>
  );
}

/**
 * Kaydın fotoğrafı: Z raporunda yüklemesi (`receipt_uuid`), masrafta taslağı
 * bu masraf olan yükleme. Görsel değilse (PDF, e-Fatura) "Belgeyi aç".
 */
function Photo({ r, engagement }: { r: MonthRecord; engagement: string }) {
  const org = useOrganization();
  const c = useColors();
  const capture = useDraftCapture(engagement, r.uuid, r.date?.slice(0, 7) ?? null, r.source === 'expense' && r.hasFile);
  const [opening, setOpening] = useState(false);
  const receipt = r.receipt ?? (capture.data && capture.data.media_type.startsWith('image/') ? capture.data.uuid : null);
  const source = useMemo(() => (receipt ? receiptImageSource(org, engagement, receipt) : null), [org, engagement, receipt]);

  if (source) return <ZoomableImage source={source} testID="record-photo" label={`${kindLabel[r.kind]} fotoğrafı`} />;
  if (r.source !== 'expense' || !r.hasFile) return null;
  if (capture.isLoading) return <ActivityIndicator color={c.brand} />;
  return (
    <Button
      testID="record-file"
      title="Belgeyi aç"
      variant="secondary"
      loading={opening}
      onPress={() => {
        setOpening(true);
        previewFile(org, { path: `/v1/tenant/engagements/${engagement}/expenses/${r.uuid}/file`, uuid: r.uuid, prefix: 'masraf', title: recordTitle(r) }).finally(() =>
          setOpening(false),
        );
      }}
    />
  );
}

const styles = StyleSheet.create({
  scroll: { padding: 20, gap: 16, paddingBottom: 32 },
  bar: { borderTopWidth: StyleSheet.hairlineWidth, paddingHorizontal: 16, paddingTop: 10, paddingBottom: 10, gap: 8 },
  pager: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  chips: { flexDirection: 'row', flexWrap: 'wrap', gap: 6, marginTop: 4 },
  info: { flexDirection: 'row', alignItems: 'flex-start', gap: 12, minHeight: 28 },
  warn: { flexDirection: 'row', gap: 10, alignItems: 'flex-start' },
  dot: { width: 8, height: 8, borderRadius: 4, marginTop: 7 },
  line: { flexDirection: 'row', alignItems: 'center', gap: 12, borderTopWidth: StyleSheet.hairlineWidth, paddingTop: 8 },
});
