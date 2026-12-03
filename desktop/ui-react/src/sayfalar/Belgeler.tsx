import {Badge, type BadgeVariant} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {Dialog, DialogHeader} from '@astryxdesign/core/Dialog';
import {EmptyState} from '@astryxdesign/core/EmptyState';
import {TextInput} from '@astryxdesign/core/TextInput';
import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {FileUp, Folder, FolderPlus} from 'lucide-react';
import {useState, type FormEvent} from 'react';
import {useDil, type Anahtar} from '../i18n';
import {useGezinme} from '../kabuk/gezinme';
import {SorunListesi} from '../kabuk/SorunListesi';
import {BosTac} from '../marka/Tac';
import {klasorEtiketi, useMerkez} from '../merkez';
import {Grup, SayfaBasi, Satir, useIslem, useKisaZaman} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import type {Klasor} from '../tauri/turler';
import {MukellefSecici} from './MukellefSecici';

export function KlasorEkle({acik, kapat, yol}: {acik: boolean; kapat: () => void; yol?: string}) {
  const {t} = useDil();
  const islem = useIslem();
  const {yenile, mukellefler} = useMerkez();
  const [mukellef, setMukellef] = useState('');
  const [klasor, setKlasor] = useState('');
  const [etiket, setEtiket] = useState('');
  const [bekliyor, setBekliyor] = useState(false);
  const secili = klasor || yol || '';
  const bitir = () => {
    setMukellef('');
    setKlasor('');
    setEtiket('');
    kapat();
  };
  const ekle = async (e: FormEvent) => {
    e.preventDefault();
    if (bekliyor) return;
    setBekliyor(true);
    const k = await islem(() => kabuk.klasorEkle({path: secili, engagement_uuid: mukellef, label: etiket.trim(), taxpayer_title: mukellefler.find((m) => m.id === mukellef)?.ad ?? ''}), 'documents.added');
    setBekliyor(false);
    if (!k) return;
    bitir();
    await yenile();
  };
  return (
    <Dialog className="form-penceresi" isOpen={acik} onOpenChange={(a) => (a ? undefined : bitir())} width={560} purpose="form" padding={0}>
      <DialogHeader className="form-basi" title={t('documents.add')} subtitle={t('documents.add_note')} onOpenChange={bitir} />
      <form className="form" onSubmit={ekle}>
        <div className="form-tam klasor-secimi">
          <span className="satir-ikon">
            <Folder size={17} aria-hidden />
          </span>
          <span className={secili ? 'yol' : 'satir-aciklama'}>{secili || t('documents.no_folder')}</span>
          <Button
            label={t('settings.dl_pick')}
            clickAction={async () => {
              const p = await islem(kabuk.klasorSec);
              if (p) setKlasor(p);
            }}
          />
        </div>
        <div className="form-tam">
          <MukellefSecici value={mukellef} onChange={setMukellef} />
        </div>
        <div className="form-tam">
          <TextInput label={t('documents.label')} value={etiket} onChange={setEtiket} isOptional size="lg" />
        </div>
        <div className="form-tam dugmeler saga">
          <Button label={t('common.cancel')} variant="ghost" size="lg" onClick={bitir} />
          <Button type="submit" variant="primary" size="lg" label={t('documents.start')} isDisabled={!secili || !mukellef} isLoading={bekliyor} />
        </div>
      </form>
    </Dialog>
  );
}

const SONUC: Record<string, [BadgeVariant, Anahtar]> = {
  uploaded: ['success', 'documents.out_uploaded'],
  duplicate: ['neutral', 'documents.out_duplicate'],
  rejected: ['error', 'documents.out_rejected'],
  failed: ['warning', 'documents.out_failed'],
};
const SAYFA_BOYU = 20;

