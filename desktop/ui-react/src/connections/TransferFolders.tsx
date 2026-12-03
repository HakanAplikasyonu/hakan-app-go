import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {Folder} from 'lucide-react';
import {useState} from 'react';
import {noteText, useLanguage} from '../i18n';
import {useHub} from '../hub';
import {Group, Row, useAction} from '../common';
import {shell} from '../tauri/shell';
import type {TransferFolder, Program} from '../tauri/types';
import {TaxpayerPicker} from '../pages/TaxpayerPicker';

/** Onaylanan fişlerin dosya olarak bırakıldığı klasörler. */
export function TransferFolders({program}: {program: Program}) {
  const {t} = useLanguage();
  const action = useAction();
  const {agent, refresh, taxpayers, taxpayerName} = useHub();
  const [taxpayer, setTaxpayer] = useState('');
  const [toDelete, setToDelete] = useState<TransferFolder>();
  const folders = (agent?.transfer_targets ?? []).filter((k) => k.driver === program);
  const add = async () => {
    const path = await action(shell.pickFolder);
    if (!path) return;
    const k = await action(
      () => shell.addTransferFolder({path, engagement_uuid: taxpayer, driver: program, taxpayer_title: taxpayers.find((m) => m.id === taxpayer)?.name ?? ''}),
      'connections.folder_added',
    );
    if (k) setTaxpayer('');
    await refresh();
  };
  return (
    <>
      {agent?.transfer?.last_error ? <Banner status="warning" title={noteText(t, agent.transfer.last_error_note, agent.transfer.last_error)} /> : null}
      <Group title={t('connections.folders_title')} description={t(`connections.folders_note_${program}`)}>
        {folders.map((k) => (
          <Row
            key={k.engagement_uuid}
            icon={Folder}
            title={taxpayerName(k)}
            description={<span className="path">{k.path}</span>}
            end={<Button label={t('common.remove')} variant="ghost" onClick={() => setToDelete(k)} />}
          />
        ))}
        <div className="add-row">
          <TaxpayerPicker value={taxpayer} onChange={setTaxpayer} />
          <Button label={t('connections.folder_pick')} isDisabled={!taxpayer} clickAction={add} />
        </div>
      </Group>
      <AlertDialog
        isOpen={!!toDelete}
        onOpenChange={(open) => {
          if (!open) setToDelete(undefined);
        }}
        title={t('connections.folder_remove_title')}
        description={t('connections.folder_remove_body', {name: toDelete ? taxpayerName(toDelete) : ''})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('common.remove')}
        onAction={async () => {
          if (toDelete) await action(() => shell.removeTransferFolder(toDelete.engagement_uuid, toDelete.driver));
          setToDelete(undefined);
          await refresh();
        }}
      />
    </>
  );
}
