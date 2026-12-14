import { Ikon, type IkonAdi } from '@hakan/mobile-core/ui/ikon';
import { metin } from '@hakan/mobile-core/ui/parcalar';
import { tokens, useTheme } from '@hakan/mobile-core/ui/theme';
import { useQuery } from '@tanstack/react-query';
import { useRouter } from 'expo-router';
import { useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, Linking, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';

import { useOrganization } from '@/core/auth/auth-provider';
import { env } from '@/core/config/env';
import { pastPeriods, shortPeriodLabel } from '@/features/month/format';

import { asistanApi, asistanKeys } from './api';
import {
  ACTION_LABELS,
  linkTarget,
  MAIN_KINDS,
  STATE_LABELS,
  type AsistanAction,
  type AsistanCard,
  type AsistanFileCard,
  type AsistanLink,
  type AsistanListItem,
  type PendingUpload,
} from './chat';
import type { ResolveBody } from './client';

const f = tokens.font;

/** Küçük, en az 44 px yüksek seçim düğmesi (soru ve öneri düğmeleri). */
export function Secim({
  label,
  onPress,
  disabled,
  tone = 'outline',
  testID,
  accessibilityLabel,
}: {
  label: string;
  onPress: () => void;
  disabled?: boolean;
  tone?: 'outline' | 'primary' | 'ghost';
  testID?: string;
  accessibilityLabel?: string;
}) {
  const { colors: c } = useTheme();
  const bg = tone === 'primary' ? c.brand : tone === 'outline' ? c.surface : 'transparent';
  const fg = tone === 'primary' ? c.onBrand : tone === 'ghost' ? c.text2 : c.text;
  return (
    <Pressable
      testID={testID}
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel ?? label}
      accessibilityState={{ disabled: !!disabled }}
      disabled={disabled}
      onPress={onPress}
      hitSlop={4}
      style={({ pressed }) => [
        styles.secim,
        { backgroundColor: bg, borderColor: tone === 'outline' ? c.lineStrong : 'transparent', opacity: disabled ? 0.5 : pressed ? 0.8 : 1 },
      ]}>
      <Text style={[metin.sm, { color: fg, fontFamily: f.sansSemi }]} numberOfLines={2}>
        {label}
      </Text>
    </Pressable>
  );
}

/** Kartın götürdüğü ekran: mobilde varsa o ekran, yoksa ofis paneli. */
export function CardLink({ link, title }: { link: AsistanLink; title?: string }) {
  const { colors: c } = useTheme();
  const router = useRouter();
  const org = useOrganization();
  const target = linkTarget(link, org, env.webUrl, title ?? '');
  if (target.kind === 'none') return null;
  const open = () => {
    if (target.kind === 'route') router.push({ pathname: target.pathname as never, params: target.params });
    else void Linking.openURL(target.url);
  };
  return (
    <Pressable
      testID="asistan-link"
      accessibilityRole="link"
      accessibilityLabel={target.kind === 'web' ? `${link.label}, ofis panelinde açılır` : link.label}
      onPress={open}
      style={({ pressed }) => [styles.link, { opacity: pressed ? 0.7 : 1 }]}>
      <Text style={[metin.sm, { color: c.brandText, fontFamily: f.sansSemi }]}>{link.label}</Text>
      <Ikon ad="ileri" boyut={16} renk={c.brandText} />
    </Pressable>
  );
}

type Durum = AsistanFileCard['state'] | 'busy';

function DurumIkonu({ durum }: { durum: Durum }) {
  const { colors: c } = useTheme();
  if (durum === 'busy') {
    return (
      <View style={[styles.durum, { backgroundColor: c.brandTint }]}>
        <ActivityIndicator size="small" color={c.brandText} />
      </View>
    );
  }
  const map: Record<AsistanFileCard['state'], [IkonAdi, string, string]> = {
    imported: ['onayla', c.okTint, c.ok],
    duplicate: ['gecmis', c.surface3, c.text2],
    needs_match: ['saat', c.warnTint, c.warn],
    failed: ['uyari', c.dangerTint, c.danger],
    dismissed: ['kapat', c.surface3, c.text2],
  };
  const [ad, bg, fg] = map[durum];
  return (
    <View style={[styles.durum, { backgroundColor: bg }]}>
      <Ikon ad={ad} boyut={16} renk={fg} />
    </View>
  );
}

