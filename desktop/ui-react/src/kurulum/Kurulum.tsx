// İlk açılış: giriş, bu bilgisayarın adı, ne yapmak istediğiniz. Tacın üç
// kristali bu üç adımdır; biten adım yükselir.
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {CheckboxInput} from '@astryxdesign/core/CheckboxInput';
import {ClickableCard} from '@astryxdesign/core/ClickableCard';
import {Collapsible} from '@astryxdesign/core/Collapsible';
import {Heading} from '@astryxdesign/core/Heading';
import {RadioList, RadioListItem} from '@astryxdesign/core/RadioList';
import {Spinner} from '@astryxdesign/core/Spinner';
import {TextInput} from '@astryxdesign/core/TextInput';
import {ArrowLeftRight, Eye, FolderUp, Play, ShieldCheck, type LucideIcon} from 'lucide-react';
import {useEffect, useState, type FormEvent, type ReactNode} from 'react';
import {depoYaz} from '../depo';
import {hataMetni} from '../hata';
import {useDil, type Anahtar} from '../i18n';
import {useGezinme, type Alt, type Sayfa} from '../kabuk/gezinme';
import {Kristal, TacIsareti, type Yer} from '../marka/Tac';
import {useMerkez} from '../merkez';
import {useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import type {Ofis} from '../tauri/turler';

const KRISTALLER: {yer: Yer; ad: Anahtar}[] = [
  {yer: 'sol', ad: 'setup.step_login'},
  {yer: 'orta', ad: 'setup.step_computer'},
  {yer: 'sag', ad: 'setup.step_start'},
];

function Cerceve({adim, baslik, aciklama, children}: {adim: number; baslik: string; aciklama?: string; children: ReactNode}) {
  const {t} = useDil();
  return (
    <main className="kurulum">
      <section className="kurulum-yuzeyi">
        <div className="marka">
          <TacIsareti />
          <span>hakan</span>
        </div>
        <div className="kurulum-taci" aria-label={t('setup.progress', {step: adim, total: 3})} role="img">
          {KRISTALLER.map((k, i) => (
            <div key={k.yer} className="kurulum-adimi" data-hal={i + 1 < adim ? 'bitti' : i + 1 === adim ? 'simdi' : 'sirada'}>
              <Kristal yer={k.yer} dolu={i + 1 < adim} />
              <span>{t(k.ad)}</span>
            </div>
          ))}
        </div>
      </section>
      <section className="kurulum-formu">
        <div className="kurulum-ic" key={adim}>
          <Heading level={1}>{baslik}</Heading>
          {aciklama ? <p className="kurulum-notu">{aciklama}</p> : null}
          {children}
        </div>
      </section>
    </main>
  );
}

function Giris({ofisler, tanit}: {ofisler: (o: Ofis[]) => void; tanit: () => void}) {
  const {t, dil} = useDil();
  const {ajan, yenile} = useMerkez();
  const [sunucu, setSunucu] = useState<string>();
  const [eposta, setEposta] = useState('');
  const [parola, setParola] = useState('');
  const [kod, setKod] = useState('');
  const [kodGerekli, setKodGerekli] = useState(false);
  const [hata, setHata] = useState('');
  const [bekliyor, setBekliyor] = useState(false);
  const [deneme, setDeneme] = useState('');
  const adres = sunucu ?? ajan?.base_url ?? '';

  const gir = async (e: FormEvent) => {
    e.preventDefault();
    if (bekliyor) return;
    setHata('');
    if (!adres.trim()) return setHata(t('setup.need_server'));
    if (!eposta.trim() || !parola) return setHata(t('setup.need_credentials'));
    setBekliyor(true);
    try {
      const r = await kabuk.giris({base_url: adres.trim(), email: eposta.trim(), password: parola, totp_code: kod.trim()});
      depoYaz('hakan.kurulum.atlandi', false);
      setParola('');
      ofisler((r.organizations ?? []).filter((o) => o.status === 'active'));
      await yenile();
    } catch (err) {
      if ((err as {code?: string})?.code === 'MFA_REQUIRED') setKodGerekli(true);
      else setHata(hataMetni(err, t, dil));
    }
    setBekliyor(false);
  };

  return (
    <Cerceve adim={1} baslik={t('setup.login_title')} aciklama={t('setup.login_note')}>
      <form className="tek-form" onSubmit={gir}>
        {hata ? <Banner status="error" title={hata} /> : null}
        <TextInput label={t('setup.email')} type="email" value={eposta} onChange={setEposta} autoComplete="username" size="lg" hasAutoFocus />
        <TextInput label={t('setup.password')} type="password" value={parola} onChange={setParola} autoComplete="current-password" size="lg" />
        {kodGerekli ? (
          <TextInput label={t('setup.code')} description={t('setup.code_note')} value={kod} onChange={setKod} inputMode="numeric" autoComplete="one-time-code" size="lg" hasAutoFocus />
        ) : null}
        <Button type="submit" variant="primary" size="lg" label={t('setup.login')} isLoading={bekliyor} />
        <Button variant="secondary" size="lg" label={t('setup.watch_first')} icon={<Play size={15} aria-hidden />} onClick={tanit} />
        <Collapsible trigger={t('setup.server')} defaultIsOpen={!ajan?.base_url}>
          <div className="sunucu">
            <TextInput label={t('setup.server_address')} value={adres} onChange={setSunucu} hasSpellCheck={false} description={deneme || undefined} />
            <Button
              label={t('setup.server_try')}
              clickAction={async () => {
                try {
                  await kabuk.sunucuyuDene(adres.trim());
                  setDeneme(t('setup.server_ok'));
                } catch (err) {
                  setDeneme(hataMetni(err, t, dil));
                }
              }}
            />
          </div>
        </Collapsible>
      </form>
    </Cerceve>
  );
}

function Bilgisayar({ilk}: {ilk: Ofis[]}) {
  const {t, dil} = useDil();
  const {yenile} = useMerkez();
  const islem = useIslem();
  const [ofisler, setOfisler] = useState(ilk);
  const [secili, setSecili] = useState(ilk[0]?.slug ?? '');
  const [ad, setAd] = useState('');
  const [hata, setHata] = useState('');
  const [okundu, setOkundu] = useState(!!ilk.length);
  const [bekliyor, setBekliyor] = useState(false);
  useEffect(() => {
    if (ilk.length) return;
    kabuk
      .ofisler()
      .then((r) => {
        const etkin = (r.organizations ?? []).filter((o) => o.status === 'active');
        setOfisler(etkin);
        setSecili(etkin[0]?.slug ?? '');
      })
      .catch((e: unknown) => setHata(hataMetni(e, t, dil)))
      .finally(() => setOkundu(true));
  }, [dil, ilk, t]);

  const sec = async (e: FormEvent) => {
    e.preventDefault();
    setBekliyor(true);
    await islem(() => kabuk.ofisKullan(secili, ad.trim()));
    await yenile();
    setBekliyor(false);
  };
  return (
    <Cerceve adim={2} baslik={t('setup.computer_title')} aciklama={t('setup.computer_note')}>
      <form className="tek-form" onSubmit={sec}>
        {hata || (okundu && !ofisler.length) ? <Banner status="error" title={hata || t('setup.no_office')} /> : null}
        <TextInput label={t('setup.computer_name')} placeholder={t('setup.computer_example')} value={ad} onChange={setAd} size="lg" hasAutoFocus />
        {ofisler.length > 1 ? (
          <RadioList label={t('setup.office')} value={secili} onChange={setSecili}>
            {ofisler.map((o) => (
              <RadioListItem key={o.slug} value={o.slug} label={o.name} />
            ))}
          </RadioList>
        ) : ofisler[0] ? (
          <p className="kurulum-notu">{t('setup.office_one', {name: ofisler[0].name})}</p>
        ) : null}
        <div className="dugmeler">
          <Button type="submit" variant="primary" size="lg" label={t('setup.continue')} isDisabled={!secili} isLoading={bekliyor} />
          <Button
            variant="ghost"
            size="lg"
            label={t('setup.other_account')}
            clickAction={async () => {
              await islem(kabuk.cikis);
              await yenile();
            }}
          />
        </div>
      </form>
    </Cerceve>
  );
}

const AMACLAR: {ikon: LucideIcon; ad: Anahtar; not: Anahtar; sayfa: Sayfa; alt?: Alt}[] = [
  {ikon: FolderUp, ad: 'setup.goal_files', not: 'setup.goal_files_note', sayfa: 'belgeler', alt: 'klasor-ekle'},
  {ikon: ArrowLeftRight, ad: 'setup.goal_luca', not: 'setup.goal_luca_note', sayfa: 'baglantilar', alt: 'luca'},
  {ikon: ShieldCheck, ad: 'setup.goal_sgk', not: 'setup.goal_sgk_note', sayfa: 'baglantilar', alt: 'sgk'},
  {ikon: Eye, ad: 'setup.goal_look', not: 'setup.goal_look_note', sayfa: 'ozet'},
];

function Amac({bitti}: {bitti: () => void}) {
  const {t} = useDil();
  const {git} = useGezinme();
  const [baslat, setBaslat] = useState(true);
  const bitir = (sayfa: Sayfa, alt?: Alt) => {
    depoYaz('hakan.kurulum.atlandi', true);
    void kabuk.otomatikBaslat(baslat).catch(() => undefined);
    git(sayfa, alt);
    bitti();
  };
  return (
    <Cerceve adim={3} baslik={t('setup.goal_title')} aciklama={t('setup.goal_note')}>
      <div className="amaclar">
        {AMACLAR.map((a) => (
          <ClickableCard key={a.ad} className="amac" label={t(a.ad)} onClick={() => bitir(a.sayfa, a.alt)}>
            <span className="satir-ikon">
              <a.ikon size={18} strokeWidth={1.9} aria-hidden />
            </span>
            <span className="satir-metin">
              <strong>{t(a.ad)}</strong>
              <span className="satir-aciklama">{t(a.not)}</span>
            </span>
          </ClickableCard>
        ))}
      </div>
      <CheckboxInput label={t('setup.autostart')} value={baslat} onChange={setBaslat} />
    </Cerceve>
  );
}

export function Kurulum({bitti, tanit}: {bitti: () => void; tanit: () => void}) {
  const {t} = useDil();
  const {ajan, yanitYok, sorunlar} = useMerkez();
  const islem = useIslem();
  const [ofisler, setOfisler] = useState<Ofis[]>([]);
  if (!ajan) {
    const hizmet = sorunlar.find((s) => s.id === 'hizmet');
    return (
      <main className="acilis">
        <TacIsareti />
        {hizmet ? (
          <Banner status="error" title={hizmet.baslik} description={hizmet.neden} endContent={<Button label={t('problems.fix_service')} clickAction={() => islem(kabuk.hizmetiYenidenBaslat)} />} />
        ) : (
          <p>
            <Spinner size="sm" /> {t(yanitYok ? 'setup.starting' : 'setup.opening')}
          </p>
        )}
      </main>
    );
  }
  if (!ajan.signed_in) return <Giris ofisler={setOfisler} tanit={tanit} />;
  if (!ajan.running) return <Bilgisayar ilk={ofisler} />;
  return <Amac bitti={bitti} />;
}
