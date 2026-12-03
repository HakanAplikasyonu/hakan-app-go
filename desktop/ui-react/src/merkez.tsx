// Bütün ekranların okuduğu canlı durum. Kabuk olayları yalnızca burada
// dinlenir; ekranlar aynı bilgiyi ayrı ayrı sormaz.
import {createContext, use, useCallback, useEffect, useMemo, useRef, useState, type ReactNode} from 'react';
import {depoOku, depoYaz} from './depo';
import {hataMetni} from './hata';
import {useDil, type Anahtar} from './i18n';
import {kodIstiyor, sorunlariTopla, type Sorun} from './sorunlar';
import {kabuk} from './tauri/kabuk';
import {useKabukOlayi} from './tauri/kancalar';
import type {AjanDurumu, Guncelleme, HizmetSorunu, Klasor, LucaGirisi, OfisPaneli, SgkDurumu, SgkGirisi, YuklemeSonucu, Yardimci} from './tauri/turler';

const TAZELEME = 15000;
const GECMIS_SINIRI = 200;

export interface Mukellef {
  id: string;
  ad: string;
}
export interface GecmisKaydi {
  at: string;
  name: string;
  taxpayer: string;
  outcome: string;
  reason: string;
}
export interface IndirilenDosya {
  at: string;
  name: string;
  folder: string;
  ok: boolean;
}
export interface BildirimSecimi {
  sorun: boolean;
  luca: boolean;
}

interface Merkez {
  ajan?: AjanDurumu;
  /** Arka plan hizmeti yanıt vermiyor; nedeni biliniyorsa `hizmet`. */
  yanitYok: boolean;
  hizmet: HizmetSorunu | null;
  duraklatildi: boolean;
  setDuraklatildi: (p: boolean) => void;
  yardimci?: Yardimci;
  setYardimci: (y: Yardimci) => void;
  /** Luca'nın kodunu soran pencere; Luca kod isteyince kendiliğinden açılır. */
  kodAcik: boolean;
  setKodAcik: (a: boolean) => void;
  sgk?: SgkDurumu;
  sgkGirisleri: SgkGirisi[];
  setSgkGirisleri: (g: SgkGirisi[]) => void;
  lucaGirisi?: LucaGirisi;
  setLucaGirisi: (g: LucaGirisi) => void;
  guncelleme?: Guncelleme;
  setGuncelleme: (g: Guncelleme) => void;
  ofis?: OfisPaneli;
  setOfis: (o: OfisPaneli) => void;
  yeniBelge: number;
  setYeniBelge: (n: number) => void;
  indirilenler: IndirilenDosya[];
  gecmis: GecmisKaydi[];
  mukellefler: Mukellef[];
  /** Liste yüklenemediyse nedeni; boş liste ile karışmaz. */
  mukellefHatasi: string;
  mukellefleriYukle: () => Promise<void>;
  mukellefAdi: (k: {engagement_uuid: string; taxpayer_title?: string}) => string;
  sorunlar: Sorun[];
  yoksay: (anahtar: string) => void;
  bildirimler: BildirimSecimi;
  setBildirimler: (b: BildirimSecimi) => void;
  yenile: () => Promise<void>;
}

const Baglam = createContext<Merkez | null>(null);

