import {Tab, TabList} from '@astryxdesign/core/TabList';
import type {ReactNode} from 'react';
import {useLanguage, type MessageKey} from '../i18n';
import {useNavigation, type SettingsSection} from '../shell/navigation';
import {PageHeader} from '../common';
import {Layout} from './LayoutSettings';
import {Appearance} from './AppearanceSettings';
import {Permissions} from './Permissions';
import {Updates} from './UpdateSettings';
import {App} from './AppSettings';

const SECTIONS: Record<SettingsSection, {title: MessageKey; screen: () => ReactNode}> = {
  app: {title: 'settings.nav_app', screen: App},
  permissions: {title: 'permissions.title', screen: Permissions},
  appearance: {title: 'settings.nav_look', screen: Appearance},
  layout: {title: 'settings.nav_layout', screen: Layout},
  update: {title: 'settings.nav_update', screen: Updates},
};

export function SettingsPage() {
  const {t} = useLanguage();
  const {sub, go} = useNavigation();
  const selected = sub && sub in SECTIONS ? (sub as SettingsSection) : 'app';
  const Screen = SECTIONS[selected].screen;
  return (
    <>
      <PageHeader title={t('settings.title')} />
      <TabList value={selected} onChange={(b) => go('settings', b as SettingsSection)} aria-label={t('settings.title')} hasDivider>
        {(Object.keys(SECTIONS) as SettingsSection[]).map((b) => (
          <Tab key={b} value={b} label={t(SECTIONS[b].title)} />
        ))}
      </TabList>
      <Screen />
    </>
  );
}
