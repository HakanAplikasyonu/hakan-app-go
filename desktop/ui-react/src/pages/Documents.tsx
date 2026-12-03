import {Badge, type BadgeVariant} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {Dialog, DialogHeader} from '@astryxdesign/core/Dialog';
import {EmptyState} from '@astryxdesign/core/EmptyState';
import {TextInput} from '@astryxdesign/core/TextInput';
import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {FileUp, Folder, FolderPlus} from 'lucide-react';
import {useState, type FormEvent} from 'react';
import {noteText, useLanguage, type MessageKey} from '../i18n';
import {useNavigation} from '../shell/navigation';
import {ProblemList} from '../shell/ProblemList';
import {EmptyCrown} from '../brand/Crown';
import {folderLabel, useHub} from '../hub';
import {Group, PageHeader, Row, useAction, useShortTime} from '../common';
import {folderCause} from '../problems';
import {shell} from '../tauri/shell';
import type {WatchedFolder} from '../tauri/types';
import {TaxpayerPicker} from './TaxpayerPicker';

export function AddFolder({open, close, path}: {open: boolean; close: () => void; path?: string}) {
  const {t} = useLanguage();
  const action = useAction();
  const {refresh, taxpayers} = useHub();
  const [taxpayer, setTaxpayer] = useState('');
  const [folder, setFolder] = useState('');
  const [label, setLabel] = useState('');
  const [waiting, setWaiting] = useState(false);
  const selected = folder || path || '';
  const finish = () => {
    setTaxpayer('');
    setFolder('');
    setLabel('');
    close();
  };
  const add = async (e: FormEvent) => {
    e.preventDefault();
    if (waiting) return;
    setWaiting(true);
    const k = await action(() => shell.addFolder({path: selected, engagement_uuid: taxpayer, label: label.trim(), taxpayer_title: taxpayers.find((m) => m.id === taxpayer)?.name ?? ''}), 'documents.added');
    setWaiting(false);
    if (!k) return;
    finish();
    await refresh();
  };
  return (
    <Dialog className="form-dialog" isOpen={open} onOpenChange={(a) => (a ? undefined : finish())} width={560} purpose="form" padding={0}>
      <DialogHeader className="form-header" title={t('documents.add')} subtitle={t('documents.add_note')} onOpenChange={finish} />
      <form className="form" onSubmit={add}>
        <div className="form-full folder-choice">
          <span className="row-icon">
            <Folder size={17} aria-hidden />
          </span>
          <span className={selected ? 'path' : 'row-description'}>{selected || t('documents.no_folder')}</span>
          <Button
            label={t('settings.dl_pick')}
            clickAction={async () => {
              const p = await action(shell.pickFolder);
              if (p) setFolder(p);
            }}
          />
        </div>
        <div className="form-full">
          <TaxpayerPicker value={taxpayer} onChange={setTaxpayer} />
        </div>
        <div className="form-full">
          <TextInput label={t('documents.label')} value={label} onChange={setLabel} isOptional size="lg" />
        </div>
        <div className="form-full buttons to-end">
          <Button label={t('common.cancel')} variant="ghost" size="lg" onClick={finish} />
          <Button type="submit" variant="primary" size="lg" label={t('documents.start')} isDisabled={!selected || !taxpayer} isLoading={waiting} />
        </div>
      </form>
    </Dialog>
  );
}

const OUTCOMES: Record<string, [BadgeVariant, MessageKey]> = {
  uploaded: ['success', 'documents.out_uploaded'],
  duplicate: ['neutral', 'documents.out_duplicate'],
  rejected: ['error', 'documents.out_rejected'],
  failed: ['warning', 'documents.out_failed'],
};
const PAGE_SIZE = 20;

