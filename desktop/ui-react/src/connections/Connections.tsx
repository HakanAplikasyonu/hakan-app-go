import {Badge, type BadgeVariant} from '@astryxdesign/core/Badge';
import {ClickableCard} from '@astryxdesign/core/ClickableCard';
import {Building2, ChevronRight, Database, FolderOutput, ShieldCheck, type LucideIcon} from 'lucide-react';
import type {ReactNode} from 'react';
import {useLanguage, type MessageKey} from '../i18n';
import {useNavigation, type ConnectionName} from '../shell/navigation';
import {useHub} from '../hub';
import {PageHeader} from '../common';
import {problemCount} from '../problems';
import {TransferFolders} from './TransferFolders';
import {ConnectionHeader} from './ConnectionHeader';
import {Luca} from './Luca';
import {Accounting} from './Accounting';
import {Sgk} from './Sgk';

function Zirve() {
  const {t} = useLanguage();
  return (
    <>
      <ConnectionHeader title={t('connections.zirve')} description={t('connections.zirve_intro')} />
      <TransferFolders program="zirve" />
    </>
  );
}

const SCREENS: Record<ConnectionName, () => ReactNode> = {
  luca: Luca,
  sgk: Sgk,
  zirve: Zirve,
  logo: () => <Accounting program="logo" />,
  mikro: () => <Accounting program="mikro" />,
};
const ICONS: Record<ConnectionName, LucideIcon> = {luca: Building2, sgk: ShieldCheck, zirve: FolderOutput, logo: Database, mikro: Database};

export function Connections() {
  const {t} = useLanguage();
  const {sub, go} = useNavigation();
  const m = useHub();
  if (sub && sub in SCREENS) {
    const Screen = SCREENS[sub as ConnectionName];
    return <Screen />;
  }
  const folder = (p: string) => (m.agent?.transfer_targets ?? []).filter((k) => k.driver === p).length;
  const lucaInstalled = !!m.lucaLogin?.saved || !!m.helper?.enabled || folder('luca') > 0;
  const status = (name: ConnectionName): [BadgeVariant, MessageKey, number?] => {
    switch (name) {
      case 'luca':
        return !lucaInstalled ? ['neutral', 'connections.set_up'] : problemCount(m.problems, 'luca') ? ['warning', 'connections.look'] : ['success', 'connections.ready'];
      case 'sgk':
        return !m.sgkLogins.length ? ['neutral', 'connections.set_up'] : problemCount(m.problems, 'sgk') ? ['warning', 'connections.look'] : ['success', 'connections.workplaces', m.sgkLogins.length];
      case 'zirve':
        return folder('zirve') ? ['success', 'connections.folders', folder('zirve')] : ['neutral', 'connections.set_up'];
      default:
        return ['neutral', 'connections.try'];
    }
  };
  const card = (name: ConnectionName) => {
    const Icon = ICONS[name];
    const [color, text, count] = status(name);
    return (
      <ClickableCard key={name} className="connection-card" label={`${t(`connections.${name}`)}: ${t(text, {count: count ?? 0})}`} onClick={() => go('connections', name)}>
        <span className="row-icon">
          <Icon size={18} strokeWidth={1.9} aria-hidden />
        </span>
        <span className="row-text">
          <strong>{t(`connections.${name}`)}</strong>
          <span className="row-description">{t(`connections.${name}_intro`)}</span>
        </span>
        <Badge variant={color} label={t(text, {count: count ?? 0})} />
        <ChevronRight size={16} aria-hidden />
      </ClickableCard>
    );
  };
  return (
    <>
      <PageHeader title={t('nav.connections')} description={t('connections.intro')} />
      <section className="connection-list" aria-label={t('connections.main')}>
        {(['luca', 'sgk'] as const).map(card)}
      </section>
      <section className="connection-list">
        <h2>{t('connections.programs')}</h2>
        {(['zirve', 'logo', 'mikro'] as const).map(card)}
      </section>
    </>
  );
}
