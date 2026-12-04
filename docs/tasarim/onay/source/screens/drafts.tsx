// Öneri ekranları (#1035, #1037, #1045). Uygulamada yoktur; onay içindir.
import '@astryxdesign/core/reset.css';
import '@astryxdesign/core/astryx.css';
import {AppShell} from '@astryxdesign/core/AppShell';
import {Badge} from '@astryxdesign/core/Badge';
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {Kbd} from '@astryxdesign/core/Kbd';
import {ProgressBar} from '@astryxdesign/core/ProgressBar';
import {SegmentedControl, SegmentedControlItem} from '@astryxdesign/core/SegmentedControl';
import {SideNav, SideNavItem, SideNavSection} from '@astryxdesign/core/SideNav';
import {StatusDot} from '@astryxdesign/core/StatusDot';
import {ArrowDown, ArrowDownToLine, ArrowLeftRight, ArrowUp, ArrowUpFromLine, Check, Compass, EyeOff, FolderOpen, FolderUp, Globe, GripVertical, House, LifeBuoy, Pause, Plug, Plus, RotateCcw, Search, Settings} from 'lucide-react';
import type {ReactNode} from 'react';
import {createRoot} from 'react-dom/client';
import {AppearanceProvider} from '@ui/appearance';
import {Crystal, CrownMark} from '@ui/brand/Crown';
import {Group, PageHeader, Row} from '@ui/common';
import '@ui/styles.css';
import './drafts.css';

const MONTHS = ['Oca', 'Şub', 'Mar', 'Nis', 'May', 'Haz', 'Tem', 'Ağu', 'Eyl', 'Eki', 'Kas', 'Ara'];
type S = 'ok' | 'diff' | 'run' | 'wait' | 'changed' | 'none';
const M: Record<string, S> = {'#': 'ok', '!': 'diff', '>': 'run', '.': 'wait', '*': 'changed', '-': 'none'};
/** Yıl × ay çizelgesi: her ay tek harfle verilir. */
function MonthGrid({rows, small}: {rows: [string, string][]; small?: boolean}) {
  return (
    <div className={small ? 'months small' : 'months'}>
      {small ? null : <div className="year year-head"><span />{MONTHS.map((a) => <span key={a}>{a}</span>)}</div>}
      {rows.map(([y, s]) => (
        <div className="year" key={y}>
          <b>{y}</b>
          {[...s].map((c, i) => <span key={i} className="month" data-s={M[c]}>{small ? null : c === '#' ? <Check size={14} /> : c === '!' ? '!' : c === '*' ? <RotateCcw size={13} /> : null}</span>)}
        </div>
      ))}
    </div>
  );
}
const Legend = ({keys}: {keys: [S, string][]}) => <div className="legend">{keys.map(([s, t]) => <span key={t}><i className="month" data-s={s} />{t}</span>)}</div>;
const Steps = ({now}: {now: number}) => (
  <div className="three">{['Mükellef ve yıllar', 'Bir aya bakın', 'Geri kalanı alınır'].map((a, i) => <span key={a} style={{display: 'contents'}}>{i ? <i /> : null}{i + 1 === now ? <b>{i + 1}. {a}</b> : <span>{i + 1}. {a}</span>}</span>)}</div>
);

function Shell({page, children}: {page: string; children: ReactNode}) {
  const item = (label: string, Icon: typeof House, end?: ReactNode) => <SideNavItem key={label} label={label} icon={<Icon size={17} strokeWidth={1.9} />} isSelected={label === page} onClick={() => undefined} endContent={end} />;
  return (
    <AppShell className="shell" contentPadding={0} mobileNav={{breakpoint: 'none'}} sideNav={
      <SideNav className="side-menu"
        header={<><div className="brand"><CrownMark /><span>hakan</span></div><Button className="search" variant="secondary" size="sm" label="Ara" icon={<Search size={14} />} endContent={<Kbd keys="mod+k" />} /></>}
        footer={<><SideNavSection title="Uygulama" isHeaderHidden>{item('Ayarlar', Settings)}{item('Yardım ve destek', LifeBuoy)}</SideNavSection><div className="connection"><StatusDot variant="success" label="Bağlı" /><div><strong>Örnek Müşavirlik</strong><span>Bağlı</span></div></div></>}>
        <SideNavSection title="Çalışma" isHeaderHidden>
          {item('Özet', House)}{item('Aktarımlar', ArrowLeftRight)}{item('Belgeler', FolderOpen)}{item('HAKAN Web', Globe)}{item('Bağlantılar', Plug)}{item('Neler yapabiliyorum?', Compass)}
        </SideNavSection>
      </SideNav>}>
      <div className="page">{children}</div>
    </AppShell>
  );
}
const Crystals = ({n}: {n: number}) => <div className="crystals">{(['left', 'middle', 'right'] as const).map((p, i) => <Crystal key={p} place={p} filled={i < n} />)}</div>;
const Job = ({icon: I, title, text, state}: {icon: typeof House; title: string; text: string; state: string}) => <div className="job"><I size={22} strokeWidth={1.8} /><strong>{title}</strong><span>{text}</span><em>{state}</em></div>;
const Tabs = ({v}: {v: string}) => <SegmentedControl label="Yön" value={v} onChange={() => undefined}><SegmentedControlItem value="to" label="Luca’ya giden" /><SegmentedControlItem value="from" label="Luca’dan gelen" /></SegmentedControl>;