function History() {
  const {t, language} = useLanguage();
  const short = useShortTime();
  const {history} = useHub();
  const [query, setQuery] = useState('');
  const [limit, setLimit] = useState(PAGE_SIZE);
  if (!history.length) return null;
  const q = query.trim().toLocaleLowerCase(language);
  const list = q ? history.filter((g) => `${g.name} ${g.taxpayer}`.toLocaleLowerCase(language).includes(q)) : history;
  return (
    <Group
      title={t('documents.history')}
      end={<TextInput label={t('documents.search')} isLabelHidden placeholder={t('documents.search')} value={query} onChange={setQuery} hasClear />}
      description={t('documents.history_note')}
    >
      {list.length ? (
        list.slice(0, limit).map((g, i) => {
          const [color, name] = OUTCOMES[g.outcome] ?? (['neutral', 'documents.out_other'] as const);
          return <Row key={`${g.at}-${g.name}-${i}`} title={<span className="file">{g.name}</span>} description={[g.taxpayer, noteText(t, g.reasonNote, g.reason)].filter(Boolean).join('. ')} end={<><span className="time">{short(g.at)}</span><Badge variant={color} label={t(name)} /></>} />;
        })
      ) : (
        <Row title={t('documents.no_match')} description={t('documents.no_match_note')} />
      )}
      {list.length > limit ? (
        <div className="group-footer">
          <Button variant="ghost" label={t('documents.more', {count: list.length - limit})} onClick={() => setLimit((s) => s + PAGE_SIZE)} />
        </div>
      ) : null}
    </Group>
  );
}

export function Documents() {
  const {t, time} = useLanguage();
  const action = useAction();
  const {sub, go} = useNavigation();
  const {agent, paused, taxpayerName, refresh} = useHub();
  const [remove, setRemove] = useState<WatchedFolder>();
  const folders = agent?.watches ?? [];
  const openAdd = () => go('documents', 'folder-add');
  const add = <Button label={t('documents.add')} variant="primary" icon={<FolderPlus size={16} aria-hidden />} onClick={openAdd} />;

  const status = (k: WatchedFolder): [BadgeVariant, string] => {
    const error = k.activity?.errors?.length ?? 0;
    const cause = folderCause(k);
    if (cause) return ['error', t(`documents.state_${cause}`)];
    if (paused) return ['neutral', t('documents.state_paused')];
    return error ? ['warning', t('documents.state_errors', {count: error})] : ['success', t('documents.state_on')];
  };

  return (
    <>
      <PageHeader title={t('nav.documents')} description={t('documents.intro')} end={folders.length ? add : null} />
      <ProblemList places={['documents']} />
      {folders.length ? (
        <Group title={t('documents.folders')}>
          {folders.map((k) => {
            const [color, text] = status(k);
            const latest = time(k.activity?.last_upload_at);
            return (
              <Row
                key={k.path}
                icon={Folder}
                title={k.label ? `${taxpayerName(k)}, ${k.label}` : taxpayerName(k)}
                description={<><span className="path">{k.path}</span>{latest ? <span className="row-extra">{t('documents.last_sent', {time: latest})}</span> : null}</>}
                end={<><Badge variant={color} label={text} /><Button variant="ghost" label={t('documents.remove')} onClick={() => setRemove(k)} /></>}
              />
            );
          })}
        </Group>
      ) : (
        <EmptyState className="empty" icon={<EmptyCrown />} title={t('documents.empty')} description={t('documents.empty_note')} actions={add} />
      )}
      <div className="drop-area">
        <FileUp size={22} strokeWidth={1.7} aria-hidden />
        <strong>{t('documents.drop')}</strong>
        <span>{t('documents.drop_note')}</span>
      </div>
      <History />
      <AddFolder open={sub === 'folder-add'} close={() => go('documents')} />
      <AlertDialog
        isOpen={!!remove}
        onOpenChange={(a) => {
          if (!a) setRemove(undefined);
        }}
        title={t('documents.remove_title')}
        description={t('documents.remove_body', {name: remove ? folderLabel(remove) : ''})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('documents.remove')}
        onAction={async () => {
          if (remove) await action(() => shell.removeFolder(remove.path));
          setRemove(undefined);
          await refresh();
        }}
      />
    </>
  );
}