export function MerkezSaglayici({children}: {children: ReactNode}) {
  const {t, dil} = useDil();
  const [ajan, setAjan] = useState<AjanDurumu>();
  const [yanitYok, setYanitYok] = useState(false);
  const [hizmet, setHizmet] = useState<HizmetSorunu | null>(null);
  const [duraklatildi, setDuraklatildi] = useState(false);
  const [yardimci, setYardimci] = useState<Yardimci>();
  const [kodAcik, setKodAcik] = useState(false);
  const [kodHali, setKodHali] = useState(false);
  const kodBekliyor = kodIstiyor(yardimci);
  if (kodBekliyor !== kodHali) {
    setKodHali(kodBekliyor);
    setKodAcik(kodBekliyor);
  }
  const [sgk, setSgk] = useState<SgkDurumu>();
  const [sgkGirisleri, setSgkGirisleri] = useState<SgkGirisi[]>([]);
  const [lucaGirisi, setLucaGirisi] = useState<LucaGirisi>();
  const [guncelleme, setGuncelleme] = useState<Guncelleme>();
  const [ofis, setOfis] = useState<OfisPaneli>();
  const [yeniBelge, setYeniBelge] = useState(0);
  const [indirilenler, setIndirilenler] = useState(() => depoOku<IndirilenDosya[]>('hakan.indirilenler', []));
  const [gecmis, setGecmis] = useState(() => depoOku<GecmisKaydi[]>('hakan.gecmis', []));
  const [yoksayilan, setYoksayilan] = useState(() => depoOku<string[]>('hakan.yoksay', []));
  const [mukellefler, setMukellefler] = useState<Mukellef[]>([]);
  const [mukellefHatasi, setMukellefHatasi] = useState('');
  const [bildirimler, setBildirimSecimi] = useState(() => depoOku<BildirimSecimi>('hakan.bildirimler', {sorun: true, luca: true}));

  const adlar = useMemo(() => new Map(mukellefler.map((m) => [m.id, m.ad])), [mukellefler]);
  const mukellefAdi = useCallback((k: {engagement_uuid: string; taxpayer_title?: string}) => k.taxpayer_title?.trim() || adlar.get(k.engagement_uuid) || t('common.taxpayer'), [adlar, t]);

  const yenile = useCallback(async () => {
    try {
      setAjan(await kabuk.ajan());
      setYanitYok(false);
    } catch {
      setYanitYok(true);
      try {
        setHizmet((await kabuk.hizmet()).problem ?? null);
      } catch {
        // Kabuk da yanıt vermedi.
      }
    }
  }, []);

  const mukellefleriYukle = useCallback(async () => {
    try {
      const {items} = await kabuk.mukellefler();
      setMukellefler((items ?? []).map((m) => ({id: m.uuid, ad: m.taxpayer_title?.trim() || t('common.taxpayer_unnamed')})).sort((a, b) => a.ad.localeCompare(b.ad, dil)));
      setMukellefHatasi('');
    } catch (e) {
      // Eski liste korunur.
      setMukellefHatasi(hataMetni(e, t, dil));
    }
  }, [dil, t]);

  const calisiyor = !!ajan?.signed_in && ajan.running;

  useEffect(() => {
    const dene = async <T,>(is: () => Promise<T>, yaz: (v: T) => void) => {
      try {
        yaz(await is());
      } catch {
        // O bölüm boş kalır; hata kullanıcının istediği bir işten gelmedi.
      }
    };
    void yenile();
    void dene(kabuk.ayarlar, (a) => setDuraklatildi(a.paused));
    void dene(kabuk.guncelleme, setGuncelleme);
    void dene(kabuk.hizmet, (h) => setHizmet(h.problem ?? null));
    const z = setInterval(() => void yenile(), TAZELEME);
    return () => clearInterval(z);
  }, [yenile]);

  // Ofise bağlanınca mükellefler ve bağlantılar okunur.
  useEffect(() => {
    if (!calisiyor) {
      setMukellefler([]);
      return;
    }
    const dene = async <T,>(is: () => Promise<T>, yaz: (v: T) => void) => {
      try {
        yaz(await is());
      } catch {
        // Bu bilgisayarda o bağlantı yok.
      }
    };
    void mukellefleriYukle();
    void dene(kabuk.ofisPaneli, setOfis);
    void dene(kabuk.lucaGirisi, setLucaGirisi);
    void dene(kabuk.sgkGirisleri, setSgkGirisleri);
    void dene(kabuk.sgkYardimcisi, setSgk);
    void (async () => {
      await dene(kabuk.codeInApp, setYardimci);
      await dene(kabuk.lucaOfis, setYardimci);
    })();
  }, [calisiyor, mukellefleriYukle]);

  useKabukOlayi('shell://paused', setDuraklatildi);
  useKabukOlayi('updater://status', setGuncelleme);
  useKabukOlayi('sidecar://health', (p) => {
    setHizmet(p);
    void yenile();
  });
  useKabukOlayi('sidecar://exit', () => setYanitYok(true));
  useKabukOlayi('office://new-documents', (o) => setYeniBelge((n) => n + (Number(o?.count) || 0)));
  useKabukOlayi('office://download', (o) => {
    if (!o?.name) return;
    const yeni = [{at: new Date().toISOString(), name: o.name, folder: o.folder ?? '', ok: !!o.ok}, ...indirilenler].slice(0, 10);
    setIndirilenler(yeni);
    depoYaz('hakan.indirilenler', yeni);
  });
  useKabukOlayi('sidecar://event', ({event, data}) => {
    if (event === 'helper') setYardimci(data as Yardimci);
    if (event === 'ready') void kabuk.codeInApp().then(setYardimci, () => undefined);
    if (event === 'helper_sgk') setSgk(data as SgkDurumu);
    if (event === 'helper.sgk_rejected') {
      void kabuk.sgkGirisleri().then(setSgkGirisleri, () => undefined);
    }
    if (event === 'upload') {
      const y = data as YuklemeSonucu;
      const gitti = y.outcome === 'uploaded' || y.outcome === 'duplicate';
      setGecmis((onceki) => {
        const yeni = [{at: new Date().toISOString(), name: y.name, taxpayer: adlar.get(y.engagement_uuid) ?? '', outcome: y.outcome, reason: gitti ? '' : (y.reason ?? '')}, ...onceki].slice(0, GECMIS_SINIRI);
        depoYaz('hakan.gecmis', yeni);
        return yeni;
      });
    }
    if (['ready', 'agent.heartbeat', 'auth.signed_out', 'agent.revoked', 'upload', 'transfer'].includes(event)) void yenile();
  });

  const sorunlar = useMemo(
    () => (calisiyor || yanitYok ? sorunlariTopla({ajan, hizmet, yardimci, sgkGirisleri, sgk, lucaGirisi, yoksayilan: new Set(yoksayilan), mukellefAdi, t}) : []),
    [ajan, calisiyor, hizmet, lucaGirisi, mukellefAdi, sgk, sgkGirisleri, t, yanitYok, yardimci, yoksayilan],
  );

  const yoksay = useCallback((anahtar: string) => {
    setYoksayilan((onceki) => {
      const yeni = [...onceki, anahtar].slice(-500);
      depoYaz('hakan.yoksay', yeni);
      return yeni;
    });
  }, []);
  const setBildirimler = useCallback((b: BildirimSecimi) => {
    setBildirimSecimi(b);
    depoYaz('hakan.bildirimler', b);
  }, []);

  useSistemBildirimleri({sorunlar, yardimci, bildirimler});

  const deger: Merkez = {
    ajan,
    yanitYok,
    hizmet,
    duraklatildi,
    setDuraklatildi,
    yardimci,
    setYardimci,
    kodAcik,
    setKodAcik,
    sgk,
    sgkGirisleri,
    setSgkGirisleri,
    lucaGirisi,
    setLucaGirisi,
    guncelleme,
    setGuncelleme,
    ofis,
    setOfis,
    yeniBelge,
    setYeniBelge,
    indirilenler,
    gecmis,
    mukellefler,
    mukellefHatasi,
    mukellefleriYukle,
    mukellefAdi,
    sorunlar,
    yoksay,
    bildirimler,
    setBildirimler,
    yenile,
  };
  return <Baglam value={deger}>{children}</Baglam>;
}

