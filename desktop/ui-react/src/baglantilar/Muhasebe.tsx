// Logo ve Mikro: veritabanı bağlantısını dener, geçen ayı önizler. Yalnızca
// okur; bilgiler kaydedilmez.
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {SegmentedControl, SegmentedControlItem} from '@astryxdesign/core/SegmentedControl';
import {Table} from '@astryxdesign/core/Table';
import {TextInput} from '@astryxdesign/core/TextInput';
import {useState, type FormEvent} from 'react';
import {DILLER, useDil, type Anahtar} from '../i18n';
import {Grup, useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import type {KaynakDenemesi, KaynakOnizleme} from '../tauri/turler';
import {BaglantiBasi} from './BaglantiBasi';

const BOS = {host: '', database: '', user: '', password: '', firm_no: '', period_no: '', port: ''};
const YON: Record<string, Anahtar> = {sales: 'connections.dir_sales', purchase: 'connections.dir_purchase'};

export function Muhasebe({program}: {program: 'logo' | 'mikro'}) {
  const {t, dil} = useDil();
  const islem = useIslem();
  const [surum, setSurum] = useState('logo_tiger');
  const [f, setF] = useState(BOS);
  const [deneme, setDeneme] = useState<KaynakDenemesi>();
  const [onizleme, setOnizleme] = useState<KaynakOnizleme>();
  const [bekliyor, setBekliyor] = useState(false);
  const etiket = DILLER[dil].etiket;
  const simdi = new Date();
  const bas = new Date(Date.UTC(simdi.getFullYear(), simdi.getMonth() - 1, 1));
  const son = new Date(Date.UTC(simdi.getFullYear(), simdi.getMonth(), 1));

  const ayar = () => {
    const port = Number(f.port);
    return {
      kind: program === 'mikro' ? 'mikro' : surum,
      host: f.host.trim(),
      database: f.database.trim(),
      user: f.user.trim(),
      password: f.password,
      ...(port ? {port} : {}),
      ...(program === 'logo' ? {firm_no: f.firm_no.trim(), period_no: f.period_no.trim()} : {}),
    };
  };
  const dene = async (e: FormEvent) => {
    e.preventDefault();
    setBekliyor(true);
    setOnizleme(undefined);
    setDeneme(await islem(() => kabuk.kaynakDene(ayar())));
    setBekliyor(false);
  };
  const alan = (ad: keyof typeof BOS, etiketi: Anahtar, ek: {tur?: 'password'; ornek?: string} = {}) => (
    <TextInput label={t(etiketi)} type={ek.tur ?? 'text'} placeholder={ek.ornek} value={f[ad]} onChange={(v) => setF((o) => ({...o, [ad]: v}))} autoComplete={ek.tur ? 'new-password' : 'off'} hasSpellCheck={false} size="lg" />
  );
  const eksik = deneme?.missing ?? [];
  const tablo = deneme?.tables?.length ?? 0;
  const para = (v?: string) => (v && !Number.isNaN(Number(v)) ? Number(v).toLocaleString(etiket, {minimumFractionDigits: 2, maximumFractionDigits: 2}) : '');
  const hazir = f.host.trim() && f.database.trim() && f.user.trim() && f.password;

  return (
    <>
      <BaglantiBasi baslik={t(`connections.${program}`)} aciklama={t(`connections.${program}_intro`)} />
      <Grup aciklama={t('connections.source_note')}>
        <form className="form" onSubmit={dene} autoComplete="off">
          {program === 'logo' ? (
            <div className="form-tam">
              <SegmentedControl label={t('connections.logo_kind')} value={surum} onChange={setSurum}>
                <SegmentedControlItem value="logo_tiger" label={t('connections.logo_tiger')} />
                <SegmentedControlItem value="logo_go" label={t('connections.logo_go')} />
              </SegmentedControl>
            </div>
          ) : null}
          {alan('host', 'connections.src_host', {ornek: 'OFIS-PC\\SQLEXPRESS'})}
          {alan('database', 'connections.src_database')}
          {alan('user', 'settings.luca_user')}
          {alan('password', 'settings.luca_password', {tur: 'password'})}
          {program === 'logo' ? alan('firm_no', 'connections.src_firm', {ornek: '001'}) : null}
          {program === 'logo' ? alan('period_no', 'connections.src_period', {ornek: '01'}) : null}
          {alan('port', 'connections.src_port', {ornek: '1433'})}
          <div className="form-tam dugmeler">
            <Button type="submit" variant="primary" size="lg" label={t('connections.src_test')} isDisabled={!hazir} isLoading={bekliyor} />
            <Button
              size="lg"
              label={t('connections.src_preview')}
              isDisabled={!hazir}
              clickAction={async () => {
                setDeneme(undefined);
                setOnizleme(await islem(() => kabuk.kaynakOnizle(ayar(), bas.toISOString().slice(0, 10), son.toISOString().slice(0, 10))));
              }}
            />
          </div>
        </form>
      </Grup>
      {deneme ? (
        <Banner
          status={deneme.ok ? 'success' : 'warning'}
          title={t(deneme.ok ? 'connections.src_ok' : 'connections.src_partial', {found: tablo - eksik.length, total: tablo})}
          description={[eksik.length ? t('connections.src_missing', {tables: eksik.join(', ')}) : '', deneme.invoice_query_error ? t('connections.src_query') : ''].filter(Boolean).join(' ') || undefined}
        />
      ) : null}
      {onizleme ? (
        <Grup
          baslik={t('connections.src_month', {month: bas.toLocaleDateString(etiket, {month: 'long', year: 'numeric', timeZone: 'UTC'}), count: onizleme.total})}
          aciklama={[
            t('connections.src_split', {sales: onizleme.by_direction?.sales ?? 0, purchase: onizleme.by_direction?.purchase ?? 0}),
            onizleme.truncated ? t('connections.src_truncated') : '',
            onizleme.total > 10 ? t('connections.src_first') : '',
          ]
            .filter(Boolean)
            .join(' ')}
        >
          <Table
            data={(onizleme.sample ?? []).slice(0, 10).map((x, i) => ({
              id: String(i),
              no: x.doc_no || x.internal_no || '',
              tarih: x.date ? new Date(x.date).toLocaleDateString(etiket, {timeZone: 'UTC'}) : '',
              tur: [t(YON[x.direction ?? ''] ?? 'connections.dir_unknown'), x.cancelled ? t('connections.src_cancelled') : ''].filter(Boolean).join(', '),
              taraf: x.counterparty_title ?? '',
              tutar: para(x.totals?.net ?? x.totals?.amount),
            }))}
            idKey="id"
            columns={[
              {key: 'no', header: t('connections.col_no')},
              {key: 'tarih', header: t('connections.col_date')},
              {key: 'tur', header: t('connections.col_kind')},
              {key: 'taraf', header: t('connections.col_party')},
              {key: 'tutar', header: t('connections.col_total'), align: 'end'},
            ]}
          />
        </Grup>
      ) : null}
    </>
  );
}