/** Yoldaki dosya (yükleniyor → tanınıyor) ya da gönderilmeden geri çevrilen. */
export function UploadRow({ upload }: { upload: PendingUpload }) {
  const { colors: c } = useTheme();
  const failed = upload.state === 'error';
  const status = failed ? (upload.error ?? '') : upload.state === 'uploading' ? 'Yükleniyor…' : 'Tanınıyor…';
  return (
    <View
      testID="asistan-upload"
      accessible
      accessibilityLabel={`${upload.name}, ${status}`}
      accessibilityState={{ busy: !failed }}
      style={[styles.kart, { backgroundColor: c.surface, borderColor: failed ? c.danger : c.line }]}>
      <View style={styles.satir}>
        <DurumIkonu durum={failed ? 'failed' : 'busy'} />
        <View style={{ flex: 1, minWidth: 0 }}>
          <Text style={[metin.sm, { color: c.text, fontFamily: f.sansSemi }]} numberOfLines={1}>
            {upload.name}
          </Text>
          <Text style={[metin.xs, { color: failed ? c.danger : c.text3 }]}>{status}</Text>
        </View>
      </View>
    </View>
  );
}

/** Yerine konan dosya: ne olduğu, nereye gittiği ve tek sonraki adım. */
export function FileCardView({ card, onResolve }: { card: AsistanFileCard; onResolve: (body: ResolveBody) => Promise<void> }) {
  const { colors: c } = useTheme();
  const state = card.state;
  return (
    <View
      testID="asistan-file"
      accessibilityLabel={`${card.title}, ${card.file_name}, ${STATE_LABELS[state]}`}
      style={[styles.kart, { backgroundColor: c.surface, borderColor: state === 'needs_match' ? c.warn : c.line }]}>
      <View style={styles.satir}>
        <DurumIkonu durum={state} />
        <View style={{ flex: 1, minWidth: 0, gap: 2 }}>
          <Text style={[metin.sm, { color: c.text, fontFamily: f.sansSemi }]}>{card.title}</Text>
          <Text style={[metin.xs, { color: c.text3 }]} numberOfLines={1}>
            {card.file_name} · {STATE_LABELS[state]}
          </Text>
          {card.note ? <Text style={[metin.sm, { color: c.text, marginTop: 2 }]}>{card.note}</Text> : null}
          {card.question && state === 'needs_match' ? (
            <Question card={card} onResolve={onResolve} />
          ) : card.link ? (
            <CardLink link={card.link} title={card.taxpayer_title} />
          ) : null}
        </View>
      </View>
    </View>
  );
}

function Question({ card, onResolve }: { card: AsistanFileCard; onResolve: (body: ResolveBody) => Promise<void> }) {
  const { colors: c } = useTheme();
  const [busy, setBusy] = useState(false);
  const [allKinds, setAllKinds] = useState(false);
  const q = card.question!;
  const run = async (body: ResolveBody) => {
    setBusy(true);
    try {
      await onResolve(body);
    } finally {
      setBusy(false);
    }
  };
  const options = q.code === 'kind' && !allKinds ? q.options.filter((o) => MAIN_KINDS.has(o.value)) : q.options;
  return (
    <View testID="asistan-question" accessibilityLabel={q.text} accessibilityState={{ busy }} style={{ gap: 8, marginTop: 8 }}>
      <Text accessibilityRole="header" style={[metin.sm, { color: c.text, fontFamily: f.sansSemi }]}>
        {q.text}
      </Text>
      {q.code === 'period' ? (
        <PeriodAnswer disabled={busy} onPick={(period) => void run({ period })} />
      ) : (
        <View style={styles.wrap}>
          {options.map((o) => (
            <Secim
              key={o.value}
              label={o.label}
              disabled={busy}
              onPress={() => void run(q.code === 'kind' ? { kind: o.value as ResolveBody['kind'] } : { engagement_uuid: o.value })}
            />
          ))}
          {q.code === 'kind' && !allKinds ? <Secim tone="ghost" label="Diğer türler…" disabled={busy} onPress={() => setAllKinds(true)} /> : null}
        </View>
      )}
      {q.code === 'taxpayer' ? <TaxpayerSearch disabled={busy} onPick={(engagement_uuid) => void run({ engagement_uuid })} /> : null}
      <View style={styles.wrap}>
        <Secim tone="ghost" label="Yok say" disabled={busy} onPress={() => void run({ dismiss: true })} />
        {busy ? <ActivityIndicator size="small" color={c.brandText} /> : null}
      </View>
    </View>
  );
}

