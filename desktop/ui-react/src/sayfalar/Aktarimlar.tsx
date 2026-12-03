import {Button} from '@astryxdesign/core/Button';
import {EmptyState} from '@astryxdesign/core/EmptyState';
import {SegmentedControl, SegmentedControlItem} from '@astryxdesign/core/SegmentedControl';
import {Switch} from '@astryxdesign/core/Switch';
import {useState} from 'react';
import {useDil} from '../i18n';
import {useGezinme} from '../kabuk/gezinme';
import {SorunListesi} from '../kabuk/SorunListesi';
import {BosTac} from '../marka/Tac';
import {useMerkez} from '../merkez';
import {Grup, SayfaBasi, Satir, useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import {AktarimSatiri, CalisanGorev, useAktarimlar} from './aktarim';

export function Aktarimlar() {
  const {t} = useDil();
  const islem = useIslem();
  const {git} = useGezinme();
  const {yardimci, setYardimci, lucaGirisi} = useMerkez();
  const aktarimlar = useAktarimlar();
  const [suzgec, setSuzgec] = useState('hepsi');
  const liste = suzgec === 'hepsi' ? aktarimlar : aktarimlar.filter((a) => a.renk === 'error' || a.renk === 'warning');
  const izin = !!yardimci?.office?.consent;
  const kurulu = izin && (lucaGirisi?.saved || yardimci?.enabled || !!aktarimlar.length);
  const calisan = yardimci?.current;

  return (
    <>
      <SayfaBasi baslik={t('nav.aktarimlar')} aciklama={t('transfers.intro')} />
      <SorunListesi yerler={['luca', 'sgk']} />
      <CalisanGorev />
      {kurulu ? (
        <Grup>
          <Satir
            baslik={t('transfers.accept')}
            aciklama={yardimci?.map?.placeholder ? t('transfers.not_open') : yardimci?.enabled ? yardimci.note || t('transfers.accept_on') : t('transfers.accept_off')}
            uc={
              <Switch
                label={t('transfers.accept')}
                isLabelHidden
                value={!!yardimci?.enabled}
                isDisabled={!!calisan}
                changeAction={async (acik) => {
                  const y = await islem(acik ? kabuk.lucaAc : kabuk.lucaKapat);
                  if (y) setYardimci(y);
                }}
              />
            }
          />
        </Grup>
      ) : null}
      {aktarimlar.length ? (
        <Grup
          baslik={t('transfers.list')}
          uc={
            <SegmentedControl label={t('transfers.filter')} size="sm" value={suzgec} onChange={setSuzgec}>
              <SegmentedControlItem value="hepsi" label={t('transfers.all')} />
              <SegmentedControlItem value="sorunlu" label={t('transfers.unfinished')} />
            </SegmentedControl>
          }
        >
          {liste.length ? liste.map((a) => <AktarimSatiri key={a.id} a={a} />) : <Satir baslik={t('transfers.none_unfinished')} />}
        </Grup>
      ) : calisan ? null : kurulu ? (
        <EmptyState className="bos" icon={<BosTac />} title={t('transfers.empty')} description={t('transfers.empty_note')} actions={<Button label={t('transfers.open_web')} variant="primary" onClick={() => git('web')} />} />
      ) : (
        <EmptyState className="bos" icon={<BosTac />} title={t('transfers.setup_title')} description={t('transfers.setup_note')} actions={<Button label={t('transfers.setup')} variant="primary" onClick={() => git('baglantilar', 'luca')} />} />
      )}
    </>
  );
}
