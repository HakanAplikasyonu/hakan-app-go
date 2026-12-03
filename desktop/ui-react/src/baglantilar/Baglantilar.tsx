import {Badge, type BadgeVariant} from '@astryxdesign/core/Badge';
import {ClickableCard} from '@astryxdesign/core/ClickableCard';
import {Building2, ChevronRight, Database, FolderOutput, ShieldCheck, type LucideIcon} from 'lucide-react';
import type {ReactNode} from 'react';
import {useDil, type Anahtar} from '../i18n';
import {useGezinme, type BaglantiAdi} from '../kabuk/gezinme';
import {useMerkez} from '../merkez';
import {SayfaBasi} from '../ortak';
import {sorunSayisi} from '../sorunlar';
import {AktarimKlasorleri} from './AktarimKlasorleri';
import {BaglantiBasi} from './BaglantiBasi';
import {Luca} from './Luca';
import {Muhasebe} from './Muhasebe';
import {Sgk} from './Sgk';

function Zirve() {
  const {t} = useDil();
  return (
    <>
      <BaglantiBasi baslik={t('connections.zirve')} aciklama={t('connections.zirve_intro')} />
      <AktarimKlasorleri program="zirve" />
    </>
  );
}

const EKRAN: Record<BaglantiAdi, () => ReactNode> = {
  luca: Luca,
  sgk: Sgk,
  zirve: Zirve,
  logo: () => <Muhasebe program="logo" />,
  mikro: () => <Muhasebe program="mikro" />,
};
const IKON: Record<BaglantiAdi, LucideIcon> = {luca: Building2, sgk: ShieldCheck, zirve: FolderOutput, logo: Database, mikro: Database};

export function Baglantilar() {
  const {t} = useDil();
  const {alt, git} = useGezinme();
  const m = useMerkez();
  if (alt && alt in EKRAN) {
    const Ekran = EKRAN[alt as BaglantiAdi];
    return <Ekran />;
  }
  const klasor = (p: string) => (m.ajan?.transfer_targets ?? []).filter((k) => k.driver === p).length;
  const lucaKurulu = !!m.lucaGirisi?.saved || !!m.yardimci?.enabled || klasor('luca') > 0;
  const durum = (ad: BaglantiAdi): [BadgeVariant, Anahtar, number?] => {
    switch (ad) {
      case 'luca':
        return !lucaKurulu ? ['neutral', 'connections.set_up'] : sorunSayisi(m.sorunlar, 'luca') ? ['warning', 'connections.look'] : ['success', 'connections.ready'];
      case 'sgk':
        return !m.sgkGirisleri.length ? ['neutral', 'connections.set_up'] : sorunSayisi(m.sorunlar, 'sgk') ? ['warning', 'connections.look'] : ['success', 'connections.workplaces', m.sgkGirisleri.length];
      case 'zirve':
        return klasor('zirve') ? ['success', 'connections.folders', klasor('zirve')] : ['neutral', 'connections.set_up'];
      default:
        return ['neutral', 'connections.try'];
    }
  };
  const kart = (ad: BaglantiAdi) => {
    const Ikon = IKON[ad];
    const [renk, yazi, count] = durum(ad);
    return (
      <ClickableCard key={ad} className="baglanti-karti" label={`${t(`connections.${ad}`)}: ${t(yazi, {count: count ?? 0})}`} onClick={() => git('baglantilar', ad)}>
        <span className="satir-ikon">
          <Ikon size={18} strokeWidth={1.9} aria-hidden />
        </span>
        <span className="satir-metin">
          <strong>{t(`connections.${ad}`)}</strong>
          <span className="satir-aciklama">{t(`connections.${ad}_intro`)}</span>
        </span>
        <Badge variant={renk} label={t(yazi, {count: count ?? 0})} />
        <ChevronRight size={16} aria-hidden />
      </ClickableCard>
    );
  };
  return (
    <>
      <SayfaBasi baslik={t('nav.baglantilar')} aciklama={t('connections.intro')} />
      <section className="baglanti-listesi" aria-label={t('connections.main')}>
        {(['luca', 'sgk'] as const).map(kart)}
      </section>
      <section className="baglanti-listesi">
        <h2>{t('connections.programs')}</h2>
        {(['zirve', 'logo', 'mikro'] as const).map(kart)}
      </section>
    </>
  );
}
