import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {RadioList, RadioListItem} from '@astryxdesign/core/RadioList';
import {Switch} from '@astryxdesign/core/Switch';
import {TextInput} from '@astryxdesign/core/TextInput';
import {AppWindow, Eye, FileCheck, KeyRound, MonitorUp, Server} from 'lucide-react';
import {useState, type FormEvent} from 'react';
import {useDil} from '../i18n';
import {kabuk} from '../tauri/kabuk';
import {Grup, Satir, useIslem} from '../ortak';
import {useMerkez} from '../merkez';
import {SorunListesi} from '../kabuk/SorunListesi';
import {LucaHali, lucaHali} from '../luca/LucaHali';
import {BaglantiBasi} from './BaglantiBasi';
import {AktarimKlasorleri} from './AktarimKlasorleri';

type Bicim = 'saved' | 'manual';

/** Luca'ya kayıtlı hesapla girer; Luca kod istiyorsa onu sorar. */
function LucayaGir() {
  const {t} = useDil();
  const islem = useIslem();
  const {yardimci: y, lucaGirisi: g, setYardimci, setKodAcik} = useMerkez();
  const hal = lucaHali(y, g);
  if (hal === 'kod') return <Button variant="primary" label={t('connections.code_enter')} onClick={() => setKodAcik(true)} />;
  // Girilmiş oturumda yapılacak bir şey kalmaz; pencere aşağıdan gösterilir.
  if (hal === 'acik') return null;
  return (
    <Button
      variant="primary"
      label={t('connections.luca_enter')}
      isLoading={hal === 'giriliyor'}
      isDisabled={!!y?.current}
      clickAction={async () => {
        const yeni = await islem(kabuk.lucaPenceresi);
        if (yeni) setYardimci(yeni);
      }}
    />
  );
}

