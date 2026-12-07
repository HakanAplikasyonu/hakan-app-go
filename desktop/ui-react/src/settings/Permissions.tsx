// İzinler (#1045): HAKAN'ın neye izni var, neden gerekiyor, şu an ne durumda.
// Durum her bakışta sistemden okunur; pencereye dönünce kendiliğinden yenilenir.
import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Badge, type BadgeVariant} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {BellRing, FolderOpen, KeyRound, Plug, Power, type LucideIcon} from 'lucide-react';
import {useCallback, useEffect, useState, type ReactNode} from 'react';
import {ConsentRow} from '../connections/ConsentRow';
import {folderLabel, useHub} from '../hub';
import {useLanguage} from '../i18n';
import {Group, Row, useAction} from '../common';
import {folderCause} from '../problems';
import {useNavigation} from '../shell/navigation';
import {useShellEvent, useShellValue} from '../tauri/hooks';
import {shell} from '../tauri/shell';
import type {Access, GatewayClient, PermissionStates} from '../tauri/types';

/** Klasör yerinde değilse sorun izin değildir; ayrı söylenir. */
type State = Access | 'missing';
const COLORS: Record<State, BadgeVariant> = {missing: 'warning', granted: 'success', denied: 'warning', not_asked: 'neutral', off: 'neutral', unknown: 'neutral'};

interface System {
  states?: PermissionStates;
  refresh: () => Promise<void>;
}

/** Sistem izinleri; kullanıcı sistem ayarlarından dönünce yeniden okunur. */
export function usePermissions(): System {
  const [states, , refresh] = useShellValue(shell.permissions);
  useShellEvent('tauri://focus', () => void refresh());
  return {states, refresh};
}

function Permission({icon, title, why, state, action}: {icon: LucideIcon; title: string; why: string; state: State; action?: ReactNode}) {
  const {t} = useLanguage();
  return (
    <Row
      icon={icon}
      title={title}
      description={why}
      end={
        <>
          <Badge variant={COLORS[state]} label={t(`permissions.state_${state}`)} />
          {action}
        </>
      }
    />
  );
}

export function NotificationRow({system: {states, refresh}}: {system: System}) {
  const {t} = useLanguage();
  const action = useAction();
  const state = states?.notifications ?? 'unknown';
  // Sistem soruyu gösteremedi (#1079): kullanıcı Sistem Ayarları'na yönlendirilir.
  const [blocked, setBlocked] = useState(false);
  const open = <Button label={t('permissions.open')} aria-label={`${t('permissions.open')}: ${t('permissions.notifications')}`} clickAction={async () => void (await action(() => shell.openPermission('notifications')))} />;
  const fix =
    state === 'not_asked' && !blocked ? (
      <Button
        label={t('permissions.ask')}
        aria-label={`${t('permissions.ask')}: ${t('permissions.notifications')}`}
        variant="primary"
        clickAction={async () => {
          if ((await action(shell.requestNotifications)) === undefined) setBlocked(true);
          await refresh();
        }}
      />
    ) : state === 'denied' || state === 'not_asked' ? (
      open
    ) : null;
  return <Permission icon={BellRing} title={t('permissions.notifications')} why={t(blocked && state === 'not_asked' ? 'permissions.notifications_blocked' : 'permissions.notifications_why')} state={state} action={fix} />;
}

export function AutostartRow({system: {states, refresh}}: {system: System}) {
  const {t} = useLanguage();
  const action = useAction();
  const state = states?.autostart ?? 'unknown';
  const fix =
    state === 'off' ? (
      <Button
        label={t('permissions.turn_on')}
        aria-label={`${t('permissions.turn_on')}: ${t('permissions.autostart')}`}
        variant="primary"
        clickAction={async () => {
          await action(() => shell.setAutostart(true));
          await refresh();
        }}
      />
    ) : state === 'denied' ? (
      <Button label={t('permissions.open')} aria-label={`${t('permissions.open')}: ${t('permissions.autostart')}`} clickAction={async () => void (await action(() => shell.openPermission('autostart')))} />
    ) : null;
  return <Permission icon={Power} title={t('permissions.autostart')} why={t('permissions.autostart_why')} state={state} action={fix} />;
}