function Gecmis() {
  const {t, dil} = useDil();
  const kisa = useKisaZaman();
  const {gecmis} = useMerkez();
  const [arama, setArama] = useState('');
  const [sinir, setSinir] = useState(SAYFA_BOYU);
  if (!gecmis.length) return null;
  const q = arama.trim().toLocaleLowerCase(dil);
  const liste = q ? gecmis.filter((g) => `${g.name} ${g.taxpayer}`.toLocaleLowerCase(dil).includes(q)) : gecmis;
  return (
    <Grup
      baslik={t('documents.history')}
      uc={<TextInput label={t('documents.search')} isLabelHidden placeholder={t('documents.search')} value={arama} onChange={setArama} hasClear />}
      aciklama={t('documents.history_note')}
    >
      {liste.length ? (
        liste.slice(0, sinir).map((g, i) => {
          const [renk, ad] = SONUC[g.outcome] ?? (['neutral', 'documents.out_other'] as const);
          return <Satir key={`${g.at}-${g.name}-${i}`} baslik={<span className="dosya">{g.name}</span>} aciklama={[g.taxpayer, g.reason].filter(Boolean).join('. ')} uc={<><span className="zaman">{kisa(g.at)}</span><Badge variant={renk} label={t(ad)} /></>} />;
        })
      ) : (
        <Satir baslik={t('documents.no_match')} aciklama={t('documents.no_match_note')} />
      )}
      {liste.length > sinir ? (
        <div className="grup-alti">
          <Button variant="ghost" label={t('documents.more', {count: liste.length - sinir})} onClick={() => setSinir((s) => s + SAYFA_BOYU)} />
        </div>
      ) : null}
    </Grup>
  );
}

export function Belgeler() {
  const {t, zaman} = useDil();
  const islem = useIslem();
  const {alt, git} = useGezinme();
  const {ajan, duraklatildi, mukellefAdi, yenile} = useMerkez();
  const [cikar, setCikar] = useState<Klasor>();
  const klasorler = ajan?.watches ?? [];
  const ekleAc = () => git('belgeler', 'klasor-ekle');
  const ekle = <Button label={t('documents.add')} variant="primary" icon={<FolderPlus size={16} aria-hidden />} onClick={ekleAc} />;

  const durum = (k: Klasor): [BadgeVariant, string] => {
    const hata = k.activity?.errors?.length ?? 0;
    if (k.activity?.folder_error) return ['error', t('documents.state_missing')];
    if (duraklatildi) return ['neutral', t('documents.state_paused')];
    return hata ? ['warning', t('documents.state_errors', {count: hata})] : ['success', t('documents.state_on')];
  };

  return (
    <>
      <SayfaBasi baslik={t('nav.belgeler')} aciklama={t('documents.intro')} uc={klasorler.length ? ekle : null} />
      <SorunListesi yerler={['belgeler']} />
      {klasorler.length ? (
        <Grup baslik={t('documents.folders')}>
          {klasorler.map((k) => {
            const [renk, yazi] = durum(k);
            const son = zaman(k.activity?.last_upload_at);
            return (
              <Satir
                key={k.path}
                ikon={Folder}
                baslik={k.label ? `${mukellefAdi(k)}, ${k.label}` : mukellefAdi(k)}
                aciklama={<><span className="yol">{k.path}</span>{son ? <span className="satir-ek">{t('documents.last_sent', {time: son})}</span> : null}</>}
                uc={<><Badge variant={renk} label={yazi} /><Button variant="ghost" label={t('documents.remove')} onClick={() => setCikar(k)} /></>}
              />
            );
          })}
        </Grup>
      ) : (
        <EmptyState className="bos" icon={<BosTac />} title={t('documents.empty')} description={t('documents.empty_note')} actions={ekle} />
      )}
      <div className="birakma">
        <FileUp size={22} strokeWidth={1.7} aria-hidden />
        <strong>{t('documents.drop')}</strong>
        <span>{t('documents.drop_note')}</span>
      </div>
      <Gecmis />
      <KlasorEkle acik={alt === 'klasor-ekle'} kapat={() => git('belgeler')} />
      <AlertDialog
        isOpen={!!cikar}
        onOpenChange={(a) => {
          if (!a) setCikar(undefined);
        }}
        title={t('documents.remove_title')}
        description={t('documents.remove_body', {name: cikar ? klasorEtiketi(cikar) : ''})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('documents.remove')}
        onAction={async () => {
          if (cikar) await islem(() => kabuk.klasorCikar(cikar.path));
          setCikar(undefined);
          await yenile();
        }}
      />
    </>
  );
}
