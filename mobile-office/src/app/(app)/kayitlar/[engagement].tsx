import { BosDurum, KristalYukleyici, YetkiYok } from '@hakan/mobile-core/hakan';
import { Stack, useFocusEffect, useLocalSearchParams, useRouter } from 'expo-router';
import { useCallback, useMemo, useRef, useState } from 'react';
import { FlatList, Pressable, RefreshControl, ScrollView, StyleSheet, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { LoadError } from '@/components/load-error';
import { PeriodChips } from '@/components/period-chips';
import { Button, Field, Notice, Text } from '@/components/ui';
import { useAuth } from '@/core/auth/auth-provider';
import { useColors } from '@/core/theme';
import { AccountPicker } from '@/features/accounts/account-picker';
import { OpenAsistanButton } from '@/features/asistan/open-asistan';
import { isPeriod, pastPeriods, shortPeriodLabel } from '@/features/month/format';
import { resultText, useMonthRecords, useRecordActions } from '@/features/records/api';
import { RecordRow, UnreadCaptures } from '@/features/records/parts';
import {
  canApprove,
  canChangeCode,
  codePermission,
  filterRecords,
  isNew,
  kindTab,
  recordTabCounts,
  type MonthRecord,
  type RecordKind,
} from '@/features/records/records';
import { periodLabel } from '@/features/warnings/format';

/**
 * Ayın kayıtları (#1167; web'deki ay ekranının "Kayıtlar" görünümü):
 * mükellefin seçili ayındaki alış / satış faturaları, masrafları, Z
 * raporları ve banka hareketleri; her birinin hesap kodu ve güveni,
 * durumu ve kısa uyarısı. Dokununca kayıt ayrıntısı (fotoğraf, satırlar,
 * KDV, kod ve gerekçe, onay); basılı tutunca seçim: toplu onay, hesap kodu
 * değişimi, incelemeye işaretleme. Mükellefin yeni çektiği fişler "Yeni"
 * olarak başta; ekrana dönünce ve aşağı çekince yenilenir.
 */
export default function MonthRecordsScreen() {
  const params = useLocalSearchParams<{ engagement: string; period?: string; title?: string; kind?: string }>();
  const { engagement, title } = params;
  const c = useColors();
  const router = useRouter();
  const { can } = useAuth();
  const periods = useMemo(() => pastPeriods(12).map((p) => ({ key: p, label: shortPeriodLabel(p) })), []);
  const [period, setPeriod] = useState(isPeriod(params.period) ? params.period : periods[0].key);
  const [kind, setKind] = useState<RecordKind | ''>((params.kind as RecordKind) || '');
  const [attention, setAttention] = useState(false);
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [selecting, setSelecting] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [message, setMessage] = useState<{ text: string; tone: 'info' | 'danger' } | null>(null);
  const [picking, setPicking] = useState(false);

  const q = useMonthRecords(engagement, period);
  const actions = useRecordActions(engagement, period);

  // Ekrana her dönüşte (ayrıntıdan, başka sekmeden) yeni fişler gelsin.
  const first = useRef(true);
  useFocusEffect(
    useCallback(() => {
      if (first.current) {
        first.current = false;
        return;
      }
      void q.refetch();
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [engagement, period]),
  );

  const counts = useMemo(() => recordTabCounts(q.records), [q.records]);
  const shown = useMemo(() => {
    const list = filterRecords(q.records, { kind, attention, search });
    // Mükellefin yeni gönderdikleri başta.
    const fresh = list.filter((r) => isNew(r));
    return fresh.length ? [...fresh, ...list.filter((r) => !isNew(r))] : list;
  }, [q.records, kind, attention, search]);
  const chosen = useMemo(() => q.records.filter((r) => selected.has(r.key)), [q.records, selected]);

  const allowedAny = can('tenant.invoices.read') || can('tenant.receipts.read') || can('tenant.bank.read');

  const toggle = (r: MonthRecord) =>
    setSelected((s) => {
      const n = new Set(s);
      if (n.has(r.key)) n.delete(r.key);
      else n.add(r.key);
      if (!n.size) setSelecting(false);
      return n;
    });
  const stopSelecting = () => {
    setSelecting(false);
    setSelected(new Set());
  };
  const open = (r: MonthRecord) =>
    router.push({
      pathname: '/kayit',
      params: { engagement, period, key: r.key, keys: shown.map((x) => x.key).join(','), title: title ?? '' },
    });

  const run = async (label: string, fn: () => Promise<{ done: number; failed: number; reason: string }>, verb: string) => {
    setBusy(label);
    setMessage(null);
    try {
      const res = await fn();
      setMessage({ text: resultText(res, verb), tone: res.done ? 'info' : 'danger' });
      if (res.done) stopSelecting();
    } finally {
      setBusy(null);
    }
  };

  const approvable = chosen.filter(canApprove);
  const codable = chosen.filter((r) => canChangeCode(r) && can(codePermission(r)));
  const flagged = chosen.length > 0 && chosen.every((r) => !!r.flag);

  const header = (
    <View style={{ gap: 12, paddingBottom: 4 }}>
      {title ? (
        <Text variant="caption" tone="muted" numberOfLines={1}>
          {title}
        </Text>
      ) : null}
      <PeriodChips
        periods={periods.some((p) => p.key === period) ? periods : [{ key: period, label: shortPeriodLabel(period) }, ...periods]}
        selected={period}
        onSelect={(p) => {
          setPeriod(p);
          stopSelecting();
          setMessage(null);
        }}
        label={(p) => `${periodLabel(p.key)} dönemi`}
        testIDPrefix="records-period"
      />
      <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.tabs} accessibilityRole="tablist">
        {counts.map((t) => {
          const on = t.tab === kind;
          return (
            <Pressable
              key={t.tab || 'all'}
              testID={`records-tab-${t.tab || 'all'}`}
              accessibilityRole="tab"
              accessibilityState={{ selected: on }}
              accessibilityLabel={`${t.tab ? kindTab[t.tab] : 'Tümü'}: ${t.total} kayıt${t.attention ? `, ${t.attention} dikkat` : ''}`}
              onPress={() => setKind(t.tab)}
              style={[styles.tab, { borderColor: on ? c.primary : c.border, backgroundColor: on ? c.primary : c.surface }]}>
              <Text variant="caption" style={{ color: on ? c.primaryText : c.text, fontWeight: '600' }}>
                {t.tab ? kindTab[t.tab] : 'Tümü'} {t.total}
              </Text>
              {t.attention ? (
                <Text variant="caption" style={{ color: on ? c.primaryText : c.warning, fontWeight: '600' }}>
                  · {t.attention} dikkat
                </Text>
              ) : null}
            </Pressable>
          );
        })}
      </ScrollView>
      <View style={{ flexDirection: 'row', gap: 8, alignItems: 'flex-end' }}>
        <View style={{ flex: 1 }}>
          <Field label="Kayıt ara" value={search} onChangeText={setSearch} placeholder="No, karşı taraf, hesap kodu" autoCapitalize="none" testID="records-search" />
        </View>
        <Pressable
          testID="records-attention"
          accessibilityRole="switch"
          accessibilityState={{ checked: attention }}
          accessibilityLabel="Yalnız dikkat isteyenler"
          onPress={() => setAttention((a) => !a)}
          style={[styles.toggle, { borderColor: attention ? c.warning : c.border, backgroundColor: c.surface }]}>
          <Text variant="caption" style={{ color: attention ? c.warning : c.text, fontWeight: '600' }}>
            {attention ? '✓ Dikkat' : 'Dikkat'}
          </Text>
        </Pressable>
      </View>
      <UnreadCaptures engagement={engagement} items={q.unread} />
      {message ? (
        <Notice tone={message.tone}>
          {message.text}
        </Notice>
      ) : null}
      {q.partial && !q.error ? (
        <Text variant="caption" tone="danger">
          Bazı listeler alınamadı; gösterilenler eksik olabilir. Aşağı çekip yenileyin.
        </Text>
      ) : null}
      {shown.length ? (
        <Text variant="caption" tone="muted">
          {selecting ? `${selected.size} kayıt seçili · dokunarak seçin` : `${shown.length} kayıt · seçmek için basılı tutun`}
        </Text>
      ) : null}
    </View>
  );

  if (!allowedAny) {
    return (
      <SafeAreaView style={{ flex: 1, backgroundColor: c.background }} edges={['left', 'right', 'bottom']}>
        <YetkiYok />
      </SafeAreaView>
    );
  }

  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: c.background }} edges={['left', 'right', 'bottom']}>
      <Stack.Screen
        options={{ title: 'Ayın kayıtları', headerRight: () => <OpenAsistanButton engagement={engagement} period={period} title={title} /> }}
      />
      <FlatList
        testID="records-list"
        data={q.isLoading || q.error ? [] : shown}
        keyExtractor={(r) => r.key}
        contentContainerStyle={{ padding: 16, gap: 8, paddingBottom: selecting ? 160 : 32 }}
        keyboardShouldPersistTaps="handled"
        ListHeaderComponent={header}
        refreshControl={<RefreshControl refreshing={q.isRefetching && !q.isLoading} onRefresh={() => void q.refetch()} tintColor={c.brand} colors={[c.primary]} />}
        ListEmptyComponent={
          q.isLoading ? (
            <KristalYukleyici etiket="Kayıtlar yükleniyor" />
          ) : q.error ? (
            <LoadError title="Kayıtlar alınamadı" error={q.error} retry={q.refetch} retrying={q.isRefetching} />
          ) : (
            <BosDurum
              baslik={q.records.length ? 'Süzgece uyan kayıt yok' : 'Bu ay için kayıt yok'}
              aciklama={
                q.records.length
                  ? 'Başka bir tür seçin ya da süzgeci kaldırın.'
                  : `${periodLabel(period)} döneminde fatura, fiş ya da banka hareketi yok. Mükellef fiş çekince burada görünür.`
              }
              eylem={
                q.records.length && (attention || search) ? (
                  <Button
                    title="Süzgeci kaldır"
                    variant="secondary"
                    onPress={() => {
                      setAttention(false);
                      setSearch('');
                    }}
                  />
                ) : undefined
              }
            />
          )
        }
        renderItem={({ item: r }) => (
          <RecordRow
            r={r}
            showKind={!kind}
            selecting={selecting}
            selected={selected.has(r.key)}
            onPress={() => (selecting ? toggle(r) : open(r))}
            onLongPress={() => {
              setSelecting(true);
              toggle(r);
            }}
          />
        )}
      />
      {selecting ? (
        <View style={[styles.bar, { backgroundColor: c.surface, borderColor: c.border }]} testID="records-selection-bar">
          <View style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' }}>
            <Text style={{ fontWeight: '600' }}>{selected.size} kayıt seçili</Text>
            <View style={{ flexDirection: 'row', gap: 4 }}>
              <SmallLink label="Tümünü seç" onPress={() => setSelected(new Set(shown.map((r) => r.key)))} testID="records-select-all" />
              <SmallLink label="Vazgeç" onPress={stopSelecting} testID="records-select-cancel" />
            </View>
          </View>
          <View style={styles.barButtons}>
            <View style={{ flex: 1 }}>
              <Button
                testID="records-approve"
                title={`Onayla${approvable.length ? ` (${approvable.length})` : ''}`}
                disabled={!approvable.length || !!busy}
                loading={busy === 'approve'}
                onPress={() => void run('approve', () => actions.approve(chosen), 'onaylandı')}
              />
            </View>
            <View style={{ flex: 1 }}>
              <Button testID="records-code" title="Kodu değiştir" variant="secondary" disabled={!codable.length || !!busy} loading={busy === 'code'} onPress={() => setPicking(true)} />
            </View>
          </View>
          <Button
            testID="records-flag"
            title={flagged ? 'İşareti kaldır' : 'İncelemeye işaretle'}
            variant="ghost"
            disabled={!chosen.length || !!busy || !can('tenant.warnings.write')}
            loading={busy === 'flag'}
            onPress={() => void run('flag', () => actions.flag(chosen, !flagged), flagged ? 'işaretten çıkarıldı' : 'incelemeye işaretlendi')}
          />
        </View>
      ) : null}
      <AccountPicker
        engagement={engagement}
        visible={picking}
        current={codable[0]?.code || null}
        onClose={() => setPicking(false)}
        onPick={(a) => {
          setPicking(false);
          void run('code', () => actions.setCode(codable, a.code, a.name), `kodu ${a.code} oldu`);
        }}
      />
    </SafeAreaView>
  );
}

function SmallLink({ label, onPress, testID }: { label: string; onPress: () => void; testID: string }) {
  const c = useColors();
  return (
    <Pressable testID={testID} accessibilityRole="button" onPress={onPress} style={styles.link} hitSlop={4}>
      <Text variant="caption" style={{ color: c.brand, fontWeight: '600' }}>
        {label}
      </Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  tabs: { gap: 8, paddingVertical: 2, alignItems: 'center' },
  tab: { minHeight: 44, borderRadius: 999, borderWidth: 1, paddingHorizontal: 14, flexDirection: 'row', alignItems: 'center', gap: 4 },
  toggle: { minHeight: 46, borderRadius: 12, borderWidth: 1, paddingHorizontal: 14, justifyContent: 'center' },
  bar: { position: 'absolute', left: 0, right: 0, bottom: 0, borderTopWidth: StyleSheet.hairlineWidth, padding: 12, paddingBottom: 20, gap: 8 },
  barButtons: { flexDirection: 'row', gap: 8 },
  link: { minHeight: 44, paddingHorizontal: 8, justifyContent: 'center' },
});
