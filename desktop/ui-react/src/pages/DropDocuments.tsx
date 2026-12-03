// Pencereye bırakılan dosyalar: mükellef, dönem ve tür seçilir, belgeler
// ofise gönderilir. Tek klasör bırakılırsa izlemeye de alınabilir.
import {Button} from '@astryxdesign/core/Button';
import {Dialog, DialogHeader} from '@astryxdesign/core/Dialog';
import {Selector} from '@astryxdesign/core/Selector';
import {useToast} from '@astryxdesign/core/Toast';
import {useState, type FormEvent} from 'react';
import {readStore, writeStore} from '../storage';
import {LANGUAGES, useLanguage} from '../i18n';
import {useNavigation} from '../shell/navigation';
import {folderName, useHub} from '../hub';
import {useAction} from '../common';
import {shell} from '../tauri/shell';
import {useShellEvent} from '../tauri/hooks';
import {AddFolder} from './Documents';
import {TaxpayerPicker} from './TaxpayerPicker';

const KINDS = ['invoice', 'z_report', 'expense', 'bank_statement', 'other'] as const;
type DocumentKind = (typeof KINDS)[number];
const looksLikeFolder = (p: string) => !/\.[a-z0-9]{2,5}$/i.test(p);

/** Son 24 ay, en yeni önce. */
export function periods(label: string, now = new Date()) {
  return Array.from({length: 24}, (_, i) => {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
    const name = d.toLocaleDateString(label, {month: 'long', year: 'numeric'});
    return {value: `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`, label: name.charAt(0).toLocaleUpperCase(label) + name.slice(1)};
  });
}

export function DropDocuments() {
  const {t, language} = useLanguage();
  const notify = useToast();
  const action = useAction();
  const {page, go} = useNavigation();
  const {taxpayers} = useHub();
  const [paths, setPaths] = useState<string[]>([]);
  const [taxpayer, setTaxpayer] = useState('');
  const options = periods(LANGUAGES[language].label);
  const [period, setPeriod] = useState(options[0]!.value);
  const [kind, setKind] = useState<DocumentKind>('invoice');
  const [toWatch, setToWatch] = useState<string>();
  const [waiting, setWaiting] = useState(false);

  useShellEvent('tauri://drag-drop', ({paths}) => {
    if (!paths?.length) return;
    // Yardım ekranında tek e-Fatura dosyası yalnızca okunur.
    if (page === 'help' && paths.length === 1 && paths[0]!.toLowerCase().endsWith('.xml')) return;
    const lastChoice = readStore<{engagement?: string; type?: string}>('hakan.upload', {});
    setTaxpayer(taxpayers.some((m) => m.id === lastChoice.engagement) ? lastChoice.engagement! : '');
    setKind(KINDS.includes(lastChoice.type as DocumentKind) ? (lastChoice.type as DocumentKind) : 'invoice');
    setPaths(paths);
  });

  const close = () => setPaths([]);
  const send = async (e: FormEvent) => {
    e.preventDefault();
    if (waiting) return;
    setWaiting(true);
    const r = await action(() => shell.sendDocuments({paths: paths, engagement_uuid: taxpayer, period: period, doc_type: kind}));
    setWaiting(false);
    if (!r) return;
    writeStore('hakan.upload', {engagement: taxpayer, type: kind});
    notify({body: t('documents.sending', {count: r.files?.length ?? 0})});
    close();
    go('documents');
  };
  const names = paths.map(folderName);
  const summary = names.length === 1 ? (looksLikeFolder(paths[0]!) ? t('documents.folder_files', {name: names[0]!}) : names[0]) : t('documents.items', {count: names.length, names: names.slice(0, 3).join(', ') + (names.length > 3 ? '…' : '')});
  const singleFolder = paths.length === 1 && looksLikeFolder(paths[0]!) ? paths[0] : undefined;

  return (
    <>
      <Dialog className="form-dialog" isOpen={!!paths.length} onOpenChange={(a) => (a ? undefined : close())} width={520} purpose="form" padding={0}>
        <DialogHeader className="form-header" title={t('documents.send_title')} subtitle={summary} onOpenChange={close} />
        <form className="form" onSubmit={send}>
          <div className="form-full">
            <TaxpayerPicker value={taxpayer} onChange={setTaxpayer} />
          </div>
          <Selector label={t('documents.period')} size="lg" options={options} value={period} onChange={setPeriod} />
          <Selector label={t('documents.type')} size="lg" options={KINDS.map((x) => ({value: x, label: t(`documents.type_${x}`)}))} value={kind} onChange={(v) => setKind(v as DocumentKind)} />
          <div className="form-full buttons to-end">
            {singleFolder ? (
              <Button
                className="to-start"
                variant="ghost"
                size="lg"
                label={t('documents.watch_instead')}
                onClick={() => {
                  setToWatch(singleFolder);
                  close();
                }}
              />
            ) : null}
            <Button label={t('common.cancel')} variant="ghost" size="lg" onClick={close} />
            <Button type="submit" variant="primary" size="lg" label={t('documents.send')} isDisabled={!taxpayer} isLoading={waiting} />
          </div>
        </form>
      </Dialog>
      <AddFolder open={!!toWatch} path={toWatch} close={() => setToWatch(undefined)} />
    </>
  );
}
