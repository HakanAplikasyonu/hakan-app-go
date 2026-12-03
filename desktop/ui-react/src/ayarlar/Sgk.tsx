import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Badge} from '@astryxdesign/core/Badge';
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {CheckboxInput} from '@astryxdesign/core/CheckboxInput';
import {Dialog, DialogHeader} from '@astryxdesign/core/Dialog';
import {EmptyState} from '@astryxdesign/core/EmptyState';
import {Selector} from '@astryxdesign/core/Selector';
import {TextInput} from '@astryxdesign/core/TextInput';
import {Factory, Plus} from 'lucide-react';
import {useState, type FormEvent} from 'react';
import {useDil, type Anahtar, type Cevir} from '../i18n';
import trMetin from '../locales/tr/settings.json';
import {BosTac} from '../marka/Tac';
import {kabuk} from '../tauri/kabuk';
import {useKabukDegeri, useKabukOlayi} from '../tauri/kancalar';
import type {SgkDurumu, SgkGirisi} from '../tauri/turler';
import {Grup, SayfaBasi, Satir, useIslem} from './ortak';

const SONUC: Record<string, ['success' | 'error' | 'neutral', Anahtar]> = {
  done: ['success', 'settings.sgk_done'],
  failed: ['error', 'settings.sgk_failed'],
  cancelled: ['neutral', 'settings.sgk_cancelled'],
};

/** Görev gerekçesi: iç kod çevrilir, bilinmeyen kod gösterilmez. */
function gerekce(reason: string | undefined, t: Cevir): string {
  if (!reason) return '';
  const anahtar = `reason_${reason}`;
  if (anahtar in trMetin) return t(`settings.${anahtar}` as Anahtar);
  return /^[A-Z][A-Z0-9_]+$/.test(reason) ? t('settings.reason_other') : reason;
}

const BOS = {mukellef: '', sicil: '', isyeri: '', kullanici: '', sistem: '', isyeriSifre: '', yetkili: false};

