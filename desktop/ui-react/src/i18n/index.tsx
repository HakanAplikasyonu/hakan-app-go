// Dil desteği (#1032). Metinler src/locales/<dil>/<ad>.json içindedir; anahtar
// düzeni web'dekiyle aynıdır (`ad.anahtar`, yer tutucu `{{x}}`). Yeni dil:
// klasörü ekleyin ve DILLER'e yazın.
import {InternationalizationProvider} from '@astryxdesign/core/i18n';
import astryxTr from '@astryxdesign/core/locales/tr-TR.generated.js';
import {createContext, use, useCallback, useEffect, useMemo, useState, type ReactNode} from 'react';
import enAyarlar from '../locales/en/settings.json';
import enAstryx from '../locales/en/astryx.json';
import enOrtak from '../locales/en/common.json';
import enHatalar from '../locales/en/errors.json';
import enNav from '../locales/en/nav.json';
import enPalette from '../locales/en/palette.json';
import enSetup from '../locales/en/setup.json';
import enSummary from '../locales/en/summary.json';
import enProblems from '../locales/en/problems.json';
import enTransfers from '../locales/en/transfers.json';
import enDocuments from '../locales/en/documents.json';
import enWeb from '../locales/en/web.json';
import enConnections from '../locales/en/connections.json';
import enHelp from '../locales/en/help.json';
import enLayout from '../locales/en/layout.json';
import enGuide from '../locales/en/guide.json';
import trAyarlar from '../locales/tr/settings.json';
import trAstryx from '../locales/tr/astryx.json';
import trOrtak from '../locales/tr/common.json';
import trHatalar from '../locales/tr/errors.json';
import trNav from '../locales/tr/nav.json';
import trPalette from '../locales/tr/palette.json';
import trSetup from '../locales/tr/setup.json';
import trSummary from '../locales/tr/summary.json';
import trProblems from '../locales/tr/problems.json';
import trTransfers from '../locales/tr/transfers.json';
import trDocuments from '../locales/tr/documents.json';
import trWeb from '../locales/tr/web.json';
import trConnections from '../locales/tr/connections.json';
import trHelp from '../locales/tr/help.json';
import trLayout from '../locales/tr/layout.json';
import trGuide from '../locales/tr/guide.json';

const tr = {settings: trAyarlar, common: trOrtak, errors: trHatalar, nav: trNav, palette: trPalette, setup: trSetup, summary: trSummary, problems: trProblems, transfers: trTransfers, documents: trDocuments, web: trWeb, connections: trConnections, help: trHelp, layout: trLayout, guide: trGuide};
const en: typeof tr = {settings: enAyarlar, common: enOrtak, errors: enHatalar, nav: enNav, palette: enPalette, setup: enSetup, summary: enSummary, problems: enProblems, transfers: enTransfers, documents: enDocuments, web: enWeb, connections: enConnections, help: enHelp, layout: enLayout, guide: enGuide};

export const DILLER = {tr: {ad: 'Türkçe', etiket: 'tr-TR'}, en: {ad: 'English', etiket: 'en-GB'}} as const;
export type Dil = keyof typeof DILLER;
const METINLER = {tr, en};

type Bolum = keyof typeof tr;
export type Anahtar = {[B in Bolum]: `${B}.${Extract<keyof (typeof tr)[B], string>}`}[Bolum];
export type Degerler = Record<string, string | number>;
export type Cevir = (anahtar: Anahtar, degerler?: Degerler) => string;

export function cevirmen(dil: Dil): Cevir {
  return (anahtar, degerler) => {
    const i = anahtar.indexOf('.');
    const bolum = METINLER[dil][anahtar.slice(0, i) as Bolum] as Record<string, string>;
    const metin = bolum[anahtar.slice(i + 1)] ?? anahtar;
    return metin.replace(/\{\{(\w+)\}\}/g, (_, ad: string) => String(degerler?.[ad] ?? ''));
  };
}

const DEPO = 'hakan.dil';

function kayitliDil(): Dil {
  try {
    const d = localStorage.getItem(DEPO);
    return d && d in DILLER ? (d as Dil) : 'tr';
  } catch {
    return 'tr';
  }
}

interface DilBaglami {
  dil: Dil;
  dilSec: (d: Dil) => void;
  t: Cevir;
  /** Kısa tarih ve saat; okunamayan tarih boş döner. */
  zaman: (iso?: string | null) => string;
}

const Baglam = createContext<DilBaglami | null>(null);

export function DilSaglayici({children}: {children: ReactNode}) {
  const [dil, setDil] = useState(kayitliDil);
  const dilSec = useCallback((d: Dil) => {
    setDil(d);
    try {
      localStorage.setItem(DEPO, d);
    } catch {
      // Depo kapalıysa seçim bu oturumda geçerli.
    }
  }, []);
  useEffect(() => {
    document.documentElement.lang = dil;
  }, [dil]);
  const deger = useMemo<DilBaglami>(() => {
    const etiket = DILLER[dil].etiket;
    return {
      dil,
      dilSec,
      t: cevirmen(dil),
      zaman: (iso) => {
        const d = iso ? new Date(iso) : null;
        if (!d || Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return '';
        return d.toLocaleString(etiket, {dateStyle: 'short', timeStyle: 'short'});
      },
    };
  }, [dil, dilSec]);
  return (
    <Baglam value={deger}>
      <InternationalizationProvider
        locale={DILLER[dil].etiket}
        messages={{'tr-TR': astryxTr}}
        overrides={{'tr-TR': trAstryx, 'en-GB': enAstryx}}
      >
        {children}
      </InternationalizationProvider>
    </Baglam>
  );
}

export function useDil(): DilBaglami {
  const b = use(Baglam);
  if (!b) throw new Error('DilSaglayici yok');
  return b;
}