/**
 * Sistem bildirimi: yeni çıkan bir sorun ya da Luca'nın sizi beklemesi bir
 * kez söylenir. Sorun giderilip yeniden çıkarsa yine söylenir.
 */
function useSistemBildirimleri({sorunlar, yardimci, bildirimler}: {sorunlar: Sorun[]; yardimci?: Yardimci; bildirimler: BildirimSecimi}) {
  const {t} = useDil();
  const soylenen = useRef(new Set(depoOku<string[]>('hakan.bildirildi', [])));
  useEffect(() => {
    const suan = new Set<string>();
    const soyle = (anahtar: string, acik: boolean, baslik: string, metin: string) => {
      suan.add(anahtar);
      if (!soylenen.current.has(anahtar) && acik) void kabuk.bildir(baslik, metin).catch(() => undefined);
    };
    for (const s of sorunlar) if (s.bildir) soyle(s.id, s.yer === 'luca' ? bildirimler.luca : bildirimler.sorun, s.baslik, s.neden);
    const bekleme = yardimci?.current?.waiting;
    if (bekleme) soyle(`luca-bekliyor-${bekleme}`, bildirimler.luca, t('transfers.waiting_notice'), t(`transfers.wait_${bekleme}` as Anahtar));
    soylenen.current = suan;
    depoYaz('hakan.bildirildi', [...suan]);
  }, [bildirimler, sorunlar, t, yardimci]);
}

export function useMerkez(): Merkez {
  const b = use(Baglam);
  if (!b) throw new Error('MerkezSaglayici yok');
  return b;
}

export const klasorAdi = (yol: string) => yol.split(/[\\/]/).filter(Boolean).pop() ?? yol;
export const klasorEtiketi = (k: Klasor) => k.label?.trim() || klasorAdi(k.path);
