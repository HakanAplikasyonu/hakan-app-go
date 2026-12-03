// "Neler yapabiliyorum?" (#1036): üç biçim ve senaryolar. "Göster" gerçek bir
// tarayıcı açar; uygulama yanına geçip adımları gösterir (canli/Canli.tsx).
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {RadioList, RadioListItem} from '@astryxdesign/core/RadioList';
import {Selector} from '@astryxdesign/core/Selector';
import {CircleCheck, Play} from 'lucide-react';
import {useEffect, useState} from 'react';
import {useCanli} from '../canli/durum';
import {useDil} from '../i18n';
import {useGezinme} from '../kabuk/gezinme';
import {useMerkez} from '../merkez';
import {SayfaBasi, useIslem, useKisaZaman} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import type {Bicim, RehberListesi, Senaryo} from '../tauri/turler';

const BICIMLER: Bicim[] = ['gosterim', 'kontrol', 'gercek'];
const HEPSI = 'hepsi';

export function Rehber({yalnizGosterim}: {yalnizGosterim?: boolean}) {
  const {t, dil} = useDil();
  const islem = useIslem();
  const [bicim, setBicim] = useState<Bicim>('gosterim');
  const [liste, setListe] = useState<RehberListesi>();
  useEffect(() => {
    void islem(() => kabuk.rehberListesi(dil)).then((l) => l && setListe(l));
  }, [dil, islem]);
  const tam = liste?.scenarios.find((s) => s.id === 'tam');
  return (
    <>
      <SayfaBasi baslik={t('nav.rehber')} aciklama={t('guide.intro')} />
      {yalnizGosterim ? null : <div className="secenekler aciklamali uc">
        <RadioList label={t('guide.mode')} isLabelHidden value={bicim} onChange={(b) => setBicim(b as Bicim)}>
          {BICIMLER.map((b) => (
            <RadioListItem key={b} value={b} label={t(`guide.mode_${b}`)} description={t(`guide.mode_${b}_note`)} />
          ))}
        </RadioList>
      </div>}
      {bicim === 'gosterim' ? (
        <section className="senaryolar">
          {liste?.scenarios.filter((s) => s.id !== 'tam').map((s) => <SenaryoKarti key={s.id} s={s} />)}
          {tam ? <TamTur tam={tam} ekranlar={liste?.screens ?? []} bicim="gosterim" /> : null}
          <p className="grup-notu">{t('guide.sample_note')}</p>
        </section>
      ) : bicim === 'kontrol' ? (
        <Kontrol ekranlar={liste?.screens ?? []} tam={tam} />
      ) : (
        <Gercek />
      )}
    </>
  );
}

function SenaryoKarti({s}: {s: Senaryo}) {
  const {t} = useDil();
  const kisa = useKisaZaman();
  const {baslat} = useCanli();
  return (
    <article className="senaryo">
      <h2>{s.title}</h2>
      <p>{s.explain}</p>
      <div className="senaryo-alt">
        <span>
          {t('guide.about', {n: s.seconds})}
          {s.last_ok ? (
            <span className="senaryo-oldu">
              <CircleCheck size={13} aria-hidden />
              {t('guide.last_ok', {when: kisa(s.last_ok)})}
            </span>
          ) : null}
        </span>
        <Button label={t('guide.show')} aria-label={t('guide.show_what', {what: s.title})} icon={<Play size={13} aria-hidden />} clickAction={() => baslat('gosterim', s.id)} />
      </div>
    </article>
  );
}

function TamTur({tam, ekranlar, bicim}: {tam: Senaryo; ekranlar: RehberListesi['screens']; bicim: Bicim}) {
  const {t} = useDil();
  const {baslat} = useCanli();
  const [ekran, setEkran] = useState(HEPSI);
  return (
    <article className="senaryo senaryo-tam">
      <div>
        <h2>{tam.title}</h2>
        <p>{tam.explain}</p>
      </div>
      <div className="senaryo-alt">
        <Selector label={t('guide.screen')} isLabelHidden width={200} value={ekran} onChange={setEkran} options={[{value: HEPSI, label: t('guide.all_screens')}, ...ekranlar.map((e) => ({value: e.id, label: e.title}))]} />
        <Button variant="primary" label={t('guide.show')} aria-label={t('guide.show_what', {what: tam.title})} icon={<Play size={13} aria-hidden />} clickAction={() => baslat(bicim, 'tam', ekran === HEPSI ? '' : ekran)} />
      </div>
    </article>
  );
}

// Kontrol biçimi ekranları haritadaki adlarıyla gezer (helper/guide.go).
const KONTROL_EKRANI: Record<string, string> = {firma: 'company', hesap_plani: 'accounts', plan_aktarim: 'plan_import', fis_aktarim: 'import', mizan: 'exports.trial_balance', bordro: 'exports.payroll'};

function Kontrol({ekranlar, tam}: {ekranlar: RehberListesi['screens']; tam?: Senaryo}) {
  const {t} = useDil();
  const {git} = useGezinme();
  const {yardimci} = useMerkez();
  if (yardimci?.map?.placeholder || !tam) return <HaritaYok />;
  return (
    <section className="senaryolar">
      <TamTur bicim="kontrol" tam={{...tam, title: t('guide.check_title'), explain: t('guide.check_note')}} ekranlar={ekranlar.flatMap((e) => (KONTROL_EKRANI[e.id] ? [{...e, id: KONTROL_EKRANI[e.id] as string}] : []))} />
      {yardimci?.enabled ? null : (
        <Banner status="info" title={t('guide.check_needs')} endContent={<Button label={t('guide.open_luca')} onClick={() => git('aktarimlar')} />} />
      )}
    </section>
  );
}

function Gercek() {
  const {t} = useDil();
  const {yardimci} = useMerkez();
  const {baslat} = useCanli();
  if (yardimci?.map?.placeholder) return <HaritaYok />;
  return (
    <section className="senaryolar">
      <article className="senaryo senaryo-tam">
        <div>
          <h2>{t('guide.real_title')}</h2>
          <p>{t('guide.real_note')}</p>
        </div>
        <div className="senaryo-alt">
          <Button variant="primary" label={t('guide.real_start')} icon={<Play size={13} aria-hidden />} isDisabled={!!yardimci?.current} clickAction={() => baslat('gercek', 'gercek')} />
        </div>
      </article>
    </section>
  );
}

function HaritaYok() {
  const {t} = useDil();
  const {git} = useGezinme();
  return <Banner status="info" title={t('guide.no_map')} description={t('guide.no_map_note')} endContent={<Button label={t('guide.teach')} onClick={() => git('yardim')} />} />;
}
