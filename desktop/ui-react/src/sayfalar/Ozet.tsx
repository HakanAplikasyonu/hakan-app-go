import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {ClickableCard} from '@astryxdesign/core/ClickableCard';
import {Heading} from '@astryxdesign/core/Heading';
import {CloudDownload, Pause, Play} from 'lucide-react';
import {useDuzen} from '../duzen';
import {useDil, type Anahtar} from '../i18n';
import {useGezinme, type Alt, type Sayfa} from '../kabuk/gezinme';
import {SorunListesi} from '../kabuk/SorunListesi';
import {Kristal, type Yer} from '../marka/Tac';
import {useMerkez} from '../merkez';
import {Grup, Satir, useIslem, useKisaZaman} from '../ortak';
import {sorunSayisi} from '../sorunlar';
import {kabuk} from '../tauri/kabuk';
import {AktarimSatiri, CalisanGorev, useAktarimlar} from './aktarim';

interface Uc {
  yer: Yer;
  ad: string;
  durum: string;
  hazir: boolean;
  git: [Sayfa, Alt?];
}

function Durum() {
  const {t} = useDil();
  const {git} = useGezinme();
  const islem = useIslem();
  const m = useMerkez();
  const bagli = !m.yanitYok && !m.ajan?.heartbeat_error;
  const klasor = m.ajan?.watches?.length ?? 0;
  const izin = !!m.yardimci?.office?.consent;
  const sgk = m.sgkGirisleri.length;
  const lucaHazir = izin && (!!m.lucaGirisi?.saved || !!m.yardimci?.enabled);
  const bak = sorunSayisi(m.sorunlar);
  const baslik: Anahtar = !bagli ? 'summary.off' : m.duraklatildi ? 'summary.paused' : bak ? 'summary.look' : klasor || lucaHazir ? 'summary.on' : 'summary.fresh';
  const not: Anahtar = !bagli ? 'summary.off_note' : m.duraklatildi ? 'settings.pause_note' : bak ? 'summary.look_note' : klasor ? 'summary.on_note' : lucaHazir ? 'summary.luca_note' : 'summary.fresh_note';
  const uclar: Uc[] = [
    {yer: 'sol', ad: 'SGK', durum: sgk ? t('settings.state_sgk_count', {count: sgk}) : t('summary.not_set'), hazir: sgk > 0, git: ['baglantilar', 'sgk']},
    {yer: 'orta', ad: 'HAKAN', durum: t(bagli ? 'settings.connected' : 'settings.disconnected'), hazir: bagli, git: ['belgeler']},
    {
      yer: 'sag',
      ad: 'Luca',
      durum: t(!m.lucaGirisi?.saved && !m.yardimci?.enabled ? 'summary.not_set' : izin ? 'settings.state_ready' : 'settings.state_luca_consent'),
      hazir: lucaHazir,
      git: ['baglantilar', 'luca'],
    },
  ];
  return (
    <section className="durum-yuzeyi" data-duraklatildi={m.duraklatildi || undefined}>
      <div className="durum-metni">
        <Heading level={1}>{t(baslik, {count: bak})}</Heading>
        <p>{t(not, {count: klasor})}</p>
        {!bagli ? null : klasor ? (
          <Button
            className="durum-dugmesi"
            label={t(m.duraklatildi ? 'settings.resume' : 'settings.pause')}
            icon={m.duraklatildi ? <Play size={15} aria-hidden /> : <Pause size={15} aria-hidden />}
            clickAction={async () => {
              const p = await islem(() => kabuk.izlemeyiDuraklat(!m.duraklatildi));
              if (p !== undefined) m.setDuraklatildi(p);
            }}
          />
        ) : (
          <Button className="durum-dugmesi" label={t('documents.add')} onClick={() => git('belgeler', 'klasor-ekle')} />
        )}
      </div>
      <div className="durum-taci">
        {uclar.map((u) => (
          <ClickableCard key={u.yer} className="durum-ucu" variant="transparent" padding={0} label={`${u.ad}: ${u.durum}`} onClick={() => git(...u.git)}>
            <Kristal yer={u.yer} dolu={u.hazir} />
            <strong>{u.ad}</strong>
            <span>{u.durum}</span>
          </ClickableCard>
        ))}
      </div>
    </section>
  );
}

