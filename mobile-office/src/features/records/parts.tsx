import { tokens } from '@hakan/mobile-core/ui/theme';
import { useRouter } from 'expo-router';
import { Pressable, StyleSheet, View } from 'react-native';

import { Card, Chip, Text } from '@/components/ui';
import { useColors } from '@/core/theme';
import { amountLabel, dateLabel } from '@/features/month/format';
import { warningMessage } from '@/features/warnings/format';

import type { ReceiptCapture } from './api';
import { confidenceLabel, isNew, kindLabel, lowConfidence, statusLabel, statusTone, type MonthRecord, type RecordWarning, type Severity } from './records';
import { shortLabel } from './short-labels';

/** Kaydın başlığı: karşı taraf, yoksa belge no ya da tür. */
export function recordTitle(r: MonthRecord): string {
  if (r.kind === 'z_report') return r.number ? `Z raporu ${r.number}` : 'Z raporu';
  return r.party || r.description || r.number || kindLabel[r.kind];
}

/** Tutar; banka hareketinde yönüyle. */
export function recordAmount(r: MonthRecord): string {
  const a = amountLabel(r.amount, r.currency);
  if (r.direction === 'in') return `+${a}`;
  if (r.direction === 'out') return `−${a}`;
  return a;
}

const ISSUE_TEXT: Record<string, string> = {
  unbalanced: 'Fişin borç ve alacağı tutmuyor.',
  unknown_account: 'Hesap kodu mükellefin hesap planında yok.',
  parent_account: 'Ana hesap seçili; alt hesabını seçin.',
  period_locked: 'Dönem kapalı; fiş değiştirilemez.',
  missing_document: 'Fişin belgesi yok.',
  possible_duplicate: 'Aynı belge daha önce kaydedilmiş olabilir.',
  cari_missing: 'Karşı tarafın carisi açılmamış.',
  cari_conflict: 'Cari hafızasındaki kod farklı.',
  vat_mismatch: 'KDV satırları belgeyle tutmuyor.',
  already_exported: "Bu belge daha önce Luca'ya aktarıldı.",
};

const CHECK_TEXT: Record<string, string> = {
  NEEDS_SUB_ACCOUNT: 'Ana hesap seçili; alt hesabını seçin.',
  BREAKDOWN_MISMATCH: 'KDV dökümü toplamı tutmuyor.',
};

/** Uyarının tam metni (ayrıntı ekranı). */
export function warningLong(w: RecordWarning): string {
  if (w.issue) return ISSUE_TEXT[w.code] ?? shortLabel(w.code);
  if (CHECK_TEXT[w.code]) return CHECK_TEXT[w.code];
  const t = warningMessage(w.code, w.params);
  return t.startsWith('Kontrol uyarısı (') ? shortLabel(w.code) : t;
}

export function severityColor(c: ReturnType<typeof useColors>, s: Severity | undefined): string {
  return s === 'blocker' ? c.danger : s === 'warning' ? c.warning : c.muted;
}

/** Hesap kodu, adı ve güven rozeti ("%87" ya da düşükse sarı). */
export function CodeLine({ r, compact }: { r: MonthRecord; compact?: boolean }) {
  const c = useColors();
  const low = lowConfidence(r);
  return (
    <View style={styles.codeLine} testID="record-code">
      {r.code ? (
        <Text style={[styles.mono, { color: c.brand }]}>{r.code}</Text>
      ) : r.codeOrigin === 'setting' ? (
        <Text variant="caption" tone="muted">
          Fiş ayarından
        </Text>
      ) : (
        <Text variant="caption" style={{ color: c.warning, fontWeight: '600' }}>
          Kod yok
        </Text>
      )}
      {r.codeName && !compact ? (
        <Text variant="caption" tone="muted" numberOfLines={1} style={{ flexShrink: 1 }}>
          {r.codeName}
        </Text>
      ) : null}
      {r.codeCount > 1 ? (
        <Text variant="caption" tone="muted">
          +{r.codeCount - 1} kod
        </Text>
      ) : null}
      {r.codeOrigin === 'suggested' ? (
        <View
          testID="record-confidence"
          style={[styles.badge, { borderColor: low ? c.warning : c.brand }]}
          accessibilityLabel={r.confidence !== null ? `Güven yüzde ${Math.round(r.confidence * 100)}` : 'Öneri'}>
          <Text style={[styles.badgeText, { color: low ? c.warning : c.brand }]}>{r.confidence !== null ? confidenceLabel(r.confidence) : 'öneri'}</Text>
        </View>
      ) : null}
    </View>
  );
}

