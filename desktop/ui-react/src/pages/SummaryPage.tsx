import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {ClickableCard} from '@astryxdesign/core/ClickableCard';
import {Heading} from '@astryxdesign/core/Heading';
import {CloudDownload, Pause, Play} from 'lucide-react';
import {useLayout} from '../layout';
import {useLanguage, type MessageKey} from '../i18n';
import {useNavigation, type SubPage, type Page} from '../shell/navigation';
import {ProblemList} from '../shell/ProblemList';
import {Crystal, type CrystalPlace} from '../brand/Crown';
import {useHub} from '../hub';
import {Group, Row, useAction, useShortTime} from '../common';
import {problemCount} from '../problems';
import {shell} from '../tauri/shell';
import {TransferRow, RunningTask, useTransfers} from './transferText';

interface End {
  place: CrystalPlace;
  name: string;
  status: string;
  ready: boolean;
  go: [Page, SubPage?];
}

function StatusBanner() {
  const {t} = useLanguage();
  const {go} = useNavigation();
  const action = useAction();
  const m = useHub();
  const connected = !m.noAnswer && !m.agent?.heartbeat_error;
  const folder = m.agent?.watches?.length ?? 0;
  const consent = !!m.helper?.office?.consent;
  const sgk = m.sgkLogins.length;
  const lucaReady = consent && (!!m.lucaLogin?.saved || !!m.helper?.enabled);
  const look = problemCount(m.problems);
  const title: MessageKey = !connected ? 'summary.off' : m.paused ? 'summary.paused' : look ? 'summary.look' : folder || lucaReady ? 'summary.on' : 'summary.fresh';
  const note: MessageKey = !connected ? 'summary.off_note' : m.paused ? 'settings.pause_note' : look ? 'summary.look_note' : folder ? 'summary.on_note' : lucaReady ? 'summary.luca_note' : 'summary.fresh_note';
  const ends: End[] = [
    {place: 'left', name: 'SGK', status: sgk ? t('settings.state_sgk_count', {count: sgk}) : t('summary.not_set'), ready: sgk > 0, go: ['connections', 'sgk']},
    {place: 'middle', name: 'HAKAN', status: t(connected ? 'settings.connected' : 'settings.disconnected'), ready: connected, go: ['documents']},
    {
      place: 'right',
      name: 'Luca',
      status: t(!m.lucaLogin?.saved && !m.helper?.enabled ? 'summary.not_set' : !consent ? 'settings.state_luca_consent' : m.helper?.browser?.signed_in ? 'summary.luca_open' : 'summary.luca_set'),
      ready: lucaReady,
      go: ['connections', 'luca'],
    },
  ];
  return (
    <section className="status-surface" data-paused={m.paused || undefined}>
      <div className="status-text">
        <Heading level={1}>{t(title, {count: look})}</Heading>
        <p>{t(note, {count: folder})}</p>
        {!connected ? null : folder ? (
          <Button
            className="status-button"
            label={t(m.paused ? 'settings.resume' : 'settings.pause')}
            icon={m.paused ? <Play size={15} aria-hidden /> : <Pause size={15} aria-hidden />}
            clickAction={async () => {
              const p = await action(() => shell.pauseWatching(!m.paused));
              if (p !== undefined) m.setPaused(p);
            }}
          />
        ) : (
          <Button className="status-button" label={t('documents.add')} onClick={() => go('documents', 'folder-add')} />
        )}
      </div>
      <div className="status-crown">
        {ends.map((u) => (
          <ClickableCard key={u.place} className="status-point" variant="transparent" padding={0} label={`${u.name}: ${u.status}`} onClick={() => go(...u.go)}>
            <Crystal place={u.place} filled={u.ready} />
            <strong>{u.name}</strong>
            <span>{u.status}</span>
          </ClickableCard>
        ))}
      </div>
    </section>
  );
}

/** Bugünün üç sayısı: gönderilen belge, Luca'ya aktarılan, tamamlanmayan. */
function Numbers() {
  const {t} = useLanguage();
  const {history} = useHub();
  const transfers = useTransfers();
  const today = new Date().toDateString();
  const todays = (at: string) => new Date(at).toDateString() === today;
  const numbers: [MessageKey, number][] = [
    ['summary.sent', history.filter((g) => g.outcome === 'uploaded' && todays(g.at)).length],
    ['summary.moved', transfers.filter((a) => a.color === 'success' && todays(a.at)).length],
    ['summary.stopped', transfers.filter((a) => (a.color === 'error' || a.color === 'warning') && todays(a.at)).length],
  ];
  return (
    <section className="numbers" aria-label={t('summary.today')}>
      <h2>{t('summary.today')}</h2>
      {numbers.map(([name, n]) => (
        <div key={name} data-zero={n === 0 || undefined}>
          <strong>{n}</strong>
          <span>{t(name)}</span>
        </div>
      ))}
    </section>
  );
}

/** Son olanlar: gönderilen belgeler ve aktarımlar tek zaman çizgisinde. */
function RecentActivity() {
  const {t} = useLanguage();
  const short = useShortTime();
  const {go} = useNavigation();
  const {history} = useHub();
  const transfers = useTransfers();
  const all = [
    ...transfers.map((a) => ({at: a.at, item: <TransferRow key={a.id} a={a} />})),
    ...history
      .filter((g) => g.outcome === 'uploaded' || g.outcome === 'duplicate')
      .map((g, i) => ({
        at: g.at,
        item: <Row key={`b-${g.at}-${i}`} title={g.name} description={[g.taxpayer, short(g.at)].filter(Boolean).join(', ')} end={<Badge variant={g.outcome === 'uploaded' ? 'success' : 'neutral'} label={t(`documents.out_${g.outcome as 'uploaded' | 'duplicate'}`)} />} />,
      })),
  ]
    .sort((a, b) => b.at.localeCompare(a.at))
    .slice(0, 5);
  if (!all.length) return null;
  return (
    <Group title={t('summary.recent')} end={<Button variant="ghost" size="sm" label={t('summary.all')} onClick={() => go('transfers')} />}>
      {all.map((h) => h.item)}
    </Group>
  );
}

export function SummaryPage() {
  const {t} = useLanguage();
  const {go} = useNavigation();
  const {layout} = useLayout();
  const {update} = useHub();
  const card = (k: (typeof layout.cards)[number]) => layout.cards.includes(k);
  return (
    <>
      {card('status') ? <StatusBanner /> : <Heading level={1}>{t('nav.summary')}</Heading>}
      <ProblemList />
      {card('task') ? <RunningTask /> : null}
      {update?.state === 'available' ? (
        <Group>
          <Row icon={CloudDownload} title={t('summary.update', {version: update.available ?? ''})} description={t('summary.update_note')} end={<Button label={t('summary.update_open')} onClick={() => go('settings', 'update')} />} />
        </Group>
      ) : null}
      {card('numbers') ? <Numbers /> : null}
      {card('recent') ? <RecentActivity /> : null}
    </>
  );
}
