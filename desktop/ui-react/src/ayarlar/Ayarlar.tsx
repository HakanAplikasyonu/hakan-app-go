import {AppShell} from '@astryxdesign/core/AppShell';
import {SideNav, SideNavItem, SideNavSection} from '@astryxdesign/core/SideNav';
import {StatusDot} from '@astryxdesign/core/StatusDot';
import {Building2, CloudDownload, LifeBuoy, Monitor, Palette, ShieldCheck, type LucideIcon} from 'lucide-react';
import {useState, type ReactNode} from 'react';
import {useDil, type Anahtar} from '../i18n';
import {TacIsareti} from '../marka/Tac';
import {kabuk} from '../tauri/kabuk';
import {useKabukDegeri} from '../tauri/kancalar';
import {Genel} from './Genel';
import {Gelismis} from './Gelismis';
import {Gorunum} from './Gorunum';
import {Guncellemeler} from './Guncellemeler';
import {Luca} from './Luca';
import {Sgk} from './Sgk';

export type BolumAdi = 'genel' | 'luca' | 'sgk' | 'gorunum' | 'guncelleme' | 'gelismis';
type BolumEkrani = (p: {git: (b: BolumAdi) => void}) => ReactNode;

const BOLUMLER: {ad: BolumAdi; baslik: Anahtar; ikon: LucideIcon; ekran: BolumEkrani}[] = [
  {ad: 'genel', baslik: 'settings.nav_general', ikon: Monitor, ekran: Genel},
  {ad: 'luca', baslik: 'settings.nav_luca', ikon: Building2, ekran: Luca},
  {ad: 'sgk', baslik: 'settings.nav_sgk', ikon: ShieldCheck, ekran: Sgk},
  {ad: 'gorunum', baslik: 'settings.nav_look', ikon: Palette, ekran: Gorunum},
  {ad: 'guncelleme', baslik: 'settings.nav_update', ikon: CloudDownload, ekran: Guncellemeler},
  {ad: 'gelismis', baslik: 'settings.nav_advanced', ikon: LifeBuoy, ekran: Gelismis},
];

/** Menünün altındaki bağlantı durumu. */
function BaglantiDurumu() {
  const {t} = useDil();
  const [ajan] = useKabukDegeri(kabuk.ajan);
  const bagli = !!ajan?.running;
  const durum = t(bagli ? 'settings.connected' : 'settings.disconnected');
  return (
    <div className="baglanti">
      <StatusDot variant={bagli ? 'success' : 'neutral'} label={durum} />
      <div>
        <strong>{ajan?.organization?.name ?? durum}</strong>
        {ajan?.agent_name ? <span>{ajan.agent_name}</span> : null}
      </div>
    </div>
  );
}

export function Ayarlar() {
  const {t} = useDil();
  const [secili, setSecili] = useState<BolumAdi>('genel');
  const Ekran = (BOLUMLER.find((b) => b.ad === secili) ?? BOLUMLER[0]!).ekran;
  return (
    <AppShell
      className="kabuk"
      contentPadding={0}
      mobileNav={{breakpoint: 'none'}}
      sideNav={
        <SideNav
          className="yan-menu"
          header={
            <div className="marka">
              <TacIsareti />
              <span>hakan</span>
            </div>
          }
          footer={<BaglantiDurumu />}
        >
          <SideNavSection title={t('settings.title')} isHeaderHidden>
            {BOLUMLER.map((b) => (
              <SideNavItem
                key={b.ad}
                label={t(b.baslik)}
                icon={<b.ikon size={17} strokeWidth={1.9} aria-hidden />}
                isSelected={b.ad === secili}
                onClick={() => setSecili(b.ad)}
              />
            ))}
          </SideNavSection>
        </SideNav>
      }
    >
      <div className="sayfa" key={secili}>
        <Ekran git={setSecili} />
      </div>
    </AppShell>
  );
}