/** Satırdaki uyarı: ilk uyarının kısa adı ve "+N"; işaretliyse "İşaretli". */
export function WarningLine({ r }: { r: MonthRecord }) {
  const c = useColors();
  const first = r.warnings[0];
  if (!first && !r.flag) return null;
  const more = r.warnings.length - 1 + (first && r.flag ? 1 : 0);
  const label = first ? shortLabel(first.code) : 'İncelemeye işaretli';
  return (
    <Text testID="record-warning" variant="caption" numberOfLines={1} style={{ color: first ? severityColor(c, first.severity) : c.warning, fontWeight: '600' }}>
      {label}
      {more > 0 ? ` +${more}` : ''}
    </Text>
  );
}

/**
 * Ayın kayıtları listesinin satırı: başlık, tür · tarih · tutar, hesap kodu
 * ve güven, durum, kısa uyarı; "Yeni" (son 24 saatte gelen mükellef fişi).
 * Seçim kipinde soldaki kutu; uzun basış seçimi başlatır.
 */
export function RecordRow({
  r,
  selecting,
  selected,
  onPress,
  onLongPress,
  showKind,
}: {
  r: MonthRecord;
  selecting: boolean;
  selected: boolean;
  onPress: () => void;
  onLongPress: () => void;
  showKind: boolean;
}) {
  const c = useColors();
  const fresh = isNew(r);
  const edge = r.warnings.some((w) => w.severity === 'blocker') ? c.danger : r.warnings.some((w) => w.severity === 'warning') || r.flag ? c.warning : 'transparent';
  return (
    <Pressable
      testID="record-row"
      accessibilityRole={selecting ? 'checkbox' : 'button'}
      accessibilityState={selecting ? { checked: selected } : undefined}
      accessibilityLabel={`${recordTitle(r)}, ${recordAmount(r)}, ${statusLabel[r.status]}${r.code ? `, hesap ${r.code}` : ''}${fresh ? ', yeni' : ''}`}
      accessibilityHint={selecting ? 'Seçmek için dokunun' : 'Kaydı açmak için dokunun; seçmek için basılı tutun'}
      onPress={onPress}
      onLongPress={onLongPress}
      delayLongPress={350}
      style={({ pressed }) => [
        styles.row,
        { backgroundColor: selected ? c.background : c.surface, borderColor: selected ? c.brand : c.border, borderLeftColor: edge === 'transparent' ? (selected ? c.brand : c.border) : edge, opacity: pressed ? 0.85 : 1 },
      ]}>
      {selecting ? (
        <View style={[styles.check, { borderColor: selected ? c.primary : c.muted, backgroundColor: selected ? c.primary : 'transparent' }]}>
          {selected ? <Text style={{ color: c.primaryText, fontWeight: '700', fontSize: 14, lineHeight: 16 }}>✓</Text> : null}
        </View>
      ) : null}
      <View style={{ flex: 1, gap: 4 }}>
        <View style={styles.top}>
          <Text style={{ fontFamily: tokens.font.sansSemi, flex: 1 }} numberOfLines={1}>
            {recordTitle(r)}
          </Text>
          <Text style={{ fontFamily: tokens.font.sansSemi }}>{recordAmount(r)}</Text>
        </View>
        <View style={styles.top}>
          <Text variant="caption" tone="muted" numberOfLines={1} style={{ flex: 1 }}>
            {[showKind ? kindLabel[r.kind] : null, dateLabel(r.date), r.kind !== 'z_report' && r.number && r.number !== recordTitle(r) ? r.number : null].filter(Boolean).join(' · ')}
          </Text>
          {fresh ? <Chip tone="brand" label="Yeni" /> : null}
          <View testID={`record-status-${r.status}`}>
            <Chip tone={statusTone[r.status]} label={statusLabel[r.status]} />
          </View>
        </View>
        <CodeLine r={r} compact />
        <WarningLine r={r} />
      </View>
    </Pressable>
  );
}

