// Dil desteği (#1032). Metinler src/locales/<dil>/<ad>.json içindedir; anahtar
// düzeni web'dekiyle aynıdır (`ad.anahtar`, yer tutucu `{{x}}`). Yeni dil:
// klasörü ekleyin ve DILLER'e yazın.
import {InternationalizationProvider} from '@astryxdesign/core/i18n';
import astryxTr from '@astryxdesign/core/locales/tr-TR.generated.js';
import {createContext, use, useCallback, useEffect, useMemo, useState, type ReactNode} from 'react';
import enSettings from '../locales/en/settings.json';
import enAstryx from '../locales/en/astryx.json';
import enCommon from '../locales/en/common.json';
import enErrors from '../locales/en/errors.json';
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
import enPermissions from '../locales/en/permissions.json';
import trSettings from '../locales/tr/settings.json';
import trAstryx from '../locales/tr/astryx.json';
import trCommon from '../locales/tr/common.json';
import trErrors from '../locales/tr/errors.json';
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
import trPermissions from '../locales/tr/permissions.json';
// Yardımcının söylediği metinler: kod yardımcıdan gelir, iki dilin metni orada durur.
import enNotes from '../../../sidecar/notes/en.json';
import trNotes from '../../../sidecar/notes/tr.json';
import {shell} from '../tauri/shell';
import type {Note} from '../tauri/types';

const tr = {settings: trSettings, common: trCommon, errors: trErrors, nav: trNav, palette: trPalette, setup: trSetup, summary: trSummary, problems: trProblems, transfers: trTransfers, documents: trDocuments, web: trWeb, connections: trConnections, help: trHelp, layout: trLayout, guide: trGuide, permissions: trPermissions, notes: trNotes};
const en: typeof tr = {settings: enSettings, common: enCommon, errors: enErrors, nav: enNav, palette: enPalette, setup: enSetup, summary: enSummary, problems: enProblems, transfers: enTransfers, documents: enDocuments, web: enWeb, connections: enConnections, help: enHelp, layout: enLayout, guide: enGuide, permissions: enPermissions, notes: enNotes};

export const LANGUAGES = {tr: {name: 'Türkçe', label: 'tr-TR'}, en: {name: 'English', label: 'en-GB'}} as const;
export type Language = keyof typeof LANGUAGES;
const MESSAGES = {tr, en};

type Section = keyof typeof tr;
export type MessageKey = {[B in Section]: `${B}.${Extract<keyof (typeof tr)[B], string>}`}[Section];
export type Values = Record<string, string | number>;
export type Translate = (key: MessageKey, values?: Values) => string;

export function translator(language: Language): Translate {
  return (key, values) => {
    const i = key.indexOf('.');
    const section = MESSAGES[language][key.slice(0, i) as Section] as Record<string, string>;
    // Anahtar ekranda görünmez; eksik anahtarı tsc ve check.mjs yakalar.
    const text = section[key.slice(i + 1)] ?? '';
    return text.replace(/\{\{(\w+)\}\}/g, (_, name: string) => String(values?.[name] ?? ''));
  };
}

/**
 * Yardımcının metni kullanıcının dilinde. Kodu olmayan metin Luca'nın ya da
 * SGK'nın kendi iletisidir; çevrilmez, öyle olduğu söylenir.
 */
export function noteText(t: Translate, note: Note | null | undefined, text: string | null | undefined): string {
  if (note && note.code in trNotes) return t(`notes.${note.code}` as MessageKey, note.args);
  return text ? t('common.foreign', {text}) : '';
}

const STORAGE = 'hakan.language';

function savedLanguage(): Language {
  try {
    const d = localStorage.getItem(STORAGE);
    return d && d in LANGUAGES ? (d as Language) : 'tr';
  } catch {
    return 'tr';
  }
}

interface LanguageContext {
  language: Language;
  chooseLanguage: (d: Language) => void;
  t: Translate;
  /** Kısa tarih ve saat; okunamayan tarih boş döner. */
  time: (iso?: string | null) => string;
}

const Context = createContext<LanguageContext | null>(null);

export function LanguageProvider({children}: {children: ReactNode}) {
  const [language, setLanguage] = useState(savedLanguage);
  const chooseLanguage = useCallback((d: Language) => {
    setLanguage(d);
    try {
      localStorage.setItem(STORAGE, d);
    } catch {
      // Depo kapalıysa seçim bu oturumda geçerli.
    }
  }, []);
  useEffect(() => {
    document.documentElement.lang = language;
    // Tepsi menüsü ve sistem pencereleri de aynı dilde olsun.
    void shell.setLanguage(language).catch(() => undefined);
  }, [language]);
  const value = useMemo<LanguageContext>(() => {
    const label = LANGUAGES[language].label;
    return {
      language,
      chooseLanguage,
      t: translator(language),
      time: (iso) => {
        const d = iso ? new Date(iso) : null;
        if (!d || Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return '';
        return d.toLocaleString(label, {dateStyle: 'short', timeStyle: 'short'});
      },
    };
  }, [language, chooseLanguage]);
  return (
    <Context value={value}>
      <InternationalizationProvider
        locale={LANGUAGES[language].label}
        messages={{'tr-TR': astryxTr}}
        overrides={{'tr-TR': trAstryx, 'en-GB': enAstryx}}
      >
        {children}
      </InternationalizationProvider>
    </Context>
  );
}

export function useLanguage(): LanguageContext {
  const b = use(Context);
  if (!b) throw new Error('LanguageProvider is missing');
  return b;
}