export function Sgk() {
  const {t, dil, zaman} = useDil();
  const islem = useIslem();
  const [durum, setDurum, yenile] = useKabukDegeri(kabuk.sgkYardimcisi);
  const [girisler, setGirisler] = useKabukDegeri(kabuk.sgkGirisleri);
  const [mukellefler] = useKabukDegeri(kabuk.mukellefler);
  const [form, setForm] = useState(BOS);
  const [yaziyor, setYaziyor] = useState(false);
  const [formAcik, setFormAcik] = useState(false);
  const [silinecek, setSilinecek] = useState<SgkGirisi>();
  useKabukOlayi('sidecar://event', ({event, data}) => {
    if (event === 'helper_sgk') setDurum(data as SgkDurumu);
    if (event === 'helper.sgk_rejected') void yenile();
  });

  if (!durum) {
    return (
      <>
        <SayfaBasi baslik={t('settings.nav_sgk')} aciklama={t('settings.sgk_intro')} />
        <EmptyState className="bos" icon={<BosTac />} title={t('settings.sgk_unavailable')} />
      </>
    );
  }

  const adi = (ad?: string) => ad?.trim() || t('settings.sgk_no_title');
  const secenekler = (mukellefler?.items ?? [])
    .map((m) => ({value: m.uuid, label: adi(m.taxpayer_title)}))
    .sort((a, b) => a.label.localeCompare(b.label, dil));
  const reddedilen = new Set((durum.logins ?? []).filter((l) => l.rejected).map((l) => `${l.engagement_uuid}.${l.sicil_suffix}`));
  const sicilGecerli = /^[0-9]{4,8}$/.test(form.sicil);
  const hazir = form.mukellef && sicilGecerli && form.kullanici.trim() && form.sistem && form.isyeriSifre && form.yetkili;
  const yaz = <K extends keyof typeof BOS>(alan: K) => (deger: (typeof BOS)[K]) => setForm((f) => ({...f, [alan]: deger}));

  const kaydet = async (e: FormEvent) => {
    e.preventDefault();
    if (!hazir || yaziyor) return;
    setYaziyor(true);
    const yeni = await islem(
      () =>
        kabuk.sgkGirisiKaydet({
          engagementUuid: form.mukellef,
          taxpayerTitle: secenekler.find((s) => s.value === form.mukellef)?.label ?? '',
          sicilSuffix: form.sicil,
          label: form.isyeri.trim(),
          user: form.kullanici.trim(),
          systemPassword: form.sistem,
          workplacePassword: form.isyeriSifre,
          authorized: form.yetkili,
        }),
      'settings.sgk_saved_ok',
    );
    setYaziyor(false);
    // Şifreler, sonuç ne olursa olsun ekranda kalmaz.
    setForm((f) => (yeni ? BOS : {...f, sistem: '', isyeriSifre: ''}));
    if (yeni) {
      setGirisler(yeni);
      setFormAcik(false);
    }
  };
  // Kapanan formda yazılan şifre kalmaz.
  const formuKapat = (acik: boolean) => {
    setFormAcik(acik);
    if (!acik) setForm(BOS);
  };


  const ekle = <Button label={t('settings.sgk_add')} variant="primary" icon={<Plus size={16} aria-hidden />} onClick={() => setFormAcik(true)} />;
  return (
    <>
      <SayfaBasi baslik={t('settings.nav_sgk')} aciklama={t('settings.sgk_intro')} uc={girisler?.length ? ekle : null} />
      {durum.last_error ? <Banner status="error" title={durum.last_error} /> : null}
      {durum.map?.placeholder ? <Banner status="warning" title={t('settings.sgk_placeholder')} /> : null}
      {durum.current ? <Banner status="info" title={durum.current.taxpayer ?? ''} description={durum.current.message} /> : null}

      {girisler?.length ? (
        <Grup aciklama={t('settings.sgk_note')}>
          {girisler.map((g) => {
            const anahtar = `${g.engagement_uuid}.${g.sicil_suffix}`;
            return (
              <Satir
                key={anahtar}
                ikon={Factory}
                baslik={adi(g.taxpayer_title)}
                aciklama={[g.label, t('settings.sgk_row', {suffix: g.sicil_suffix})].filter(Boolean).join(', ')}
                uc={
                  <>
                    {g.rejected || reddedilen.has(anahtar) ? <Badge variant="error" label={t('settings.sgk_rejected')} /> : null}
                    <Button label={t('common.delete')} variant="ghost" onClick={() => setSilinecek(g)} />
                  </>
                }
              />
            );
          })}
        </Grup>
      ) : (
        <EmptyState className="bos" icon={<BosTac />} title={t('settings.sgk_empty')} description={t('settings.sgk_empty_note')} actions={ekle} />
      )}

      {durum.recent?.length ? (
        <Grup baslik={t('settings.sgk_recent')}>
          {durum.recent.map((g, i) => {
            const [renk, ad] = SONUC[g.outcome] ?? (['neutral', 'settings.sgk_finished'] as const);
            return (
              <Satir key={`${g.at}-${i}`} baslik={adi(g.taxpayer)} aciklama={[zaman(g.at), gerekce(g.reason, t)].filter(Boolean).join(', ')} uc={<Badge variant={renk} label={t(ad)} />} />
            );
          })}
        </Grup>
      ) : null}

      <Dialog className="form-penceresi" isOpen={formAcik} onOpenChange={formuKapat} width={560} purpose="form" padding={0}>
        <DialogHeader className="form-basi" title={t('settings.sgk_add')} subtitle={t('settings.sgk_form_note')} onOpenChange={formuKapat} />
        <form className="form" onSubmit={kaydet} autoComplete="off">
          <div className="form-tam">
            <Selector
              label={t('settings.sgk_taxpayer')}
              placeholder={t('settings.sgk_taxpayer_pick')}
              searchPlaceholder={t('settings.sgk_taxpayer_search')}
              hasSearch
              size="lg"
              options={secenekler}
              value={form.mukellef || undefined}
              onChange={yaz('mukellef')}
            />
          </div>
          <TextInput
            label={t('settings.sgk_suffix')}
            value={form.sicil}
            onChange={(v) => yaz('sicil')(v.trim())}
            inputMode="numeric"
            size="lg"
            status={form.sicil && !sicilGecerli ? {type: 'error', message: t('settings.sgk_suffix_bad')} : undefined}
          />
          <TextInput label={t('settings.sgk_label')} value={form.isyeri} onChange={yaz('isyeri')} isOptional size="lg" />
          <div className="form-tam">
            <TextInput label={t('settings.sgk_user')} value={form.kullanici} onChange={yaz('kullanici')} autoComplete="off" hasSpellCheck={false} size="lg" />
          </div>
          <TextInput label={t('settings.sgk_system_password')} type="password" value={form.sistem} onChange={yaz('sistem')} autoComplete="new-password" size="lg" />
          <TextInput label={t('settings.sgk_workplace_password')} type="password" value={form.isyeriSifre} onChange={yaz('isyeriSifre')} autoComplete="new-password" size="lg" />
          <div className="form-tam">
            <CheckboxInput label={t('settings.sgk_authorized')} value={form.yetkili} onChange={yaz('yetkili')} />
          </div>
          <div className="form-tam dugmeler saga">
            <Button label={t('common.cancel')} variant="ghost" size="lg" onClick={() => formuKapat(false)} />
            <Button type="submit" variant="primary" size="lg" label={t('settings.sgk_save')} isLoading={yaziyor} isDisabled={!hazir} />
          </div>
        </form>
      </Dialog>

      <AlertDialog
        isOpen={!!silinecek}
        onOpenChange={(acik) => {
          if (!acik) setSilinecek(undefined);
        }}
        title={t('settings.sgk_delete_title')}
        description={t('settings.sgk_delete_body', {name: adi(silinecek?.taxpayer_title)})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('common.delete')}
        onAction={async () => {
          if (!silinecek) return;
          const yeni = await islem(() => kabuk.sgkGirisiSil(silinecek.engagement_uuid, silinecek.sicil_suffix), 'settings.sgk_deleted_ok');
          if (yeni) setGirisler(yeni);
          setSilinecek(undefined);
        }}
      />
    </>
  );
}
