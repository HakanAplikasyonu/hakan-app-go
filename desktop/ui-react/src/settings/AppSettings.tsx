import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Button} from '@astryxdesign/core/Button';
import {Switch} from '@astryxdesign/core/Switch';
import {BellRing, FileWarning, FolderDown, LogOut, Power, Server} from 'lucide-react';
import {useState} from 'react';
import {useLanguage} from '../i18n';
import {useHub} from '../hub';
import {Group, Row, useAction} from '../common';
import {shell} from '../tauri/shell';
import {useShellValue} from '../tauri/hooks';

export function App() {
  const {t, time} = useLanguage();
  const action = useAction();
  const [setting, setSetting] = useShellValue(shell.settings);
  const {agent, refresh, office, setOffice, notifications, setNotifications} = useHub();
  const [signOutAsked, setSignOutAsked] = useState(false);
  const lastSync = time(agent?.last_heartbeat);
  return (
    <>
      <Group title={t('settings.run_title')}>
        <Row
          icon={Power}
          title={t('settings.autostart')}
          description={t('settings.tray_note')}
          end={
            <Switch
              label={t('settings.autostart')}
              isLabelHidden
              value={setting?.autostart ?? false}
              isDisabled={!setting}
              changeAction={async (open) => {
                const autostart = await action(() => shell.setAutostart(open));
                if (autostart !== undefined) setSetting((a) => (a ? {...a, autostart} : a));
              }}
            />
          }
        />
        <Row
          icon={FolderDown}
          title={t('settings.dl_title')}
          description={<span className={office?.download_dir ? 'path' : undefined}>{office?.download_dir ?? t('settings.dl_default')}</span>}
          end={
            <>
              {office?.download_dir ? (
                <Button
                  label={t('settings.dl_reset')}
                  variant="ghost"
                  clickAction={async () => {
                    const o = await action(shell.clearDownloadFolder);
                    if (o) setOffice(o);
                  }}
                />
              ) : null}
              <Button
                label={t('settings.dl_pick')}
                clickAction={async () => {
                  const o = await action(shell.pickDownloadFolder);
                  if (o) setOffice(o);
                }}
              />
            </>
          }
        />
      </Group>

      <Group title={t('settings.notify_title')}>
        <Row
          icon={FileWarning}
          title={t('settings.notify_problem')}
          description={t('settings.notify_problem_note')}
          end={<Switch label={t('settings.notify_problem')} isLabelHidden value={notifications.problem} onChange={(problem) => setNotifications({...notifications, problem})} />}
        />
        <Row
          icon={BellRing}
          title={t('settings.notify_luca')}
          description={t('settings.notify_luca_note')}
          end={<Switch label={t('settings.notify_luca')} isLabelHidden value={notifications.luca} onChange={(luca) => setNotifications({...notifications, luca})} />}
        />
      </Group>

      {agent?.signed_in ? (
        <Group title={t('settings.account_title')}>
          <Row
            icon={Server}
            title={agent.organization?.name ?? t('settings.account_title')}
            description={[agent.agent_name, lastSync && t('settings.last_sync', {time: lastSync})].filter(Boolean).join(', ')}
            end={<Button label={t('settings.sign_out')} variant="ghost" icon={<LogOut size={15} aria-hidden />} onClick={() => setSignOutAsked(true)} />}
          />
        </Group>
      ) : null}

      <AlertDialog
        isOpen={signOutAsked}
        onOpenChange={setSignOutAsked}
        title={t('settings.sign_out')}
        description={t('settings.sign_out_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('settings.sign_out')}
        onAction={async () => {
          await action(shell.signOut);
          setSignOutAsked(false);
          await refresh();
        }}
      />
    </>
  );
}
