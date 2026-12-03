import {Badge, type BadgeVariant} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {ProgressBar} from '@astryxdesign/core/ProgressBar';
import {Selector} from '@astryxdesign/core/Selector';
import {Switch} from '@astryxdesign/core/Switch';
import {GitBranch, Moon, RefreshCw} from 'lucide-react';
import {useState} from 'react';
import {useLanguage, type Translate} from '../i18n';
import {errorCodeText} from '../errors';
import {useHub} from '../hub';
import {shell} from '../tauri/shell';
import {useShellEvent} from '../tauri/hooks';
import type {UpdateStatus, UpdateState, DownloadProgress} from '../tauri/types';
import {Group, Row, useAction} from '../common';

const BADGE: Record<UpdateState, BadgeVariant> = {
  disabled: 'neutral',
  idle: 'neutral',
  checking: 'neutral',
  up_to_date: 'success',
  available: 'info',
  downloading: 'info',
  installing: 'info',
  error: 'error',
};

function description(g: UpdateStatus, t: Translate, time: (iso?: string | null) => string): string {
  if (!g.enabled) return t('settings.up_disabled');
  const check = time(g.checked_at);
  const checkedText = check ? ` ${t('settings.up_checked_at', {time: check})}` : '';
  switch (g.state) {
    case 'available':
      return [t('settings.up_available', {version: g.current}), g.notes].filter(Boolean).join(' ');
    case 'error':
      return (g.error_code ? errorCodeText(g.error_code, t) : t('settings.up_error')) + checkedText;
    case 'up_to_date':
      return t('settings.up_up_to_date', {version: g.current}) + checkedText;
    case 'downloading':
      return t('settings.up_downloading', {version: g.available ?? ''});
    case 'installing':
      return t('settings.up_installing');
    case 'checking':
      return t('settings.up_checking');
    default:
      return t('settings.up_idle', {version: g.current});
  }
}

const size = (n: number) => (n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`);

export function Updates() {
  const {t, time} = useLanguage();
  const action = useAction();
  const {update: g, setUpdate: setG} = useHub();
  const [download, setDownload] = useState<DownloadProgress>();
  useShellEvent('updater://progress', setDownload);
  if (!g) return null;

  const installing = g.state === 'downloading' || g.state === 'installing';
  const apply = async (run: () => Promise<UpdateStatus>) => {
    const next = await action(run);
    if (next) setG(next);
  };

  const newVersion = g.state === 'available' || installing;
  return (
    <>
      <section className="version">
        <div className="version-number">
          <strong>{newVersion ? g.available : g.current}</strong>
          <Badge variant={BADGE[g.state]} label={t(`settings.up_badge_${g.state}`)} />
        </div>
        <p aria-live="polite">{description(g, t, time)}</p>
        {installing ? (
          <ProgressBar
            label={t('settings.up_progress')}
            value={download?.downloaded ?? 0}
            max={download?.total || 100}
            isIndeterminate={!download?.total}
            hasValueLabel
            formatValueLabel={(v, m) => `${size(v)} / ${size(m)}`}
          />
        ) : null}
        <div className="buttons">
          {newVersion ? (
            <Button
              label={t('settings.up_install')}
              variant="primary"
              size="lg"
              isDisabled={installing}
              clickAction={async () => {
                await action(shell.installUpdate);
              }}
            />
          ) : null}
          <Button
            label={t('settings.up_check')}
            size="lg"
            icon={<RefreshCw size={15} aria-hidden />}
            isDisabled={!g.enabled || installing || g.state === 'checking'}
            clickAction={() => apply(shell.checkUpdate)}
          />
        </div>
      </section>
      <Group>
        <Row
          icon={GitBranch}
          title={t('settings.up_channel')}
          description={t('settings.up_channel_note')}
          end={
            <Selector
              label={t('settings.up_channel')}
              isLabelHidden
              value={g.channel}
              isDisabled={!g.enabled}
              width={190}
              options={[
                {value: 'stable', label: t('settings.up_stable')},
                {value: 'beta', label: t('settings.up_beta')},
              ]}
              changeAction={(channel) => apply(() => shell.setUpdateChannel(channel))}
            />
          }
        />
        <Row
          icon={Moon}
          title={t('settings.up_night')}
          description={t('settings.up_night_note')}
          end={
            <Switch
              label={t('settings.up_night')}
              isLabelHidden
              value={g.night_install ?? false}
              isDisabled={!g.enabled}
              changeAction={(open) => apply(() => shell.nightInstall(open))}
            />
          }
        />
      </Group>
    </>
  );
}
