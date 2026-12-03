import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Button} from '@astryxdesign/core/Button';
import {Switch} from '@astryxdesign/core/Switch';
import {BellRing, FileWarning, FolderDown, LogOut, Power, Server} from 'lucide-react';
import {useState} from 'react';
import {useDil} from '../i18n';
import {useMerkez} from '../merkez';
import {Grup, Satir, useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import {useKabukDegeri} from '../tauri/kancalar';

export function Uygulama() {
  const {t, zaman} = useDil();
  const islem = useIslem();
  const [ayar, setAyar] = useKabukDegeri(kabuk.ayarlar);
  const {ajan, yenile, ofis, setOfis, bildirimler, setBildirimler} = useMerkez();
  const [cikisSorusu, setCikisSorusu] = useState(false);
  const sonEsitleme = zaman(ajan?.last_heartbeat);
  return (
    <>
      <Grup baslik={t('settings.run_title')}>
        <Satir
          ikon={Power}
          baslik={t('settings.autostart')}
          aciklama={t('settings.tray_note')}
          uc={
            <Switch
              label={t('settings.autostart')}
              isLabelHidden
              value={ayar?.autostart ?? false}
              isDisabled={!ayar}
              changeAction={async (acik) => {
                const autostart = await islem(() => kabuk.otomatikBaslat(acik));
                if (autostart !== undefined) setAyar((a) => (a ? {...a, autostart} : a));
              }}
            />
          }
        />
        <Satir
          ikon={FolderDown}
          baslik={t('settings.dl_title')}
          aciklama={<span className={ofis?.download_dir ? 'yol' : undefined}>{ofis?.download_dir ?? t('settings.dl_default')}</span>}
          uc={
            <>
              {ofis?.download_dir ? (
                <Button
                  label={t('settings.dl_reset')}
                  variant="ghost"
                  clickAction={async () => {
                    const o = await islem(kabuk.indirmeKlasoruSil);
                    if (o) setOfis(o);
                  }}
                />
              ) : null}
              <Button
                label={t('settings.dl_pick')}
                clickAction={async () => {
                  const o = await islem(kabuk.indirmeKlasoruSec);
                  if (o) setOfis(o);
                }}
              />
            </>
          }
        />
      </Grup>

      <Grup baslik={t('settings.notify_title')}>
        <Satir
          ikon={FileWarning}
          baslik={t('settings.notify_problem')}
          aciklama={t('settings.notify_problem_note')}
          uc={<Switch label={t('settings.notify_problem')} isLabelHidden value={bildirimler.sorun} onChange={(sorun) => setBildirimler({...bildirimler, sorun})} />}
        />
        <Satir
          ikon={BellRing}
          baslik={t('settings.notify_luca')}
          aciklama={t('settings.notify_luca_note')}
          uc={<Switch label={t('settings.notify_luca')} isLabelHidden value={bildirimler.luca} onChange={(luca) => setBildirimler({...bildirimler, luca})} />}
        />
      </Grup>

      {ajan?.signed_in ? (
        <Grup baslik={t('settings.account_title')}>
          <Satir
            ikon={Server}
            baslik={ajan.organization?.name ?? t('settings.account_title')}
            aciklama={[ajan.agent_name, sonEsitleme && t('settings.last_sync', {time: sonEsitleme})].filter(Boolean).join(', ')}
            uc={<Button label={t('settings.sign_out')} variant="ghost" icon={<LogOut size={15} aria-hidden />} onClick={() => setCikisSorusu(true)} />}
          />
        </Grup>
      ) : null}

      <AlertDialog
        isOpen={cikisSorusu}
        onOpenChange={setCikisSorusu}
        title={t('settings.sign_out')}
        description={t('settings.sign_out_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('settings.sign_out')}
        onAction={async () => {
          await islem(kabuk.cikis);
          setCikisSorusu(false);
          await yenile();
        }}
      />
    </>
  );
}
