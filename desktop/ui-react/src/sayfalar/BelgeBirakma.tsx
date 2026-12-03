// Pencereye bırakılan dosyalar: mükellef, dönem ve tür seçilir, belgeler
// ofise gönderilir. Tek klasör bırakılırsa izlemeye de alınabilir.
import {Button} from '@astryxdesign/core/Button';
import {Dialog, DialogHeader} from '@astryxdesign/core/Dialog';
import {Selector} from '@astryxdesign/core/Selector';
import {useToast} from '@astryxdesign/core/Toast';
import {useState, type FormEvent} from 'react';
import {depoOku, depoYaz} from '../depo';
import {DILLER, useDil} from '../i18n';
import {useGezinme} from '../kabuk/gezinme';
import {klasorAdi, useMerkez} from '../merkez';
import {useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import {useKabukOlayi} from '../tauri/kancalar';
import {KlasorEkle} from './Belgeler';
import {MukellefSecici} from './MukellefSecici';

const TURLER = ['invoice', 'z_report', 'expense', 'bank_statement', 'other'] as const;
type Tur = (typeof TURLER)[number];
const klasorGibi = (p: string) => !/\.[a-z0-9]{2,5}$/i.test(p);

/** Son 24 ay, en yeni önce. */
export function donemler(etiket: string, simdi = new Date()) {
  return Array.from({length: 24}, (_, i) => {
    const d = new Date(simdi.getFullYear(), simdi.getMonth() - i, 1);
    const ad = d.toLocaleDateString(etiket, {month: 'long', year: 'numeric'});
    return {value: `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`, label: ad.charAt(0).toLocaleUpperCase(etiket) + ad.slice(1)};
  });
}

export function BelgeBirakma() {
  const {t, dil} = useDil();
  const bildir = useToast();
  const islem = useIslem();
  const {sayfa, git} = useGezinme();
  const {mukellefler} = useMerkez();
  const [yollar, setYollar] = useState<string[]>([]);
  const [mukellef, setMukellef] = useState('');
  const secenekler = donemler(DILLER[dil].etiket);
  const [donem, setDonem] = useState(secenekler[0]!.value);
  const [tur, setTur] = useState<Tur>('invoice');
  const [izlenecek, setIzlenecek] = useState<string>();
  const [bekliyor, setBekliyor] = useState(false);

  useKabukOlayi('tauri://drag-drop', ({paths}) => {
    if (!paths?.length) return;
    // Yardım ekranında tek e-Fatura dosyası yalnızca okunur.
    if (sayfa === 'yardim' && paths.length === 1 && paths[0]!.toLowerCase().endsWith('.xml')) return;
    const son = depoOku<{engagement?: string; type?: string}>('hakan.yukleme', {});
    setMukellef(mukellefler.some((m) => m.id === son.engagement) ? son.engagement! : '');
    setTur(TURLER.includes(son.type as Tur) ? (son.type as Tur) : 'invoice');
    setYollar(paths);
  });

  const kapat = () => setYollar([]);
  const gonder = async (e: FormEvent) => {
    e.preventDefault();
    if (bekliyor) return;
    setBekliyor(true);
    const r = await islem(() => kabuk.belgeGonder({paths: yollar, engagement_uuid: mukellef, period: donem, doc_type: tur}));
    setBekliyor(false);
    if (!r) return;
    depoYaz('hakan.yukleme', {engagement: mukellef, type: tur});
    bildir({body: t('documents.sending', {count: r.files?.length ?? 0})});
    kapat();
    git('belgeler');
  };
  const adlar = yollar.map(klasorAdi);
  const ozet = adlar.length === 1 ? (klasorGibi(yollar[0]!) ? t('documents.folder_files', {name: adlar[0]!}) : adlar[0]) : t('documents.items', {count: adlar.length, names: adlar.slice(0, 3).join(', ') + (adlar.length > 3 ? '…' : '')});
  const tekKlasor = yollar.length === 1 && klasorGibi(yollar[0]!) ? yollar[0] : undefined;

  return (
    <>
      <Dialog className="form-penceresi" isOpen={!!yollar.length} onOpenChange={(a) => (a ? undefined : kapat())} width={520} purpose="form" padding={0}>
        <DialogHeader className="form-basi" title={t('documents.send_title')} subtitle={ozet} onOpenChange={kapat} />
        <form className="form" onSubmit={gonder}>
          <div className="form-tam">
            <MukellefSecici value={mukellef} onChange={setMukellef} />
          </div>
          <Selector label={t('documents.period')} size="lg" options={secenekler} value={donem} onChange={setDonem} />
          <Selector label={t('documents.type')} size="lg" options={TURLER.map((x) => ({value: x, label: t(`documents.type_${x}`)}))} value={tur} onChange={(v) => setTur(v as Tur)} />
          <div className="form-tam dugmeler saga">
            {tekKlasor ? (
              <Button
                className="sola"
                variant="ghost"
                size="lg"
                label={t('documents.watch_instead')}
                onClick={() => {
                  setIzlenecek(tekKlasor);
                  kapat();
                }}
              />
            ) : null}
            <Button label={t('common.cancel')} variant="ghost" size="lg" onClick={kapat} />
            <Button type="submit" variant="primary" size="lg" label={t('documents.send')} isDisabled={!mukellef} isLoading={bekliyor} />
          </div>
        </form>
      </Dialog>
      <KlasorEkle acik={!!izlenecek} yol={izlenecek} kapat={() => setIzlenecek(undefined)} />
    </>
  );
}
