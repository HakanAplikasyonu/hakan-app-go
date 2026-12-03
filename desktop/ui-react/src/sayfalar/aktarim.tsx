// Aktarımlar: Luca görevleri, SGK görevleri ve klasöre bırakılan dosyalar tek
// listede; her satır sonucunu ve nedenini söyler.
import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {ProgressBar} from '@astryxdesign/core/ProgressBar';
import {AppWindow} from 'lucide-react';
import {useEffect, useMemo, useState} from 'react';
import {sgkGerekcesi} from '../baglantilar/Sgk';
import {AdimListesi} from '../canli/AdimListesi';
import {adimlariTopla, type Adim} from '../canli/durum';
import {useDil, type Anahtar, type Cevir} from '../i18n';
import trMetin from '../locales/tr/transfers.json';
import {useMerkez} from '../merkez';
import {Satir, useIslem, useKisaZaman} from '../ortak';
import {kodIstiyor} from '../sorunlar';
import {kabuk} from '../tauri/kabuk';
import {useKabukOlayi} from '../tauri/kancalar';
import type {AdimOlayi, Gorev} from '../tauri/turler';

export interface Aktarim {
  id: string;
  at: string;
  mukellef: string;
  is: string;
  neden: string;
  renk: 'success' | 'warning' | 'error' | 'neutral';
  sonuc: string;
}

const varsa = (anahtar: string, t: Cevir, yoksa: Anahtar) => t(anahtar in trMetin ? (`transfers.${anahtar}` as Anahtar) : yoksa);
const RENK: Record<string, Aktarim['renk']> = {done: 'success', delivered: 'success', partial: 'warning', needs_check: 'warning', retry: 'warning', failed: 'error'};

export function useAktarimlar(): Aktarim[] {
  const {t} = useDil();
  const {yardimci, sgk, ajan, mukellefAdi} = useMerkez();
  return useMemo(() => {
    const liste: Aktarim[] = [];
    for (const g of yardimci?.recent ?? []) {
      liste.push({id: `l-${g.task_uuid}-${g.at}`, at: g.at, mukellef: g.taxpayer ?? '', is: varsa(`kind_${g.kind}`, t, 'transfers.kind_other'), neden: g.reason ?? '', renk: RENK[g.outcome] ?? 'neutral', sonuc: varsa(`out_${g.outcome}`, t, 'transfers.out_other')});
    }
    (sgk?.recent ?? []).forEach((g, i) => {
      if (!g.at) return;
      liste.push({id: `s-${g.at}-${i}`, at: g.at, mukellef: g.taxpayer ?? '', is: t('transfers.kind_sgk'), neden: sgkGerekcesi(g.reason, t), renk: RENK[g.outcome] ?? 'neutral', sonuc: varsa(`sgk_${g.outcome}`, t, 'transfers.out_other')});
    });
    (ajan?.transfer?.recent ?? []).forEach((g, i) => {
      const oldu = g.outcome === 'delivered';
      liste.push({
        id: `k-${g.at}-${i}`,
        at: g.at,
        mukellef: mukellefAdi(g),
        is: [t(`transfers.folder_${g.driver}`), g.period].filter(Boolean).join(', '),
        neden: oldu ? t('transfers.folder_done', {folder: g.folder ?? '', files: (g.files ?? []).join(', ')}) : (g.reason ?? ''),
        renk: RENK[g.outcome] ?? 'neutral',
        sonuc: varsa(`out_${g.outcome}`, t, 'transfers.out_other'),
      });
    });
    return liste.sort((a, b) => b.at.localeCompare(a.at));
  }, [ajan, mukellefAdi, sgk, t, yardimci]);
}

export function AktarimSatiri({a}: {a: Aktarim}) {
  const kisa = useKisaZaman();
  return <Satir baslik={a.mukellef || a.is} aciklama={[a.mukellef ? a.is : '', a.neden].filter(Boolean).join('. ')} uc={<><span className="zaman">{kisa(a.at)}</span><Badge variant={a.renk} label={a.sonuc} /></>} />;
}

