import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Button} from '@astryxdesign/core/Button';
import {IconButton} from '@astryxdesign/core/IconButton';
import {RadioList, RadioListItem} from '@astryxdesign/core/RadioList';
import {Selector} from '@astryxdesign/core/Selector';
import {Switch} from '@astryxdesign/core/Switch';
import {ArrowDown, ArrowUp} from 'lucide-react';
import {useState} from 'react';
import {KARTLAR, MENU_SIRASI, VARSAYILAN, useDuzen, type Duzen as DuzenKaydi} from '../duzen';
import {useDil} from '../i18n';
import type {Sayfa} from '../kabuk/gezinme';
import {Grup, Satir} from '../ortak';

/** Hazır düzenler: işe göre menüde kalanlar ve açılış ekranı. */
const HAZIR: Record<'tam' | 'belge' | 'aktarim', Partial<DuzenKaydi>> = {
  tam: VARSAYILAN,
  belge: {sira: ['belgeler', 'web', 'aktarimlar', 'baglantilar', 'rehber'], gizli: ['aktarimlar', 'rehber'], kartlar: ['durum', 'sayilar', 'son'], acilis: 'belgeler'},
  aktarim: {sira: ['aktarimlar', 'web', 'baglantilar', 'belgeler', 'rehber'], gizli: [], kartlar: ['durum', 'gorev', 'sayilar', 'son'], acilis: 'aktarimlar'},
};
const ayni = (d: DuzenKaydi, h: Partial<DuzenKaydi>) => (Object.keys(h) as (keyof DuzenKaydi)[]).every((k) => k === 'dar' || JSON.stringify(d[k]) === JSON.stringify(h[k]));

export function Duzen() {
  const {t} = useDil();
  const {duzen, degistir} = useDuzen();
  const [sor, setSor] = useState(false);
  const tasi = (s: Sayfa, yon: -1 | 1) => {
    const sira = [...duzen.sira];
    const i = sira.indexOf(s);
    const j = i + yon;
    if (j < 0 || j >= sira.length) return;
    [sira[i], sira[j]] = [sira[j]!, sira[i]!];
    degistir({sira});
  };
  const gorunen = ['ozet', ...duzen.sira.filter((s) => !duzen.gizli.includes(s))] as Sayfa[];
  const secili = (Object.keys(HAZIR) as (keyof typeof HAZIR)[]).find((h) => ayni(duzen, HAZIR[h])) ?? '';
  return (
    <>
      <RadioList containerClassName="secenekler uc aciklamali" label={t('layout.ready')} orientation="horizontal" value={secili} onChange={(v) => degistir(HAZIR[v as keyof typeof HAZIR])}>
        {(['tam', 'belge', 'aktarim'] as const).map((h) => (
          <RadioListItem key={h} value={h} label={t(`layout.ready_${h}`)} description={t(`layout.ready_${h}_note`)} />
        ))}
      </RadioList>
      <Grup baslik={t('layout.menu')} aciklama={t('layout.menu_note')}>
        {duzen.sira.map((s, i) => (
          <Satir
            key={s}
            baslik={t(`nav.${s}`)}
            uc={
              <>
                <IconButton variant="ghost" label={t('layout.up', {name: t(`nav.${s}`)})} icon={<ArrowUp size={16} aria-hidden />} isDisabled={i === 0} onClick={() => tasi(s, -1)} />
                <IconButton variant="ghost" label={t('layout.down', {name: t(`nav.${s}`)})} icon={<ArrowDown size={16} aria-hidden />} isDisabled={i === MENU_SIRASI.length - 1} onClick={() => tasi(s, 1)} />
                <Switch
                  label={t('layout.show', {name: t(`nav.${s}`)})}
                  isLabelHidden
                  value={!duzen.gizli.includes(s)}
                  onChange={(acik) =>
                    degistir({
                      gizli: acik ? duzen.gizli.filter((g) => g !== s) : [...duzen.gizli, s],
                      // Gizlenen ekran açılış ekranı olarak kalmaz.
                      ...(!acik && duzen.acilis === s ? {acilis: 'ozet' as const} : {}),
                    })
                  }
                />
              </>
            }
          />
        ))}
      </Grup>
      <Grup baslik={t('layout.summary')}>
        {KARTLAR.map((k) => (
          <Satir
            key={k}
            baslik={t(`layout.card_${k}`)}
            uc={<Switch label={t(`layout.card_${k}`)} isLabelHidden value={duzen.kartlar.includes(k)} onChange={(acik) => degistir({kartlar: KARTLAR.filter((x) => (x === k ? acik : duzen.kartlar.includes(x)))})} />}
          />
        ))}
      </Grup>
      <Grup>
        <Satir
          baslik={t('layout.start')}
          aciklama={t('layout.start_note')}
          uc={<Selector label={t('layout.start')} isLabelHidden width={190} value={duzen.acilis} options={gorunen.map((s) => ({value: s, label: t(`nav.${s}`)}))} onChange={(v) => degistir({acilis: v as Sayfa})} />}
        />
        <Satir baslik={t('layout.reset')} aciklama={t('layout.reset_note')} uc={<Button label={t('layout.reset_do')} onClick={() => setSor(true)} />} />
      </Grup>
      <AlertDialog
        isOpen={sor}
        onOpenChange={setSor}
        title={t('layout.reset')}
        description={t('layout.reset_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('layout.reset_do')}
        actionVariant="primary"
        onAction={() => {
          degistir(VARSAYILAN);
          setSor(false);
        }}
      />
    </>
  );
}