/** Bugünün üç sayısı: gönderilen belge, Luca'ya aktarılan, tamamlanmayan. */
function Sayilar() {
  const {t} = useDil();
  const {gecmis} = useMerkez();
  const aktarimlar = useAktarimlar();
  const bugun = new Date().toDateString();
  const bugunku = (at: string) => new Date(at).toDateString() === bugun;
  const sayilar: [Anahtar, number][] = [
    ['summary.sent', gecmis.filter((g) => g.outcome === 'uploaded' && bugunku(g.at)).length],
    ['summary.moved', aktarimlar.filter((a) => a.renk === 'success' && bugunku(a.at)).length],
    ['summary.stopped', aktarimlar.filter((a) => (a.renk === 'error' || a.renk === 'warning') && bugunku(a.at)).length],
  ];
  return (
    <section className="sayilar" aria-label={t('summary.today')}>
      <h2>{t('summary.today')}</h2>
      {sayilar.map(([ad, n]) => (
        <div key={ad} data-sifir={n === 0 || undefined}>
          <strong>{n}</strong>
          <span>{t(ad)}</span>
        </div>
      ))}
    </section>
  );
}

/** Son olanlar: gönderilen belgeler ve aktarımlar tek zaman çizgisinde. */
function SonOlanlar() {
  const {t} = useDil();
  const kisa = useKisaZaman();
  const {git} = useGezinme();
  const {gecmis} = useMerkez();
  const aktarimlar = useAktarimlar();
  const hepsi = [
    ...aktarimlar.map((a) => ({at: a.at, oge: <AktarimSatiri key={a.id} a={a} />})),
    ...gecmis
      .filter((g) => g.outcome === 'uploaded' || g.outcome === 'duplicate')
      .map((g, i) => ({
        at: g.at,
        oge: <Satir key={`b-${g.at}-${i}`} baslik={g.name} aciklama={[g.taxpayer, kisa(g.at)].filter(Boolean).join(', ')} uc={<Badge variant={g.outcome === 'uploaded' ? 'success' : 'neutral'} label={t(`documents.out_${g.outcome as 'uploaded' | 'duplicate'}`)} />} />,
      })),
  ]
    .sort((a, b) => b.at.localeCompare(a.at))
    .slice(0, 5);
  if (!hepsi.length) return null;
  return (
    <Grup baslik={t('summary.recent')} uc={<Button variant="ghost" size="sm" label={t('summary.all')} onClick={() => git('aktarimlar')} />}>
      {hepsi.map((h) => h.oge)}
    </Grup>
  );
}

export function Ozet() {
  const {t} = useDil();
  const {git} = useGezinme();
  const {duzen} = useDuzen();
  const {guncelleme} = useMerkez();
  const kart = (k: (typeof duzen.kartlar)[number]) => duzen.kartlar.includes(k);
  return (
    <>
      {kart('durum') ? <Durum /> : <Heading level={1}>{t('nav.ozet')}</Heading>}
      <SorunListesi />
      {kart('gorev') ? <CalisanGorev /> : null}
      {guncelleme?.state === 'available' ? (
        <Grup>
          <Satir ikon={CloudDownload} baslik={t('summary.update', {version: guncelleme.available ?? ''})} aciklama={t('summary.update_note')} uc={<Button label={t('summary.update_open')} onClick={() => git('ayarlar', 'guncelleme')} />} />
        </Grup>
      ) : null}
      {kart('sayilar') ? <Sayilar /> : null}
      {kart('son') ? <SonOlanlar /> : null}
    </>
  );
}
