import {AppShell} from '@astryxdesign/core/AppShell';
import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {Kbd} from '@astryxdesign/core/Kbd';
import {SideNav, SideNavItem, SideNavSection} from '@astryxdesign/core/SideNav';
import {StatusDot} from '@astryxdesign/core/StatusDot';
import {ArrowLeft, ArrowLeftRight, Compass, FolderOpen, Globe, House, LifeBuoy, Plug, Search, Settings, type LucideIcon} from 'lucide-react';
import {useEffect, useState, type ReactNode} from 'react';
import {Ayarlar} from '../ayarlar/Ayarlar';
import {Baglantilar} from '../baglantilar/Baglantilar';
import {Canli} from '../canli/Canli';
import {useCanli} from '../canli/durum';
import {useDuzen} from '../duzen';
import {useDil, type Anahtar} from '../i18n';
import {Kurulum} from '../kurulum/Kurulum';
import {TacIsareti} from '../marka/Tac';
import {useMerkez} from '../merkez';
import {Aktarimlar} from '../sayfalar/Aktarimlar';
import {BelgeBirakma} from '../sayfalar/BelgeBirakma';
import {Belgeler} from '../sayfalar/Belgeler';
import {Ozet} from '../sayfalar/Ozet';
import {Rehber} from '../sayfalar/Rehber';
import {Web} from '../sayfalar/Web';
import {Yardim} from '../sayfalar/Yardim';
import {sorunSayisi} from '../sorunlar';
import {useKabukOlayi} from '../tauri/kancalar';
import {useGezinme, type Sayfa} from './gezinme';
import {KomutPaleti} from './KomutPaleti';

const EKRAN: Record<Sayfa, {ikon: LucideIcon; ekran: () => ReactNode}> = {
  ozet: {ikon: House, ekran: Ozet},
  aktarimlar: {ikon: ArrowLeftRight, ekran: Aktarimlar},
  belgeler: {ikon: FolderOpen, ekran: Belgeler},
  web: {ikon: Globe, ekran: Web},
  baglantilar: {ikon: Plug, ekran: Baglantilar},
  rehber: {ikon: Compass, ekran: () => <Rehber />},
  ayarlar: {ikon: Settings, ekran: Ayarlar},
  yardim: {ikon: LifeBuoy, ekran: Yardim},
};

// Tepsi menüsünün eski ekran adları.
const TEPSI: Record<string, Sayfa> = {panel: 'web', folders: 'belgeler', history: 'belgeler', problems: 'ozet', settings: 'ayarlar', program: 'baglantilar'};

/** Menünün altındaki bağlantı durumu. */
function BaglantiDurumu() {
  const {t} = useDil();
  const {ajan, yanitYok, duraklatildi, sorunlar} = useMerkez();
  const [renk, anahtar]: ['success' | 'warning' | 'error' | 'neutral', Anahtar] = yanitYok
    ? ['error', 'nav.state_service']
    : ajan?.heartbeat_error
      ? ['error', 'nav.state_offline']
      : duraklatildi
        ? ['neutral', 'nav.state_paused']
        : sorunSayisi(sorunlar)
          ? ['warning', 'nav.state_look']
          : ['success', 'nav.state_ok'];
  return (
    <div className="baglanti">
      <StatusDot variant={renk} label={t(anahtar)} />
      <div>
        <strong>{ajan?.organization?.name}</strong>
        <span>{t(anahtar)}</span>
      </div>
    </div>
  );
}

export function Uygulama() {
  const {t} = useDil();
  const {sayfa, git} = useGezinme();
  const {duzen} = useDuzen();
  const m = useMerkez();
  const {acik} = useCanli();
  const [palet, setPalet] = useState(false);
  // Hesap açmadan önce de HAKAN'ın ne yaptığı izlenebilir (örnek Luca).
  const [tanitim, setTanitim] = useState(false);
  const [kurulumBitti, setKurulumBitti] = useState(false);
  useKabukOlayi('shell://navigate', (ad) => {
    const s = TEPSI[ad];
    if (s) git(s);
  });
  useEffect(() => {
    if (m.ajan && !m.ajan.signed_in) setKurulumBitti(false);
  }, [m.ajan]);

  if (acik) return <Canli />;
  const hazir = !!m.ajan?.signed_in && m.ajan.running;
  if (!hazir && tanitim) {
    return (
      <main className="tanitim">
        <div className="sayfa">
          <div className="alt-sayfa-basi">
            <Button variant="ghost" size="sm" label={t('guide.back_login')} icon={<ArrowLeft size={15} aria-hidden />} onClick={() => setTanitim(false)} />
          </div>
          <Rehber yalnizGosterim />
        </div>
      </main>
    );
  }
  if (!hazir || (!kurulumBitti && !m.ajan?.watches?.length && kurulumGerekli())) return <Kurulum bitti={() => setKurulumBitti(true)} tanit={() => setTanitim(true)} />;
  const sayi: Partial<Record<Sayfa, number>> = {
    ozet: sorunSayisi(m.sorunlar, 'hizmet'),
    belgeler: sorunSayisi(m.sorunlar, 'belgeler'),
    baglantilar: sorunSayisi(m.sorunlar, 'luca', 'sgk'),
    web: m.yeniBelge,
  };
  const satir = (s: Sayfa) => {
    const Ikon = EKRAN[s].ikon;
    const n = sayi[s] ?? 0;
    const guncel = s === 'ayarlar' && m.guncelleme?.state === 'available';
    return (
      <SideNavItem
        key={s}
        label={t(`nav.${s}`)}
        icon={<Ikon size={17} strokeWidth={1.9} aria-hidden />}
        isSelected={s === sayfa}
        onClick={() => git(s)}
        endContent={n ? <Badge variant={s === 'web' ? 'info' : 'warning'} label={n} /> : guncel ? <Badge variant="info" label={t('nav.update')} /> : undefined}
      />
    );
  };
  const Ekran = EKRAN[sayfa].ekran;

  return (
    <AppShell
      className="kabuk"
      contentPadding={0}
      mobileNav={{breakpoint: 'none'}}
      sideNav={
        <SideNav
          className="yan-menu"
          header={
            <>
              <div className="marka">
                <TacIsareti />
                <span>hakan</span>
              </div>
              <Button className="ara" variant="secondary" size="sm" label={t('palette.open')} icon={<Search size={14} aria-hidden />} endContent={<Kbd keys="mod+k" />} onClick={() => setPalet(true)} />
            </>
          }
          footer={
            <>
              <SideNavSection title={t('nav.app')} isHeaderHidden>
                {satir('ayarlar')}
                {satir('yardim')}
              </SideNavSection>
              <BaglantiDurumu />
            </>
          }
        >
          <SideNavSection title={t('nav.work')} isHeaderHidden>
            {satir('ozet')}
            {duzen.sira.filter((s) => !duzen.gizli.includes(s)).map(satir)}
          </SideNavSection>
        </SideNav>
      }
    >
      <div className="sayfa" data-sayfa={sayfa} key={sayfa}>
        <Ekran />
      </div>
      <KomutPaleti acik={palet} setAcik={setPalet} />
      <BelgeBirakma />
    </AppShell>
  );
}

const kurulumGerekli = () => {
  try {
    return localStorage.getItem('hakan.kurulum.atlandi') !== 'true';
  } catch {
    return false;
  }
};
