import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {MetadataList, MetadataListItem} from '@astryxdesign/core/MetadataList';
import {Compass, FileDown} from 'lucide-react';
import {useState} from 'react';
import {sonTeknikHata} from '../hata';
import {DILLER, useDil} from '../i18n';
import {useGezinme} from '../kabuk/gezinme';
import {kabuk} from '../tauri/kabuk';
import {useKabukDegeri, useKabukOlayi} from '../tauri/kancalar';
import type {FaturaOzeti} from '../tauri/turler';
import {Grup, SayfaBasi, Satir, useIslem} from '../ortak';
import {EkranTanitma} from './EkranTanitma';

function Bilgiler({satirlar}: {satirlar: [string, string | number | undefined][]}) {
  return (
    <MetadataList className="bilgiler">
      {satirlar
        .filter(([, d]) => d)
        .map(([ad, d]) => (
          <MetadataListItem key={ad} label={ad}>
            {d}
          </MetadataListItem>
        ))}
    </MetadataList>
  );
}

const dosyaAdi = (yol: string) => yol.split(/[\\/]/).pop() || yol;

function FaturaDenetimi() {
  const {t, dil} = useDil();
  const [sonuc, setSonuc] = useState<{dosya: string; fatura?: FaturaOzeti}>();
  useKabukOlayi('tauri://drag-drop', ({paths}) => {
    const yol = paths?.length === 1 ? paths[0] : undefined;
    if (!yol?.toLowerCase().endsWith('.xml')) return;
    const dosya = dosyaAdi(yol);
    kabuk.faturaIncele(yol).then(
      (fatura) => setSonuc({dosya, fatura}),
      () => setSonuc({dosya}),
    );
  });
  const f = sonuc?.fatura;
  const tutar = Number(f?.payable);
  return (
    <Grup baslik={t('settings.ubl_title')}>
      {sonuc && !f ? <Banner status="error" title={t('settings.ubl_bad')} description={sonuc.dosya} /> : null}
      {f ? (
        <Bilgiler
          satirlar={[
            [t('settings.ubl_file'), sonuc?.dosya],
            [t('settings.ubl_id'), f.id],
            [t('settings.ubl_profile'), [f.profile, f.type].filter(Boolean).join(' / ')],
            [t('settings.ubl_supplier'), f.supplier],
            [t('settings.ubl_customer'), f.customer],
            [
              t('settings.ubl_payable'),
              f.payable && !Number.isNaN(tutar)
                ? `${tutar.toLocaleString(DILLER[dil].etiket, {minimumFractionDigits: 2})} ${f.currency ?? ''}`.trim()
                : f.payable,
            ],
          ]}
        />
      ) : null}
      <div className="birakma">
        <FileDown size={22} strokeWidth={1.7} aria-hidden />
        <strong>{t('settings.ubl_drop')}</strong>
        <span>{t('settings.ubl_note')}</span>
      </div>
    </Grup>
  );
}

export function Yardim() {
  const {t} = useDil();
  const islem = useIslem();
  const {git} = useGezinme();
  const [hizmet, setHizmet, yenile] = useKabukDegeri(kabuk.hizmet);
  const [guncelleme] = useKabukDegeri(kabuk.guncelleme);
  useKabukOlayi('sidecar://health', (problem) => setHizmet((h) => (h ? {...h, problem} : h)));
  const b = hizmet?.ready;
  return (
    <>
      <SayfaBasi baslik={t('nav.yardim')} aciklama={t('help.intro')} />
      <Grup>
        <Satir ikon={Compass} baslik={t('nav.rehber')} aciklama={t('help.guide_note')} uc={<Button label={t('help.guide_open')} onClick={() => git('rehber')} />} />
      </Grup>
      <EkranTanitma />
      <FaturaDenetimi />
      <Grup baslik={t('help.support')} aciklama={t('settings.adv_note')}>
        <Bilgiler
          satirlar={[
            [t('settings.adv_app'), guncelleme?.current],
            [t('settings.adv_service'), hizmet?.alive ? t('settings.adv_running', {version: b?.version ?? ''}) : t('settings.adv_stopped')],
            [t('settings.adv_platform'), b?.os ? `${b.os} / ${b.arch}` : undefined],
            [t('settings.adv_pid'), b?.pid],
            [t('settings.adv_log'), t('settings.adv_log_value')],
            [t('settings.adv_problem'), hizmet?.problem?.detail],
            [t('settings.adv_last_error'), sonTeknikHata()],
          ]}
        />
        <div className="dugmeler grup-alti">
          <Button
            label={t('settings.adv_ping')}
            clickAction={async () => {
              await islem(kabuk.yokla, 'settings.adv_ping_ok');
              // Son teknik hata satırı da yenilenir.
              await yenile();
            }}
          />
          <Button
            label={t('settings.adv_restart')}
            clickAction={async () => {
              await islem(kabuk.hizmetiYenidenBaslat, 'settings.adv_restart_ok');
              await yenile();
            }}
          />
        </div>
      </Grup>
    </>
  );
}