function LucaGirisi() {
  const {t} = useDil();
  const islem = useIslem();
  const {lucaGirisi: giris, setLucaGirisi: setGiris, setYardimci} = useMerkez();
  const [bicim, setBicim] = useState<Bicim>('saved');
  const [degistir, setDegistir] = useState(false);
  const [silSorusu, setSilSorusu] = useState(false);
  const [musteri, setMusteri] = useState('');
  const [kullanici, setKullanici] = useState('');
  const [sifre, setSifre] = useState('');
  const [yaziyor, setYaziyor] = useState(false);

  const kaydet = async (e: FormEvent) => {
    e.preventDefault();
    if (yaziyor) return;
    setYaziyor(true);
    const g = await islem(() => kabuk.lucaGirisiKaydet(musteri.trim(), kullanici.trim(), sifre), 'settings.luca_saved_ok');
    // Şifre, sonuç ne olursa olsun ekranda kalmaz.
    setSifre('');
    setYaziyor(false);
    if (g) {
      setGiris(g);
      setMusteri('');
      setKullanici('');
      setDegistir(false);
      // Kaydedilen hesapla hemen girilir: doğru olup olmadığı burada görülür.
      const y = await islem(kabuk.lucaPenceresi);
      if (y) setYardimci(y);
    }
  };

  return (
    <>
      <RadioList
        containerClassName="secenekler iki aciklamali"
        label={t('settings.luca_mode')}
        orientation="horizontal"
        value={bicim}
        onChange={(v) => {
          // Kayıtlı giriş varken elle girişe geçmek onu siler: önce sorulur.
          if (v === 'manual' && giris?.saved) setSilSorusu(true);
          else setBicim(v as Bicim);
        }}
      >
        <RadioListItem value="saved" label={t('settings.luca_saved_mode')} description={t('settings.luca_saved_mode_note')} />
        <RadioListItem value="manual" label={t('settings.luca_manual_mode')} description={t('settings.luca_manual_note')} />
      </RadioList>

      {bicim === 'saved' && giris ? (
        <Grup aciklama={t('settings.luca_note')}>
          {giris.saved ? (
            <Satir
              ikon={KeyRound}
              baslik={giris.user}
              aciklama={giris.customer ? t('settings.luca_customer_is', {no: giris.customer}) : t('settings.luca_saved_here')}
              alt={<LucaHali />}
              uc={
                <>
                  <Button label={t('settings.luca_delete')} variant="ghost" onClick={() => setSilSorusu(true)} />
                  {degistir ? null : <Button label={t('settings.luca_change')} variant="ghost" onClick={() => setDegistir(true)} />}
                  {degistir ? null : <LucayaGir />}
                </>
              }
            />
          ) : null}
          {!giris.saved || degistir ? (
            <form className="form" onSubmit={kaydet} autoComplete="off">
              <TextInput label={t('settings.luca_customer')} value={musteri} onChange={setMusteri} autoComplete="off" hasSpellCheck={false} size="lg" />
              <TextInput label={t('settings.luca_user')} value={kullanici} onChange={setKullanici} autoComplete="off" hasSpellCheck={false} size="lg" />
              <div className="form-tam">
                <TextInput label={t('settings.luca_password')} type="password" value={sifre} onChange={setSifre} autoComplete="new-password" size="lg" />
              </div>
              <div className="form-tam dugmeler">
                <Button type="submit" variant="primary" size="lg" label={t('settings.luca_save')} isLoading={yaziyor} isDisabled={!kullanici.trim() || !sifre} />
                {degistir ? <Button label={t('common.cancel')} variant="ghost" size="lg" onClick={() => setDegistir(false)} /> : null}
              </div>
            </form>
          ) : null}
        </Grup>
      ) : null}

      <AlertDialog
        isOpen={silSorusu}
        onOpenChange={setSilSorusu}
        title={t('settings.luca_delete')}
        description={t('settings.luca_delete_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('common.delete')}
        onAction={async () => {
          const g = await islem(kabuk.lucaGirisiSil, 'settings.luca_deleted_ok');
          if (g) {
            setGiris(g);
            setDegistir(false);
            setBicim('manual');
          }
          setSilSorusu(false);
        }}
      />
    </>
  );
}

function Aktarim() {
  const {t, zaman} = useDil();
  const islem = useIslem();
  const {yardimci: y, setYardimci: setY} = useMerkez();
  const [geriAlSorusu, setGeriAlSorusu] = useState(false);
  const izin = y?.office?.consent;
  const calistiran = y?.office?.runner;
  const harita = y?.map?.version ? [t('settings.map_line', {version: y.map.version}), y.map.note].filter(Boolean).join('. ') : undefined;
  return (
    <>
      <Grup baslik={t('settings.transfer_title')} aciklama={harita}>
        <Satir
          ikon={MonitorUp}
          baslik={t('settings.runner')}
          aciklama={t('settings.runner_note')}
          uc={
            <Switch
              label={t('settings.runner')}
              isLabelHidden
              value={y?.always_on ?? false}
              isDisabled={!y}
              changeAction={async (acik) => {
                const yeni = await islem(() => kabuk.aktariciBilgisayar(acik));
                if (!yeni) return;
                setY(yeni);
                // Aktarıcı bilgisayar, açılışta kendiliğinden başlamalı.
                if (acik) await islem(() => kabuk.otomatikBaslat(true));
              }}
            />
          }
        />
        <Satir
          ikon={FileCheck}
          baslik={t('settings.consent_title')}
          aciklama={
            izin
              ? t('settings.consent_given', {who: [izin.given_by_name, zaman(izin.given_at)].filter(Boolean).join(', ')})
              : t(y?.office?.known ? 'settings.consent_missing' : 'settings.consent_unknown')
          }
          uc={
            izin ? (
              <Button label={t('settings.consent_withdraw')} variant="ghost" onClick={() => setGeriAlSorusu(true)} />
            ) : y?.office?.known ? (
              <Button
                label={t('connections.consent_give')}
                variant="primary"
                clickAction={async () => {
                  const yeni = await islem(kabuk.ofisIzniVer, 'problems.fixed_consent');
                  if (yeni) setY(yeni);
                }}
              />
            ) : null
          }
        />
        {calistiran ? (
          <Satir
            ikon={Server}
            baslik={t('connections.runner_is', {name: calistiran.name || t('connections.runner_unnamed')})}
            aciklama={calistiran.last_seen_at ? t('connections.runner_seen', {time: zaman(calistiran.last_seen_at)}) : undefined}
            uc={<Badge variant={calistiran.online ? 'success' : 'neutral'} label={t(calistiran.online ? 'connections.online' : 'connections.offline')} />}
          />
        ) : null}
      </Grup>
      <AlertDialog
        isOpen={geriAlSorusu}
        onOpenChange={setGeriAlSorusu}
        title={t('settings.consent_withdraw')}
        description={t('settings.consent_withdraw_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('settings.consent_withdraw')}
        onAction={async () => {
          const yeni = await islem(kabuk.ofisIzniniGeriAl, 'settings.consent_withdrawn_ok');
          if (yeni) setY(yeni);
          setGeriAlSorusu(false);
        }}
      />
    </>
  );
}

/** Luca'nın açıldığı tarayıcı penceresi. */
function Pencere() {
  const {t} = useDil();
  const islem = useIslem();
  const {yardimci: y, lucaGirisi: g, setYardimci} = useMerkez();
  if (!y) return null;
  // Giriş sürerken pencere değişirse giriş yarım kalır.
  const busy = !!y.current || lucaHali(y, g) === 'giriliyor';
  const gorunur = !!y.browser?.open && !y.browser.hidden;
  return (
    <Grup baslik={t('connections.luca_window')}>
      <Satir
        ikon={AppWindow}
        baslik={t(gorunur ? 'connections.luca_visible' : 'connections.luca_hidden')}
        aciklama={t(y.current ? 'transfers.show_window_busy' : 'connections.luca_window_note')}
        uc={
          <>
            {y.enabled ? (
              <Button
                label={t('connections.luca_sign_out')}
                variant="ghost"
                isDisabled={busy}
                clickAction={async () => {
                  const yeni = await islem(kabuk.lucaCikis, 'connections.luca_signed_out');
                  if (yeni) setYardimci(yeni);
                }}
              />
            ) : null}
            <Button
              label={t(gorunur ? 'connections.luca_hide' : 'connections.luca_show')}
              isDisabled={busy}
              clickAction={async () => {
                const yeni = await islem(() => kabuk.lucaGoster(!gorunur, false));
                if (yeni) setYardimci(yeni);
              }}
            />
          </>
        }
      />
      <Satir
        ikon={Eye}
        baslik={t('connections.luca_always')}
        aciklama={t('connections.luca_always_note')}
        uc={
          <Switch
            label={t('connections.luca_always')}
            isLabelHidden
            value={!!y.show_luca}
            isDisabled={busy}
            changeAction={async (acik) => {
              const yeni = await islem(() => kabuk.lucaGoster(acik, true));
              if (yeni) setYardimci(yeni);
            }}
          />
        }
      />
    </Grup>
  );
}

export function Luca() {
  const {t} = useDil();
  return (
    <>
      <BaglantiBasi baslik={t('settings.nav_luca')} aciklama={t('settings.luca_intro')} />
      <SorunListesi yerler={['luca']} />
      <LucaGirisi />
      <Aktarim />
      <Pencere />
      <AktarimKlasorleri program="luca" />
    </>
  );
}
