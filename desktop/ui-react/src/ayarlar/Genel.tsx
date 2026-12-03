import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Button} from '@astryxdesign/core/Button';
import {ClickableCard} from '@astryxdesign/core/ClickableCard';
import {Heading} from '@astryxdesign/core/Heading';
import {Switch} from '@astryxdesign/core/Switch';
import {FolderDown, LogOut, Pause, Play, Power, Server} from 'lucide-react';
import {useState} from 'react';
import {useDil, type Anahtar} from '../i18n';
import {Kristal, type Yer} from '../marka/Tac';
import {kabuk} from '../tauri/kabuk';
import {useKabukDegeri, useKabukOlayi} from '../tauri/kancalar';
import type {BolumAdi} from './Ayarlar';
import {Grup, Satir, useIslem} from './ortak';

interface Uc {
  yer: Yer;
  ad: string;
  durum: string;
  hazir: boolean;
  bolum: BolumAdi;
}

export function Genel({git}: {git: (b: BolumAdi) => void}) {
  const {t, zaman} = useDil();
  const islem = useIslem();
  const [ayar, setAyar] = useKabukDegeri(kabuk.ayarlar);
  const [ajan, setAjan] = useKabukDegeri(kabuk.ajan);
  const [ofis, setOfis] = useKabukDegeri(kabuk.ofisPaneli);
  const [luca] = useKabukDegeri(kabuk.lucaGirisi);
  const [yardimci] = useKabukDegeri(kabuk.lucaYardimcisi);
  const [sgk] = useKabukDegeri(kabuk.sgkGirisleri);
  const [cikisSorusu, setCikisSorusu] = useState(false);
  useKabukOlayi('shell://paused', (paused) => setAyar((a) => (a ? {...a, paused} : a)));

  const bagli = !!ajan?.running;
  const izin = !!yardimci?.office?.consent;
  const lucaDurumu: Anahtar = !luca?.saved ? 'settings.state_luca_login' : izin ? 'settings.state_ready' : 'settings.state_luca_consent';
  const sgkSayisi = sgk?.length ?? 0;
  const uclar: Uc[] = [
    {yer: 'sol', ad: 'SGK', durum: sgkSayisi ? t('settings.state_sgk_count', {count: sgkSayisi}) : t('settings.state_sgk_none'), hazir: sgkSayisi > 0, bolum: 'sgk'},
    {yer: 'orta', ad: 'HAKAN', durum: t(bagli ? 'settings.connected' : 'settings.disconnected'), hazir: bagli, bolum: 'gelismis'},
    {yer: 'sag', ad: 'Luca', durum: t(lucaDurumu), hazir: !!luca?.saved && izin, bolum: 'luca'},
  ];
  const baslik: Anahtar = !bagli ? 'settings.hero_off' : ayar?.paused ? 'settings.hero_paused' : 'settings.hero_on';
  const klasor = ajan?.watches?.length ?? 0;
  const not: Anahtar = !bagli
    ? 'settings.hero_off_note'
    : !klasor
      ? 'settings.hero_no_folder'
      : ayar?.paused
        ? 'settings.pause_note'
        : 'settings.hero_on_note';
  const sonEsitleme = zaman(ajan?.last_heartbeat);

  const duraklat = async () => {
    const paused = await islem(() => kabuk.izlemeyiDuraklat(!ayar?.paused));
    if (paused !== undefined) setAyar((a) => (a ? {...a, paused} : a));
  };

  return (
    <>
      <section className="durum-yuzeyi" data-duraklatildi={ayar?.paused || undefined}>
        <div className="durum-metni">
          <Heading level={1}>{t(baslik)}</Heading>
          <p>{t(not, {count: klasor})}</p>
          {bagli ? (
            <Button
              className="durum-dugmesi"
              label={t(ayar?.paused ? 'settings.resume' : 'settings.pause')}
              icon={ayar?.paused ? <Play size={15} aria-hidden /> : <Pause size={15} aria-hidden />}
              isDisabled={!ayar}
              clickAction={duraklat}
            />
          ) : null}
        </div>
        <div className="durum-taci">
          {uclar.map((u) => (
            <ClickableCard key={u.yer} className="durum-ucu" variant="transparent" padding={0} label={`${u.ad}: ${u.durum}`} onClick={() => git(u.bolum)}>
              <Kristal yer={u.yer} dolu={u.hazir} />
              <strong>{u.ad}</strong>
              <span>{u.durum}</span>
            </ClickableCard>
          ))}
        </div>
      </section>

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
          const a = await islem(kabuk.cikis);
          if (a) setAjan(a);
          setCikisSorusu(false);
        }}
      />
    </>
  );
}