function TaxpayerSearch({ onPick, disabled }: { onPick: (engagement: string) => void; disabled?: boolean }) {
  const { colors: c } = useTheme();
  const org = useOrganization();
  const [q, setQ] = useState('');
  const [query, setQuery] = useState('');
  useEffect(() => {
    const t = setTimeout(() => setQuery(q.trim()), 250);
    return () => clearTimeout(t);
  }, [q]);
  const hits = useQuery({
    queryKey: asistanKeys.taxpayers(org, query),
    queryFn: () => asistanApi.taxpayers(org, query),
    enabled: query.length >= 2,
    staleTime: 60_000,
  });
  const items = query.length >= 2 ? (hits.data?.items ?? []).slice(0, 5) : [];
  return (
    <View style={{ gap: 6 }}>
      <TextInput
        value={q}
        onChangeText={setQ}
        placeholder="Mükellef ara"
        accessibilityLabel="Mükellef ara"
        placeholderTextColor={c.text3}
        autoCorrect={false}
        style={[styles.input, { color: c.text, backgroundColor: c.surface2, borderColor: c.line }]}
      />
      {items.length ? (
        <View style={styles.wrap}>
          {items.map((h) => (
            <Secim key={h.engagement_uuid} label={h.title} disabled={disabled} onPress={() => onPick(h.engagement_uuid)} />
          ))}
        </View>
      ) : null}
    </View>
  );
}

function PeriodAnswer({ onPick, disabled }: { onPick: (period: string) => void; disabled?: boolean }) {
  const periods = useMemo(() => pastPeriods(6), []);
  return (
    <View style={styles.wrap} accessibilityLabel="Ay">
      {periods.map((p) => (
        <Secim key={p} label={shortPeriodLabel(p)} disabled={disabled} onPress={() => onPick(p)} accessibilityLabel={`${shortPeriodLabel(p)} ayına kaydet`} />
      ))}
    </View>
  );
}

const TONE = (c: ReturnType<typeof useTheme>['colors'], tone: string) => (tone === 'good' ? c.ok : tone === 'warn' ? c.warn : tone === 'bad' ? c.danger : c.text);

function ListRows({ items, more }: { items: AsistanListItem[]; more?: number }) {
  const { colors: c } = useTheme();
  return (
    <View>
      {items.map((it, i) => (
        <View
          key={i}
          accessible
          accessibilityLabel={[it.title, it.subtitle, it.value].filter(Boolean).join(', ')}
          style={[styles.listRow, { borderTopColor: c.line, borderTopWidth: i === 0 ? 0 : StyleSheet.hairlineWidth }]}>
          <View style={{ flex: 1, minWidth: 0 }}>
            <Text style={[metin.sm, { color: c.text }]} numberOfLines={2}>
              {it.title}
            </Text>
            {it.subtitle ? (
              <Text style={[metin.xs, { color: c.text3 }]} numberOfLines={1}>
                {it.subtitle}
              </Text>
            ) : null}
          </View>
          {it.value ? <Text style={[metin.sm, { color: c.text, fontVariant: ['tabular-nums'] }]}>{it.value}</Text> : null}
        </View>
      ))}
      {more ? <Text style={[metin.xs, { color: c.text3, paddingVertical: 6 }]}>ve {more} tane daha</Text> : null}
    </View>
  );
}

