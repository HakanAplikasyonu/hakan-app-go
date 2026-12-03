// Logo ve Mikro: veritabanı bağlantısını dener, geçen ayı önizler. Yalnızca
// okur; bilgiler kaydedilmez.
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {SegmentedControl, SegmentedControlItem} from '@astryxdesign/core/SegmentedControl';
import {Table} from '@astryxdesign/core/Table';
import {TextInput} from '@astryxdesign/core/TextInput';
import {useState, type FormEvent} from 'react';
import {LANGUAGES, useLanguage, type MessageKey} from '../i18n';
import {Group, useAction} from '../common';
import {shell} from '../tauri/shell';
import type {SourceTest, SourcePreview} from '../tauri/types';
import {ConnectionHeader} from './ConnectionHeader';

const EMPTY = {host: '', database: '', user: '', password: '', firm_no: '', period_no: '', port: ''};
const DIRECTIONS: Record<string, MessageKey> = {sales: 'connections.dir_sales', purchase: 'connections.dir_purchase'};

export function Accounting({program}: {program: 'logo' | 'mikro'}) {
  const {t, language} = useLanguage();
  const action = useAction();
  const [version, setVersion] = useState('logo_tiger');
  const [f, setF] = useState(EMPTY);
  const [result, setResult] = useState<SourceTest>();
  const [preview, setPreview] = useState<SourcePreview>();
  const [waiting, setWaiting] = useState(false);
  const locale = LANGUAGES[language].label;
  const now = new Date();
  const from = new Date(Date.UTC(now.getFullYear(), now.getMonth() - 1, 1));
  const until = new Date(Date.UTC(now.getFullYear(), now.getMonth(), 1));

  const setting = () => {
    const port = Number(f.port);
    return {
      kind: program === 'mikro' ? 'mikro' : version,
      host: f.host.trim(),
      database: f.database.trim(),
      user: f.user.trim(),
      password: f.password,
      ...(port ? {port} : {}),
      ...(program === 'logo' ? {firm_no: f.firm_no.trim(), period_no: f.period_no.trim()} : {}),
    };
  };
  const test = async (e: FormEvent) => {
    e.preventDefault();
    setWaiting(true);
    setPreview(undefined);
    setResult(await action(() => shell.testSource(setting())));
    setWaiting(false);
  };
  const field = (name: keyof typeof EMPTY, fieldLabel: MessageKey, extra: {kind?: 'password'; sample?: string} = {}) => (
    <TextInput label={t(fieldLabel)} type={extra.kind ?? 'text'} placeholder={extra.sample} value={f[name]} onChange={(v) => setF((o) => ({...o, [name]: v}))} autoComplete={extra.kind ? 'new-password' : 'off'} hasSpellCheck={false} size="lg" />
  );
  const missing = result?.missing ?? [];
  const table = result?.tables?.length ?? 0;
  const money = (v?: string) => (v && !Number.isNaN(Number(v)) ? Number(v).toLocaleString(locale, {minimumFractionDigits: 2, maximumFractionDigits: 2}) : '');
  const ready = f.host.trim() && f.database.trim() && f.user.trim() && f.password;

  return (
    <>
      <ConnectionHeader title={t(`connections.${program}`)} description={t(`connections.${program}_intro`)} />
      <Group description={t('connections.source_note')}>
        <form className="form" onSubmit={test} autoComplete="off">
          {program === 'logo' ? (
            <div className="form-full">
              <SegmentedControl label={t('connections.logo_kind')} value={version} onChange={setVersion}>
                <SegmentedControlItem value="logo_tiger" label={t('connections.logo_tiger')} />
                <SegmentedControlItem value="logo_go" label={t('connections.logo_go')} />
              </SegmentedControl>
            </div>
          ) : null}
          {field('host', 'connections.src_host', {sample: 'OFIS-PC\\SQLEXPRESS'})}
          {field('database', 'connections.src_database')}
          {field('user', 'settings.luca_user')}
          {field('password', 'settings.luca_password', {kind: 'password'})}
          {program === 'logo' ? field('firm_no', 'connections.src_firm', {sample: '001'}) : null}
          {program === 'logo' ? field('period_no', 'connections.src_period', {sample: '01'}) : null}
          {field('port', 'connections.src_port', {sample: '1433'})}
          <div className="form-full buttons">
            <Button type="submit" variant="primary" size="lg" label={t('connections.src_test')} isDisabled={!ready} isLoading={waiting} />
            <Button
              size="lg"
              label={t('connections.src_preview')}
              isDisabled={!ready}
              clickAction={async () => {
                setResult(undefined);
                setPreview(await action(() => shell.previewSource(setting(), from.toISOString().slice(0, 10), until.toISOString().slice(0, 10))));
              }}
            />
          </div>
        </form>
      </Group>
      {result ? (
        <Banner
          status={result.ok ? 'success' : 'warning'}
          title={t(result.ok ? 'connections.src_ok' : 'connections.src_partial', {found: table - missing.length, total: table})}
          description={[missing.length ? t('connections.src_missing', {tables: missing.join(', ')}) : '', result.invoice_query_error ? t('connections.src_query') : ''].filter(Boolean).join(' ') || undefined}
        />
      ) : null}
      {preview ? (
        <Group
          title={t('connections.src_month', {month: from.toLocaleDateString(locale, {month: 'long', year: 'numeric', timeZone: 'UTC'}), count: preview.total})}
          description={[
            t('connections.src_split', {sales: preview.by_direction?.sales ?? 0, purchase: preview.by_direction?.purchase ?? 0}),
            preview.truncated ? t('connections.src_truncated') : '',
            preview.total > 10 ? t('connections.src_first') : '',
          ]
            .filter(Boolean)
            .join(' ')}
        >
          <Table
            data={(preview.sample ?? []).slice(0, 10).map((x, i) => ({
              id: String(i),
              no: x.doc_no || x.internal_no || '',
              date: x.date ? new Date(x.date).toLocaleDateString(locale, {timeZone: 'UTC'}) : '',
              kind: [t(DIRECTIONS[x.direction ?? ''] ?? 'connections.dir_unknown'), x.cancelled ? t('connections.src_cancelled') : ''].filter(Boolean).join(', '),
              side: x.counterparty_title ?? '',
              amount: money(x.totals?.net ?? x.totals?.amount),
            }))}
            idKey="id"
            columns={[
              {key: 'no', header: t('connections.col_no')},
              {key: 'date', header: t('connections.col_date')},
              {key: 'kind', header: t('connections.col_kind')},
              {key: 'side', header: t('connections.col_party')},
              {key: 'amount', header: t('connections.col_total'), align: 'end'},
            ]}
          />
        </Group>
      ) : null}
    </>
  );
}
