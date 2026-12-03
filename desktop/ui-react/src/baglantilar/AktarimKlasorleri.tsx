import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {Folder} from 'lucide-react';
import {useState} from 'react';
import {useDil} from '../i18n';
import {useMerkez} from '../merkez';
import {Grup, Satir, useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import type {AktarimKlasoru, Program} from '../tauri/turler';
import {MukellefSecici} from '../sayfalar/MukellefSecici';

/** Onaylanan fişlerin dosya olarak bırakıldığı klasörler. */
export function AktarimKlasorleri({program}: {program: Program}) {
  const {t} = useDil();
  const islem = useIslem();
  const {ajan, yenile, mukellefler, mukellefAdi} = useMerkez();
  const [mukellef, setMukellef] = useState('');
  const [silinecek, setSilinecek] = useState<AktarimKlasoru>();
  const klasorler = (ajan?.transfer_targets ?? []).filter((k) => k.driver === program);
  const ekle = async () => {
    const path = await islem(kabuk.klasorSec);
    if (!path) return;
    const k = await islem(
      () => kabuk.aktarimKlasoruEkle({path, engagement_uuid: mukellef, driver: program, taxpayer_title: mukellefler.find((m) => m.id === mukellef)?.ad ?? ''}),
      'connections.folder_added',
    );
    if (k) setMukellef('');
    await yenile();
  };
  return (
    <>
      {ajan?.transfer?.last_error ? <Banner status="warning" title={ajan.transfer.last_error} /> : null}
      <Grup baslik={t('connections.folders_title')} aciklama={t(`connections.folders_note_${program}`)}>
        {klasorler.map((k) => (
          <Satir
            key={k.engagement_uuid}
            ikon={Folder}
            baslik={mukellefAdi(k)}
            aciklama={<span className="yol">{k.path}</span>}
            uc={<Button label={t('common.remove')} variant="ghost" onClick={() => setSilinecek(k)} />}
          />
        ))}
        <div className="ekle-satiri">
          <MukellefSecici value={mukellef} onChange={setMukellef} />
          <Button label={t('connections.folder_pick')} isDisabled={!mukellef} clickAction={ekle} />
        </div>
      </Grup>
      <AlertDialog
        isOpen={!!silinecek}
        onOpenChange={(acik) => {
          if (!acik) setSilinecek(undefined);
        }}
        title={t('connections.folder_remove_title')}
        description={t('connections.folder_remove_body', {name: silinecek ? mukellefAdi(silinecek) : ''})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('common.remove')}
        onAction={async () => {
          if (silinecek) await islem(() => kabuk.aktarimKlasoruCikar(silinecek.engagement_uuid, silinecek.driver));
          setSilinecek(undefined);
          await yenile();
        }}
      />
    </>
  );
}