export const gorevTuru = (kind: string, t: Cevir) => varsa(`kind_${kind}`, t, 'transfers.kind_other');
export const gorevAdi = (g: Gorev, t: Cevir) => g.title || gorevTuru(g.kind ?? '', t);

/** Çalışan görevin Luca'daki adımları; görev değişince baştan başlar. */
function useGunlukAdimlar(gorev?: string): Adim[] {
  const [kayit, setKayit] = useState<{gorev?: string; olaylar: AdimOlayi[]}>({olaylar: []});
  useEffect(() => {
    if (!gorev) return;
    let birakildi = false;
    kabuk.adimlar().then(
      (a) => !birakildi && setKayit({gorev, olaylar: a.items ?? []}),
      () => undefined,
    );
    return () => {
      birakildi = true;
    };
  }, [gorev]);
  useKabukOlayi('sidecar://event', ({event, data}) => {
    if (event !== 'helper.step' || !gorev) return;
    const o = data as AdimOlayi;
    setKayit((k) => (k.olaylar.some((x) => x.seq === o.seq) ? k : {gorev, olaylar: [...k.olaylar, o]}));
  });
  return useMemo(() => (kayit.gorev === gorev ? adimlariTopla([], kayit.olaylar) : []), [gorev, kayit]);
}

/** Şu an çalışan görev; kullanıcıyı bekliyorsa ne yapacağını söyler. */
export function CalisanGorev() {
  const {t} = useDil();
  const islem = useIslem();
  const {yardimci, setYardimci, setKodAcik} = useMerkez();
  const [iptal, setIptal] = useState(false);
  const adimlar = useGunlukAdimlar(yardimci?.current?.task_uuid);
  const g = yardimci?.current;
  if (!g) return null;
  const bekliyor = g.waiting ? varsa(`wait_${g.waiting}`, t, 'transfers.wait_other') : '';
  return (
    <section className="gorev" data-bekliyor={bekliyor ? '' : undefined} aria-live="polite">
      <div className="gorev-basi">
        <div>
          <h2>{g.taxpayer || gorevAdi(g, t)}</h2>
          <span>{[g.taxpayer ? gorevAdi(g, t) : '', g.total && g.total > 1 ? t('transfers.position', {n: g.position ?? 1, total: g.total}) : ''].filter(Boolean).join(', ')}</span>
        </div>
        <Badge variant={bekliyor ? 'warning' : 'info'} label={t(bekliyor ? 'transfers.waiting' : 'transfers.running')} />
      </div>
      <p>{bekliyor || g.message}</p>
      {g.steps ? <ProgressBar label={t('transfers.progress')} isLabelHidden value={g.step ?? 0} max={g.steps} /> : null}
      {adimlar.length ? <AdimListesi adimlar={adimlar} /> : null}
      <div className="dugmeler">
        {kodIstiyor(yardimci) ? (
          <Button variant="primary" label={t('connections.code_enter')} onClick={() => setKodAcik(true)} />
        ) : (
        <Button
          variant={bekliyor ? 'primary' : 'secondary'}
          icon={<AppWindow size={15} aria-hidden />}
          label={t('transfers.show_window')}
          clickAction={async () => {
            const y = await islem(() => kabuk.lucaGoster(true, false));
            if (y) setYardimci(y);
          }}
          isDisabled={!bekliyor}
          tooltip={bekliyor ? undefined : t('transfers.show_window_busy')}
        />
        )}
        <Button variant="ghost" label={t('transfers.cancel')} onClick={() => setIptal(true)} />
      </div>
      <AlertDialog
        isOpen={iptal}
        onOpenChange={setIptal}
        title={t('transfers.cancel_title')}
        description={t('transfers.cancel_body', {name: gorevAdi(g, t)})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('transfers.cancel')}
        onAction={async () => {
          const y = await islem(kabuk.goreviIptalEt, 'transfers.cancelled_ok');
          if (y) setYardimci(y);
          setIptal(false);
        }}
      />
    </section>
  );
}