const CAPTURE_KIND: Record<string, string> = { expense_receipt: 'Gider fişi', fuel_receipt: 'Akaryakıt fişi', z_report: 'Z raporu', purchase_invoice: 'Alış faturası' };

/** "13.12 17:35" (Türkiye saati). */
function shortTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  return new Intl.DateTimeFormat('tr-TR', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit', timeZone: 'Europe/Istanbul' }).format(d);
}

/**
 * Mükellefin gönderip kayda dönmeyen fişleri: okunuyor ya da okunamadı.
 * Ofis fotoğrafı açıp bakar; okunamayanı web panelinden elle girer ya da
 * mükelleften yeniden ister (mükellefte "Tekrar çek" görünür).
 */
export function UnreadCaptures({ engagement, items }: { engagement: string; items: readonly ReceiptCapture[] }) {
  const c = useColors();
  const router = useRouter();
  if (!items.length) return null;
  const failed = items.filter((x) => x.status === 'failed').length;
  return (
    <Card style={{ gap: 6 }}>
      <Text style={{ fontFamily: tokens.font.sansSemi }} testID="records-unread">
        {failed ? `${failed} fiş okunamadı` : 'Fişler okunuyor'}
        {items.length - failed ? ` · ${items.length - failed} okunuyor` : ''}
      </Text>
      <Text variant="caption" tone="muted">
        Mükellefin gönderdiği bu fişler henüz kayda dönmedi. Okunamayanı web panelinden elle girin; mükellef “Tekrar çek” ile yeniden gönderebilir.
      </Text>
      {items.map((x) => {
        const image = x.media_type.startsWith('image/');
        return (
          <Pressable
            key={x.uuid}
            testID="records-unread-row"
            accessibilityRole={image ? 'button' : undefined}
            accessibilityLabel={`${CAPTURE_KIND[x.kind ?? ''] ?? 'Fiş'}, ${x.status === 'failed' ? 'okunamadı' : 'okunuyor'}${image ? '. Fotoğrafı açmak için dokunun' : ''}`}
            disabled={!image}
            onPress={() => router.push({ pathname: '/gorsel', params: { engagement, receipt: x.uuid } })}
            style={({ pressed }) => [styles.unread, { borderColor: c.border, opacity: pressed ? 0.85 : 1 }]}>
            <Text style={{ flex: 1 }} numberOfLines={1}>
              {CAPTURE_KIND[x.kind ?? ''] ?? 'Fiş'} · {shortTime(x.created_at)}
            </Text>
            <Chip tone={x.status === 'failed' ? 'danger' : 'brand'} label={x.status === 'failed' ? 'Okunamadı' : 'Okunuyor'} />
          </Pressable>
        );
      })}
    </Card>
  );
}

const styles = StyleSheet.create({
  unread: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 44, borderTopWidth: StyleSheet.hairlineWidth, paddingTop: 6 },
  row: { flexDirection: 'row', gap: 12, alignItems: 'center', borderWidth: StyleSheet.hairlineWidth, borderLeftWidth: 3, borderRadius: 14, paddingVertical: 12, paddingHorizontal: 12, minHeight: 72 },
  top: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  codeLine: { flexDirection: 'row', alignItems: 'center', gap: 6, flexWrap: 'wrap' },
  mono: { fontFamily: tokens.font.mono, fontSize: 14 },
  badge: { borderRadius: 6, borderWidth: 1, paddingHorizontal: 6, paddingVertical: 1 },
  badgeText: { fontSize: 11, fontFamily: tokens.font.sansSemi },
  check: { width: 24, height: 24, borderRadius: 6, borderWidth: 2, alignItems: 'center', justifyContent: 'center' },
});