function FolderRow({system}: {system: System}) {
  const {t} = useLanguage();
  const action = useAction();
  const {go} = useNavigation();
  const {agent} = useHub();
  const folders = agent?.watches ?? [];
  if (!folders.length) return null;
  const bad = folders.filter((k) => k.activity?.folder_error);
  const denied = bad.some((k) => folderCause(k) === 'denied');
  return (
    <Permission
      icon={FolderOpen}
      title={t('permissions.folders')}
      why={[bad.length ? t('permissions.folders_bad', {names: bad.map(folderLabel).join(', ')}) : '', t('permissions.folders_why')].filter(Boolean).join(' ')}
      state={denied ? 'denied' : bad.length ? 'missing' : 'granted'}
      action={
        !bad.length ? null : denied && system.states?.folder_page ? (
          <Button label={t('permissions.open')} aria-label={`${t('permissions.open')}: ${t('permissions.folders')}`} clickAction={async () => void (await action(() => shell.openPermission('folders')))} />
        ) : (
          <Button label={t('permissions.folders_go')} onClick={() => go('documents')} />
        )
      }
    />
  );
}

function VaultRow() {
  const {t} = useLanguage();
  const {go} = useNavigation();
  const {lucaLogin, sgkLogins} = useHub();
  if (!lucaLogin?.saved && !lucaLogin?.problem && !sgkLogins.length) return null;
  return (
    <Permission
      icon={KeyRound}
      title={t('permissions.vault')}
      why={t('permissions.vault_why')}
      state={lucaLogin?.problem ? 'denied' : 'granted'}
      action={lucaLogin?.problem ? <Button label={t('permissions.vault_fix')} onClick={() => go('connections', 'luca')} /> : null}
    />
  );
}

function Clients() {
  const {t} = useLanguage();
  const action = useAction();
  const [answer, setAnswer, refresh] = useShellValue(shell.gatewayClients);
  const [toRemove, setToRemove] = useState<GatewayClient>();
  useShellEvent('tauri://focus', () => void refresh());
  if (!answer?.clients?.length) return null;
  return (
    <Group title={t('permissions.clients')} description={t('permissions.clients_note')}>
      {answer.clients.map((c) => (
        <Row
          key={c.id}
          icon={Plug}
          title={c.name}
          description={t(c.approved ? 'permissions.client_allowed' : 'permissions.client_pending', {id: c.fingerprint})}
          end={
            <>
              {c.approved ? (
                <Badge variant="success" label={t('permissions.state_granted')} />
              ) : (
                <Button
                  label={t('permissions.ask')}
                  aria-label={`${t('permissions.ask')}: ${c.name}`}
                  variant="primary"
                  clickAction={async () => {
                    const next = await action(() => shell.approveClient(c.id));
                    if (next) setAnswer(next);
                  }}
                />
              )}
              <Button label={t('permissions.client_remove')} aria-label={`${t('permissions.client_remove')}: ${c.name}`} variant="ghost" onClick={() => setToRemove(c)} />
            </>
          }
        />
      ))}
      <AlertDialog
        isOpen={!!toRemove}
        onOpenChange={(open) => {
          if (!open) setToRemove(undefined);
        }}
        title={t('permissions.client_remove_title', {name: toRemove?.name ?? ''})}
        description={t('permissions.client_remove_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('permissions.client_remove')}
        onAction={async () => {
          if (!toRemove) return;
          const next = await action(() => shell.removeClient(toRemove.id), 'permissions.client_removed');
          if (next) setAnswer(next);
          setToRemove(undefined);
        }}
      />
    </Group>
  );
}

export function Permissions() {
  const {t} = useLanguage();
  const system = usePermissions();
  const {helper, lucaLogin, refresh} = useHub();
  const look = useCallback(() => void shell.checkFolders().then(refresh, () => undefined), [refresh]);
  useEffect(look, [look]);
  useShellEvent('tauri://focus', look);
  return (
    <>
      <Group title={t('permissions.computer')} description={t('permissions.intro')}>
        <NotificationRow system={system} />
        <AutostartRow system={system} />
        <FolderRow system={system} />
        <VaultRow />
      </Group>
      {helper?.office?.consent || lucaLogin?.saved ? (
        <Group title={t('permissions.office')}>
          <ConsentRow why={t('permissions.consent_why')} />
        </Group>
      ) : null}
      <Clients />
    </>
  );
}