/** Cevabın bir kartı: sayılar, kısa liste, onay kartı ya da seçenekler. */
export function AnswerCard({
  card,
  onSend,
  onDecide,
  disabled,
}: {
  card: AsistanCard;
  onSend: (text: string) => void;
  onDecide: (action: AsistanAction, confirm: boolean) => Promise<void>;
  disabled?: boolean;
}) {
  const { colors: c } = useTheme();
  if (card.type === 'choices') {
    return (
      <View testID="asistan-choices" accessibilityLabel={card.title} style={styles.wrap}>
        {(card.options ?? []).map((o) => (
          <Secim key={o.send} label={o.label} disabled={disabled} onPress={() => onSend(o.send)} />
        ))}
      </View>
    );
  }
  if (card.type === 'action' && card.action) return <ActionCard action={card.action} onDecide={onDecide} />;
  return (
    <View style={[styles.kart, { backgroundColor: c.surface, borderColor: c.line }]} accessibilityLabel={card.title}>
      <Text accessibilityRole="header" style={[metin.sm, { color: c.text, fontFamily: f.sansSemi }]}>
        {card.title}
      </Text>
      {card.stats?.length ? (
        <View style={styles.stats}>
          {card.stats.map((s) => (
            <View key={s.label} style={styles.stat} accessible accessibilityLabel={`${s.label}: ${s.value}`}>
              <Text style={[metin.xs, { color: c.text3 }]} numberOfLines={2}>
                {s.label}
              </Text>
              <Text style={[metin.sm, { color: TONE(c, s.tone), fontFamily: f.sansSemi, fontVariant: ['tabular-nums'] }]}>{s.value}</Text>
            </View>
          ))}
        </View>
      ) : null}
      {card.items?.length ? <ListRows items={card.items} more={card.more} /> : null}
      {card.link ? <CardLink link={card.link} /> : null}
    </View>
  );
}

/** Onay kartı: ne yazılacağı; iş ancak kullanıcı onaylayınca yapılır. */
export function ActionCard({ action, onDecide }: { action: AsistanAction; onDecide: (action: AsistanAction, confirm: boolean) => Promise<void> }) {
  const { colors: c } = useTheme();
  const [busy, setBusy] = useState<'confirm' | 'cancel' | null>(null);
  const pending = action.status === 'pending';
  const run = async (confirm: boolean) => {
    setBusy(confirm ? 'confirm' : 'cancel');
    try {
      await onDecide(action, confirm);
    } finally {
      setBusy(null);
    }
  };
  return (
    <View
      testID="asistan-action"
      accessibilityLabel={`${action.title}. ${ACTION_LABELS[action.status]}`}
      style={[styles.kart, { backgroundColor: pending ? c.brandTint : c.surface, borderColor: pending ? c.brand : c.line }]}>
      <Text testID={`asistan-action-${action.status}`} style={[metin.xs, { color: c.text3, fontFamily: f.sansSemi }]}>
        {ACTION_LABELS[action.status]}
      </Text>
      <Text accessibilityRole="header" style={[metin.sm, { color: c.text, fontFamily: f.sansSemi }]}>
        {action.title}
      </Text>
      <Text style={[metin.sm, { color: c.text2 }]}>{action.summary}</Text>
      {action.items.length ? <ListRows items={action.items} /> : null}
      {pending ? (
        <View style={styles.wrap}>
          <Secim
            testID="asistan-action-confirm"
            tone="primary"
            label={busy === 'confirm' ? 'Yapılıyor…' : action.confirm_label}
            disabled={busy !== null}
            onPress={() => void run(true)}
          />
          <Secim testID="asistan-action-cancel" tone="ghost" label="Vazgeç" disabled={busy !== null} onPress={() => void run(false)} />
        </View>
      ) : (
        <>
          {action.result ? <Text style={[metin.sm, { color: action.status === 'done' ? c.ok : c.text2 }]}>{action.result}</Text> : null}
          {action.link && action.status === 'done' ? <CardLink link={action.link} title={action.taxpayer_title} /> : null}
        </>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  secim: { minHeight: 44, paddingHorizontal: 14, paddingVertical: 8, borderRadius: 12, borderWidth: 1, justifyContent: 'center', maxWidth: '100%' },
  link: { minHeight: 44, flexDirection: 'row', alignItems: 'center', gap: 4, alignSelf: 'flex-start' },
  durum: { width: 32, height: 32, borderRadius: 16, alignItems: 'center', justifyContent: 'center' },
  kart: { borderWidth: 1, borderRadius: tokens.radius.lg, paddingHorizontal: 12, paddingVertical: 10, gap: 6 },
  satir: { flexDirection: 'row', alignItems: 'flex-start', gap: 10 },
  wrap: { flexDirection: 'row', flexWrap: 'wrap', gap: 8, alignItems: 'center' },
  input: { minHeight: 44, borderWidth: 1, borderRadius: tokens.radius.md, paddingHorizontal: 12, fontSize: 15, fontFamily: f.sans },
  listRow: { flexDirection: 'row', alignItems: 'baseline', gap: 10, paddingVertical: 6 },
  stats: { flexDirection: 'row', flexWrap: 'wrap', rowGap: 8 },
  stat: { width: '50%', paddingRight: 8 },
});
