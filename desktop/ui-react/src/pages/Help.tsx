import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {MetadataList, MetadataListItem} from '@astryxdesign/core/MetadataList';
import {Compass, FileDown} from 'lucide-react';
import {useState} from 'react';
import {lastTechnicalError} from '../errors';
import {LANGUAGES, useLanguage} from '../i18n';
import {useNavigation} from '../shell/navigation';
import {shell} from '../tauri/shell';
import {useShellValue, useShellEvent} from '../tauri/hooks';
import type {InvoiceSummary} from '../tauri/types';
import {Group, PageHeader, Row, useAction} from '../common';
import {TeachScreens} from './TeachScreens';

function Details({rows}: {rows: [string, string | number | undefined][]}) {
  return (
    <MetadataList className="details">
      {rows
        .filter(([, d]) => d)
        .map(([name, d]) => (
          <MetadataListItem key={name} label={name}>
            {d}
          </MetadataListItem>
        ))}
    </MetadataList>
  );
}

const fileName = (path: string) => path.split(/[\\/]/).pop() || path;

function InvoiceCheck() {
  const {t, language} = useLanguage();
  const [result, setResult] = useState<{file: string; invoice?: InvoiceSummary}>();
  useShellEvent('tauri://drag-drop', ({paths}) => {
    const path = paths?.length === 1 ? paths[0] : undefined;
    if (!path?.toLowerCase().endsWith('.xml')) return;
    const file = fileName(path);
    shell.inspectInvoice(path).then(
      (invoice) => setResult({file, invoice}),
      () => setResult({file}),
    );
  });
  const f = result?.invoice;
  const amount = Number(f?.payable);
  return (
    <Group title={t('settings.ubl_title')}>
      {result && !f ? <Banner status="error" title={t('settings.ubl_bad')} description={result.file} /> : null}
      {f ? (
        <Details
          rows={[
            [t('settings.ubl_file'), result?.file],
            [t('settings.ubl_id'), f.id],
            [t('settings.ubl_profile'), [f.profile, f.type].filter(Boolean).join(' / ')],
            [t('settings.ubl_supplier'), f.supplier],
            [t('settings.ubl_customer'), f.customer],
            [
              t('settings.ubl_payable'),
              f.payable && !Number.isNaN(amount)
                ? `${amount.toLocaleString(LANGUAGES[language].label, {minimumFractionDigits: 2})} ${f.currency ?? ''}`.trim()
                : f.payable,
            ],
          ]}
        />
      ) : null}
      <div className="drop-area">
        <FileDown size={22} strokeWidth={1.7} aria-hidden />
        <strong>{t('settings.ubl_drop')}</strong>
        <span>{t('settings.ubl_note')}</span>
      </div>
    </Group>
  );
}

export function Help() {
  const {t} = useLanguage();
  const action = useAction();
  const {go} = useNavigation();
  const [service, setService, refresh] = useShellValue(shell.service);
  const [update] = useShellValue(shell.update);
  useShellEvent('sidecar://health', (problem) => setService((h) => (h ? {...h, problem} : h)));
  const b = service?.ready;
  return (
    <>
      <PageHeader title={t('nav.help')} description={t('help.intro')} />
      <Group>
        <Row icon={Compass} title={t('nav.guide')} description={t('help.guide_note')} end={<Button label={t('help.guide_open')} onClick={() => go('guide')} />} />
      </Group>
      <TeachScreens />
      <InvoiceCheck />
      <Group title={t('help.support')} description={t('settings.adv_note')}>
        <Details
          rows={[
            [t('settings.adv_app'), update?.current],
            [t('settings.adv_service'), service?.alive ? t('settings.adv_running', {version: b?.version ?? ''}) : t('settings.adv_stopped')],
            [t('settings.adv_platform'), b?.os ? `${b.os} / ${b.arch}` : undefined],
            [t('settings.adv_pid'), b?.pid],
            [t('settings.adv_log'), t('settings.adv_log_value')],
            [t('settings.adv_problem'), service?.problem?.detail],
            [t('settings.adv_last_error'), lastTechnicalError()],
          ]}
        />
        <div className="buttons group-footer">
          <Button
            label={t('settings.adv_ping')}
            clickAction={async () => {
              await action(shell.probe, 'settings.adv_ping_ok');
              // Son teknik hata satırı da yenilenir.
              await refresh();
            }}
          />
          <Button
            label={t('settings.adv_restart')}
            clickAction={async () => {
              await action(shell.restartService, 'settings.adv_restart_ok');
              await refresh();
            }}
          />
        </div>
      </Group>
    </>
  );
}
