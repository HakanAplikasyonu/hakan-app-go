import {AppShell} from '@astryxdesign/core/AppShell';
import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {Kbd} from '@astryxdesign/core/Kbd';
import {SideNav, SideNavItem, SideNavSection} from '@astryxdesign/core/SideNav';
import {StatusDot} from '@astryxdesign/core/StatusDot';
import {ArrowLeftRight, Compass, FolderOpen, Globe, House, LifeBuoy, Plug, Search, Settings, type LucideIcon} from 'lucide-react';
import {useEffect, useState, type ReactNode} from 'react';
import {SettingsPage} from '../settings/SettingsPage';
import {Connections} from '../connections/Connections';
import {LiveGuide} from '../live/LiveGuide';
import {useLiveGuide} from '../live/state';
import {useLayout} from '../layout';
import {useLanguage, type MessageKey} from '../i18n';
import {Setup} from '../setup/Setup';
import {CrownMark} from '../brand/Crown';
import {useHub} from '../hub';
import {Transfers} from '../pages/Transfers';
import {DropDocuments} from '../pages/DropDocuments';
import {Documents} from '../pages/Documents';
import {SummaryPage} from '../pages/SummaryPage';
import {Guide} from '../pages/Guide';
import {Web} from '../pages/Web';
import {Help} from '../pages/Help';
import {problemCount} from '../problems';
import {useShellEvent} from '../tauri/hooks';
import {useNavigation, type Page} from './navigation';
import {CommandMenu} from './CommandMenu';

const SCREENS: Record<Page, {icon: LucideIcon; screen: () => ReactNode}> = {
  summary: {icon: House, screen: SummaryPage},
  transfers: {icon: ArrowLeftRight, screen: Transfers},
  documents: {icon: FolderOpen, screen: Documents},
  web: {icon: Globe, screen: Web},
  connections: {icon: Plug, screen: Connections},
  guide: {icon: Compass, screen: Guide},
  settings: {icon: Settings, screen: SettingsPage},
  help: {icon: LifeBuoy, screen: Help},
};

// Tepsi menüsünün eski ekran adları.
const TRAY: Record<string, Page> = {panel: 'web', folders: 'documents', history: 'documents', problems: 'summary', settings: 'settings', program: 'connections'};

/** Menünün altındaki bağlantı durumu. */
function ConnectionStatus() {
  const {t} = useLanguage();
  const {agent, noAnswer, paused, problems} = useHub();
  const [color, key]: ['success' | 'warning' | 'error' | 'neutral', MessageKey] = noAnswer
    ? ['error', 'nav.state_service']
    : agent?.heartbeat_error
      ? ['error', 'nav.state_offline']
      : paused
        ? ['neutral', 'nav.state_paused']
        : problemCount(problems)
          ? ['warning', 'nav.state_look']
          : ['success', 'nav.state_ok'];
  return (
    <div className="connection">
      <StatusDot variant={color} label={t(key)} />
      <div>
        <strong>{agent?.organization?.name}</strong>
        <span>{t(key)}</span>
      </div>
    </div>
  );
}

export function App() {
  const {t} = useLanguage();
  const {page, go} = useNavigation();
  const {layout} = useLayout();
  const m = useHub();
  const {open} = useLiveGuide();
  const [palette, setPalette] = useState(false);
  const [setupDone, setSetupDone] = useState(false);
  useShellEvent('shell://navigate', (name) => {
    const s = TRAY[name];
    if (s) go(s);
  });
  useEffect(() => {
    if (m.agent && !m.agent.signed_in) setSetupDone(false);
  }, [m.agent]);

  if (open) return <LiveGuide />;
  const ready = !!m.agent?.signed_in && m.agent.running;
  if (!ready || (!setupDone && !m.agent?.watches?.length && setupNeeded())) return <Setup onDone={() => setSetupDone(true)} />;
  const counts: Partial<Record<Page, number>> = {
    summary: problemCount(m.problems, 'service'),
    documents: problemCount(m.problems, 'documents'),
    connections: problemCount(m.problems, 'luca', 'sgk'),
    web: m.newDocuments,
  };
  const row = (s: Page) => {
    const Icon = SCREENS[s].icon;
    const n = counts[s] ?? 0;
    const updateReady = s === 'settings' && m.update?.state === 'available';
    return (
      <SideNavItem
        key={s}
        label={t(`nav.${s}`)}
        icon={<Icon size={17} strokeWidth={1.9} aria-hidden />}
        isSelected={s === page}
        onClick={() => go(s)}
        endContent={n ? <Badge variant={s === 'web' ? 'info' : 'warning'} label={n} /> : updateReady ? <Badge variant="info" label={t('nav.update')} /> : undefined}
      />
    );
  };
  const Screen = SCREENS[page].screen;

  return (
    <AppShell
      className="shell"
      contentPadding={0}
      mobileNav={{breakpoint: 'none'}}
      sideNav={
        <SideNav
          className="side-menu"
          header={
            <>
              <div className="brand">
                <CrownMark />
                <span>hakan</span>
              </div>
              <Button className="search" variant="secondary" size="sm" label={t('palette.open')} icon={<Search size={14} aria-hidden />} endContent={<Kbd keys="mod+k" />} onClick={() => setPalette(true)} />
            </>
          }
          footer={
            <>
              <SideNavSection title={t('nav.app')} isHeaderHidden>
                {row('settings')}
                {row('help')}
              </SideNavSection>
              <ConnectionStatus />
            </>
          }
        >
          <SideNavSection title={t('nav.work')} isHeaderHidden>
            {row('summary')}
            {layout.order.filter((s) => !layout.hidden.includes(s)).map(row)}
          </SideNavSection>
        </SideNav>
      }
    >
      <div className="page" data-page={page} key={page}>
        <Screen />
      </div>
      <CommandMenu open={palette} setOpen={setPalette} />
      <DropDocuments />
    </AppShell>
  );
}

const setupNeeded = () => {
  try {
    return localStorage.getItem('hakan.setup.skipped') !== 'true';
  } catch {
    return false;
  }
};