const SCREENS: Record<string, () => ReactNode> = {
  summary: () => (
    <Shell page="Özet">
      <section className="next"><div><h1>Akçay Tekstil’in kasım fişleri Luca’ya hazır</h1><p>38 fiş web’de onaylandı. Göndermeden önce firma, dönem ve toplamı göreceksiniz.</p><Button className="status-button" label="Gözden geçir" /></div><Crystals n={2} /></section>
      <Group title="Sonra"><Row title="Güneş Oto Servis: kasım mizanında fark var" description="102 Bankalar hesabı 1.250,00 TL tutmuyor" end={<Button label="Farka bak" />} /><Row title="Deniz Kırtasiye: ekim belgeleri eksik" description="Banka ekstresi gelmedi" end={<Button label="Belge ver" />} /></Group>
      <section className="jobs">
        <Job icon={FolderUp} title="Belge ver" text="Dosyayı bırakın ya da klasör izletin." state="Bugün 2 belge gitti" />
        <Job icon={ArrowUpFromLine} title="Luca’ya aktar" text="Onaylı fişler, sonucu Luca’da görülerek." state="1 mükellef hazır" />
        <Job icon={ArrowDownToLine} title="Luca’dan al" text="Geçmiş yılların fişi ve mizanı." state="Efe Yapı alınıyor, 22 / 36 ay" />
      </section>
    </Shell>
  ),
  'summary-empty': () => (
    <Shell page="Özet">
      <section className="next"><div><h1>İlk işi seçin</h1><p>Hangisini seçerseniz yalnız onun için gerekenler sorulur. Diğerlerini sonra açabilirsiniz.</p></div><Crystals n={1} /></section>
      <section className="jobs">
        <Job icon={FolderUp} title="Belge ver" text="Dosyayı bırakın ya da klasör izletin." state="Hemen başlar" />
        <Job icon={ArrowUpFromLine} title="Luca’ya aktar" text="Onaylı fişler, sonucu Luca’da görülerek." state="Luca girişi ister" />
        <Job icon={ArrowDownToLine} title="Luca’dan al" text="Geçmiş yılların fişi ve mizanı." state="Luca girişi ister" />
      </section>
    </Shell>
  ),
  'summary-edit': () => (
    <Shell page="Özet">
      <PageHeader title="Özet’i düzenle" description="Sürükleyin ya da okları kullanın. Her bilgisayarınızda aynı görünür." end={<Button variant="primary" label="Bitti" />} />
      <div className="bar"><SegmentedControl label="Hazır düzen" value="a" onChange={() => undefined}><SegmentedControlItem value="a" label="Aktarım yapan" /><SegmentedControlItem value="b" label="Belge toplayan" /><SegmentedControlItem value="c" label="Yönetici" /></SegmentedControl><Button variant="ghost" label="Varsayılana dön" icon={<RotateCcw size={14} />} /></div>
      <div className="group">
        {[['Sıradaki iş', 'Her zaman en üstte'], ['Süren aktarımlar', 'Adımlarıyla'], ['Yaklaşan beyanname tarihleri', 'Önümüzdeki 14 gün'], ['Sabit mükellefler', 'Akçay Tekstil, Lale Çiçekçilik']].map(([a, b], i) => (
          <div className="edit" key={a} data-drag={i === 2 || undefined}><GripVertical size={18} /><div><strong>{a}</strong><p>{b}</p></div>
            {i ? <div className="buttons"><Button size="sm" variant="ghost" label="Yukarı" icon={<ArrowUp size={15} />} isIconOnly /><Button size="sm" variant="ghost" label="Aşağı" icon={<ArrowDown size={15} />} isIconOnly /><Button size="sm" variant="ghost" label="Gizle" icon={<EyeOff size={15} />} isIconOnly /></div> : null}</div>
        ))}
        <div><Button label="Kart ekle" icon={<Plus size={15} />} /></div>
      </div>
    </Shell>
  ),
  list: () => (
    <Shell page="Aktarımlar">
      <PageHeader title="Aktarımlar" description="Luca’daki geçmiş yıllar. Her kutu bir ay." end={<Button variant="primary" label="Geçmiş al" icon={<ArrowDownToLine size={15} />} />} />
      <Tabs v="from" />
      <Group>
        {([
          ['Akçay Tekstil Ltd. Şti.', 'Güncel. Son bakış bugün 01.40', [['2024', '############'], ['2025', '############'], ['2026', '###########-']], <Badge variant="success" label="Tamam" />],
          ['Efe Yapı Malzemeleri Ltd. Şti.', 'Kasım 2025 alınıyor', [['2024', '############'], ['2025', '##########>.'], ['2026', '...........-']], <Badge variant="info" label="Alınıyor" />],
          ['Güneş Oto Servis', '1 ayda fark var', [['2025', '############'], ['2026', '##########!-']], <Button size="sm" label="Farka bak" />],
          ['Beyaz Çınar Gıda A.Ş.', 'Kapalı bir ay Luca’da değişti', [['2025', '########*###'], ['2026', '###########-']], <Button size="sm" label="Değişikliği gör" />],
        ] as [string, string, [string, string][], ReactNode][]).map(([a, b, r, e]) => <Row key={a} title={a} description={b} end={<><MonthGrid small rows={r} /><div style={{width: 128, textAlign: 'end'}}>{e}</div></>} />)}
      </Group>
      <Legend keys={[['ok', 'Alındı, mizanla tutuyor'], ['run', 'Alınıyor'], ['diff', 'Fark var'], ['changed', 'Luca’da sonradan değişti'], ['wait', 'Sırada'], ['none', 'Kayıt yok']]} />
    </Shell>
  ),
  pick: () => (
    <Shell page="Aktarımlar">
      <PageHeader title="Hangi mükellefin hangi yılları?" description="Yıllar Luca’dan okundu. Yalnız seçtikleriniz alınır." />
      <Steps now={1} />
      <Group>
        {([['Akçay Tekstil Ltd. Şti.', 'Bilanço', ['2022', '2023', '2024', '2025', '2026'], [2, 3, 4]], ['Efe Yapı Malzemeleri Ltd. Şti.', 'Bilanço', ['2024', '2025', '2026'], [0, 1, 2]], ['Lale Çiçekçilik', 'İşletme defteri. Yalnız hesap özeti alınır', ['2025', '2026'], []]] as [string, string, string[], number[]][]).map(([a, b, ys, on]) => (
          <div className="pick" key={a}><span className="box" data-on={on.length ? '' : undefined}>{on.length ? <Check size={13} strokeWidth={3} /> : null}</span><div className="row-text"><span className="row-title">{a}</span><span className="row-description">{b}</span></div><div className="years">{ys.map((y, i) => <span className="chip" key={y} data-on={on.includes(i) || undefined}>{y}</span>)}</div></div>
        ))}
      </Group>
      <Group title="Ne zaman çalışsın?"><Row title="Yalnız 20.00 ile 07.00 arasında" description="Gündüz Luca’yı siz kullanırsınız. 2 mükellef, 72 ay: yaklaşık 40 dakika (tahmin)" end={<Button label="Değiştir" />} /></Group>
      <div className="bar"><p>Luca’da hiçbir şey değişmez. Kaydeden düğmelere basılmaz.</p><Button variant="primary" size="lg" label="Önce bir aya bak" /></div>
    </Shell>
  ),
  preview: () => (
    <Shell page="Aktarımlar">
      <PageHeader title="Akçay Tekstil, Ekim 2026" description="Örnek ay Luca’dan okundu. Henüz HAKAN’a kaydedilmedi." />
      <Steps now={2} />
      <Group><div className="sums"><div><span>Fiş</span><strong>64</strong></div><div><span>Fişlerin borç toplamı</span><strong>842.310,55</strong></div><div><span>Mizanın borç toplamı</span><strong>842.310,55</strong></div></div></Group>
      <Banner status="success" title="Fişlerle mizan kuruşu kuruşuna tutuyor" />
      <Group title="İlk fişler"><table className="tbl"><thead><tr><th>Tarih</th><th>Fiş</th><th>Açıklama</th><th>Hesaplar</th><th className="n">Tutar</th></tr></thead><tbody>
        {[['01.10.2026', '00512', 'Kumaş alımı', '153, 191, 320', '48.000,00'], ['02.10.2026', '00513', 'Kira ödemesi', '770, 360, 102', '30.000,00'], ['03.10.2026', '00514', 'Toptan satış', '120, 600, 391', '96.600,00']].map((r) => <tr key={r[1]}><td>{r[0]}</td><td><code>{r[1]}</code></td><td>{r[2]}</td><td><code>{r[3]}</code></td><td className="n">{r[4]}</td></tr>)}
      </tbody></table></Group>
      <div className="bar"><Button variant="ghost" label="Geri" /><Button variant="primary" size="lg" label="Doğru, 72 ayı al" /></div>
    </Shell>
  ),
  progress: () => (
    <Shell page="Aktarımlar">
      <PageHeader title="Efe Yapı’nın geçmişi alınıyor" description="Pencereyi kapatabilirsiniz. Bilgisayar kapanırsa kaldığı aydan sürer." end={<Button label="Duraklat" icon={<Pause size={15} />} />} />
      <section className="task"><div className="task-header"><div><h2>Kasım 2025</h2><span>3 işten 2’ncisi: fişler okunuyor</span></div><Badge variant="info" label="22 / 36 ay" /></div><ProgressBar label="İlerleme" isLabelHidden value={22} max={36} /><p>Yaklaşık 8 dakika kaldı. Luca’ya istekler sırayla, aralarında beklenerek gidiyor.</p></section>
      <Group><div className="pad"><MonthGrid rows={[['2024', '############'], ['2025', '##########>.'], ['2026', '...........-']]} /><Legend keys={[['ok', 'Alındı, mizanla tutuyor'], ['run', 'Alınıyor'], ['wait', 'Sırada'], ['none', 'Henüz kayıt yok']]} /></div></Group>
      <Group title="Son alınanlar"><Row title="Ekim 2025" description="71 fiş, mizanla tutuyor" end={<Badge variant="success" label="Tamam" />} /><Row title="Eylül 2025" description="66 fiş, mizanla tutuyor" end={<Badge variant="success" label="Tamam" />} /></Group>
    </Shell>
  ),
  diff: () => (
    <Shell page="Aktarımlar">
      <PageHeader title="Kasım 2026 mizanla tutmuyor" description="Güneş Oto Servis. 43 fiş alındı, iki hesapta fark var. Ay “tamam” sayılmadı." />
      <Group><table className="tbl"><thead><tr><th>Hesap</th><th className="n">Fişlerden</th><th className="n">Luca mizanı</th><th className="n">Fark</th></tr></thead><tbody>
        <tr><td><code>102.01</code> Bankalar</td><td className="n">118.400,00</td><td className="n">119.650,00</td><td className="n bad">1.250,00</td></tr>
        <tr><td><code>770.05</code> Banka masrafları</td><td className="n">2.310,40</td><td className="n">1.060,40</td><td className="n bad">−1.250,00</td></tr>
        <tr><td>Diğer 38 hesap</td><td className="n">604.118,22</td><td className="n">604.118,22</td><td className="n">0,00</td></tr>
      </tbody></table></Group>
      <Banner status="info" title="Olası neden: alım sürerken Luca’da fiş değişti" description="Fiş 00871 listede okundu, mizan ondan 4 dakika sonra alındı." />
      <div className="bar"><div className="buttons"><Button label="Luca’da göster" /><Button variant="ghost" label="Farkla kabul et ve not yaz" /></div><Button variant="primary" size="lg" label="Bu ayı yeniden al" /></div>
    </Shell>
  ),
  done: () => (
    <Shell page="Aktarımlar">
      <section className="next"><div><h1>Efe Yapı’nın 3 yılı HAKAN’da</h1><p>36 ayın 35’i mizanla tutuyor, aralık 2026 için henüz kayıt yok. Bu fişler Luca’ya geri gönderilemez.</p><Button className="status-button" label="Web’de aç" /></div><Crystals n={3} /></section>
      <Group><div className="sums"><div><span>Fiş</span><strong>2.318</strong></div><div><span>Fiş satırı</span><strong>9.740</strong></div><div><span>Hesap</span><strong>412</strong></div></div></Group>
      <Group><div className="pad"><MonthGrid rows={[['2024', '############'], ['2025', '############'], ['2026', '###########-']]} /></div></Group>
      <Group><Row title="Güncel kalsın" description="Her gece aylık mizan toplamına bakılır, yalnız değişen ay yeniden alınır." end={<Badge variant="success" label="Açık" />} /></Group>
    </Shell>
  ),
  changed: () => (
    <Shell page="Aktarımlar">
      <PageHeader title="Eylül 2025 Luca’da değişmiş" description="Beyaz Çınar Gıda A.Ş. Bu ay HAKAN’da kilitliydi, üzerine yazılmadı." />
      <Group><table className="tbl"><thead><tr><th>Fiş</th><th>Ne oldu</th><th className="n">Önce</th><th className="n">Şimdi</th></tr></thead><tbody>
        <tr><td><code>00644</code> Nakliye gideri</td><td>Tutar değişti</td><td className="n">8.400,00</td><td className="n">9.400,00</td></tr>
        <tr><td><code>00702</code> Reeskont kaydı</td><td>Yeni eklendi</td><td className="n">yok</td><td className="n">3.115,20</td></tr>
      </tbody></table></Group>
      <div className="bar"><p>Eski hâli her durumda saklanır; kimin ne zaman kabul ettiği yazılır.</p><div className="buttons"><Button label="Eskisi kalsın" /><Button variant="primary" label="Yeni hâlini al" /></div></div>
    </Shell>
  ),
  web: () => (
    <div className="web"><nav><div className="brand"><CrownMark /><span>hakan</span></div>{['Genel bakış', 'Mükellefler', 'Belgeler', 'Yevmiye', 'Beyannameler', 'Raporlar', 'Ayarlar'].map((a) => <a key={a} data-on={a === 'Mükellefler' || undefined}>{a}</a>)}</nav>
      <main><h1>Efe Yapı Malzemeleri Ltd. Şti.</h1><div className="tabs">{['Özet', 'Belgeler', 'Fişler', 'Mizan', 'Luca geçmişi', 'Yazışma'].map((a) => <span key={a} data-on={a === 'Luca geçmişi' || undefined}>{a}</span>)}</div>
        <Group><div className="pad"><MonthGrid rows={[['2024', '############'], ['2025', '############'], ['2026', '###########-']]} /><Legend keys={[['ok', 'Alındı, mizanla tutuyor'], ['none', 'Henüz kayıt yok']]} /></div></Group>
        <div className="bar"><div className="filters"><Button size="sm" label="Ekim 2025" /><Button size="sm" label="Bütün hesaplar" /></div><p>Salt okunur. Kaynak: Luca, bugün 04.12</p></div>
        <Group><table className="tbl"><thead><tr><th>Tarih</th><th>Fiş</th><th>Açıklama</th><th>Durum</th><th className="n">Borç</th><th className="n">Alacak</th></tr></thead><tbody>
          {[['01.10.2025', '00431', 'Çimento alımı', 'Luca’dan', '72.000,00'], ['02.10.2025', '00432', 'Personel avansı', 'Luca’dan', '15.000,00'], ['02.10.2025', '00433', 'Toptan satış', 'HAKAN göndermişti', '118.800,00']].map((r) => <tr key={r[1]}><td>{r[0]}</td><td><code>{r[1]}</code></td><td>{r[2]}</td><td><Badge variant={r[3] === 'Luca’dan' ? 'neutral' : 'info'} label={r[3]} /></td><td className="n">{r[4]}</td><td className="n">{r[4]}</td></tr>)}
        </tbody></table></Group></main></div>
  ),
};
const Screen = SCREENS[new URLSearchParams(location.search).get('draft') ?? 'summary']!;
createRoot(document.getElementById('root')!).render(<AppearanceProvider><Screen /></AppearanceProvider>);
